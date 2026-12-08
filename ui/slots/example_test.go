package slots_test

import (
	"fmt"
	"image"

	"github.com/krapht-foundation/goje/engine"
	"github.com/krapht-foundation/goje/engine/inventory"
	"github.com/krapht-foundation/goje/ui"
	"github.com/krapht-foundation/goje/ui/slots"
)

// A hotbar of nine slots over a backpack of three rows, drawn from a bag, with the game applying
// the move that a drag reports.
func Example() {
	const turnip inventory.Item = 1
	bag, _ := inventory.New(36, 9)
	bag.Add(turnip, 5, 20, 0)

	grid := &slots.Grid{
		Origin: image.Pt(10, 20), Cols: 9, Count: len(bag.Slots), Cell: image.Pt(20, 20), Spacing: 2,
		HotbarRows: 1, Gap: 6, NumberLabels: 9, Drag: true, Style: ui.DefaultStyle(),
		Icon: func(c engine.Canvas, i int, r image.Rectangle) {
			if bag.Slots[i].Item != inventory.None {
				c.Image(image.Rect(0, 0, 16, 16), float32(r.Min.X+2), float32(r.Min.Y+2), 16, 16)
			}
		},
		Stack: func(i int) int { return int(bag.Slots[i].Count) },
	}

	// A press on slot 0, a drag, and a release on the first backpack slot, over three ticks.
	from, to := grid.Rect(0), grid.Rect(9)
	centerOf := func(r image.Rectangle) (x, y float64) {
		return float64(r.Min.X+r.Max.X) / 2, float64(r.Min.Y+r.Max.Y) / 2
	}
	x0, y0 := centerOf(from)
	x1, y1 := centerOf(to)
	grid.Update(engine.Input{
		PrimaryPress: engine.MousePress{X: x0, Y: y0, Valid: true}, PrimaryHeld: true,
		Pointer: engine.Pointer{X: x0, Y: y0, Inside: true},
	})
	grid.Update(engine.Input{PrimaryHeld: true, Pointer: engine.Pointer{X: x1, Y: y1, Inside: true}})
	res := grid.Update(engine.Input{
		PrimaryRelease: engine.MousePress{X: x1, Y: y1, Valid: true},
		Pointer:        engine.Pointer{X: x1, Y: y1, Inside: true},
	})
	if res.Moved { // The grid reports the move. The bag is the game's, so the game swaps.
		bag.Slots[res.From], bag.Slots[res.To] = bag.Slots[res.To], bag.Slots[res.From]
	}
	fmt.Println(res.Moved, res.From, res.To, bag.Slots[0].Count, bag.Slots[9].Count)
	// Output: true 0 9 0 5
}
