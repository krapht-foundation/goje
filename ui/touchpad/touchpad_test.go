package touchpad

import (
	"image"
	"math"
	"testing"

	"github.com/krapht-foundation/goje/engine"
	"github.com/krapht-foundation/goje/engine/enginetest"
	"github.com/krapht-foundation/goje/engine/rng"
	"github.com/krapht-foundation/goje/font"
)

// Three buttons side by side: left, right, and a wide one above.
const (
	left = iota
	right
	top
)

func newPad() *Pad {
	return &Pad{Buttons: []Button{
		left:  {Rect: image.Rect(0, 20, 20, 40), Label: "<"},
		right: {Rect: image.Rect(20, 20, 40, 40), Label: ">"},
		top:   {Rect: image.Rect(0, 0, 40, 20), Label: "UP"},
	}}
}

// at is a finger of the given ID.
type at struct {
	id   uint32
	x, y float64
}

// input builds one tick: the fingers in landing order. The first finger drives the pointer
// only through the edges that the caller adds with press and release.
func input(fingers ...at) (in engine.Input) {
	for i, f := range fingers {
		in.Touches[i] = engine.Touch{ID: f.id, X: f.x, Y: f.y, Active: true}
	}
	return in
}

func press(in engine.Input, x, y float64) engine.Input {
	in.PrimaryPress = engine.MousePress{X: x, Y: y, Valid: true}
	return in
}

func release(in engine.Input, x, y float64) engine.Input {
	in.PrimaryRelease = engine.MousePress{X: x, Y: y, Valid: true}
	return in
}

// state describes the pad as the three bit sets of its first three buttons.
func state(p *Pad) (held, pressed, released string) {
	row := func(f func(int) bool) string {
		b := []byte("...")
		for i := range 3 {
			if f(i) {
				b[i] = "LRT"[i]
			}
		}
		return string(b)
	}
	return row(p.Held), row(p.Pressed), row(p.Released)
}

func expect(t *testing.T, p *Pad, step, held, pressed, released string) {
	t.Helper()
	if h, pr, re := state(p); h != held || pr != pressed || re != released {
		t.Fatalf(
			"%s: held %s pressed %s released %s, want %s %s %s",
			step,
			h,
			pr,
			re,
			held,
			pressed,
			released,
		)
	}
}

func TestLandHoldLiftOutside(t *testing.T) {
	p := newPad()
	p.Update(press(input(at{1, 10, 30}), 10, 30))
	expect(t, p, "land", "L..", "L..", "...")
	if !p.Active {
		t.Fatal("a touch must activate the pad")
	}
	p.Update(input(at{1, 10, 30}))
	expect(t, p, "rest", "L..", "...", "...")
	p.Update(input(at{1, 10, 30}))
	expect(t, p, "rest again", "L..", "...", "...")
	// The finger slides off every button and lifts out there.
	p.Update(input(at{1, 100, 100}))
	expect(t, p, "slide off", "...", "...", "L..")
	p.Update(release(engine.Input{}, 100, 100))
	expect(t, p, "lift outside", "...", "...", "...")
}

func TestDragBetweenButtons(t *testing.T) {
	p := newPad()
	p.Update(press(input(at{1, 10, 30}), 10, 30))
	p.Update(input(at{1, 19.9, 30}))
	expect(t, p, "at the edge", "L..", "...", "...")
	p.Update(input(at{1, 20, 30}))
	expect(t, p, "across the shared edge", ".R.", ".R.", "L..")
	p.Update(input(at{1, 30, 10}))
	expect(t, p, "up to the top button", "..T", "..T", ".R.")
	p.Update(release(engine.Input{}, 30, 10))
	expect(t, p, "lift", "...", "...", "..T")
}

