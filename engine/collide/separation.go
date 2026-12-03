package collide

import (
	"cmp"
	"slices"

	"github.com/krapht-foundation/goje/engine/fixed"
)

// Size returns the width and height of the board in tiles.
func (w *World) Size() (width, height int) { return w.width, w.height }

// Solid returns the solid with the given ID.
func (w *World) Solid(id uint64) (Shape, bool) {
	i, ok := slices.BinarySearchFunc(w.solids.shapes, id, func(s Shape, id uint64) int {
		return cmp.Compare(s.ID, id)
	})
	if !ok {
		return Shape{}, false
	}
	return w.solids.shapes[i], true
}

// Separation reports whether the footprints of two shapes overlap by the rules of
// package collide, and if so how to pull them apart in the ground plane. The normal is
// a unit vector from a toward b, and the depth is the distance in whole units, rounded
// up, that b must move along it for the two to touch. Vertical extents and layers are
// ignored.
//
// For two boxes the normal is the direction of the smallest move of b along an axis that
// separates them, trying positive X, negative X, positive Y, and then negative Y on a
// tie. For any other pair with
// distinct cores, it is the direction between the nearest points of the two cores, and
// the depth is the sum of the radii less the distance between those points. When the
// cores overlap, the rule for two boxes applies to the footprints.
func Separation(a, b Shape) (normal fixed.Vec2, depth fixed.Num, ok bool) {
	ga, gb := a.geom(), b.geom()
	if !overlap(ga, gb) {
		return fixed.Vec2{}, 0, false
	}
	gx, gy := max(gb.x0-ga.x1, ga.x0-gb.x1), max(gb.y0-ga.y1, ga.y0-gb.y1)
	if r := ga.r + gb.r; r > 0 && (gx > 0 || gy > 0) {
		// The vector from a's nearest core point to b's, in doubled units.
		vx, vy := signedGap(gb.x0-ga.x1, ga.x0-gb.x1), signedGap(gb.y0-ga.y1, ga.y0-gb.y1)
		d := int64(isqrtCeil(0, uint64(vx*vx+vy*vy))) // #nosec G115 -- the sum is non-negative.
		if d*d > vx*vx+vy*vy {
			d--
		}
		return radial(vx, vy), fixed.Num((r - d + 1) >> 1), true // #nosec G115 -- the depth is small.
	}
	// The smallest translation of b along an axis that ends the overlap.
	fa, fb := a.Footprint, b.Footprint
	right, left := fa.Max.X-fb.Min.X, fb.Max.X-fa.Min.X
	down, up := fa.Max.Y-fb.Min.Y, fb.Max.Y-fa.Min.Y
	switch best := min(right, left, down, up); best {
	case right:
		return fixed.Vec2{X: fixed.One}, best, true
	case left:
		return fixed.Vec2{X: -fixed.One}, best, true
	case down:
		return fixed.Vec2{Y: fixed.One}, best, true
	default:
		return fixed.Vec2{Y: -fixed.One}, best, true
	}
}

// signedGap returns the gap between two cores along one axis with the sign of the
// direction from a to b, or zero when the cores overlap on the axis. After is the gap
// when b lies beyond a, and before the gap when it lies before it.
func signedGap(after, before int64) int64 {
	switch {
	case after > 0:
		return after
	case before > 0:
		return -before
	}
	return 0
}
