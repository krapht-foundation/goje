package fixed

import (
	"math"
	"math/bits"
)

// FineFrac is the number of fractional bits in a Fine.
const FineFrac = 32

// FineOne is the Fine that represents 1.
const FineOne Fine = 1 << FineFrac

// fineScale is FineOne as a float64, for conversions.
const fineScale = float64(FineOne)

// fineShift is the number of bits that separate a Fine from a Num.
const fineShift = FineFrac - Frac

// Fine is a signed count of 2⁻³² units, for values that a simulation multiplies every tick
// and that a Num would round away: velocities, accelerations, damping, and friction.
// A Num of 1/256 units is the right size for a position and for authored data, but a speed
// damped by 0.95 a tick stops shrinking once the product rounds back to the same Num. A
// Fine keeps the small part, and a caller converts it to a Num when motion changes a
// position. Its arithmetic saturates like a Num's and uses only integer operations. The
// zero value is 0.
type Fine int64

// FineFromInt returns n whole units, saturating when n is out of range.
func FineFromInt(n int) Fine {
	switch {
	case n > math.MaxInt32:
		return Fine(math.MaxInt64)
	case n < math.MinInt32:
		return Fine(math.MinInt64)
	}
	return Fine(int64(n) << FineFrac)
}

// FineFromFloat rounds f to the nearest unit, with ties away from zero. It returns false for
// NaN, infinities, and values outside the Fine range. Use it to read authored data and in
// tests; simulation code never needs it.
func FineFromFloat(f float64) (Fine, bool) {
	scaled := math.Round(f * fineScale)
	// 2^63 is exactly representable, so a scaled value at or beyond it is out of range.
	if math.IsNaN(scaled) || scaled < -(1<<63) || scaled >= 1<<63 {
		return 0, false
	}
	return Fine(scaled), true
}

// Float64 returns the value of f for drawing. Values beyond 2^53 units of 2⁻³² lose their
// lowest bits, as any float64 does.
func (f Fine) Float64() float64 { return float64(f) / fineScale }

// Fine returns n exactly.
func (n Num) Fine() Fine { return Fine(int64(n) << fineShift) }

// Num returns f rounded to the nearest unit, with ties away from zero, and saturating.
func (f Fine) Num() Num {
	const half = uint64(1) << (fineShift - 1)
	negative := f < 0
	m := f.magnitude()
	if m > math.MaxUint64-half {
		return saturated(negative)
	}
	m = (m + half) >> fineShift
	switch {
	case !negative && m > uint64(Max), negative && m > uint64(Max)+1:
		return saturated(negative)
	case negative:
		return Num(-int64(m)) // #nosec G115 -- m is at most 2^31.
	}
	return Num(m) // #nosec G115 -- m is at most 2^31 − 1.
}

// Sign returns −1, 0, or 1 for a negative, zero, or positive f.
func (f Fine) Sign() int {
	switch {
	case f < 0:
		return -1
	case f > 0:
		return 1
	}
	return 0
}

// Min returns the smaller of f and g.
func (f Fine) Min(g Fine) Fine { return min(f, g) }

// Max returns the larger of f and g.
func (f Fine) Max(g Fine) Fine { return max(f, g) }

// Clamp returns f limited to [low, high]. If low is greater than high, it returns low.
func (f Fine) Clamp(low, high Fine) Fine { return min(max(f, low), max(low, high)) }

// Neg returns −f. The minimum saturates to the maximum.
func (f Fine) Neg() Fine {
	if f == math.MinInt64 {
		return math.MaxInt64
	}
	return -f
}

// Abs returns |f|. The minimum saturates to the maximum.
func (f Fine) Abs() Fine {
	if f < 0 {
		return f.Neg()
	}
	return f
}

// Add returns f+g, saturating on overflow.
func (f Fine) Add(g Fine) Fine {
	sum := f + g
	// The sum wrapped if both operands share a sign and the result does not.
	if (f >= 0) == (g >= 0) && (sum >= 0) != (f >= 0) {
		if f < 0 {
			return math.MinInt64
		}
		return math.MaxInt64
	}
	return sum
}

