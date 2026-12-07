package fixed

import (
	"math/bits"
)

// The constants of the circle as Fines, each rounded to the nearest unit. Rounding each one
// independently makes FineTwoPi one unit less than twice FinePi, because π×2³² is
// 13493037704.52 and 2π×2³² is 26986075409.04. That is the best value of each constant, and
// the difference is 0.96 units, 2×10⁻¹⁰ rad, so it matters only to code that mixes the two.
//
// To keep an angle in [−π, π), call Fine.Wrap(−FinePi, FinePi). That span is 2×FinePi, which
// is exact for the wrap and 0.96 units longer than 2π. Do not reduce by FineTwoPi and then
// compare with FinePi: an angle one unit below FinePi would leave the range.
const (
	// FinePi is π.
	FinePi Fine = 13493037705
	// FineTwoPi is 2π, a full turn in radians. It is 2×FinePi−1; see the constants above.
	FineTwoPi Fine = 26986075409
	// FineHalfPi is π/2, a quarter turn in radians.
	FineHalfPi Fine = 6746518852
)

// invTwoPiHi and invTwoPiLo are 2¹²⁸÷2π, truncated, as two 64-bit words. A test checks them
// against big-number arithmetic. With 126 bits of the constant, a product with a 63-bit
// magnitude errs by less than 2⁻⁶⁵ of a unit of angle, so the nearest angle is exact except
// where the radians sit within that of a tie.
const (
	invTwoPiHi uint64 = 0x28be60db9391054a
	invTwoPiLo uint64 = 0x7f09d5f47d4d3770
)

// twoPi61 is 2π×2⁶¹ rounded to the nearest integer. A test checks it against big-number
// arithmetic.
const twoPi61 uint64 = 14488038916154245685

// AngleFromRadians returns r radians as the nearest angle, a count of 2⁻³² turns, wrapped
// into one turn. Every magnitude wraps correctly, up to the whole Fine range of about
// ±2.1×10⁹ rad, because the division by 2π keeps 126 bits of 1÷2π and 64 bits of the
// quotient's fraction. Ties round away from zero, so the angle of −r is the negation of the
// angle of r. An angle unit is about 1.46×10⁻⁹ rad, six Fine units, so the angle is within
// 3.1 Fine units of r.
func AngleFromRadians(r Fine) Angle {
	a, _ := radiansToAngle(r.magnitude())
	if r < 0 {
		return -a
	}
	return a
}

// radiansToAngle returns the nearest angle to m radians, m being a count of Fine units, and
// the difference m − angle in Fine units scaled by 2²⁰, which is within ±3.15×2²⁰ and
// negative when the angle lies above m.
func radiansToAngle(m uint64) (angle Angle, rem int64) {
	// m ÷ 2π, in angle units, is m×(hi×2⁶⁴+lo)÷2¹²⁸. Its integer part is in h1 and the carry,
	// its fraction in the 64 bits below. The low word of m×lo cannot carry into them.
	h1, l1 := bits.Mul64(m, invTwoPiHi)
	h2, _ := bits.Mul64(m, invTwoPiLo)
	frac, carry := bits.Add64(l1, h2, 0)
	n := h1 + carry
	negative := frac >= 1<<63
	if negative {
		n++
		frac = -frac // The angle is above m, and frac is now the distance to it.
	}
	// The distance in angle units times 2π, in Fine units times 2²⁰: frac×2π×2²⁰÷2⁶⁴, where
	// the product with 2π×2⁶¹ keeps its top word shifted by 41 bits more.
	rh, _ := bits.Mul64(frac, twoPi61)
	rem = int64((rh + 1<<40) >> 41) // #nosec G115 -- at most 3.15×2²⁰.
	if negative {
		rem = -rem
	}
	return Angle(uint32(n)), rem // #nosec G115 -- the wrap is the intent.
}

