package view

import (
	"image"

	"github.com/krapht-foundation/goje/engine"
	"github.com/krapht-foundation/goje/engine/fixed"
)

// Tile returns the rectangle of the launch image to draw in the cell (x, y), and false when the
// cell shows nothing on this layer. Add the offset of the sheet in the launch image to the
// rectangle, as sprite.Clip.InAtlas does for clips. It is called for every visible cell of a
// layer on every frame, so it should read a table and allocate nothing.
type Tile func(x, y int) (source image.Rectangle, ok bool)

// Grid is a rectangle of square cells, Cols by Rows, each Size pixels on a side, whose cell
// (x, y) covers the world pixels from (x*Size, y*Size) up to ((x+1)*Size, (y+1)*Size). A Grid
// with a field below 1 has no cells: its methods return empty results and draw nothing.
type Grid struct {
	Cols, Rows, Size int
}

// Visible returns the cells that the camera can show, as a half-open range of cells, within
// the grid and empty when none is visible. A cell counts when any of its pixels lies in the
// view grown by margin world pixels on every side: pass as far as a tall tile, a tree, or an
// actor on a cell reaches beyond it. A negative margin is 0.
func (g Grid) Visible(c *Camera, margin int) image.Rectangle {
	if g.Cols < 1 || g.Rows < 1 || g.Size < 1 {
		return image.Rectangle{}
	}
	margin = min(max(margin, 0), MaxCoord)
	v := c.VisibleRect().Inset(-margin)
	return image.Rect(
		floorDiv(v.Min.X, g.Size), floorDiv(v.Min.Y, g.Size),
		floorDiv(v.Max.X-1, g.Size)+1, floorDiv(v.Max.Y-1, g.Size)+1,
	).Intersect(image.Rect(0, 0, g.Cols, g.Rows))
}

// floorDiv rounds a quotient toward negative infinity, which Go's division does not for a
// negative dividend.
func floorDiv(a, b int) int {
	q := a / b
	if a%b < 0 {
		q--
	}
	return q
}

// Draw paints the layers over the cells of the range, in world pixels, so push the camera's
// transform first: c.Push(cam.Engine().Affine()), and Pop after the world. Each layer draws
// completely before the next, in the row-by-row order of the cells, so a later layer paints
// over an earlier one. Every tile is drawn at the size of a cell: a prop taller than a cell
// belongs in an [Order], not in a layer. A range is limited to the grid. A cell whose layer
// returns false draws nothing for that layer. It allocates nothing as long as the layer
// functions do not.
func (g Grid) Draw(c engine.Canvas, cells image.Rectangle, layers ...Tile) {
	if g.Cols < 1 || g.Rows < 1 || g.Size < 1 {
		return
	}
	cells = cells.Intersect(image.Rect(0, 0, g.Cols, g.Rows))
	size := float32(g.Size)
	for _, layer := range layers {
		for y := cells.Min.Y; y < cells.Max.Y; y++ {
			for x := cells.Min.X; x < cells.Max.X; x++ {
				if src, ok := layer(x, y); ok {
					c.Image(src, float32(x*g.Size), float32(y*g.Size), size, size)
				}
			}
		}
	}
}

// CellAt returns the cell that holds a world point, and false when the point is outside the
// grid. Use it with [Camera.ToWorld] to turn a click into a cell.
func (g Grid) CellAt(p fixed.FineVec2) (x, y int, ok bool) {
	if g.Cols < 1 || g.Rows < 1 || g.Size < 1 {
		return 0, 0, false
	}
	x, y = floorDiv(floorInt(p.X), g.Size), floorDiv(floorInt(p.Y), g.Size)
	return x, y, x >= 0 && y >= 0 && x < g.Cols && y < g.Rows
}