// Sub returns f−g, saturating on overflow.
func (f Fine) Sub(g Fine) Fine {
	if g == math.MinInt64 {
		// f−Min is f+2^63, which fits only for a negative f.
		if f < 0 {
			return f + math.MaxInt64 + 1
		}
		return math.MaxInt64
	}
	return f.Add(-g)
}

// Mul returns f×g rounded to the nearest unit, with ties away from zero, and saturating on
// overflow. The product is kept in 128 bits.
func (f Fine) Mul(g Fine) Fine {
	negative := (f < 0) != (g < 0)
	hi, lo := bits.Mul64(f.magnitude(), g.magnitude())
	var carry uint64
	lo, carry = bits.Add64(lo, 1<<(FineFrac-1), 0)
	hi += carry
	if hi>>FineFrac != 0 {
		return saturatedFine(negative)
	}
	return fineFromMagnitude(hi<<(64-FineFrac)|lo>>FineFrac, negative)
}

// Div returns f÷g rounded to the nearest unit, with ties away from zero, and saturating on
// overflow. Division by zero saturates toward the sign of f, and 0÷0 is 0.
func (f Fine) Div(g Fine) Fine {
	if g == 0 {
		return saturatedFineOrZero(f)
	}
	negative := (f < 0) != (g < 0)
	ug := g.magnitude()
	uf := f.magnitude()
	hi, lo := uf>>(64-FineFrac), uf<<FineFrac
	if hi >= ug {
		return saturatedFine(negative)
	}
	q, r := bits.Div64(hi, lo, ug)
	if r >= ug-r {
		if q == math.MaxUint64 {
			return saturatedFine(negative)
		}
		q++
	}
	return fineFromMagnitude(q, negative)
}

// Lerp returns f + (to−f)×t, so t of 0 gives f and t of FineOne gives to. A t outside
// [0, FineOne] extrapolates. Saturation follows Add, Sub, and Mul.
func (f Fine) Lerp(to, t Fine) Fine { return f.Add(to.Sub(f).Mul(t)) }

// magnitude returns |f| as a uint64, which holds the minimum's 2^63.
func (f Fine) magnitude() uint64 {
	if f < 0 {
		return -uint64(f) // #nosec G115 -- the two's complement negation is the magnitude.
	}
	return uint64(f) // #nosec G115 -- f is not negative.
}

func fineFromMagnitude(m uint64, negative bool) Fine {
	switch {
	case !negative && m > math.MaxInt64, negative && m > 1<<63:
		return saturatedFine(negative)
	case negative:
		return Fine(-m) // #nosec G115 -- m is at most 2^63, and the negation wraps to the minimum.
	}
	return Fine(m) // #nosec G115 -- m is at most 2^63 − 1.
}

func saturatedFine(negative bool) Fine {
	if negative {
		return math.MinInt64
	}
	return math.MaxInt64
}

func saturatedFineOrZero(f Fine) Fine {
	if f == 0 {
		return 0
	}
	return saturatedFine(f < 0)
}

// FineVec2 is a pair of Fine, such as a velocity on the ground plane.
type FineVec2 struct{ X, Y Fine }

// Fine returns v exactly.
func (v Vec2) Fine() FineVec2 { return FineVec2{v.X.Fine(), v.Y.Fine()} }

// Vec2 returns v rounded to the nearest unit. See Fine.Num.
func (v FineVec2) Vec2() Vec2 { return Vec2{v.X.Num(), v.Y.Num()} }

// Add returns the component-wise sum, saturating on overflow.
func (v FineVec2) Add(w FineVec2) FineVec2 { return FineVec2{v.X.Add(w.X), v.Y.Add(w.Y)} }

// Sub returns the component-wise difference, saturating on overflow.
func (v FineVec2) Sub(w FineVec2) FineVec2 { return FineVec2{v.X.Sub(w.X), v.Y.Sub(w.Y)} }

// Neg returns the vector pointing the other way.
func (v FineVec2) Neg() FineVec2 { return FineVec2{v.X.Neg(), v.Y.Neg()} }

// Scale returns v with each component multiplied by f, as Fine.Mul does.
func (v FineVec2) Scale(f Fine) FineVec2 { return FineVec2{v.X.Mul(f), v.Y.Mul(f)} }