// FineRadians returns the angle in radians, in [−π, π), rounded to the nearest unit with
// ties away from zero. The half turn is −FinePi, so a.FineRadians().Wrap(−FinePi, FinePi)
// is a.FineRadians(). Angle.Radians gives [0, 2π) as a float64 for drawing.
//
// It is the inverse of AngleFromRadians to within half an angle unit: for an angle a,
// AngleFromRadians(a.FineRadians()) is a.
func (a Angle) FineRadians() Fine {
	signed := int64(a.Signed())
	// One angle unit is 2π units of a Fine, and the product with 2π×2⁶¹ is below 2⁹⁵.
	hi, lo := bits.Mul64(uint64(max(signed, -signed)), twoPi61) // #nosec G115 -- non-negative.
	lo, carry := bits.Add64(lo, 1<<60, 0)
	r := Fine((hi+carry)<<3 | lo>>61) // #nosec G115 -- at most 2^31×2π, below 2^35.
	if signed < 0 {
		return -r
	}
	return r
}

// FineSinCos returns the sine and cosine of r radians as Fines in [−1, 1].
//
// Accuracy: each result is within 0.501 units of 2⁻³² (2.2×10⁻¹⁰) of the exact value, for
// every r in the Fine range, up to ±2.1×10⁹ rad: half a unit is the rounding to a Fine, and
// the rest is the table's. The worst of 200,000 arguments in a test is 0.5002. The sine is exactly
// odd and the cosine
// exactly even: FineSinCos(−r) is (−sin, cos). Multiples of a quarter turn of the exact angle
// are exact only as far as r is: FinePi is not π, so FineSinCos(FinePi) is the sine of a
// number 0.48 units above π.
//
// It takes the nearest angle to r, whose Angle.SinCos has a sine and cosine good to 10⁻¹³,
// and adds the first-order correction for the leftover of at most 3.15 units that the angle's
// resolution of 1.46×10⁻⁹ rad cannot hold: sin(a+δ) = sin a + δ cos a, and the second-order
// term is below 10⁻⁹ units. The sum is rounded once. Taking Angle.Sin of AngleFromRadians
// instead is up to 3.6 units off.
func FineSinCos(r Fine) (sin, cos Fine) {
	a, rem := radiansToAngle(r.magnitude())
	s, c := a.sinCosWide()
	// The correction is in 2⁻⁵⁶ units: 2⁻⁴⁰ of c times the leftover in 2⁻²⁰ Fine units gives
	// 2⁻⁶⁰ of a Fine, and 2⁻⁵⁶ is 2⁴ more of it, so the shift is 60−24.
	ds, dc := (c>>16)*rem>>36, (s>>16)*rem>>36
	sin = roundWide(min(max(s+ds, -1<<wideBits), 1<<wideBits))
	cos = roundWide(min(max(c-dc, -1<<wideBits), 1<<wideBits))
	if r < 0 {
		sin = -sin
	}
	return sin, cos
}

// FineAtan2 returns the direction of the point (x, y) as an Angle, with the convention of
// Atan2: angle 0 along +X, and a quarter turn along +Y. Unlike Atan2 it takes Fines and keeps
// their resolution: a point at one raw unit of 2⁻³² from the origin has its direction found
// exactly, because the coordinates are scaled by a power of two before the CORDIC rotation.
// The result is within one Angle unit, 1.46×10⁻⁹ rad, of the exact direction for every
// magnitude, and in a test within 0.52 units: a coordinate beyond 51 bits is rounded to 51 before
// the rotation, which is
// below 10⁻¹⁵ of the direction. The origin has no direction and gives 0.
func FineAtan2(y, x Fine) Angle {
	n := bits.Len64(max(x.magnitude(), y.magnitude()))
	if shift := n - 51; shift > 0 {
		x, y = roundShift(x, shift), roundShift(y, shift)
	}
	return atan2Raw(int64(y), int64(x))
}

// roundShift returns f÷2^shift rounded to the nearest unit with ties away from zero.
func roundShift(f Fine, shift int) Fine {
	m := (f.magnitude() + 1<<(shift-1)) >> shift
	if f < 0 {
		return Fine(-int64(m)) // #nosec G115 -- m is at most 2^51.
	}
	return Fine(m) // #nosec G115 -- m is at most 2^51.
}
