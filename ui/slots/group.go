package slots

import (
	"github.com/krapht-foundation/goje/engine"
	"github.com/krapht-foundation/goje/font"
)

// Ref names a slot of a Group: the position of its grid in Group.Grids and the slot number in
// that grid. The zero value is the first slot of the first grid; -1 and -1 is no slot.
type Ref struct{ Grid, Slot int }

// none is the Ref of no slot.
var none = Ref{Grid: -1, Slot: -1}

// Group is grids that share one drag, such as a backpack and the worn slots, so that an item can
// be dragged from any of them to any of them. Update and Draw the group instead of its grids.
// The grids stay the game's: it sets their fields, and each keeps its own selection, scrolling,
// and Navigate. Their areas must not overlap.
type Group struct {
	Grids []*Grid
}

// GroupResult is what one Group.Update saw.
type GroupResult struct {
	// Select is the slot that a press selected this tick, or no slot, which is Grid -1 and Slot -1.
	Select Ref
	// Moved is true when a drag ended on another slot, of the same grid or of another. From and To
	// are then the two slots, and the game decides what the move means. Both are no slot otherwise.
	Moved    bool
	From, To Ref
}

// Update reads one tick of input for every grid, as Grid.Update does for one, and reports a
// drag that ends on a slot of any grid of the group. A grid that is not Drag does not start a
// drag but can receive one. A drop outside every grid, over a gap, or on the dragged slot is no
// move.
func (gr *Group) Update(in engine.Input) GroupResult {
	res := GroupResult{Select: none, From: none, To: none}
	for k, g := range gr.Grids {
		g.track(in)
		if i := g.press(in); i >= 0 && res.Select == none {
			res.Select = Ref{k, i}
		}
		g.startDrag(in)
		if from, dropped := g.finish(in); dropped {
			res.From = Ref{k, from}
		}
	}
	if res.From == none {
		return res
	}
	for k, g := range gr.Grids {
		if i := g.At(in.PrimaryRelease.X, in.PrimaryRelease.Y); i >= 0 {
			if to := (Ref{k, i}); to != res.From {
				res.Moved, res.To = true, to
			}
			break
		}
	}
	if !res.Moved {
		res.From = none
	}
	return res
}

// Dragging returns the slot that is being dragged and true while a drag is in progress.
func (gr *Group) Dragging() (Ref, bool) {
	for k, g := range gr.Grids {
		if slot, ok := g.Dragging(); ok {
			return Ref{k, slot}, true
		}
	}
	return none, false
}

// Draw paints every grid, then the dragged icon, once, above all of them.
func (gr *Group) Draw(canvas engine.Canvas, face font.Face) {
	for _, g := range gr.Grids {
		g.drawSlots(canvas, face)
		g.drawBar(canvas)
	}
	for _, g := range gr.Grids {
		g.drawDragged(canvas)
	}
}
