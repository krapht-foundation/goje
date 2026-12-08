package slots

import (
	"image"
	"image/color"
	"math"
	"testing"

	"github.com/krapht-foundation/goje/engine"
	"github.com/krapht-foundation/goje/engine/enginetest"
	"github.com/krapht-foundation/goje/font"
	"github.com/krapht-foundation/goje/ui"
)

// farm is the layout of the reference game: a hotbar row of nine and three backpack rows of nine
// after a gap, so 36 slots.
func farm() *Grid {
	return &Grid{
		Origin: image.Pt(10, 20), Cols: 9, Count: 36, Cell: image.Pt(20, 20), Spacing: 2,
		HotbarRows: 1, Gap: 6, NumberLabels: 9, Style: ui.DefaultStyle(),
	}
}

func click(x, y float64) engine.Input {
	return engine.Input{
		PrimaryPress: engine.MousePress{X: x, Y: y, Valid: true},
		PrimaryHeld:  true,
		Pointer:      engine.Pointer{X: x, Y: y, Inside: true},
	}
}

func center(g *Grid, i int) (x, y float64) {
	r := g.Rect(i)
	return float64(r.Min.X+r.Max.X) / 2, float64(r.Min.Y+r.Max.Y) / 2
}

func TestAtAgreesWithRectOnEveryPixel(t *testing.T) {
	for _, g := range []*Grid{
		farm(),
		{Origin: image.Pt(3, 4), Cols: 4, Count: 10, Cell: image.Pt(5, 7)},             // No spacing, a partial row.
		{Cols: 3, Count: 9, Cell: image.Pt(4, 4), Spacing: 1, HotbarRows: 2, Gap: 5},   // A two-row hotbar.
		{Cols: 3, Count: 9, Cell: image.Pt(4, 4), Spacing: -3, HotbarRows: 1, Gap: -9}, // Negative values act as 0.
		{Cols: 3, Count: 5, Cell: image.Pt(4, 4), HotbarRows: 9, Gap: 5},               // Every row is hotbar.
	} {
		for y := -3; y < 140; y++ {
			for x := -3; x < 140; x++ {
				want := -1
				for i := range g.Count {
					if image.Pt(x, y).In(g.Rect(i)) {
						want = i
					}
				}
				if got := g.At(float64(x), float64(y)); got != want {
					t.Fatalf("grid %+v: At(%d, %d) = %d, want %d", *g, x, y, got, want)
				}
			}
		}
	}
}

func TestGapSeparatesHotbarFromBackpack(t *testing.T) {
	g := farm()
	if g.Rect(9).Min.Y-g.Rect(8).Max.Y != g.Spacing+g.Gap {
		t.Fatalf("hotbar ends at %v and the backpack starts at %v", g.Rect(8), g.Rect(9))
	}
	if g.Rect(18).Min.Y-g.Rect(9).Max.Y != g.Spacing {
		t.Fatal("backpack rows are not evenly spaced")
	}
	if x, y := float64(g.Rect(0).Min.X), float64(g.Rect(8).Max.Y)+1; g.At(x, y) != -1 {
		t.Fatal("a point in the spacing hit a slot")
	}
	if x, y := float64(g.Rect(0).Min.X), float64(g.Rect(8).Max.Y+g.Spacing)+2; g.At(x, y) != -1 {
		t.Fatal("a point in the gap hit a slot")
	}
}

