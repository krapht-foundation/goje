package fixed

// Neg returns the vector pointing the other way. Min saturates to Max, as Num.Neg does.
func (v Vec2) Neg() Vec2 { return Vec2{v.X.Neg(), v.Y.Neg()} }

// Scale returns v with each component multiplied by n, as Num.Mul does.
func (v Vec2) Scale(n Num) Vec2 { return Vec2{v.X.Mul(n), v.Y.Mul(n)} }

// Dot returns the dot product, rounded to the nearest unit and saturating. It is positive
// for vectors that point the same way, zero for perpendicular ones, and negative for
// opposite ones.
func (v Vec2) Dot(w Vec2) Num {
	return roundProducts(int64(v.X)*int64(w.X), int64(v.Y)*int64(w.Y))
}

// Cross returns the z component of the cross product, x₁y₂ − y₁x₂, rounded to the nearest
// unit and saturating. It is positive when w is counterclockwise of v on a screen whose y
// axis points down, and its magnitude is the area of the parallelogram they span.
func (v Vec2) Cross(w Vec2) Num {
	return roundProducts(int64(v.X)*int64(w.Y), -int64(v.Y)*int64(w.X))
}

// Perp returns v turned a quarter turn, (−y, x). Its dot product with v is zero. Min in y
// saturates to Max, as Neg does.
func (v Vec2) Perp() Vec2 { return Vec2{v.Y.Neg(), v.X} }

// LengthSq returns x²+y² rounded to the nearest unit and saturating. It avoids the square
// root when only a comparison is needed, but it saturates sooner than Length.
func (v Vec2) LengthSq() Num { return v.Dot(v) }

// Length returns √(x²+y²) rounded to the nearest unit. It is exact for every vector, and
// it does not overflow even when the squared length would not fit in a Num, and a length
// beyond the range of a Num saturates.
func (v Vec2) Length() Num {
	return saturate(
		int64(isqrtRound(sumSquares(int64(v.X), int64(v.Y)))),
	) // #nosec G115 -- the root is at most 2^32.
}

// Distance returns the length of w−v. The difference saturates before the length is taken.
func (v Vec2) Distance(w Vec2) Num { return w.Sub(v).Length() }

// Normalize returns the vector with the direction of v and length One. A zero vector stays
// zero. See WithLength for the rounding.
func (v Vec2) Normalize() Vec2 { return v.WithLength(One) }

// Lerp returns v + (w−v)×t, so t of 0 gives v and t of One gives w. See Num.Lerp.
func (v Vec2) Lerp(w Vec2, t Num) Vec2 { return Vec2{v.X.Lerp(w.X, t), v.Y.Lerp(w.Y, t)} }

// Vec3 is a ground position or direction with an elevation. X and Y are the ground plane,
// as in Vec2, and Z is the height above it.
type Vec3 struct{ X, Y, Z Num }

// XY returns the ground components.
func (v Vec3) XY() Vec2 { return Vec2{v.X, v.Y} }

// Add returns the component-wise sum, saturating on overflow.
func (v Vec3) Add(w Vec3) Vec3 { return Vec3{v.X.Add(w.X), v.Y.Add(w.Y), v.Z.Add(w.Z)} }

// Sub returns the component-wise difference, saturating on overflow.
func (v Vec3) Sub(w Vec3) Vec3 { return Vec3{v.X.Sub(w.X), v.Y.Sub(w.Y), v.Z.Sub(w.Z)} }

// Neg returns the vector pointing the other way.
func (v Vec3) Neg() Vec3 { return Vec3{v.X.Neg(), v.Y.Neg(), v.Z.Neg()} }

// Scale returns v with each component multiplied by n, as Num.Mul does.
func (v Vec3) Scale(n Num) Vec3 { return Vec3{v.X.Mul(n), v.Y.Mul(n), v.Z.Mul(n)} }

// Dot returns the dot product, rounded to the nearest unit and saturating.
func (v Vec3) Dot(w Vec3) Num {
	return roundProducts(int64(v.X)*int64(w.X), int64(v.Y)*int64(w.Y), int64(v.Z)*int64(w.Z))
}

// Cross returns the cross product, which is perpendicular to both v and w, with each
// component rounded to the nearest unit and saturating.
func (v Vec3) Cross(w Vec3) Vec3 {
	return Vec3{
		X: roundProducts(int64(v.Y)*int64(w.Z), -int64(v.Z)*int64(w.Y)),
		Y: roundProducts(int64(v.Z)*int64(w.X), -int64(v.X)*int64(w.Z)),
		Z: roundProducts(int64(v.X)*int64(w.Y), -int64(v.Y)*int64(w.X)),
	}
}

// Length returns √(x²+y²+z²) rounded to the nearest unit and saturating. The sum of three
// squares is at most 1.5 × 2^63, which fits in 64 unsigned bits.
func (v Vec3) Length() Num {
	x, y, z := uint64(
		abs(int64(v.X)),
	), uint64(
		abs(int64(v.Y)),
	), uint64(
		abs(int64(v.Z)),
	) // #nosec G115 -- abs is non-negative.
	return saturate(
		int64(isqrtRound(x*x + y*y + z*z)),
	) // #nosec G115 -- the root is at most 2^32.
}

// Lerp returns v + (w−v)×t. See Num.Lerp.
func (v Vec3) Lerp(w Vec3, t Num) Vec3 {
	return Vec3{v.X.Lerp(w.X, t), v.Y.Lerp(w.Y, t), v.Z.Lerp(w.Z, t)}
}
