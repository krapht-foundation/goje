package gmath

import "math"

// Affine is a 2D affine transform, the top two rows of a 3×3 matrix:
//
//	x' = XX·x + XY·y + X0
//	y' = YX·x + YY·y + Y0
//
// The zero value maps every point to the origin, so start from Identity. A game that draws in
// 2.5D needs nothing more, because a camera, an isometric ground, and a sprite's placement
// are all affine. A 4×4 matrix would be for a true 3D view, which no part of Goje has.
type Affine struct{ XX, XY, X0, YX, YY, Y0 float64 }

// Identity maps every point to itself.
var Identity = Affine{XX: 1, YY: 1}

// Translate returns the transform that moves a point by (x, y).
func Translate(x, y float64) Affine { return Affine{XX: 1, YY: 1, X0: x, Y0: y} }

// Scale returns the transform that scales x by sx and y by sy about the origin.
func Scale(sx, sy float64) Affine { return Affine{XX: sx, YY: sy} }

// Rotate returns the transform that turns a point about the origin by an angle in radians,
// from +x toward +y.
func Rotate(angle float64) Affine {
	sin, cos := math.Sincos(angle)
	return Affine{XX: cos, XY: -sin, YX: sin, YY: cos}
}

// Then returns the transform that applies m first and next second. Read a chain left to right
// as the order of the steps: Scale(2, 2).Then(Rotate(a)).Then(Translate(x, y)) scales, turns,
// and then moves.
func (m Affine) Then(next Affine) Affine {
	return Affine{
		XX: next.XX*m.XX + next.XY*m.YX,
		XY: next.XX*m.XY + next.XY*m.YY,
		X0: next.XX*m.X0 + next.XY*m.Y0 + next.X0,
		YX: next.YX*m.XX + next.YY*m.YX,
		YY: next.YX*m.XY + next.YY*m.YY,
		Y0: next.YX*m.X0 + next.YY*m.Y0 + next.Y0,
	}
}

// Apply transforms a point, including the translation.
func (m Affine) Apply(p Vec2) Vec2 {
	return Vec2{m.XX*p.X + m.XY*p.Y + m.X0, m.YX*p.X + m.YY*p.Y + m.Y0}
}

// ApplyDir transforms a direction or an offset, which a translation does not move.
func (m Affine) ApplyDir(v Vec2) Vec2 { return Vec2{m.XX*v.X + m.XY*v.Y, m.YX*v.X + m.YY*v.Y} }

// Det returns the determinant of the linear part. It is the factor by which the transform
// scales areas, and it is negative when the transform flips the plane.
func (m Affine) Det() float64 { return m.XX*m.YY - m.XY*m.YX }

// Inverse returns the transform that undoes m. It returns false when m flattens the plane to a
// line or a point, so that no inverse exists.
func (m Affine) Inverse() (Affine, bool) {
	det := m.Det()
	if det == 0 || math.IsNaN(det) || math.IsInf(det, 0) {
		return Affine{}, false
	}
	inv := Affine{XX: m.YY / det, XY: -m.XY / det, YX: -m.YX / det, YY: m.XX / det}
	inv.X0 = -(inv.XX*m.X0 + inv.XY*m.Y0)
	inv.Y0 = -(inv.YX*m.X0 + inv.YY*m.Y0)
	return inv, true
}

// Transform places something in the plane by a position, a rotation in radians, and a scale. It
// is applied in that order of meaning: the thing is scaled, then turned, then moved.
type Transform struct {
	Position Vec2
	Rotation float64
	Scale    Vec2
}

// Affine returns the matrix of t. A Transform with a zero Scale flattens everything, so set
// Scale to Vec2{1, 1} for none.
func (t Transform) Affine() Affine {
	return Scale(
		t.Scale.X,
		t.Scale.Y,
	).Then(Rotate(t.Rotation)).
		Then(Translate(t.Position.X, t.Position.Y))
}
