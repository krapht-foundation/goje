package slots

import (
	"image"
	"image/color"
	"testing"

	"github.com/krapht-foundation/goje/engine"
	"github.com/krapht-foundation/goje/engine/enginetest"
	"github.com/krapht-foundation/goje/font"
	"github.com/krapht-foundation/goje/ui"
)

// bag30 is a backpack of 30 slots in 6 columns, so 5 rows, of which 3 show.
func bag30() *Grid {
	return &Grid{
		Origin: image.Pt(10, 20), Cols: 6, Count: 30, Rows: 3, Cell: image.Pt(10, 10), Spacing: 2,
		Drag: true, Style: ui.DefaultStyle(),
	}
}

func TestWindowMapsSlotNumbersOfTheWholeList(t *testing.T) {
	g := bag30()
	g.Offset = 2
	if !g.Rect(0).Empty() || !g.Rect(11).Empty() || !g.Rect(30).Empty() {
		t.Fatal("slots outside rows 2 to 4 have a rectangle")
	}
	if got := g.Rect(12); got.Min != g.Origin {
		t.Fatalf("slot 12 is at %v, want the origin", got)
	}
	if got := g.Rect(29).Max; got != g.Bounds().Max {
		t.Fatalf("the last slot ends at %v and the bounds at %v", got, g.Bounds().Max)
	}
	// At agrees with Rect on every pixel, also in the tail below the window that a Gap leaves.
	g.Gap = 6
	for _, g.Offset = range []int{0, 1, 2} {
		for y := 15; y < 80; y++ {
			for x := 5; x < 90; x++ {
				want := -1
				for i := range g.Count {
					if image.Pt(x, y).In(g.Rect(i)) {
						want = i
					}
				}
				if got := g.At(float64(x), float64(y)); got != want {
					t.Fatalf("Offset %d: At(%d, %d) = %d, want %d", g.Offset, x, y, got, want)
				}
			}
		}
	}
}

func TestOffsetOutOfRangeActsAsTheNearestEdge(t *testing.T) {
	for _, c := range []struct{ offset, first int }{{-4, 0}, {0, 0}, {2, 12}, {3, 12}, {1 << 40, 12}} {
		g := bag30()
		g.Offset = c.offset
		if got := g.At(11, 21); got != c.first {
			t.Errorf("Offset %d: the first visible slot is %d, want %d", c.offset, got, c.first)
		}
	}
	// A window of every row, or of more, or none, does not scroll.
	for _, rows := range []int{0, -1, 5, 9} {
		g := bag30()
		g.Rows, g.Offset = rows, 3
		if g.Scroll(1) != 0 || g.At(11, 21) != 0 || g.Rect(29).Empty() {
			t.Errorf("Rows %d scrolled", rows)
		}
	}
	empty := &Grid{Rows: 2, Offset: 5, Cell: image.Pt(4, 4)}
	if empty.Scroll(3) != 0 || !empty.Bounds().Empty() || empty.ScrollWheel(wheelAt(0, 0, 120)) != 0 {
		t.Fatal("a grid without slots scrolled")
	}
}

func TestScrollStopsAtTheFirstAndLastRow(t *testing.T) {
	g := bag30()
	if got := g.Scroll(-1); got != 0 {
		t.Fatalf("Scroll up from the top gave %d", got)
	}
	if got := g.Scroll(1); got != 1 {
		t.Fatalf("Scroll(1) gave %d", got)
	}
	if got := g.Scroll(99); got != 2 {
		t.Fatalf("Scroll past the end gave %d, want 2", got)
	}
}

func wheelAt(x, y float64, units int32) engine.Input {
	return engine.Input{
		Pointer: engine.Pointer{X: x, Y: y, Inside: true},
		Wheel:   engine.Wheel{Y: units},
	}
}