func TestTwoFingersOnOneButton(t *testing.T) {
	p := newPad()
	p.Update(press(input(at{1, 5, 25}), 5, 25))
	p.Update(input(at{1, 5, 25}, at{2, 15, 35}))
	expect(t, p, "second finger", "L..", "...", "...")
	// The first finger lifts, which is the pointer's release, and the second keeps the button.
	p.Update(release(input(at{2, 15, 35}), 5, 25))
	expect(t, p, "first lifts", "L..", "...", "...")
	// The second slides to the other button while a third lands on the first.
	p.Update(input(at{2, 25, 35}, at{3, 5, 25}))
	expect(t, p, "swap", "LR.", ".R.", "...")
	p.Update(input(at{3, 5, 25}))
	expect(t, p, "second lifts", "L..", "...", ".R.")
	p.Update(engine.Input{})
	expect(t, p, "last lifts", "...", "...", "L..")
}

func TestFiveFingersOnFiveButtonsAndOverlap(t *testing.T) {
	p := &Pad{}
	fingers := make([]at, 0, engine.MaxTouches)
	for i := range engine.MaxTouches {
		p.Buttons = append(p.Buttons, Button{Rect: image.Rect(10*i, 0, 10*i+10, 10)})
		fingers = append(fingers, at{uint32(i + 1), float64(10*i + 5), 5})
	}
	p.Update(input(fingers...))
	for i := range engine.MaxTouches {
		if !p.Held(i) || !p.Pressed(i) || p.Released(i) {
			t.Fatalf(
				"button %d: held %v pressed %v released %v",
				i,
				p.Held(i),
				p.Pressed(i),
				p.Released(i),
			)
		}
	}
	// Two buttons that overlap are both held by one finger.
	p.Buttons = []Button{{Rect: image.Rect(0, 0, 10, 10)}, {Rect: image.Rect(5, 0, 15, 10)}}
	p.Update(input(at{1, 7, 5}))
	if !p.Held(0) || !p.Held(1) {
		t.Fatal("a finger on two overlapping buttons holds both")
	}
}

func TestQuickTapAndInactivePad(t *testing.T) {
	p := newPad()
	tap := release(press(engine.Input{}, 5, 25), 5, 25) // A tap with no entry in Touches.
	p.Update(tap)
	expect(t, p, "tap before any touch", "...", "...", "...")
	if p.Active {
		t.Fatal("a primary press must not activate the pad: a mouse click reports the same")
	}
	p.Update(input(at{1, 100, 100}))
	if !p.Active {
		t.Fatal("a finger anywhere must activate the pad")
	}
	p.Update(tap)
	expect(t, p, "quick tap", "...", "L..", "L..")
	p.Update(press(engine.Input{}, 5, 25)) // A press whose release has not come yet.
	expect(t, p, "press without a release", "...", "L..", "...")
	p.Update(press(engine.Input{}, 100, 100))
	expect(t, p, "tap off the buttons", "...", "...", "...")
	// A pad that a game shows by hand reads taps at once.
	manual := &Pad{Buttons: p.Buttons, Active: true}
	manual.Update(tap)
	expect(t, manual, "manual", "...", "L..", "L..")
}

// TestFirstFingerIsThePointer plays the rules that engine.Input documents for a first finger
// that lands alone, a second one that lands later, and the first lifting while the second stays:
// the first drives the primary edges, the second appears only in Touches, and the pad reads the
// same buttons either way.
func TestFirstFingerIsThePointer(t *testing.T) {
	p := newPad()
	p.Update(press(input(at{1, 5, 25}), 5, 25)) // The first finger lands on left: pointer and touch.
	expect(t, p, "first lands", "L..", "L..", "...")
	p.Update(input(at{1, 5, 25}, at{2, 30, 30})) // The second lands: no primary press.
	expect(t, p, "second lands", "LR.", ".R.", "...")
	p.Update(release(input(at{2, 30, 30}), 5, 25)) // The first lifts: the release is the pointer's.
	expect(t, p, "first lifts", ".R.", "...", "L..")
	p.Update(input(at{2, 30, 30})) // The second stays, and the pointer stays up.
	expect(t, p, "second stays", ".R.", "...", "...")
	p.Update(engine.Input{})
	expect(t, p, "second lifts", "...", "...", ".R.")
}

