package engine

import "github.com/krapht-foundation/goje/engine/gmath"

// Camera pans and uniformly scales a view of any pixel space: the projected
// pixels of an isometric world, or the pixels of a flat top-down or side-on
// one, for which Affine at Zoom 1 scrolls the drawing. CenterX and CenterY are
// unzoomed projected pixels. Width and Height are logical viewport pixels. Dimensions and Zoom must
// be positive, and all fields must be finite.
// The camera does not know about the framebuffer or letterboxing.
// For a flat world that follows a target, eases, clamps to its bounds, and does its arithmetic in
// fixed point, use view.Camera in package engine/view, whose Engine method returns this type.
type Camera struct {
	CenterX, CenterY float64
	Width, Height    float64
	Zoom             float64
}

// ToLogical maps an unzoomed projected point to logical viewport pixels.
// The camera center always maps to the middle of the viewport.
func (c Camera) ToLogical(x, y float64) (logicalX, logicalY float64) {
	return (x-c.CenterX)*c.Zoom + 0.5*c.Width, (y-c.CenterY)*c.Zoom + 0.5*c.Height
}

// ToProjected undoes ToLogical. It does not clip to the viewport or infer an
// elevation. Hosts reject presses outside the viewport before using this mapping.
func (c Camera) ToProjected(x, y float64) (projectedX, projectedY float64) {
	return (x-0.5*c.Width)/c.Zoom + c.CenterX, (y-0.5*c.Height)/c.Zoom + c.CenterY
}

// ToLogicalPoint is ToLogical for a typed point.
func (c Camera) ToLogicalPoint(p gmath.Point[gmath.Projected]) gmath.Point[gmath.Logical] {
	x, y := c.ToLogical(p.X, p.Y)
	return gmath.At[gmath.Logical](x, y)
}

// ToProjectedPoint is ToProjected for a typed point.
func (c Camera) ToProjectedPoint(p gmath.Point[gmath.Logical]) gmath.Point[gmath.Projected] {
	x, y := c.ToProjected(p.X, p.Y)
	return gmath.At[gmath.Projected](x, y)
}

// Shift returns the camera moved by an offset in unzoomed projected pixels, as a screen shake does.
func (c Camera) Shift(dx, dy float64) Camera {
	c.CenterX += dx
	c.CenterY += dy
	return c
}

// Affine returns ToLogical as a transform, so that it composes with others.
func (c Camera) Affine() gmath.Affine {
	return gmath.Affine{
		XX: c.Zoom, YY: c.Zoom,
		X0: 0.5*c.Width - c.CenterX*c.Zoom,
		Y0: 0.5*c.Height - c.CenterY*c.Zoom,
	}
}