func TestWheelScrollsOneRowPerNotchOverTheGridOnly(t *testing.T) {
	g := bag30()
	in := wheelAt(15, 25, -engine.WheelNotch) // Toward the user: later rows.
	if got := g.ScrollWheel(in); got != 1 {
		t.Fatalf("a notch down gave offset %d", got)
	}
	if got := g.ScrollWheel(wheelAt(15, 25, engine.WheelNotch)); got != 0 {
		t.Fatalf("a notch up gave offset %d", got)
	}
	if got := g.ScrollWheel(wheelAt(200, 25, -engine.WheelNotch)); got != 0 {
		t.Fatalf("a wheel away from the grid scrolled to %d", got)
	}
	outside := wheelAt(15, 25, -engine.WheelNotch)
	outside.Pointer.Inside = false
	if got := g.ScrollWheel(outside); got != 0 {
		t.Fatalf("a wheel with the pointer outside the viewport scrolled to %d", got)
	}
	// Three notches in one tick are three rows, stopped at the end.
	if got := g.ScrollWheel(wheelAt(15, 25, -3*engine.WheelNotch)); got != 2 {
		t.Fatalf("three notches gave %d", got)
	}
}

func TestWheelFractionsAddUpAndDoNotPileUpAtTheEdge(t *testing.T) {
	g := bag30()
	g.Offset = 1
	for i := range 3 { // Three quarters of a notch each.
		got := g.ScrollWheel(wheelAt(15, 25, -90))
		if want := []int{1, 2, 2}[i]; got != want {
			t.Fatalf("tick %d: offset %d, want %d", i, got, want)
		}
	}
	// At the last row a big push is forgotten, so scrolling back needs a whole notch.
	g.ScrollWheel(wheelAt(15, 25, -119))
	g.ScrollWheel(wheelAt(15, 25, -600))
	if got := g.ScrollWheel(wheelAt(15, 25, 60)); got != 2 {
		t.Fatalf("half a notch back scrolled to %d", got)
	}
	if got := g.ScrollWheel(wheelAt(15, 25, 60)); got != 1 {
		t.Fatalf("a whole notch back scrolled to %d", got)
	}
}

func TestStepScrollsToTheSelection(t *testing.T) {
	g := bag30()
	g.Selected = 0
	for range 4 {
		g.Step(0, 1)
	}
	if g.Selected != 24 || g.Offset != 2 {
		t.Fatalf("selected %d at offset %d, want 24 at 2", g.Selected, g.Offset)
	}
	g.Step(0, -1)
	g.Step(0, -1)
	g.Step(0, -1)
	if g.Selected != 6 || g.Offset != 1 {
		t.Fatalf("selected %d at offset %d, want 6 at 1", g.Selected, g.Offset)
	}
	g.Selected = 0
	g.Reveal()
	if g.Offset != 0 {
		t.Fatalf("Reveal left offset %d for slot 0", g.Offset)
	}
	g.Selected = -1
	g.Offset = 1
	g.Reveal()
	if g.Offset != 1 {
		t.Fatal("Reveal moved the window for no selection")
	}
}

func TestClickAndMoveUseWholeListNumbers(t *testing.T) {
	g := bag30()
	g.Offset = 2
	x, y := center(g, 13)
	if res := g.Update(click(x, y)); res.Select != 13 || g.Selected != 13 {
		t.Fatalf("a click on the second visible slot selected %d", res.Select)
	}
	x2, y2 := center(g, 28)
	g.Update(engine.Input{PrimaryHeld: true, Pointer: engine.Pointer{X: x2, Y: y2, Inside: true}})
	res := g.Update(engine.Input{
		PrimaryRelease: engine.MousePress{X: x2, Y: y2, Valid: true},
		Pointer:        engine.Pointer{X: x2, Y: y2, Inside: true},
	})
	if !res.Moved || res.From != 13 || res.To != 28 {
		t.Fatalf("a drag reported %+v, want 13 to 28", res)
	}
}