func TestFocusLossReleasesEverything(t *testing.T) {
	p := newPad()
	p.Update(input(at{1, 5, 25}, at{2, 30, 30}))
	p.Update(engine.Input{}) // The host clears every touch without a release edge.
	expect(t, p, "focus lost", "...", "...", "LR.")
	if !p.Active {
		t.Fatal("the pad must stay active")
	}
}

func TestHitTestEdgesAndHostileCoordinates(t *testing.T) {
	p := &Pad{Buttons: []Button{{Rect: image.Rect(0, 0, 10, 10)}}}
	for _, c := range []struct {
		x, y float64
		in   bool
	}{
		{0, 0, true},
		{9.99, 9.99, true},
		{10, 5, false},
		{5, 10, false},
		{-0.5, 5, false},
		{5, -0.5, false}, // A truncation toward zero would put these on the button.
		{math.NaN(), 5, false},
		{5, math.NaN(), false},
		{math.Inf(1), 5, false},
		{math.Inf(-1), 5, false},
		{math.MaxFloat64, math.MaxFloat64, false},
		{1e300, -1e300, false},
	} {
		p.Update(input(at{1, c.x, c.y}))
		if p.Held(0) != c.in || p.Contains(c.x, c.y) != c.in {
			t.Errorf(
				"(%v, %v): held %v, contains %v, want %v",
				c.x,
				c.y,
				p.Held(0),
				p.Contains(c.x, c.y),
				c.in,
			)
		}
	}
	// An empty button has no cell, and an empty pad holds nothing.
	empty := &Pad{Buttons: []Button{{}}}
	empty.Update(input(at{1, 0, 0}))
	if empty.Held(0) || (&Pad{}).Contains(0, 0) {
		t.Fatal("an empty rectangle must hold nothing")
	}
}

func TestAnInactivePadContainsNoPoint(t *testing.T) {
	p := &Pad{Buttons: []Button{{Rect: image.Rect(0, 0, 20, 20)}}}
	if p.Contains(5, 5) {
		t.Fatal("an inactive pad swallows a tap")
	}
	p.Active = true
	if !p.Contains(5, 5) {
		t.Fatal("an active pad does not contain a point on a button")
	}
}

func TestIndicesOutsideTheButtonsAndMoreThan32Buttons(t *testing.T) {
	p := &Pad{}
	for i := range 40 {
		p.Buttons = append(p.Buttons, Button{Rect: image.Rect(i, 0, i+1, 1)})
	}
	p.Update(input(at{1, 5.5, 0.5}, at{2, 35.5, 0.5}))
	if !p.Held(5) || !p.Pressed(5) {
		t.Fatal("button 5 must be held")
	}
	if p.Held(35) || p.Contains(35.5, 0.5) {
		t.Fatal("a button after the 32nd must report nothing")
	}
	for _, i := range []int{-1, -1 << 62, 40, 1000, math.MaxInt, math.MinInt} {
		if p.Held(i) || p.Pressed(i) || p.Released(i) {
			t.Fatalf("index %d reported", i)
		}
	}
	p.Update(input(at{1, 31.5, 0.5}))
	if !p.Held(31) || p.Held(5) || !p.Released(5) {
		t.Fatal("button 31 is the last that the pad reads")
	}
}

