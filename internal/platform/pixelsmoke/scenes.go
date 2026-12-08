package main

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"log"
	"strings"
	"sync"

	"github.com/krapht-foundation/goje/engine"
	"github.com/krapht-foundation/goje/engine/effects"
	"github.com/krapht-foundation/goje/engine/gmath"
	"github.com/krapht-foundation/goje/sprite"
)

const (
	width, height = 320, 200
	dt            = 1.0 / 60
)

// scenario is a named group of frames. A frame is one fixed picture: the same id always draws the
// same pixels, whatever the host's clock does, so a host's pixels can be compared with a reference.
type scenario struct {
	name  string
	steps int
}

// Scenarios are the pictures that the hosts are compared on. Their ids run on from one scenario
// to the next, so the id of a frame is the number of frames before it.
var scenarios = [...]scenario{
	{"transform", 4},
	{"backdrop", 4},
	{"effects", 6},
	{"clip", 8},
}

// Benchmark ids follow the compared frames. They draw a large board and a full particle pool and
// have no reference, because only the cost of drawing them is of interest.
var compared = func() (n int) {
	for _, s := range scenarios {
		n += s.steps
	}
	return n
}()

const (
	benchBoard = 24 // The id of the large board; see boardSide.
	benchPool  = 25 // The id of the full particle pool; see poolSize.
	idBits     = 5
)

const (
	boardSide = 100  // Tiles on a side of the benchmark board.
	poolSize  = 8192 // Particles in the benchmark pool.
)

// locate returns the scenario and step of a compared frame id.
func locate(id int) (name string, step int) {
	for _, s := range scenarios {
		if id < s.steps {
			return s.name, id
		}
		id -= s.steps
	}
	log.Fatalf("pixelsmoke: no frame %d", id)
	return "", 0
}

// The atlas regions, 16 by 16 texels each, in one row.
var (
	regionTest = image.Rect(
		0,
		0,
		16,
		16,
	) // Four colored quadrants with notches, a half-transparent row.
	regionFar    = image.Rect(16, 0, 32, 16) // An opaque backdrop tile with stripes.
	regionNear   = image.Rect(32, 0, 48, 16) // A backdrop tile that is mostly transparent.
	regionCross  = image.Rect(48, 0, 64, 16) // The first clip's frame.
	regionRing   = image.Rect(64, 0, 80, 16) // The second clip's frame.
	regionStripe = image.Rect(80, 0, 96, 16) // The overlay's first frame.
	regionSpot   = image.Rect(96, 0, 112, 16)
)

var atlasOnce = sync.OnceValue(func() *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, 128, 16))
	set := func(r image.Rectangle, f func(x, y int) color.NRGBA) {
		for y := range r.Dy() {
			for x := range r.Dx() {
				img.SetNRGBA(r.Min.X+x, r.Min.Y+y, f(x, y))
			}
		}
	}
	none := color.NRGBA{}
	set(regionTest, func(x, y int) color.NRGBA {
		switch {
		case x >= 14 && y < 8:
			return none
		case y == 15:
			return color.NRGBA{R: 255, G: 255, B: 255, A: 128}
		case x >= 2 && x < 6 && y >= 2 && y < 6:
			return color.NRGBA{R: 255, G: 255, B: 255, A: 255}
		case x < 8 && y < 8:
			return color.NRGBA{R: 220, G: 50, B: 50, A: 255}
		case y < 8:
			return color.NRGBA{R: 60, G: 200, B: 80, A: 255}
		case x < 8:
			return color.NRGBA{R: 50, G: 90, B: 230, A: 255}
		default:
			return color.NRGBA{R: 240, G: 210, B: 60, A: 255}
		}
	})
	set(regionFar, func(x, y int) color.NRGBA {
		switch {
		case x < 2 && y < 2:
			return color.NRGBA{R: 255, G: 255, B: 255, A: 255}
		case x == 3 || x == 4:
			return color.NRGBA{R: 120, G: 170, B: 240, A: 255}
		case y == 10 || y == 11:
			return color.NRGBA{R: 240, G: 150, B: 60, A: 255}
		default:
			return color.NRGBA{R: 30, G: 60, B: 110, A: 255}
		}
	})
	set(regionNear, func(x, y int) color.NRGBA {
		if (x+y)%8 < 2 {
			return color.NRGBA{R: 90, G: 180, B: 120, A: 255}
		}
		return none
	})
	set(regionCross, func(x, y int) color.NRGBA {
		if x >= 6 && x < 10 || y >= 6 && y < 10 {
			return color.NRGBA{R: 220, G: 50, B: 50, A: 255}
		}
		return none
	})
	set(regionRing, func(x, y int) color.NRGBA {
		// A frame 2 texels wide with a clear gap inside it, so that the cross shows through.
		if x < 2 || x >= 14 || y < 2 || y >= 14 {
			return color.NRGBA{R: 50, G: 90, B: 230, A: 255}
		}
		return none
	})
	set(regionStripe, func(x, y int) color.NRGBA {
		if (x+y)%6 < 2 {
			return color.NRGBA{R: 255, G: 255, B: 255, A: 255}
		}
		return none
	})
	set(regionSpot, func(x, y int) color.NRGBA {
		if x >= 4 && x < 12 && y >= 4 && y < 12 {
			return color.NRGBA{R: 250, G: 230, B: 60, A: 255}
		}
		return none
	})
	return img
})