func TestBadGridsAreEmpty(t *testing.T) {
	g := farm()
	g.Count = 0
	nan, inf := math.NaN(), math.Inf(1)
	for _, g := range []*Grid{g, {Count: -5, Cols: 3, Cell: image.Pt(5, 5)}, {Count: 5, Cell: image.Pt(0, 5)}} {
		for _, p := range [][2]float64{{10, 20}, {0, 0}, {nan, 5}, {5, nan}, {inf, 5}, {-inf, 5}, {1e300, 1e300}} {
			if i := g.At(p[0], p[1]); i != -1 {
				t.Fatalf("At(%v) = %d on an empty grid", p, i)
			}
		}
		if got := g.Step(1, 1); got != -1 && g.Count < 1 {
			t.Fatalf("Step on a grid without slots returned %d", got)
		}
		var c enginetest.Counter
		g.Draw(&c, font.Builtin())
		if c.Calls != 0 {
			t.Fatalf("a grid with no drawable slot made %d draw calls", c.Calls)
		}
		if res := g.Update(click(12, 22)); res.Select != -1 || res.Moved {
			t.Fatalf("an empty grid reported %+v", res)
		}
	}
	// One column when Cols is below 1.
	one := &Grid{Count: 3, Cell: image.Pt(4, 4)}
	if one.Rect(2).Min != image.Pt(0, 8) || one.At(1, 9) != 2 {
		t.Fatalf("Cols 0 did not make one column: %v", one.Rect(2))
	}
	// Indexes outside the grid.
	for _, i := range []int{-1, 36, math.MaxInt, math.MinInt} {
		if !farm().Rect(i).Empty() {
			t.Fatalf("Rect(%d) is not empty", i)
		}
	}
	for _, p := range [][2]float64{{nan, nan}, {-inf, -inf}, {inf, inf}, {1e300, -1e300}} {
		if farm().At(p[0], p[1]) != -1 {
			t.Fatalf("At(%v) hit a slot", p)
		}
	}
}

func TestClickAndTapSelect(t *testing.T) {
	g := farm()
	x, y := center(g, 12)
	res := g.Update(click(x, y))
	if res.Select != 12 || g.Selected != 12 || res.Moved {
		t.Fatalf("click: %+v, selected %d", res, g.Selected)
	}
	// A tap shorter than a tick has a press and a release and no finger in Touches.
	g.Selected = 0
	x, y = center(g, 3)
	in := click(x, y)
	in.PrimaryRelease = engine.MousePress{X: x, Y: y, Valid: true}
	in.PrimaryHeld = false
	if res := g.Update(in); res.Select != 3 || g.Selected != 3 {
		t.Fatalf("tap: %+v, selected %d", res, g.Selected)
	}
	// A press in the gap, off the grid, or with no press at all changes nothing.
	for _, p := range [][2]float64{{12, 20 + 22 + 3}, {0, 0}, {400, 400}} {
		if res := g.Update(click(p[0], p[1])); res.Select != -1 || g.Selected != 3 {
			t.Fatalf("press at %v: %+v, selected %d", p, res, g.Selected)
		}
	}
	if res := g.Update(engine.Input{}); res.Select != -1 {
		t.Fatalf("idle: %+v", res)
	}
}

func TestFingersOtherThanTheFirstAreIgnored(t *testing.T) {
	g := farm()
	g.Drag = true
	g.Selected = 7
	x, y := center(g, 1)
	var in engine.Input
	// Five fingers on five slots, none of which drives the pointer: no press edge, no selection.
	for i := range in.Touches {
		fx, fy := center(g, i)
		in.Touches[i] = engine.Touch{ID: uint32(i + 1), X: fx, Y: fy, Active: true}
	}
	if res := g.Update(in); res.Select != -1 || g.Selected != 7 || res.Moved {
		t.Fatalf("five fingers without a primary press: %+v, selected %d", res, g.Selected)
	}
	// The first finger lands, and with it the primary press: the slot under it is selected.
	in.PrimaryPress = engine.MousePress{X: x, Y: y, Valid: true}
	in.PrimaryHeld = true
	in.Pointer = engine.Pointer{X: x, Y: y, Inside: true}
	if res := g.Update(in); res.Select != 1 {
		t.Fatalf("first finger: %+v", res)
	}
}

