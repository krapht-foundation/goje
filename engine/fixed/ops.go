package fixed

import (
	"math"
	"math/bits"
)

// Sign returns −1, 0, or 1 for a negative, zero, or positive n.
func (n Num) Sign() int {
	switch {
	case n < 0:
		return -1
	case n > 0:
		return 1
	}
	return 0
}

// Min returns the smaller of n and m.
func (n Num) Min(m Num) Num { return min(n, m) }

// Max returns the larger of n and m.
func (n Num) Max(m Num) Num { return max(n, m) }

// Clamp returns n limited to [low, high]. If low is greater than high, it returns low, so
// the result is always defined.
func (n Num) Clamp(low, high Num) Num {
	return min(max(n, low), max(low, high))
}

// Mod returns the remainder of n÷m with the sign of m, so the result lies in [0, m) for a
// positive m and wraps a position or an angle into a range. A zero m returns 0.
func (n Num) Mod(m Num) Num {
	if m == 0 {
		return 0
	}
	r := int64(n) % int64(m)
	if r != 0 && (r < 0) != (m < 0) {
		r += int64(m)
	}
	return Num(r) // #nosec G115 -- |r| < |m|, which fits in a Num.
}

// Lerp returns n + (to−n)×t, so t of 0 gives n and t of One gives to. A t outside [0, One]
// extrapolates; clamp it first to stay between the ends. The result is rounded once, to the
// nearest unit with ties away from zero, and saturates on overflow. The difference is not
// saturated first, so Min.Lerp(Max, One) is Max.
func (n Num) Lerp(to, t Num) Num {
	return roundProducts(int64(n)*int64(One), (int64(to)-int64(n))*int64(t))
}

// MulRatio returns n×num÷den rounded to the nearest unit, with ties away from zero and
// saturating on overflow. The product is kept in 64 bits, so it does not overflow before
// the division. Unlike Mul and Div, num and den are plain integers, not Nums. A zero den
// saturates toward the sign of n×num, and 0÷0 is 0, as Div does.
func (n Num) MulRatio(num, den int32) Num {
	return saturate(mulDivRound(int64(n), int64(num), int64(den)))
}

// InverseLerp returns where n lies between a and b as a fraction, so that a.Lerp(b, t) is
// n: 0 at a, One at b, and a value outside [0, One] when n is outside [a, b]. It rounds to
// the nearest unit and does not clamp; clamp the result for a bounded fraction. It returns
// 0 when a equals b, since every n then lies at the same place.
func (n Num) InverseLerp(a, b Num) Num {
	if a == b {
		return 0
	}
	return saturate(mulDivRound(int64(n)-int64(a), int64(One), int64(b)-int64(a)))
}

// Remap maps n from the range [a, b] to the range [c, d]: it is Lerp(c, d, InverseLerp(a, b))
// but rounded once, so a wide range does not lose precision to a fraction of 1/256. A value
// outside [a, b] extrapolates, and either range may run backward. It returns c when a
// equals b.
func (n Num) Remap(a, b, c, d Num) Num {
	if a == b {
		return c
	}
	return saturate(int64(c) + mulDivRound(int64(n)-int64(a), int64(d)-int64(c), int64(b)-int64(a)))
}

// Wrap returns n brought into [low, high) by adding or subtracting whole multiples of the
// span, as a position that leaves one edge of a map and enters at the other. It returns low
// when high is not greater than low. Mod does the same for a range that starts at zero.
func (n Num) Wrap(low, high Num) Num {
	span := int64(high) - int64(low)
	if span <= 0 {
		return low
	}
	r := (int64(n) - int64(low)) % span
	if r < 0 {
		r += span
	}
	return Num(int64(low) + r) // #nosec G115 -- the result lies in [low, high).
}

