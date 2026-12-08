package fixed

import "math/bits"

// Dot returns the dot product, rounded once to the nearest unit with ties away from zero, and
// saturating. The products are kept in 128 bits, so nothing overflows before the rounding. It
// is positive for vectors that point the same way, zero for perpendicular ones, and negative
// for opposite ones.
func (v FineVec2) Dot(w FineVec2) Fine { return sumProducts(v.X, w.X, v.Y, w.Y, false) }

// Cross returns the z component of the cross product, x₁y₂ − y₁x₂, rounded once to the nearest
// unit with ties away from zero, and saturating. It is positive when w is counterclockwise of
// v with y pointing up, and its magnitude is the area of the parallelogram they span.
func (v FineVec2) Cross(w FineVec2) Fine { return sumProducts(v.X, w.Y, v.Y, w.X, true) }

// LengthSq returns x²+y² rounded to the nearest unit and saturating. It avoids the square root
// when only a comparison is needed, but it saturates for a length beyond about 46,340 units,
// sooner than Length does.
func (v FineVec2) LengthSq() Fine { return v.Dot(v) }

// Length returns √(x²+y²) rounded to the nearest unit, saturating at the largest Fine. See
// FineHypot.
func (v FineVec2) Length() Fine { return FineHypot(v.X, v.Y) }

// Normalize returns the vector with the direction of v and length FineOne, each component
// within half a unit of the exact value, up to the error of the length's rounding, which a
// test bounds by 0.51 units. A zero vector stays zero, and a vector of a single unit
// of the Fine keeps its direction. The vector is first scaled by a power of two to near the top
// of the range, which keeps its direction and leaves the rounding of the length far below a
// unit of the result.
func (v FineVec2) Normalize() FineVec2 {
	x, y := v.scaledUp()
	if x == 0 && y == 0 {
		return FineVec2{}
	}
	l := FineHypot(x, y)
	return FineVec2{x.Div(l), y.Div(l)}
}

// WithLength returns the vector with the direction of v and length n, so a mover can head for
// a target at a speed. A zero vector stays zero, and a negative n points the other way. Each
// component is x·n/√(x²+y²) computed in 128 bits and rounded once to the nearest unit, with
// ties away from zero, and saturated at the ends of the range. The root is the one that
// Normalize uses, so a component is within one unit of the exact value for a length n of up
// to 2⁶¹ units (2²⁹ whole units) and within two for any n, instead of the double rounding of
// Normalize followed by Scale.
func (v FineVec2) WithLength(n Fine) FineVec2 {
	x, y := v.scaledUp()
	if (x == 0 && y == 0) || n == 0 {
		return FineVec2{}
	}
	l, m := FineHypot(x, y).magnitude(), n.magnitude()
	return FineVec2{
		fineScaled(x, m, l, (x < 0) != (n < 0)),
		fineScaled(y, m, l, (y < 0) != (n < 0)),
	}
}

// fineScaled returns |c|·m/l rounded to the nearest unit, with ties away from zero, and the
// given sign, saturating.
func fineScaled(c Fine, m, l uint64, negative bool) Fine {
	hi, lo := bits.Mul64(c.magnitude(), m)
	if hi >= l {
		return saturatedFine(negative)
	}
	q, r := bits.Div64(hi, lo, l)
	if r >= l-r {
		q++ // Cannot wrap: |c| ≤ l, so q ≤ m ≤ 2⁶³.
	}
	return fineFromMagnitude(q, negative)
}

// scaledUp returns v scaled by a power of two to near the top of the range, which keeps its
// direction and leaves the rounding of the length far below a unit of the result. A zero
// vector stays zero.
func (v FineVec2) scaledUp() (x, y Fine) {
	m := max(v.X.magnitude(), v.Y.magnitude())
	if m == 0 {
		return 0, 0
	}
	x, y = v.X, v.Y
	if s := bits.LeadingZeros64(m) - 2; s >= 0 {
		return x << s, y << s
	}
	// Only a magnitude of 2⁶² or more. Halving rounds toward zero, so the result stays odd.
	return x / 2, y / 2
}

// Rotate returns v turned by a, with the direction of increasing angles, which is
// counterclockwise with y up. Each component is rounded once to the nearest unit from the
// sine and cosine of SinCos, so the error is the one unit of the sine and cosine times the
// size of v, and the length is kept to within that.
func (v FineVec2) Rotate(a Angle) FineVec2 {
	s, c := a.SinCos()
	return FineVec2{
		X: sumProducts(v.X, c, v.Y, s, true),
		Y: sumProducts(v.X, s, v.Y, c, false),
	}
}

// sumProducts returns a×b + c×d, or a×b − c×d if subtract is set, rounded once to the nearest
// unit with ties away from zero, and saturating. It works on the 128-bit magnitudes of the two
// products and their signs, since the sum of two squares of a Fine can need all 128 bits.
func sumProducts(a, b, c, d Fine, subtract bool) Fine {
	h1, l1 := bits.Mul64(a.magnitude(), b.magnitude())
	h2, l2 := bits.Mul64(c.magnitude(), d.magnitude())
	neg1, neg2 := (a < 0) != (b < 0), (c < 0) != (d < 0) != subtract
	var hi, lo uint64
	var negative bool
	if neg1 == neg2 {
		var carry uint64
		lo, carry = bits.Add64(l1, l2, 0)
		hi, _ = bits.Add64(h1, h2, carry) // The sum is at most 2¹²⁷.
		negative = neg1
	} else {
		// Subtract the smaller magnitude from the larger, and take the larger's sign.
		if h1 < h2 || h1 == h2 && l1 < l2 {
			h1, l1, h2, l2, neg1 = h2, l2, h1, l1, neg2
		}
		var borrow uint64
		lo, borrow = bits.Sub64(l1, l2, 0)
		hi, _ = bits.Sub64(h1, h2, borrow)
		negative = neg1
	}
	var carry uint64
	lo, carry = bits.Add64(lo, 1<<(FineFrac-1), 0)
	hi += carry
	if hi>>FineFrac != 0 {
		return saturatedFine(negative)
	}
	return fineFromMagnitude(hi<<(64-FineFrac)|lo>>FineFrac, negative)
}