func TestDrag(t *testing.T) {
	// The release is on slot 20 in every case that is not the cancel it names.
	g := farm()
	g.Drag = true
	x0, y0 := center(g, 2)
	x1, y1 := center(g, 20)

	var res Result
	step := func(in engine.Input) { res = g.Update(in) }
	move := func(x, y float64) engine.Input {
		return engine.Input{PrimaryHeld: true, Pointer: engine.Pointer{X: x, Y: y, Inside: true}}
	}
	release := func(x, y float64) engine.Input {
		return engine.Input{
			PrimaryRelease: engine.MousePress{X: x, Y: y, Valid: true},
			Pointer:        engine.Pointer{X: x, Y: y, Inside: true},
		}
	}

	step(click(x0, y0))
	if _, ok := g.Dragging(); ok {
		t.Fatal("a press alone is a drag")
	}
	step(move(x0+DragDistance-1, y0))
	if _, ok := g.Dragging(); ok {
		t.Fatal("a movement below the drag distance is a drag")
	}
	step(move(x0+DragDistance, y0))
	if from, ok := g.Dragging(); !ok || from != 2 {
		t.Fatalf("Dragging() = %d, %v", from, ok)
	}
	step(move(x1, y1))
	step(release(x1, y1))
	if !res.Moved || res.From != 2 || res.To != 20 || g.Selected != 2 {
		t.Fatalf("drop: %+v, selected %d", res, g.Selected)
	}
	if _, ok := g.Dragging(); ok {
		t.Fatal("the drag outlived its release")
	}

	for name, end := range map[string]engine.Input{
		"the same slot": release(x0, y0),
		"outside":       release(0, 0),
		"the gap":       release(x0, 20+22+3),
		"a lost button": {Pointer: engine.Pointer{X: x1, Y: y1, Inside: true}},
		"a click short": release(x0+1, y0),
		"another click": click(x0, y0), // A new press restarts instead of dropping.
	} {
		g.Selected = 0
		step(click(x0, y0))
		step(move(x1, y1))
		step(end)
		if res.Moved {
			t.Fatalf("%s: reported %+v", name, res)
		}
		if _, ok := g.Dragging(); ok && name != "another click" {
			t.Fatalf("%s: still dragging", name)
		}
		step(release(x1, y1)) // A stray release after a cancel is not a drop.
		if res.Moved {
			t.Fatalf("%s: a later release dropped %+v", name, res)
		}
	}

	// Drag off: the same gesture only selects.
	g.Drag = false
	step(click(x0, y0))
	step(move(x1, y1))
	step(release(x1, y1))
	if res.Moved {
		t.Fatalf("drag off reported %+v", res)
	}
	if _, ok := g.Dragging(); ok {
		t.Fatal("drag off dragged")
	}
}

