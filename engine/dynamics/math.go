package dynamics

import (
	"math"
	"math/bits"

	"github.com/krapht-foundation/goje/engine/fixed"
)

// length returns √(x²+y²) as a Fine, exactly rounded down and saturating, using a
// 128-bit intermediate so no speed overflows.
func length(x, y fixed.Fine) fixed.Fine {
	ax, ay := magnitude(x), magnitude(y)
	xh, xl := bits.Mul64(ax, ax)
	yh, yl := bits.Mul64(ay, ay)
	lo, carry := bits.Add64(xl, yl, 0)
	hi, _ := bits.Add64(xh, yh, carry)
	root := isqrt(hi, lo)
	if root > math.MaxInt64 {
		return fixed.Fine(math.MaxInt64)
	}
	return fixed.Fine(root) // #nosec G115 -- checked above.
}

func magnitude(f fixed.Fine) uint64 {
	if f < 0 {
		return -uint64(f) // #nosec G115 -- the two's complement of a negative value is its magnitude.
	}
	return uint64(f)
}

// isqrt returns the largest s with s·s ≤ hi·2⁶⁴+lo.
func isqrt(hi, lo uint64) uint64 {
	if hi == 0 && lo == 0 {
		return 0
	}
	n := bits.Len64(lo)
	if hi != 0 {
		n = 64 + bits.Len64(hi)
	}
	// 2^⌈n/2⌉ is at least the root, and Newton's method falls from there.
	x := uint64(math.MaxUint64)
	if shift := (n + 1) / 2; shift < 64 {
		x = uint64(1) << shift
	}
	for {
		if hi >= x {
			// Only for a root near 2⁶⁴, where the quotient could overflow.
			return x
		}
		q, _ := bits.Div64(hi, lo, x)
		y := x/2 + q/2 + (x & q & 1)
		if y >= x {
			break
		}
		x = y
	}
	if sh, sl := bits.Mul64(x, x); sh > hi || (sh == hi && sl > lo) {
		x--
	}
	return x
}

// mulTrunc returns f·g with the product truncated toward zero. Damping uses it so that
// a velocity decays to exactly zero, where a product rounded to nearest would stall at
// one unit.
func mulTrunc(f, g fixed.Fine) fixed.Fine {
	hi, lo := bits.Mul64(magnitude(f), magnitude(g))
	p := hi<<(64-fixed.FineFrac) | lo>>fixed.FineFrac
	p = min(p, math.MaxInt64)
	if (f < 0) != (g < 0) {
		return -fixed.Fine(p) // #nosec G115 -- bounded above.
	}
	return fixed.Fine(p) // #nosec G115 -- bounded above.
}