// sheet is the atlas read back as a sprite sheet, so that the clip scenes play the library's own
// Machine over frames that the real decoder produced.
var sheetOnce = sync.OnceValues(func() (*sprite.Sheet, error) {
	var sheetPNG bytes.Buffer
	if err := png.Encode(&sheetPNG, atlasOnce()); err != nil {
		return nil, fmt.Errorf("encode sheet: %w", err)
	}
	frame := func(r image.Rectangle, ticks int) string {
		return fmt.Sprintf(`{"x":%d,"y":%d,"width":16,"height":16,"pivotX":8,"pivotY":8,"ticks":%d}`,
			r.Min.X, r.Min.Y, ticks)
	}
	clips := fmt.Sprintf(`{"version":2,"clips":[`+
		`{"name":"cross","frames":[%s]},{"name":"ring","frames":[%s]},{"name":"flash","frames":[%s,%s]}]}`,
		frame(regionCross, 600), frame(regionRing, 600), frame(regionStripe, 3), frame(regionSpot, 3))
	return sprite.Decode(&sheetPNG, strings.NewReader(clips))
})

func strip(c engine.Canvas, id int) {
	cell := func(i int, lit bool) {
		tint := color.NRGBA{A: 255}
		if lit {
			tint = color.NRGBA{R: 255, G: 255, B: 255, A: 255}
		}
		c.Rect(float32(4*i), 0, 4, 4, tint)
	}
	// The first cell is always lit, so that a frame that was never drawn cannot read as id 0.
	cell(0, true)
	for bit := range idBits {
		cell(bit+1, id>>bit&1 == 1)
	}
}

// bench is the state the benchmark frames keep between ticks.
type bench struct {
	ticks int
	pool  *effects.Particles
}

// draw paints the frame with the id. A scene may not leave a Push open.
func draw(c engine.Canvas, id int, b *bench) {
	c = latest{c}
	switch id {
	case benchBoard:
		drawBoard(c, b.ticks)
	case benchPool:
		c.Clear(color.NRGBA{R: 10, G: 10, B: 20, A: 255})
		if b.pool != nil {
			b.pool.Draw(c, view)
		}
	default:
		name, step := locate(id)
		switch name {
		case "transform":
			drawTransform(c, step)
		case "backdrop":
			drawBackdrop(c, step)
		case "effects":
			drawEffects(c, step)
		case "clip":
			drawClip(c, step)
		}
	}
	strip(c, id)
}

var view = engine.Camera{
	CenterX: width / 2,
	CenterY: height / 2,
	Width:   width,
	Height:  height,
	Zoom:    1,
}

