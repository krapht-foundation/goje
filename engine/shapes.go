package engine

import (
	"image/color"
	"math"
)

// FillCircle draws a filled disc with center (cx, cy) and radius r, in the logical pixels of
// the canvas, as one Rect strip a pixel high for each row of pixels. It is for the bob of a
// pendulum, a dot, a joint, and anything else that is round, because the Canvas has no
// circle. A radius that is not positive and a center or radius that is NaN or infinite draw
// nothing.
//
// A pixel is covered when its center is inside the disc, so a strip runs across the disc at
// the height of the middle of its row, and the rows follow one another with no gap and no
// overlap, which matters for a tint that is not opaque. The strips cover the whole disc of
// radius r−½ and none of a point farther than r+½ from the center, so the edge is within half
// a pixel of the exact circle. The disc is symmetric left to right about cx, and top to
// bottom too when 2×cy is a whole number; other centers snap the rows to the pixel grid, as
// every Rect does.
//
// The cost is one Rect for each row, 2r in all, and no clipping happens here: a disc far
// off the screen is as dear as one on it, so skip it first.
func FillCircle(c Canvas, cx, cy, r float32, tint color.NRGBA) {
	x, y, rad := float64(cx), float64(cy), float64(r)
	if !(rad > 0) || math.IsNaN(x) || math.IsInf(x, 0) || math.IsNaN(y) || math.IsInf(y, 0) ||
		math.IsInf(rad, 0) {
		return
	}
	// A row [row, row+1) is drawn when the middle of it is within r of cy.
	for row := math.Ceil(y - rad - 0.5); row+0.5 <= y+rad; row++ {
		dy := row + 0.5 - y
		half := math.Sqrt(max(rad*rad-dy*dy, 0))
		if half > 0 {
			c.Rect(float32(x-half), float32(row), float32(2*half), 1, tint)
		}
	}
}
