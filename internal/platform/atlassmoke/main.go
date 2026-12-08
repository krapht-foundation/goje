// Command atlassmoke is the browser fixture of scripts/smoke-font-atlas.mjs. It packs the
// built-in font beside a checkered image and draws the transparent cells of both over a black
// background at many fractional sizes and positions, so that any texel of a neighboring cell
// that reaches the screen shows as a lit pixel.
package main

import (
	"context"
	"image"
	"image/color"
	"log"

	"github.com/krapht-foundation/goje/engine"
	"github.com/krapht-foundation/goje/engine/gmath"
	"github.com/krapht-foundation/goje/font"
	"github.com/krapht-foundation/goje/platform"
)

const (
	width, height = 320, 200
	cell          = 8
	slot          = 40
	// markerSize is the side of the white square in the lower-right corner of the frame.
	markerSize = 4
)

var white = color.NRGBA{R: 255, G: 255, B: 255, A: 255}

// checks is two transparent cells on the diagonal and two opaque ones between them, so each
// transparent cell has an opaque neighbor on every side that is inside the image.
func checks() *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, 2*cell, 2*cell))
	for y := range 2 * cell {
		for x := range 2 * cell {
			if (x/cell+y/cell)%2 == 1 {
				img.SetNRGBA(x, y, white)
			}
		}
	}
	return img
}

type scene struct {
	face   font.Face
	checks image.Point
}

func (*scene) Enter() error                                  { return nil }
func (*scene) Exit()                                         {}
func (*scene) Update(engine.Tick) (engine.Transition, error) { return engine.Transition{}, nil }

// Draw lays out slot-sized squares. Row 0 draws plain images, row 1 tinted ones, row 2 turned
// ones, and row 3 the blank glyph of the face. Every square has its own fractional offset and size.
func (s *scene) Draw(c engine.Canvas) {
	c.Clear(color.NRGBA{A: 255})
	// The marker shows that a frame was presented, which an all-black frame cannot.
	c.Rect(width-markerSize, height-markerSize, markerSize, markerSize, white)
	blank := image.Rectangle{Min: s.checks, Max: s.checks.Add(image.Pt(cell, cell))}
	diagonal := blank.Add(image.Pt(cell, cell))
	for col := range width / slot {
		f := float32(col)
		x, y := float32(col*slot)+1.3+f*0.17, 1.1+f*0.29
		size := float32(cell) * (1 + f*0.45)
		src := blank
		if col%2 == 1 {
			src = diagonal
		}
		c.Image(src, x, y, size, size)
		c.ImageTinted(src, x, y+slot, size, size, color.NRGBA{R: 255, G: 128, B: 64, A: 255})
		c.Push(
			gmath.Translate(float64(x)+float64(size)/2, float64(y)+2*slot+float64(size)/2).
				Then(gmath.Rotate(0.1 * float64(col+1))),
		)
		c.Image(src, -size/2, -size/2, size, size)
		c.Pop()
		s.face.Draw(c, " ", x, y+3*slot, 1+col%3, white)
	}
}

func main() {
	face := font.Builtin()
	atlas, at := platform.Pack(face.Image(), checks())
	scene := &scene{face: face.InAtlas(at[0]), checks: at[1]}
	config := platform.Config{Title: "atlas smoke", Width: width, Height: height, Image: atlas}
	if err := platform.Run(
		context.Background(),
		config,
		func() engine.Scene { return scene },
	); err != nil {
		log.Fatal(err)
	}
}
