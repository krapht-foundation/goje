package main

import (
	"hash/fnv"
	"image"
	"image/color"
	"math"
	"testing"

	"github.com/krapht-foundation/goje/engine"
	"github.com/krapht-foundation/goje/engine/gmath"
)

// hashCanvas folds every drawing call, with its exact arguments, into a hash, so that a
// change to how a frame is computed shows up even when it moves a pixel by one bit.
type hashCanvas struct {
	engine.CanvasDefaults
	h      uint64
	calls  int
	behind float64 // 1 − Alpha, so that the zero value draws the latest state.
}

func (c *hashCanvas) Alpha() float64 { return 1 - c.behind }

func (c *hashCanvas) Push(m gmath.Affine) {
	c.mix(6, math.Float64bits(m.XX), math.Float64bits(m.XY), math.Float64bits(m.X0),
		math.Float64bits(m.YX), math.Float64bits(m.YY), math.Float64bits(m.Y0))
}

func (c *hashCanvas) Pop() { c.mix(7) }

func (c *hashCanvas) mix(vs ...uint64) {
	c.calls++
	h := fnv.New64a()
	var b [8]byte
	for _, v := range append([]uint64{c.h}, vs...) {
		for i := range b {
			b[i] = byte(v >> (8 * i))
		}
		_, _ = h.Write(b[:])
	}
	c.h = h.Sum64()
}

func f(v float32) uint64 { return uint64(math.Float32bits(v)) }

func rgba(t color.NRGBA) uint64 {
	return uint64(t.R)<<24 | uint64(t.G)<<16 | uint64(t.B)<<8 | uint64(t.A)
}

func (c *hashCanvas) Clear(t color.NRGBA) { c.mix(1, rgba(t)) }
func (c *hashCanvas) Rect(x, y, w, h float32, t color.NRGBA) {
	c.mix(2, f(x), f(y), f(w), f(h), rgba(t))
}

func (c *hashCanvas) Line(x1, y1, x2, y2, w float32, t color.NRGBA) {
	c.mix(3, f(x1), f(y1), f(x2), f(y2), f(w), rgba(t))
}

func (c *hashCanvas) Image(s image.Rectangle, x, y, w, h float32) {
	c.mix(
		4,
		uint64(s.Min.X),
		uint64(s.Min.Y),
		uint64(s.Max.X),
		uint64(s.Max.Y),
		f(x),
		f(y),
		f(w),
		f(h),
	)
}

func (c *hashCanvas) ImageTinted(s image.Rectangle, x, y, w, h float32, t color.NRGBA) {
	c.mix(
		5,
		uint64(s.Min.X),
		uint64(s.Min.Y),
		uint64(s.Max.X),
		uint64(s.Max.Y),
		f(x),
		f(y),
		f(w),
		f(h),
		rgba(t),
	)
}

// goldenFrames is the hash of the drawing calls of several frames of the scripted run: the
// camera, the projection, the swing's fan, and the dash afterimage all feed it. A change to how
// those are computed must leave it as it is, or change it on purpose.
const goldenFrames uint64 = 0x7edcde2228cf27e5

func TestFramesDrawTheSameCalls(t *testing.T) {
	w := newWorld(t)
	runtime, err := engine.Start(w.newScene)
	if err != nil {
		t.Fatal(err)
	}
	canvas := &hashCanvas{}
	for i, in := range script(900) {
		if err := runtime.Step(in); err != nil {
			t.Fatal(err)
		}
		if i%45 == 0 {
			if err := runtime.Draw(canvas); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := runtime.Stop(); err != nil {
		t.Fatal(err)
	}
	if canvas.calls < 1000 {
		t.Fatalf("only %d drawing calls, so the frames hardly exercise the scene", canvas.calls)
	}
	if canvas.h != goldenFrames {
		t.Errorf("frame hash %#x over %d calls, want %#x", canvas.h, canvas.calls, goldenFrames)
	}
}

// A host that draws between updates reports an Alpha below 1, and the hero, the enemies, and the
// camera then draw between their previous and latest positions.
func TestDrawInterpolatesBetweenUpdates(t *testing.T) {
	w := newWorld(t)
	runtime, err := engine.Start(w.newScene)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = runtime.Stop() }()
	for _, in := range script(300) {
		if err := runtime.Step(in); err != nil {
			t.Fatal(err)
		}
	}
	hashAt := func(alpha float64) uint64 {
		c := &hashCanvas{behind: 1 - alpha}
		if err := runtime.Draw(c); err != nil {
			t.Fatal(err)
		}
		return c.h
	}
	before, half, after := hashAt(0), hashAt(0.5), hashAt(1)
	if before == after || half == before || half == after {
		t.Errorf(
			"frames at alpha 0, 0.5, 1 hash %#x, %#x, %#x; each should differ",
			before,
			half,
			after,
		)
	}
}
