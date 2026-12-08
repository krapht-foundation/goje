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

// Round returns f rounded to the nearest whole unit, with ties away from zero, so
// FineFromInt(3).Add(FineOne/2).Round() is 4 and the same value negated gives −4. It never
// saturates, since a Fine holds at most 2³¹ whole units. A shift by FineFrac, by contrast,
// rounds toward negative infinity, which is Floor.
func (f Fine) Round() int {
	m := (f.magnitude() + 1<<(FineFrac-1)) >> FineFrac // Cannot overflow: the sum is below 2⁶⁴.
	if f < 0 {
		return -int(m) // #nosec G115 -- m is at most 2^31.
	}
	return int(m) // #nosec G115 -- m is at most 2^31.
}

// Floor returns the largest whole number of units that is not above f, so the result for a
// negative f with a fraction is one below its truncation: (−FineOne/2).Floor() is −1. It
// equals a shift by FineFrac and never saturates, since a Fine holds at most 2³¹ whole units.
func (f Fine) Floor() int { return int(f >> FineFrac) }

// Ceil returns the smallest whole number of units that is not below f:
// (FineOne/2).Ceil() is 1 and (−FineOne/2).Ceil() is 0. It never saturates, and it does not
// overflow at the largest Fine, whose Ceil is 2³¹.
func (f Fine) Ceil() int {
	n := f.Floor()
	if f&(FineOne-1) != 0 {
		n++
	}
	return n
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

// FineFromRatio returns num÷den rounded to the nearest unit, with ties away from zero, and
// saturating on overflow. It names a fraction that is not a whole number, such as 9.8 as
// FineFromRatio(98, 10), without a float: FineFromFloat cannot be used in a constant. A zero
// den saturates toward the sign of num, and 0÷0 is 0, as Div does. The arguments are plain
// integers, so the whole range of int64 is available; FineFromInt reaches only ±2³¹ whole
// units, so a ratio of its results saturates for a larger numerator.
func FineFromRatio(num, den int64) Fine { return Fine(num).Div(Fine(den)) }

// Sqrt returns the square root of f, the integer square root of f×2³² rounded to the
// nearest unit, so it is never more than half a unit away from the exact value. A negative
// or zero f returns 0, as Num.Sqrt does.
func (f Fine) Sqrt() Fine {
	if f <= 0 {
		return 0
	}
	return Fine(
		isqrt128(uint64(f)>>FineFrac, uint64(f)<<FineFrac),
	) // #nosec G115 -- the root of f×2³² is below 2^48.
}

// FineHypot returns √(x²+y²) rounded to the nearest unit and saturating at the largest Fine.
// The squares are kept in 128 bits, so the result keeps its precision when one coordinate is
// tiny and its square would round to zero as a Fine, and nothing overflows before the root.
func FineHypot(x, y Fine) Fine {
	hx, lx := bits.Mul64(x.magnitude(), x.magnitude())
	hy, ly := bits.Mul64(y.magnitude(), y.magnitude())
	lo, carry := bits.Add64(lx, ly, 0)
	hi := hx + hy + carry
	// Squares of values below 2^63 sum to at most 2^127, and a sum from 2^126 up has a root
	// from 2^63 up, beyond the Fine range.
	if hi>>62 != 0 {
		return math.MaxInt64
	}
	return fineFromMagnitude(isqrt128(hi, lo), false)
}

// isqrt128 returns √(hi×2⁶⁴+lo) rounded to the nearest integer, which is the integer root
// plus one when the radicand exceeds r²+r, since (r+½)² is r²+r+¼. It needs hi below 2⁶²,
// so that the root stays below 2⁶³ and nothing overflows. Newton's iteration starts at a
// power of two above the root, or for a large radicand from a float estimate that one
// step makes safe, and falls to the integer root, so the result is exact for every radicand.
func isqrt128(hi, lo uint64) uint64 {
	n := 128 - bits.LeadingZeros64(hi)
	if hi == 0 {
		n = 64 - bits.LeadingZeros64(lo)
	}
	if n == 0 {
		return 0
	}
	r := uint64(1) << ((n + 1) / 2)
	if n > 52 {
		// The hardware square root of the radicand is within 2⁻⁵² of the root, which starts
		// the iteration two divisions from the end. It may be below the root, and one step
		// of Newton's iteration, which never ends below it, makes it a valid start. The
		// float only sets the speed: the result is exact whatever it holds.
		r = uint64(math.Sqrt(float64(hi)*(1<<64)+float64(lo))) + 1
		q, _ := bits.Div64(hi, lo, r)
		r = r>>1 + q>>1 + r&q&1
	}
	for {
		q, _ := bits.Div64(hi, lo, r) // hi < r, because r is at least the root.
		next := (r + q) / 2
		if next >= r {
			break
		}
		r = next
	}
	// The radicand minus r² is below 2r, so the low words hold all of it.
	_, square := bits.Mul64(r, r)
	if lo-square > r {
		r++
	}
	return r
}

// Wrap returns f brought into [low, high) by adding or subtracting whole multiples of the
// span, as Num.Wrap does, for example to keep an angle in radians in [−FinePi, FinePi). It
// returns low when high is not greater than low. The span may be as wide as the whole Fine
// range, and the result never saturates.
func (f Fine) Wrap(low, high Fine) Fine {
	if high <= low {
		return low
	}
	// The differences fit a uint64 even when they do not fit an int64.
	span := uint64(high) - uint64(low) // #nosec G115 -- high > low, so the difference is positive.
	if f >= low {
		return Fine(
			uint64(low) + (uint64(f)-uint64(low))%span,
		) // #nosec G115 -- the result is below high.
	}
	r := (uint64(low) - uint64(f)) % span // #nosec G115 -- f < low, so the difference is positive.
	if r != 0 {
		r = span - r
	}
	return Fine(uint64(low) + r) // #nosec G115 -- the result is below high.
}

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