func drawBoard(c engine.Canvas, tick int) {
	c.Clear(color.NRGBA{A: 255})
	for y := range boardSide {
		for x := range boardSide {
			src := regionFar
			if (x+y)%2 == 1 {
				src = regionNear
			}
			c.Image(src, float32(x*8-tick%400), float32(y*8-tick%300), 8, 8)
		}
	}
}

func drawTransform(c engine.Canvas, step int) {
	c.Clear(color.NRGBA{R: 24, G: 24, B: 32, A: 255})
	switch step {
	case 0: // Rotated about its center.
		c.Push(gmath.Rotate(0.35).Then(gmath.Translate(100, 100)))
		c.Image(regionTest, -24, -24, 48, 48)
		c.Pop()
	case 1: // Scaled by different factors on the two axes, beside the same image at its own size.
		c.Image(regionTest, 24, 140, 16, 16)
		c.Push(gmath.Scale(3, 2).Then(gmath.Translate(190, 50)))
		c.Image(regionTest, 0, 0, 16, 16)
		c.Pop()
	case 2: // Mirrored on its own and with a turn.
		c.Push(gmath.Scale(-1, 1).Then(gmath.Translate(80, 60)))
		c.Image(regionTest, 0, 0, 40, 40)
		c.Pop()
		c.Push(gmath.Scale(-1, 1).Then(gmath.Rotate(-0.5)).Then(gmath.Translate(220, 120)))
		c.Image(regionTest, -30, -30, 60, 60)
		c.Pop()
	case 3: // A group in a group, with a tint, a rectangle, and half alpha.
		c.Push(gmath.Scale(2, 2).Then(gmath.Translate(100, 70)))
		c.Push(gmath.Rotate(0.6).Then(gmath.Translate(20, 20)))
		c.ImageTinted(regionTest, -16, -16, 32, 32, color.NRGBA{R: 255, G: 160, B: 80, A: 255})
		c.Rect(-6, -6, 12, 4, color.NRGBA{R: 60, G: 220, B: 120, A: 255})
		c.Pop()
		c.Pop()
		c.ImageTinted(regionTest, 220, 130, 48, 48, color.NRGBA{R: 255, G: 255, B: 255, A: 180})
	}
}

// drawBackdrop draws two parallax layers and a world marker, each from the camera that follows the
// world by its own factor, at one of several camera positions.
func drawBackdrop(c engine.Canvas, step int) {
	// The positions keep the pixels' centers away from every texel boundary at the scales the hosts
	// use; TestPicturesWithoutTurnsAvoidTies checks that.
	centers := [...]gmath.Vec2{
		{X: 160, Y: 100},
		{X: 196.95, Y: 133.05},
		{X: -46.95, Y: 16.95},
		{X: 1003.05, Y: -333.05},
	}
	cam := view
	cam.CenterX, cam.CenterY = centers[step].X, centers[step].Y
	c.Clear(color.NRGBA{R: 10, G: 10, B: 14, A: 255})
	far := cam.Parallax(0.3)
	x, y := far.ToLogical(0, 0)
	engine.RepeatImage(c, cam, regionFar, x, y, 32, 32)
	near := cam.Parallax(0.6)
	x, y = near.ToLogical(0, 0)
	engine.RepeatImage(c, cam, regionNear, x, y, 48, 48)
	x, y = cam.ToLogical(200, 120)
	c.Rect(float32(x), float32(y), 10, 10, color.NRGBA{R: 255, G: 80, B: 80, A: 255})
}

// effectsBurst is a fan of sparks that fades while it falls.
var effectsBurst = effects.Burst{
	Count:     40,
	Life:      [2]float64{0.8, 1.2},
	Speed:     [2]float64{60, 140},
	Direction: -1.5708,
	Spread:    3.1416,
	Gravity:   gmath.Vec2{Y: 200},
	Drag:      0.5,
	Size:      [2]float64{6, 2},
	From:      color.NRGBA{R: 255, G: 220, B: 80, A: 255},
	To:        color.NRGBA{R: 255, G: 60, B: 20},
}

var flashTint = color.NRGBA{R: 255, G: 240, B: 200, A: 200}