// mulDivRound returns x×y÷z rounded to the nearest integer, with ties away from zero. The
// product is kept in 128 bits. A zero z saturates toward the sign of x×y, with 0÷0 being 0,
// and a quotient beyond the int64 range saturates.
func mulDivRound(x, y, z int64) int64 {
	negative := (x < 0) != (y < 0)
	if z < 0 {
		negative = !negative
	}
	if x == 0 || y == 0 {
		return 0
	}
	uz := uint64(abs(z))                                 // #nosec G115 -- abs is non-negative.
	hi, lo := bits.Mul64(uint64(abs(x)), uint64(abs(y))) // #nosec G115 -- abs is non-negative.
	if uz == 0 || hi >= uz {
		return saturatedInt64(negative)
	}
	q, r := bits.Div64(hi, lo, uz)
	if r >= uz-r {
		if q == math.MaxUint64 {
			return saturatedInt64(negative)
		}
		q++
	}
	switch {
	case !negative && q > math.MaxInt64:
		return math.MaxInt64
	case negative && q > 1<<63:
		return math.MinInt64
	case negative:
		return -int64(q) // #nosec G115 -- q is at most 2^63.
	}
	return int64(q) // #nosec G115 -- q is at most 2^63 − 1.
}

func saturatedInt64(negative bool) int64 {
	if negative {
		return math.MinInt64
	}
	return math.MaxInt64
}

// Sqrt returns the square root of n rounded to the nearest unit, with ties rounded up. A
// negative n returns 0. It uses only integer arithmetic and is exact for every Num.
func (n Num) Sqrt() Num {
	if n <= 0 {
		return 0
	}
	return Num(
		isqrtRound(uint64(n) << Frac),
	) // #nosec G115 -- the root of at most 2^39 is below 2^20.
}

// isqrtRound returns √v rounded to the nearest integer, rounding up at an exact half.
func isqrtRound(v uint64) uint64 {
	r := uint64(math.Sqrt(float64(v)))
	// The float result can be off by one for large v. Correct it with exact comparisons.
	// r stays at most 2^32 − 1 so that r×r and (r+1)² do not overflow uint64.
	r = min(r, 1<<32-1)
	for r > 0 && r*r > v {
		r--
	}
	for r < 1<<32-1 && (r+1)*(r+1) <= v {
		r++
	}
	// (r+½)² = r² + r + ¼, so v rounds up when it exceeds r² + r.
	if v-r*r > r {
		r++
	}
	return r
}

// sumSquares returns x²+y² as a uint64. Each square is at most 2^62, so the sum fits.
func sumSquares(x, y int64) uint64 {
	ux, uy := uint64(abs(x)), uint64(abs(y)) // #nosec G115 -- abs is non-negative.
	return ux*ux + uy*uy
}

// roundProducts returns the sum of products, each with 2×Frac fractional bits, as a Num rounded
// to the nearest unit with ties away from zero and saturating on overflow. The sum is kept
// in 128 bits, so a long sum of large products never wraps before it is rounded.
func roundProducts(products ...int64) Num {
	var hi int64
	var lo uint64
	for _, p := range products {
		var carry uint64
		lo, carry = bits.Add64(lo, uint64(p), 0) // #nosec G115 -- the two's complement bits are wanted.
		hi += int64(
			carry,
		) + p>>63 // #nosec G115 -- a carry is 0 or 1. p>>63 sign-extends p.
	}
	negative := hi < 0
	uhi := uint64(hi) // #nosec G115 -- the two's complement bits are wanted.
	if negative {
		var borrow uint64
		lo, borrow = bits.Add64(^lo, 1, 0)
		uhi = ^uhi + borrow
	}
	// Round to the nearest unit: add half a unit, then drop the fractional bits.
	var carry uint64
	lo, carry = bits.Add64(lo, uint64(One)/2, 0)
	uhi += carry
	if uhi>>Frac != 0 {
		return saturated(negative)
	}
	magnitude := uhi<<(64-Frac) | lo>>Frac
	if magnitude > uint64(Max)+boolToUint(negative) {
		return saturated(negative)
	}
	if negative {
		return Num(-int64(magnitude)) // #nosec G115 -- the magnitude is at most 2^31.
	}
	return Num(magnitude) // #nosec G115 -- the magnitude is at most 2^31 − 1.
}

func saturated(negative bool) Num {
	if negative {
		return Min
	}
	return Max
}

func boolToUint(b bool) uint64 {
	if b {
		return 1
	}
	return 0
}
