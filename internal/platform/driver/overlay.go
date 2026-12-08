package driver

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"strings"
	"time"

	"github.com/krapht-foundation/goje/engine"
	"github.com/krapht-foundation/goje/font"
)

// Overlay is the development overlay of a host: a panel of frame and runtime numbers drawn over the
// scene on the top layer. It is a host feature and not a scene: it reads the input that the host
// already holds and the clocks of the host, shows what it read, and feeds nothing back. The scene,
// its state hash, and the recorded paths never see it, and a run without an Overlay does none of
// its work. A hidden Overlay costs one key and one touch check per tick and one counter increment;
// only a visible one reads a clock, formats text, or draws.
//
// The glyphs come from the built-in font, which Compose appends below the launch image, so the
// overlay draws through the same canvas as the game. A Session calls it on the host loop and a
// caller must not use it from another goroutine.
type Overlay struct {
	// Lines returns extra lines to show below the built-in ones, or nil. It runs in the draw phase of
	// a frame while the overlay is visible, and must not change the game's state.
	Lines func() []string

	face    font.Face
	ready   bool // The font sheet is in the current texture.
	visible bool
	// fingers is whether the previous tick had four fingers down, so that holding them toggles once.
	fingers bool

	ticks uint64
	// The figures of the second in progress. The shown ones replace them when the second ends.
	windowStart          time.Duration
	started              bool
	frames, windowTicks  int
	updateSum, updateMax time.Duration
	drawSum, drawMax     time.Duration
	shown                stats
	hash                 uint64
	hashed               bool
	logical              image.Point
	scale                float64
}

// stats is what the panel shows of the last whole second.
type stats struct {
	fps                  int
	updateAvg, updateMax time.Duration
	drawAvg, drawMax     time.Duration
}

// Compose returns img with the font sheet appended below it, so that the sheet cannot overlap a
// region that the game draws, and remembers where it put it. The result is img when the sheet
// would make the texture taller than limit, which is 0 for no limit, and then the overlay draws
// nothing until a smaller image arrives. A new image is allocated; img is not changed.
func (o *Overlay) Compose(img *image.NRGBA, limit int) *image.NRGBA {
	sheet := font.Builtin().Image()
	bounds := img.Bounds()
	size := image.Pt(max(bounds.Dx(), sheet.Bounds().Dx()), bounds.Dy()+sheet.Bounds().Dy())
	if limit > 0 && (size.X > limit || size.Y > limit) {
		o.ready = false
		return img
	}
	out := image.NewNRGBA(image.Rectangle{Max: size})
	draw.Draw(out, bounds.Sub(bounds.Min), img, bounds.Min, draw.Src)
	draw.Draw(
		out,
		image.Rect(0, bounds.Dy(), sheet.Bounds().Dx(), size.Y),
		sheet,
		sheet.Bounds().Min,
		draw.Src,
	)
	o.face, o.ready = font.Builtin().InAtlas(image.Pt(0, bounds.Dy())), true
	return out
}

// observe reads the input of the tick that is about to run: F3, or the moment the fourth finger
// lands, switches the panel. Both still reach the scene, so a game that uses F3 for itself should
// leave the overlay unconfigured.
func (o *Overlay) observe(in engine.Input) {
	o.ticks++
	four := in.Touches[3].Active
	if in.Pressed.Has(engine.KeyF3) || four && !o.fingers {
		o.visible = !o.visible
	}
	o.fingers = four
}

// recordUpdate adds the time of one update to the second in progress.
func (o *Overlay) recordUpdate(d time.Duration) {
	o.windowTicks++
	o.updateSum += d
	o.updateMax = max(o.updateMax, d)
}

// recordFrame adds the time of one scene draw to the second in progress, and closes the second
// when now, a monotonic time from the host, is a second past its start.
func (o *Overlay) recordFrame(now, drawn time.Duration) {
	if !o.started {
		o.started, o.windowStart = true, now
	}
	o.frames++
	o.drawSum += drawn
	o.drawMax = max(o.drawMax, drawn)
	if now-o.windowStart < time.Second {
		return
	}
	o.shown = stats{fps: o.frames, updateMax: o.updateMax, drawMax: o.drawMax}
	if o.windowTicks > 0 {
		o.shown.updateAvg = o.updateSum / time.Duration(o.windowTicks)
	}
	o.shown.drawAvg = o.drawSum / time.Duration(o.frames)
	o.windowStart = now
	o.frames, o.windowTicks = 0, 0
	o.updateSum, o.updateMax, o.drawSum, o.drawMax = 0, 0, 0, 0
}

// lines formats the panel. The hash line exists only when the scene has a hash.
func (o *Overlay) lines() []string {
	s := o.shown
	lines := []string{
		fmt.Sprintf("FPS %d", s.fps),
		fmt.Sprintf("TICK %d", o.ticks),
		fmt.Sprintf("UPD %dus MAX %dus", s.updateAvg.Microseconds(), s.updateMax.Microseconds()),
		fmt.Sprintf("DRW %dus MAX %dus", s.drawAvg.Microseconds(), s.drawMax.Microseconds()),
	}
	if o.hashed {
		lines = append(lines, fmt.Sprintf("HASH %016x", o.hash))
	}
	lines = append(lines, fmt.Sprintf("VIEW %dx%d SCALE %.2f", o.logical.X, o.logical.Y, o.scale))
	if o.Lines != nil {
		lines = append(lines, o.Lines()...)
	}
	return lines
}

// drawPanel paints the panel at the upper-left corner of c and returns the rectangle it covers.
func (o *Overlay) drawPanel(c engine.Canvas) image.Rectangle {
	text := strings.Join(o.lines(), "\n")
	const pad = 2
	w, h := o.face.Measure(text, 1)
	c.Layer(maxLayer)
	c.Rect(0, 0, float32(w+2*pad), float32(h+2*pad), color.NRGBA{A: 160})
	o.face.Draw(c, text, pad, pad, 1, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
	return image.Rect(0, 0, w+2*pad, h+2*pad)
}