// effectsStates lists what each step simulates: the ticks to run, the trauma to add first, and
// whether to trigger the flash first.
var effectsStates = [...]struct {
	ticks  int
	trauma float64
	flash  bool
}{{0, 0, false}, {10, 0, false}, {30, 0, false}, {25, 0.9, false}, {0, 0, true}, {15, 0, true}}

func drawEffects(c engine.Canvas, step int) {
	st := effectsStates[step]
	particles := effects.NewParticles(256, 42)
	particles.Emit(effectsBurst, gmath.Vec2{X: 160, Y: 100})
	var shake effects.Shake
	var flash effects.Flash
	shake.Add(st.trauma)
	if st.flash {
		flash.Trigger(flashTint, 0.5)
	}
	for range st.ticks {
		particles.Step(dt)
		shake.Step(dt)
		flash.Step(dt)
	}
	cam := view.Shift(shake.Offset(10).X, shake.Offset(10).Y)
	// A known background: two halves of different colors, with a grid of markers in the world.
	c.Clear(color.NRGBA{R: 60, G: 90, B: 60, A: 255})
	c.Rect(160, 0, 160, height, color.NRGBA{R: 70, G: 60, B: 90, A: 255})
	for i := range 4 {
		for j := range 3 {
			x, y := cam.ToLogical(float64(40+i*80), float64(40+j*60))
			c.Rect(float32(x), float32(y), 12, 12, color.NRGBA{R: 200, G: 200, B: 210, A: 255})
		}
	}
	particles.Draw(c, cam)
	flash.Draw(c, cam)
}

// clipStates lists what each step plays: the ticks to run, the tick of the swap to the ring clip,
// and the tick after which the overlay starts, with 0 for no overlay. The rule's blend is 6 ticks.
var clipStates = [...]struct{ ticks, swap, overlay int }{
	{1, 99, 0}, {3, 3, 0}, {6, 3, 0}, {8, 3, 0}, {12, 3, 0}, {12, 3, 12}, {16, 3, 12}, {19, 3, 12},
}

const clipBlend = 6

// clipFrames is what the machine shows at a step: the frame that fades out and its weight, the
// base frame, and the overlay frame, each with whether it shows.
type clipFrames struct {
	fade, base, over       sprite.Frame
	weight                 float64
	hasFade, hasBase, hasO bool
}

func clipAt(step int) clipFrames {
	sheet, err := sheetOnce()
	if err != nil {
		log.Fatal(err)
	}
	cross, _ := sheet.Clip("cross")
	ring, _ := sheet.Clip("ring")
	flash, _ := sheet.Clip("flash")
	st := clipStates[step]
	m := sprite.NewMachine()
	a, b := m.Add(cross), m.Add(ring)
	swap := false
	m.Rule(sprite.Rule{From: a, To: b, When: func() bool { return swap }, Blend: clipBlend})
	for tick := 1; tick <= st.ticks; tick++ {
		swap = tick == st.swap
		m.Step()
		if tick == st.overlay {
			m.Overlay(flash)
		}
	}
	var f clipFrames
	f.fade, f.weight, f.hasFade = m.Fade()
	f.base, f.hasBase = m.Frame()
	f.over, f.hasO = m.OverlayFrame()
	return f
}

func drawClip(c engine.Canvas, step int) {
	c.Clear(color.NRGBA{R: 40, G: 40, B: 48, A: 255})
	f := clipAt(step)
	const scale = 6
	frame := func(fr sprite.Frame, tint color.NRGBA) {
		x, y, w, h := fr.Destination(160, 100, scale)
		c.ImageTinted(fr.Source, x, y, w, h, tint)
	}
	// As docs/animation.md says: the frame that fades out is drawn under the current one, with its
	// alpha scaled by the weight, and the overlay over the base.
	if f.hasFade {
		frame(f.fade, color.NRGBA{R: 255, G: 255, B: 255, A: uint8(f.weight*255 + 0.5)})
	}
	if f.hasBase {
		frame(f.base, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
	}
	if f.hasO {
		frame(f.over, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
	}
}
