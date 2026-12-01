package engine

import (
	"image"
	"math"
)

// maxRepeats limits how many copies RepeatImage draws in one call.
const maxRepeats = 1 << 16

// VisibleCells returns the cells of a cols by rows board that a camera can show, as a half-open
// range: x from Min.X up to Max.X, and likewise for y. A cell counts when its center is inside
// the viewport grown by margin logical pixels on every side, so margin should be as far as a
// tile, wall, or sprite on the cell reaches from that center. The range is the smallest box of
// cells that holds the view's diamond, so it can include cells that are off screen at its
// corners. It is empty when nothing is visible. Cells are in tiles with the center of cell
// (x, y) at (x+0.5, y+0.5), as everywhere in the engine, and the projection and camera must
// have positive sizes.
func (p Isometric) VisibleCells(c Camera, cols, rows int, margin float64) image.Rectangle {
	minX, minY := math.Inf(1), math.Inf(1)
	maxX, maxY := math.Inf(-1), math.Inf(-1)
	for _, corner := range [...][2]float64{
		{-margin, -margin},
		{c.Width + margin, -margin},
		{c.Width + margin, c.Height + margin},
		{-margin, c.Height + margin},
	} {
		px, py := c.ToProjected(corner[0], corner[1])
		x, y := p.Unproject(px, py, 0)
		minX, maxX = min(minX, x), max(maxX, x)
		minY, maxY = min(minY, y), max(maxY, y)
	}
	// A cell is in when its center, x+0.5, is inside the box.
	return image.Rect(
		int(math.Ceil(minX-0.5)), int(math.Ceil(minY-0.5)),
		int(math.Floor(maxX-0.5))+1, int(math.Floor(maxY-0.5))+1,
	).Intersect(image.Rect(0, 0, cols, rows))
}

// Sees reports whether a logical point, grown by margin pixels on every side, touches the
// viewport. Use it to skip drawing what the camera cannot show.
func (c Camera) Sees(x, y, margin float64) bool {
	return x+margin > 0 && x-margin < c.Width && y+margin > 0 && y-margin < c.Height
}

// Parallax returns the camera of a layer that follows this one by a factor. A factor of 1
// moves with the world, 0 stays fixed in the viewport, and a value between is a layer that
// seems farther away. Pass the result's ToLogical to a layer's anchor.
func (c Camera) Parallax(factor float64) Camera {
	c.CenterX *= factor
	c.CenterY *= factor
	return c
}

// Cull appends to dst the items whose anchor, grown by margin logical pixels, touches the
// camera's viewport, in their order, and returns the result. Pass a reused slice cut to zero
// length to avoid allocating. An item's margin is how far its art reaches from its anchor.
func Cull(dst, items []WorldItem, p Isometric, c Camera, margin float64) []WorldItem {
	for i := range items {
		x, y := c.ToLogical(items[i].ProjectedAnchor(p))
		if c.Sees(x, y, margin) {
			dst = append(dst, items[i])
		}
	}
	return dst
}

// RepeatImage tiles a region of the launch image over the camera's viewport, in copies of
// width by height with the upper-left corner of one copy at (originX, originY), and draws only
// the copies that touch the viewport. A scrolling or parallax backdrop passes the logical
// position of its anchor as the origin. Whole-pixel sizes and origins leave no seams. A call
// that would need more than 65,536 copies, or that has a size that is not positive and finite,
// draws nothing.
func RepeatImage(
	c Canvas,
	view Camera,
	source image.Rectangle,
	originX, originY, width, height float64,
) {
	if !(width > 0 && height > 0) || math.IsInf(width, 0) || math.IsInf(height, 0) ||
		math.IsNaN(originX) || math.IsNaN(originY) || math.IsInf(originX, 0) || math.IsInf(originY, 0) {
		return
	}
	// The first copy that touches the viewport starts at or before its edge.
	startX := originX - width*math.Ceil(originX/width)
	startY := originY - height*math.Ceil(originY/height)
	nx, ny := int(math.Ceil((view.Width-startX)/width)), int(math.Ceil((view.Height-startY)/height))
	if nx <= 0 || ny <= 0 || nx > maxRepeats/ny {
		return
	}
	for j := range ny {
		for i := range nx {
			c.Image(source, float32(startX+float64(i)*width), float32(startY+float64(j)*height),
				float32(width), float32(height))
		}
	}
}
