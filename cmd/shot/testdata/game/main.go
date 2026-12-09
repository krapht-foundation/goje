// Command game is the scratch game that the test of cmd/shot builds. It is a 16x8 view with a red
// square that moves right by 2 for each tick that the right arrow is held and follows the pointer
// while the left button is down, drawn from the launch
// image of one green texel, and it never opens a window under the goje_shot tag. It enables the
// development overlay, which only a script that presses F3 shows.
package main

import (
	"context"
	"image"
	"image/color"
	"log"

	"github.com/krapht-foundation/goje/engine"
	"github.com/krapht-foundation/goje/platform"
)

type scene struct{ x int }

func (s *scene) Enter() error { return nil }
func (s *scene) Exit()        {}
func (s *scene) Update(t engine.Tick) (engine.Transition, error) {
	if t.Input.Held&engine.KeyArrowRight != 0 {
		s.x += 2
	}
	if t.Input.PrimaryHeld { // A dragged square follows the pointer.
		s.x = int(t.Input.Pointer.X)
	}
	return engine.Transition{}, nil
}

func (s *scene) Draw(c engine.Canvas) {
	c.Clear(color.NRGBA{A: 255})
	c.Rect(float32(s.x), 2, 4, 4, color.NRGBA{R: 255, A: 255})
	c.Image(image.Rect(0, 0, 1, 1), 0, 0, 2, 2) // The launch image is one green texel.
}

func main() {
	atlas := image.NewNRGBA(image.Rect(0, 0, 1, 1))
	atlas.SetNRGBA(0, 0, color.NRGBA{G: 255, A: 255})
	cfg := platform.Config{Title: "scratch", Width: 16, Height: 8, Image: atlas,
		DevOverlay: &platform.DevOverlay{Corner: platform.OverlayBottomRight}}
	if err := platform.Run(context.Background(), cfg, func() engine.Scene { return &scene{} }); err != nil {
		log.Fatal(err)
	}
}