func TestDragWhileScrolledAwayKeepsDraggingAndDrawsTheIcon(t *testing.T) {
	g := bag30()
	var drawn []image.Rectangle
	var slotsDrawn []int
	g.Icon = func(_ engine.Canvas, slot int, r image.Rectangle) {
		slotsDrawn = append(slotsDrawn, slot)
		drawn = append(drawn, r)
	}
	x, y := center(g, 1)
	g.Update(click(x, y))
	g.Update(
		engine.Input{PrimaryHeld: true, Pointer: engine.Pointer{X: x + 20, Y: y + 20, Inside: true}},
	)
	g.Scroll(2) // Row 0 leaves the window while slot 1 is being dragged.
	g.Update(
		engine.Input{PrimaryHeld: true, Pointer: engine.Pointer{X: x + 20, Y: y + 20, Inside: true}},
	)
	if slot, ok := g.Dragging(); !ok || slot != 1 {
		t.Fatalf("Dragging = %d, %v after scrolling", slot, ok)
	}
	g.Draw(&enginetest.Counter{}, font.Builtin())
	last := len(drawn) - 1
	if slotsDrawn[last] != 1 || drawn[last].Dx() != 10 || drawn[last].Dy() != 10 {
		t.Fatalf("the dragged icon was drawn for slot %d into %v", slotsDrawn[last], drawn[last])
	}
	for _, s := range slotsDrawn[:last] {
		if s < 12 || s > 29 {
			t.Fatalf("Icon was called for slot %d, which is outside the window", s)
		}
	}
	x2, y2 := center(g, 20)
	res := g.Update(engine.Input{
		PrimaryRelease: engine.MousePress{X: x2, Y: y2, Valid: true},
		Pointer:        engine.Pointer{X: x2, Y: y2, Inside: true},
	})
	if !res.Moved || res.From != 1 || res.To != 20 {
		t.Fatalf("dropping reported %+v, want 1 to 20", res)
	}
}

func TestHoverFollowsScrollingWithoutPointerMovement(t *testing.T) {
	g := bag30()
	in := engine.Input{Pointer: engine.Pointer{X: 11, Y: 21, Inside: true}}
	g.Update(in)
	if g.hot != 1 {
		t.Fatalf("hovered slot %d, want 0", g.hot-1)
	}
	g.Scroll(1)
	g.Update(in)
	if g.hot != 7 {
		t.Fatalf("hovered slot %d after scrolling, want 6", g.hot-1)
	}
}

func TestDrawVisitsOnlyTheWindow(t *testing.T) {
	g := bag30()
	g.Style.BorderWidth = 1
	var all, window enginetest.Counter
	g.Rows = 0
	g.Draw(&all, font.Builtin())
	g.Rows = 3
	g.Draw(&window, font.Builtin())
	// The window also draws its scroll bar, one call.
	if (window.Calls-1)*5 != all.Calls*3 {
		t.Fatalf("a window of 3 of 5 rows made %d calls against %d for all", window.Calls, all.Calls)
	}
}

// rectRecorder keeps the rectangles that a draw call paints.
type rectRecorder struct {
	enginetest.Counter
	rects []image.Rectangle
}

func (r *rectRecorder) Rect(x, y, w, h float32, _ color.NRGBA) {
	r.rects = append(r.rects, image.Rect(int(x), int(y), int(x+w), int(y+h)))
}

func TestScrollBarShowsTheWindowAndOnlyWhenTheGridScrolls(t *testing.T) {
	g := bag30() // Bounds are 10,20 to 80,54: 3 of 5 rows.
	g.Icon, g.Style.BorderWidth = nil, 1
	bar := func() []image.Rectangle {
		var r rectRecorder
		g.Draw(&r, font.Builtin())
		return r.rects[len(r.rects)-1:]
	}
	// The bar stands right of the slots: 34 pixels of track, a thumb of 3/5 of it.
	if got, want := bar()[0], image.Rect(81, 20, 83, 40); got != want {
		t.Fatalf("the bar at the top is %v, want %v", got, want)
	}
	g.Offset = 2
	if got, want := bar()[0], image.Rect(81, 34, 83, 54); got != want {
		t.Fatalf("the bar at the end is %v, want %v", got, want)
	}
	g.Offset = 1
	if got, want := bar()[0], image.Rect(81, 27, 83, 47); got != want {
		t.Fatalf("the bar in the middle is %v, want %v", got, want)
	}
	g.Rows = 0
	var r rectRecorder
	g.Draw(&r, font.Builtin())
	for _, got := range r.rects {
		if got.Dx() == 2 {
			t.Fatalf("a grid that shows every row drew the bar %v", got)
		}
	}
}

func TestGroupDrawsTheScrollBarOfAScrollingGrid(t *testing.T) {
	g := Group{Grids: []*Grid{bag30()}}
	var r rectRecorder
	g.Draw(&r, font.Builtin())
	if got, want := r.rects[len(r.rects)-1], image.Rect(81, 20, 83, 40); got != want {
		t.Fatalf("the last rectangle of a group is %v, want the bar %v", got, want)
	}
}