// TestSweepGoldenHash feeds seeded random fingers and taps and hashes what the pad reports, so
// the pad must give the same bits natively, as WebAssembly, and on linux/amd64. It also checks
// what must hold on every tick: a button that is Pressed and not Released is Held, one that is
// Released and not Pressed is not Held, and Pressed and Released together are a tap.
func TestSweepGoldenHash(t *testing.T) {
	const want = 0xaaaad268aad72970
	r := rng.New(31)
	p := newPad()
	h := uint64(14695981039346656037)
	for tick := range 5000 {
		var in engine.Input
		for i := range r.IntN(engine.MaxTouches + 1) {
			in.Touches[i] = engine.Touch{
				ID:     uint32(i + 1),
				X:      float64(r.IntN(480))/8 - 5,
				Y:      float64(r.IntN(360))/8 - 5,
				Active: true,
			}
		}
		if r.Chance(1, 4) {
			in.PrimaryPress = engine.MousePress{
				X:     float64(r.IntN(400)) / 8,
				Y:     float64(r.IntN(320)) / 8,
				Valid: true,
			}
		}
		if r.Chance(1, 4) {
			in.PrimaryRelease = engine.MousePress{
				X:     float64(r.IntN(400)) / 8,
				Y:     float64(r.IntN(320)) / 8,
				Valid: true,
			}
		}
		p.Update(in)
		for i := range 3 {
			if p.Held(i) && p.Released(i) ||
				p.Pressed(i) && !p.Held(i) && !p.Released(i) && in.PrimaryRelease.Valid {
				t.Fatalf(
					"tick %d button %d: held %v pressed %v released %v",
					tick,
					i,
					p.Held(i),
					p.Pressed(i),
					p.Released(i),
				)
			}
		}
		for _, set := range [...]uint32{p.held, p.pressed, p.released} {
			h = (h ^ uint64(set)) * 1099511628211
		}
	}
	if h != want {
		t.Fatalf("golden hash = %#x, want %#x", h, uint64(want))
	}
}

func TestDrawShowsActiveButtonsAndHeldState(t *testing.T) {
	face := font.Builtin()
	p := newPad()
	var c enginetest.Counter
	p.Draw(&c, face, DefaultStyle())
	if c.Calls != 0 {
		t.Fatalf("an inactive pad drew %d calls", c.Calls)
	}
	p.Active = true
	p.Draw(&c, face, DefaultStyle())
	idle := c.Hash()
	if c.Calls < 3 {
		t.Fatalf("drew %d calls for 3 buttons", c.Calls)
	}
	p.Update(input(at{1, 5, 25}))
	c.Reset()
	p.Draw(&c, face, DefaultStyle())
	if c.Hash() == idle {
		t.Fatal("a held button must look different")
	}
	// Frames at rest are identical, and the pad's drawing allocates nothing.
	c.Reset()
	p.Draw(&c, face, DefaultStyle())
	again := c.Hash()
	c.Reset()
	p.Draw(&c, face, DefaultStyle())
	if c.Hash() != again {
		t.Fatal("two frames of the same state differ")
	}
	if n := testing.AllocsPerRun(
		100,
		func() { c.Reset(); p.Draw(&c, face, DefaultStyle()) },
	); n != 0 {
		t.Fatalf("Draw: %v allocations", n)
	}
}

func TestUpdateDoesNotAllocate(t *testing.T) {
	p := newPad()
	in := press(input(at{1, 5, 25}, at{2, 30, 30}), 5, 25)
	var sink bool
	if n := testing.AllocsPerRun(100, func() {
		p.Update(in)
		sink = p.Held(0) || p.Pressed(1) || p.Released(2) || p.Contains(1, 1)
	}); n != 0 {
		t.Fatalf("%v allocations", n)
	}
	_ = sink
}

func BenchmarkUpdateFiveFingersNineButtons(b *testing.B) {
	p := &Pad{}
	for i := range 9 {
		p.Buttons = append(p.Buttons, Button{Rect: image.Rect(40*i, 0, 40*i+38, 40)})
	}
	in := input(at{1, 10, 10}, at{2, 60, 10}, at{3, 130, 10}, at{4, 200, 10}, at{5, 300, 10})
	b.ReportAllocs()
	for range b.N {
		p.Update(in)
	}
}

func BenchmarkDraw(b *testing.B) {
	p := newPad()
	p.Active = true
	face := font.Builtin()
	style := DefaultStyle()
	var c enginetest.Counter
	b.ReportAllocs()
	for range b.N {
		c.Reset()
		p.Draw(&c, face, style)
	}
}
