// Package gmath provides the floating-point math of presentation: vectors, 2D affine
// transforms, coordinate spaces that the type checker keeps apart, interpolation and easing
// curves, and color arithmetic.
//
// Everything here uses float64 and the standard library's math package, so the results may
// differ in their last bits between architectures. That is fine for drawing, camera motion,
// and effects, and it is wrong for anything that decides what happens in a game. The
// simulation uses engine/fixed, which gives the same bits on every target. See docs/math.md.
package gmath

import "math"

// Vec2 is a point or a direction in the plane.
type Vec2 struct{ X, Y float64 }

// Add returns the component-wise sum.
func (v Vec2) Add(w Vec2) Vec2 { return Vec2{v.X + w.X, v.Y + w.Y} }

// Sub returns the component-wise difference.
func (v Vec2) Sub(w Vec2) Vec2 { return Vec2{v.X - w.X, v.Y - w.Y} }

// Mul returns v scaled by s.
func (v Vec2) Mul(s float64) Vec2 { return Vec2{v.X * s, v.Y * s} }

// Neg returns the vector pointing the other way.
func (v Vec2) Neg() Vec2 { return Vec2{-v.X, -v.Y} }

// Dot returns the dot product.
func (v Vec2) Dot(w Vec2) float64 { return v.X*w.X + v.Y*w.Y }

// Cross returns the z component of the cross product, x₁y₂ − y₁x₂. It is positive when w is a
// turn of less than half a turn from v toward +y.
func (v Vec2) Cross(w Vec2) float64 { return v.X*w.Y - v.Y*w.X }

// Len returns the length of v. It does not overflow for large components.
func (v Vec2) Len() float64 { return math.Hypot(v.X, v.Y) }

// Dist returns the distance from v to w.
func (v Vec2) Dist(w Vec2) float64 { return v.Sub(w).Len() }

// Normalize returns the vector of length one in the direction of v, or the zero vector for the
// zero vector.
func (v Vec2) Normalize() Vec2 {
	n := v.Len()
	if n == 0 {
		return Vec2{}
	}
	return Vec2{v.X / n, v.Y / n}
}

// Perp returns v turned a quarter turn toward +y, (−y, x).
func (v Vec2) Perp() Vec2 { return Vec2{-v.Y, v.X} }

// Lerp returns the point t of the way from v to w, exactly v at 0 and w at 1.
func (v Vec2) Lerp(w Vec2, t float64) Vec2 { return Vec2{Lerp(v.X, w.X, t), Lerp(v.Y, w.Y, t)} }

// Rotate returns v turned by the angle in radians, from +x toward +y.
func (v Vec2) Rotate(angle float64) Vec2 {
	sin, cos := math.Sincos(angle)
	return Vec2{v.X*cos - v.Y*sin, v.X*sin + v.Y*cos}
}

// Angle returns the direction of v in radians, in (−π, π], from +x toward +y.
func (v Vec2) Angle() float64 { return math.Atan2(v.Y, v.X) }

// FromAngle returns the unit vector at an angle in radians.
func FromAngle(angle float64) Vec2 {
	sin, cos := math.Sincos(angle)
	return Vec2{cos, sin}
}

// Vec3 is a point or a direction in space. In a 2.5D game X and Y are the ground and Z is the
// height above it.
type Vec3 struct{ X, Y, Z float64 }

// XY returns the ground components.
func (v Vec3) XY() Vec2 { return Vec2{v.X, v.Y} }

// Add returns the component-wise sum.
func (v Vec3) Add(w Vec3) Vec3 { return Vec3{v.X + w.X, v.Y + w.Y, v.Z + w.Z} }

// Sub returns the component-wise difference.
func (v Vec3) Sub(w Vec3) Vec3 { return Vec3{v.X - w.X, v.Y - w.Y, v.Z - w.Z} }

// Mul returns v scaled by s.
func (v Vec3) Mul(s float64) Vec3 { return Vec3{v.X * s, v.Y * s, v.Z * s} }

// Neg returns the vector pointing the other way.
func (v Vec3) Neg() Vec3 { return Vec3{-v.X, -v.Y, -v.Z} }

// Dot returns the dot product.
func (v Vec3) Dot(w Vec3) float64 { return v.X*w.X + v.Y*w.Y + v.Z*w.Z }

// Cross returns the cross product, which is perpendicular to both v and w.
func (v Vec3) Cross(w Vec3) Vec3 {
	return Vec3{v.Y*w.Z - v.Z*w.Y, v.Z*w.X - v.X*w.Z, v.X*w.Y - v.Y*w.X}
}

// Len returns the length of v.
func (v Vec3) Len() float64 { return math.Sqrt(v.Dot(v)) }

// Normalize returns the vector of length one in the direction of v, or the zero vector for the
// zero vector.
func (v Vec3) Normalize() Vec3 {
	n := v.Len()
	if n == 0 {
		return Vec3{}
	}
	return Vec3{v.X / n, v.Y / n, v.Z / n}
}

// Lerp returns the point t of the way from v to w, exactly v at 0 and w at 1.
func (v Vec3) Lerp(w Vec3, t float64) Vec3 {
	return Vec3{Lerp(v.X, w.X, t), Lerp(v.Y, w.Y, t), Lerp(v.Z, w.Z, t)}
}
