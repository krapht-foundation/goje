package slots

import (
	"image"
	"testing"

	"github.com/krapht-foundation/goje/engine"
	"github.com/krapht-foundation/goje/engine/enginetest"
	"github.com/krapht-foundation/goje/font"
	"github.com/krapht-foundation/goje/ui"
)

// pair is a backpack of 6 slots at the left and 3 worn slots at the right.
func pair() (group *Group, bag, worn *Grid) {
	bag = &Grid{Cols: 3, Count: 6, Cell: image.Pt(10, 10), Drag: true, Style: ui.DefaultStyle()}
	worn = &Grid{
		Origin: image.Pt(100, 0),
		Cols:   1,
		Count:  3,
		Cell:   image.Pt(10, 10),
		Drag:   true,
		Style:  ui.DefaultStyle(),
	}
	return &Group{Grids: []*Grid{bag, worn}}, bag, worn
}

func drag(gr *Group, from, to image.Point) GroupResult {
	pf, pt := engine.Pointer{X: float64(from.X), Y: float64(from.Y), Inside: true},
		engine.Pointer{X: float64(to.X), Y: float64(to.Y), Inside: true}
	gr.Update(engine.Input{
		PrimaryPress: engine.MousePress{X: pf.X, Y: pf.Y, Valid: true}, PrimaryHeld: true, Pointer: pf,
	})
	gr.Update(engine.Input{PrimaryHeld: true, Pointer: pt})
	return gr.Update(
		engine.Input{PrimaryRelease: engine.MousePress{X: pt.X, Y: pt.Y, Valid: true}, Pointer: pt},
	)
}

func TestGroupMovesBetweenGridsBothWays(t *testing.T) {
	gr, _, _ := pair()
	res := drag(gr, image.Pt(5, 15), image.Pt(105, 25)) // Backpack slot 3 to worn slot 2.
	if !res.Moved || res.From != (Ref{0, 3}) || res.To != (Ref{1, 2}) {
		t.Fatalf("bag to worn reported %+v", res)
	}
	res = drag(gr, image.Pt(105, 5), image.Pt(25, 5)) // Worn slot 0 to backpack slot 2.
	if !res.Moved || res.From != (Ref{1, 0}) || res.To != (Ref{0, 2}) {
		t.Fatalf("worn to bag reported %+v", res)
	}
	res = drag(gr, image.Pt(5, 5), image.Pt(15, 5)) // Inside one grid.
	if !res.Moved || res.From != (Ref{0, 0}) || res.To != (Ref{0, 1}) {
		t.Fatalf("inside the bag reported %+v", res)
	}
}

func TestGroupDropsThatAreNoMove(t *testing.T) {
	gr, _, _ := pair()
	for name, to := range map[string]image.Point{
		"the dragged slot": {9, 9}, "outside every grid": {60, 60}, "an empty cell": {105, 45},
	} {
		res := drag(gr, image.Pt(1, 1), to)
		if res.Moved || res.From != none || res.To != none {
			t.Errorf("a drop on %s reported %+v", name, res)
		}
		if _, ok := gr.Dragging(); ok {
			t.Errorf("a drop on %s left the drag running", name)
		}
	}
}

func TestGroupSelectsInTheGridPressedAndDragsOnlyFromDragGrids(t *testing.T) {
	gr, bag, worn := pair()
	res := gr.Update(click(105, 15))
	if res.Select != (Ref{1, 1}) || worn.Selected != 1 || bag.Selected != 0 {
		t.Fatalf(
			"a press on the worn grid reported %+v with selections %d and %d",
			res,
			bag.Selected,
			worn.Selected,
		)
	}
	if res = gr.Update(engine.Input{}); res.Select != none || res.From != none {
		t.Fatalf("an idle tick reported %+v", res)
	}
	worn.Drag = false
	if res := drag(gr, image.Pt(105, 5), image.Pt(5, 5)); res.Moved {
		t.Fatalf("a grid without Drag started a drag: %+v", res)
	}
	if res := drag(gr, image.Pt(5, 5), image.Pt(105, 5)); !res.Moved {
		t.Fatalf("a grid without Drag could not receive: %+v", res)
	}
}

func TestGroupDragsFromAScrolledWindow(t *testing.T) {
	gr, bag, _ := pair()
	bag.Count, bag.Rows, bag.Offset = 12, 2, 1 // Slots 3 to 8 show.
	res := drag(gr, image.Pt(5, 5), image.Pt(105, 5))
	if !res.Moved || res.From != (Ref{0, 3}) || res.To != (Ref{1, 0}) {
		t.Fatalf("a drag from a scrolled grid reported %+v", res)
	}
}

func TestGroupDrawsTheDraggedIconOnceAboveEveryGrid(t *testing.T) {
	gr, bag, worn := pair()
	var order []int
	bag.Icon = func(_ engine.Canvas, slot int, _ image.Rectangle) { order = append(order, slot) }
	worn.Icon = func(_ engine.Canvas, slot int, _ image.Rectangle) { order = append(order, 100+slot) }
	pf, pt := engine.Pointer{X: 5, Y: 5, Inside: true}, engine.Pointer{X: 105, Y: 5, Inside: true}
	gr.Update(
		engine.Input{
			PrimaryPress: engine.MousePress{X: 5, Y: 5, Valid: true},
			PrimaryHeld:  true,
			Pointer:      pf,
		},
	)
	gr.Update(engine.Input{PrimaryHeld: true, Pointer: pt})
	if ref, ok := gr.Dragging(); !ok || ref != (Ref{0, 0}) {
		t.Fatalf("Dragging = %v, %v", ref, ok)
	}
	gr.Draw(&enginetest.Counter{}, font.Builtin())
	// Slot 0 is hidden while dragged, the worn grid draws after the backpack, and the dragged icon is
	// last.
	want := []int{1, 2, 3, 4, 5, 100, 101, 102, 0}
	if len(order) != len(want) {
		t.Fatalf("Icon calls %v, want %v", order, want)
	}
	for i := range want {
		if order[i] != want[i] {
			t.Fatalf("Icon calls %v, want %v", order, want)
		}
	}
}

func TestGroupUpdateAllocatesNothing(t *testing.T) {
	gr, _, _ := pair()
	in, face, c := click(5, 5), font.Builtin(), &enginetest.Counter{}
	if n := testing.AllocsPerRun(50, func() { gr.Update(in); gr.Draw(c, face) }); n != 0 {
		t.Fatalf("a group tick allocated %v times", n)
	}
}
