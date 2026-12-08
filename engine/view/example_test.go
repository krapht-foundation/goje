package view_test

import (
	"fmt"
	"image"

	"github.com/krapht-foundation/goje/engine/enginetest"
	"github.com/krapht-foundation/goje/engine/fixed"
	"github.com/krapht-foundation/goje/engine/view"
)

// A 100 by 100 cell map of 16 pixel cells seen through a 320 by 180 view. The camera follows a
// hero, clamps to the map, and turns a pointer position into a cell; the grid draws only the
// cells in view. Everything that a rule reads here is integer or fixed.Fine arithmetic.
func Example() {
	grid := view.Grid{Cols: 100, Rows: 100, Size: 16}
	cam, err := view.New(view.Config{
		Width: 320, Height: 180,
		Bounds: image.Rect(0, 0, grid.Cols*grid.Size, grid.Rows*grid.Size),
		Smooth: fixed.FineOne / 8,
	})
	if err != nil {
		fmt.Println(err)
		return
	}

	// The hero stands near the top left corner, so the clamp keeps the view on the map.
	hero := fixed.FineVec2{X: fixed.FineFromInt(20), Y: fixed.FineFromInt(20)}
	cam.Snap(hero)
	fmt.Println("view:", cam.VisibleRect())

	// A press at the middle of the screen is the cell under the camera's center.
	p := cam.ToWorld(fixed.FineFromInt(160), fixed.FineFromInt(90))
	x, y, ok := grid.CellAt(p)
	fmt.Println("cell under the pointer:", x, y, ok)

	// Draw a layer of one flat tile over the visible cells, with a margin for a tall tile. A
	// counting canvas stands in for the host's.
	cells := grid.Visible(cam, 16)
	var canvas enginetest.Counter
	grid.Draw(&canvas, cells, func(x, y int) (image.Rectangle, bool) {
		return image.Rect(0, 0, 16, 16), true
	})
	fmt.Println("cells drawn:", cells.Dx()*cells.Dy(), "calls:", canvas.Calls)

	// Things that stand upright are drawn from back to front by the height of their feet.
	var order view.Order
	order.Add(300, 0, 0) // Actor 0 stands low on the screen, so it is in front.
	order.Add(100, 1, 0) // Tree 0.
	order.Add(200, 0, 1) // Actor 1.
	order.Sort()
	for _, it := range order.Items() {
		fmt.Print(it.Kind, ":", it.Index, " ")
	}
	fmt.Println()
	// Output:
	// view: (0,0)-(320,180)
	// cell under the pointer: 10 5 true
	// cells drawn: 273 calls: 273
	// 1:0 0:1 0:0
}