func TestDraggedIconFollowsThePointer(t *testing.T) {
	g := farm()
	g.Drag = true
	var drawn []int
	var ghost image.Rectangle
	g.Icon = func(_ engine.Canvas, slot int, r image.Rectangle) {
		drawn = append(drawn, slot)
		if slot == 4 {
			ghost = r
		}
	}
	x, y := center(g, 4)
	g.Update(click(x, y))
	g.Update(engine.Input{PrimaryHeld: true, Pointer: engine.Pointer{X: 200, Y: 90, Inside: true}})
	var c enginetest.Counter
	g.Draw(&c, font.Builtin())
	if len(drawn) != g.Count { // Every slot but the dragged one, and the ghost.
		t.Fatalf("icon calls: %d for %d slots", len(drawn), g.Count)
	}
	// Slot 4 is drawn once, by the ghost, centered on the pointer, and not in its own cell.
	if ghost != image.Rect(190, 80, 210, 100) {
		t.Fatalf("the dragged icon was drawn into %v", ghost)
	}
	count := 0
	for _, s := range drawn {
		if s == 4 {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("slot 4 was drawn %d times", count)
	}
}

func TestNavigate(t *testing.T) {
	g := farm()
	press := func(key engine.Keys) engine.Input { return engine.Input{Pressed: key} }

	g.Selected = 0
	for _, c := range []struct {
		key  engine.Keys
		want int
	}{
		{engine.KeyArrowRight, 1}, {engine.KeyArrowLeft, 0}, {engine.KeyArrowLeft, 0}, // The left edge stops.
		{engine.KeyArrowUp, 0}, {engine.KeyArrowDown, 9}, {engine.KeyArrowDown, 18},
	} {
		if got := g.Navigate(press(c.key)); got != c.want || g.Selected != c.want {
			t.Fatalf("%v: got %d, want %d", c.key, got, c.want)
		}
	}
	if got := g.Navigate(engine.Input{}); got != -1 {
		t.Fatalf("no input moved to %d", got)
	}
	g.Selected = 35
	if got := g.Navigate(press(engine.KeyArrowRight)); got != 35 {
		t.Fatalf("right of the last slot is %d", got)
	}
	// A partial last row: moving down from a column it lacks lands on its last slot.
	p := &Grid{Cols: 4, Count: 10, Cell: image.Pt(4, 4), Selected: 3}
	p.Step(0, 1)
	p.Step(0, 1)
	if p.Selected != 9 {
		t.Fatalf("down into a partial row: %d", p.Selected)
	}
	// An out-of-range selection starts at 0, and a grid without slots has none.
	p.Selected = -7
	if p.Step(0, 0) != 0 {
		t.Fatalf("Step from -7 selected %d", p.Selected)
	}
	p.Selected = 1 << 40
	if p.Step(0, 0) != 9 {
		t.Fatalf("Step from a huge index selected %d", p.Selected)
	}
	if (&Grid{}).Step(1, 1) != -1 || (&Grid{}).Navigate(press(engine.KeyArrowDown)) != -1 {
		t.Fatal("a grid without slots stepped")
	}
}

func TestNavigateGamepad(t *testing.T) {
	g := farm()
	pad := func(b engine.GamepadButtons, lx, ly int8) (in engine.Input) {
		in.Gamepads[1] = engine.Gamepad{Buttons: b, LeftX: lx, LeftY: ly}
		return in
	}
	// A direction that is already held when the grid first sees the pad is not a press.
	if got := g.Navigate(pad(engine.GamepadRight, 0, 0)); got != -1 {
		t.Fatalf("a held D-pad moved to %d", got)
	}
	if got := g.Navigate(pad(engine.GamepadRight, 0, 0)); got != -1 {
		t.Fatalf("holding the D-pad repeated to %d", got)
	}
	g.Navigate(pad(0, 0, 0))
	if got := g.Navigate(pad(engine.GamepadRight, 0, 0)); got != 1 {
		t.Fatalf("D-pad right: %d", got)
	}
	g.Navigate(pad(0, 0, 0))
	if got := g.Navigate(pad(0, 0, 100)); got != 10 {
		t.Fatalf("stick down: %d", got)
	}
	if got := g.Navigate(pad(0, 0, 100)); got != -1 {
		t.Fatalf("holding the stick repeated to %d", got)
	}
	g.Navigate(pad(0, 0, 0))
	if got := g.Navigate(pad(0, -100, 0)); got != 9 {
		t.Fatalf("stick left: %d", got)
	}
	g.Navigate(pad(0, 0, 0))
	if got := g.Navigate(pad(engine.GamepadUp, 0, 0)); got != 0 {
		t.Fatalf("D-pad up: %d", got)
	}
}

// glyphs records the quads of the drawn text and every icon call.
type glyphs struct {
	enginetest.Counter
	quads []image.Rectangle
}

func (g *glyphs) ImageTinted(src image.Rectangle, x, y, w, h float32, t color.NRGBA) {
	g.quads = append(g.quads, image.Rect(int(x), int(y), int(x+w), int(y+h)))
	g.Counter.ImageTinted(src, x, y, w, h, t)
}

func TestStackCounts(t *testing.T) {
	g := farm()
	g.NumberLabels = 0
	g.Count = 1
	g.Cell = image.Pt(28, 28)
	g.Selected = -1
	face := font.Builtin()
	for _, c := range []struct{ n, glyphs int }{
		{-5, 0}, {0, 0}, {1, 0}, {2, 1}, {10, 2}, {99, 2}, {100, 3}, {math.MaxInt, 3},
	} {
		g.Stack = func(int) int { return c.n }
		var rec glyphs
		g.Draw(&rec, face)
		if len(rec.quads) != c.glyphs {
			t.Fatalf("count %d drew %d glyphs, want %d", c.n, len(rec.quads), c.glyphs)
		}
		for _, q := range rec.quads {
			if !q.In(g.Rect(0).Inset(1)) {
				t.Fatalf("count %d drew a glyph at %v outside the slot %v", c.n, q, g.Rect(0))
			}
			if q.Max.X > g.Rect(0).Max.X-2 || q.Max.Y > g.Rect(0).Max.Y-2 {
				t.Fatalf("count %d drew a glyph at %v off the bottom right", c.n, q)
			}
		}
	}
	// 12 is drawn as "1" then "2", left to right, ending at the right edge.
	g.Stack = func(int) int { return 12 }
	var rec glyphs
	g.Draw(&rec, face)
	if len(rec.quads) != 2 ||
		rec.quads[0].Max.X != rec.quads[1].Min.X && rec.quads[0].Max.X > rec.quads[1].Min.X ||
		rec.quads[1].Max.X != g.Rect(0).Max.X-2 {
		t.Fatalf("count 12 drew %v in %v", rec.quads, g.Rect(0))
	}
}

func TestNumberLabels(t *testing.T) {
	g := farm()
	g.Selected = -1
	var rec glyphs
	g.Draw(&rec, font.Builtin())
	if len(rec.quads) != 9 {
		t.Fatalf("nine numbered slots drew %d glyphs", len(rec.quads))
	}
	for i, q := range rec.quads {
		if !q.In(g.Rect(i)) {
			t.Fatalf("label %d is at %v, outside %v", i+1, q, g.Rect(i))
		}
	}
	g.NumberLabels = 12
	rec = glyphs{}
	g.Draw(&rec, font.Builtin())
	if len(rec.quads) != 9+2+2+2 {
		t.Fatalf("labels 1 to 12 drew %d glyphs, want 15", len(rec.quads))
	}
}

func TestSelectedAndHoveredSlotsLookDifferent(t *testing.T) {
	hash := func(selected int, hover bool) uint64 {
		g := farm()
		g.Selected = selected
		if hover {
			x, y := center(g, 5)
			g.Update(engine.Input{Pointer: engine.Pointer{X: x, Y: y, Inside: true}})
		}
		var c enginetest.Counter
		g.Draw(&c, font.Builtin())
		return c.Hash()
	}
	plain, sel, hov := hash(-1, false), hash(5, false), hash(-1, true)
	if plain == sel || plain == hov || sel == hov {
		t.Fatalf("plain %x, selected %x, hovered %x", plain, sel, hov)
	}
	if hash(-3, false) != plain || hash(36, false) != plain || hash(math.MaxInt, false) != plain {
		t.Fatal("a selection outside the grid highlighted a slot")
	}
}

func TestUpdateAndDrawAllocateNothing(t *testing.T) {
	g := farm()
	g.Drag = true
	g.Icon = func(c engine.Canvas, _ int, r image.Rectangle) {
		c.Image(image.Rect(0, 0, 16, 16), float32(r.Min.X), float32(r.Min.Y), 16, 16)
	}
	g.Stack = func(i int) int { return i * 37 }
	var c enginetest.Counter
	face := font.Builtin()
	x, y := center(g, 2)
	g.Update(click(x, y))
	g.Update(engine.Input{PrimaryHeld: true, Pointer: engine.Pointer{X: 90, Y: 90, Inside: true}})
	in := click(x, y)
	in.Pressed = engine.KeyArrowDown
	if n := testing.AllocsPerRun(100, func() {
		g.Update(in)
		g.Navigate(in)
		g.Draw(&c, face)
	}); n != 0 {
		t.Fatalf("%v allocations per Update, Navigate and Draw", n)
	}
}

func BenchmarkDraw(b *testing.B) {
	g := farm()
	g.Icon = func(c engine.Canvas, _ int, r image.Rectangle) {
		c.Image(image.Rect(0, 0, 16, 16), float32(r.Min.X), float32(r.Min.Y), 16, 16)
	}
	g.Stack = func(i int) int { return i + 2 }
	var c enginetest.Counter
	face := font.Builtin()
	b.ReportAllocs()
	for b.Loop() {
		g.Draw(&c, face)
	}
}
