package fixed

import (
	"math"
	"math/bits"
)

// Angle is a direction as a fraction of a full turn, in units of 2⁻³² turn. It is an
// unsigned integer, so an angle wraps around the circle by itself: adding a quarter turn to
// the last quarter gives the first, with no saturation and no range to check. Angle 0
// points along +X, and a quarter turn points along +Y. On a screen whose y axis points down,
// increasing angles turn clockwise.
//
// Sine, cosine, and arctangent use only integer arithmetic, so they give the same result on
// every desktop and browser target. Simulation code uses them instead of the standard
// library's trigonometry, which may differ between architectures.
type Angle uint32

const (
	// QuarterTurn is 90°.
	QuarterTurn Angle = 1 << 30
	// HalfTurn is 180°.
	HalfTurn Angle = 1 << 31
)

// AngleFromDegrees returns the angle of deg degrees, wrapped into one turn and rounded to the
// nearest unit. Use it to read authored data and in tests; simulation code never needs it.
// It returns false for NaN and infinities.
func AngleFromDegrees(deg float64) (Angle, bool) {
	if math.IsNaN(deg) || math.IsInf(deg, 0) {
		return 0, false
	}
	turns := math.Mod(deg, 360) / 360
	return Angle(
		uint32(int64(math.Round(turns * (1 << 32)))),
	), true // #nosec G115 -- the conversion wraps, which is the intent.
}

// Degrees returns the angle in [0, 360) for display.
func (a Angle) Degrees() float64 { return float64(a) * 360 / (1 << 32) }

// Radians returns the angle in [0, 2π) for drawing, where the standard library's
// trigonometry is allowed.
func (a Angle) Radians() float64 { return float64(a) * 2 * math.Pi / (1 << 32) }

// Add returns a turned by b, wrapping around the circle.
func (a Angle) Add(b Angle) Angle { return a + b }

// Sub returns a turned back by b, wrapping around the circle.
func (a Angle) Sub(b Angle) Angle { return a - b }

// Neg returns the angle that undoes a.
func (a Angle) Neg() Angle { return -a }

// Signed returns the angle as a signed count of 2⁻³² turns in [−HalfTurn, HalfTurn). For
// the difference of two directions, a.Sub(b).Signed() is the shortest turn from b to a: it
// is negative when the shorter way is toward smaller angles.
func (a Angle) Signed() int32 { return int32(a) } // #nosec G115 -- the wrap is the intent.

// cordicSteps is the number of CORDIC iterations. The angle left over after the last one is
// below atan(2⁻³⁵), about 2.9×10⁻¹¹ radians, which is under 1/32 of an Angle unit.
const cordicSteps = 36

// cordicGain is ∏ 1/√(1+2⁻²ⁱ) for i below cordicSteps, times 2⁶⁰. Starting a rotation from
// this length cancels the stretch that each iteration adds.
const cordicGain int64 = 700114967507363238

// cordicAngles holds atan(2⁻ⁱ) as a fraction of a turn, times 2⁴⁸, rounded to the nearest
// integer. The 16 extra bits keep the rounding error of 36 additions far below an Angle unit.
// A test checks every entry against math.Atan.
var cordicAngles = [cordicSteps]int64{
	35184372088832,
	20770547670515,
	10974586953444,
	5570871696862,
	2796246208089,
	1399486241028,
	699913886760,
	349978300884,
	174991820497,
	87496244017,
	43748163730,
	21874087080,
	10937044192,
	5468522177,
	2734261099,
	1367130551,
	683565276,
	341782638,
	170891319,
	85445659,
	42722830,
	21361415,
	10680707,
	5340354,
	2670177,
	1335088,
	667544,
	333772,
	166886,
	83443,
	41722,
	20861,
	10430,
	5215,
	2608,
	1304,
}

// anglePrecision is the number of extra fractional bits in the CORDIC angle over an Angle.
const anglePrecision = 16

// cordicRotate returns the sine and cosine of an offset into the first quarter turn, in units
// of 2⁻³² turn, scaled by 2⁶⁰. It rotates (cordicGain, 0) with CORDIC, and the remaining angle
// z shrinks toward 0. The offset 0 is exact, and the others are clamped to [0, 1], where the
// sine and the cosine lie in the first quarter turn.
func cordicRotate(offset int64) (sin, cos int64) {
	if offset == 0 {
		return 0, 1 << 60
	}
	x, y, z := cordicGain, int64(0), offset<<anglePrecision
	for i, step := range cordicAngles {
		if z >= 0 {
			x, y, z = x-y>>i, y+x>>i, z-step
		} else {
			x, y, z = x+y>>i, y-x>>i, z+step
		}
	}
	// The last step leaves |z| below atan(2⁻³⁵), about 3×10⁻¹¹ radians, which is larger than the
	// 2⁻⁶⁰ the table keeps. One first-order turn by the leftover removes it, leaving z²/2, about
	// 4×10⁻²², and z is at most about 1,600 units, so the product fits in 64 bits.
	zr := z * int64(twoPi60>>12) >> 36 // #nosec G115 -- twoPi60>>12 is below 2^52.
	x, y = x-mulSigned60(y, zr), y+mulSigned60(x, zr)
	return min(max(y, 0), 1<<60), min(max(x, 0), 1<<60)
}

// mulSigned60 returns a×b÷2⁶⁰, rounded toward zero, for a not negative and a b of either sign.
func mulSigned60(a, b int64) int64 {
	hi, lo := bits.Mul64(uint64(a), uint64(abs(b))) // #nosec G115 -- a and abs(b) are not negative.
	r := int64(hi<<4 | lo>>60)                      // #nosec G115 -- the result is far below 2^63.
	if b < 0 {
		return -r
	}
	return r
}

// tableBits is the base-2 logarithm of the number of table entries in a quarter turn.
const tableBits = 10

// sinTable and cosTable hold the sine and cosine of the first quarter turn at every
// 2^(30−tableBits) units of angle, scaled by 2⁶⁰. They are built once from the CORDIC
// rotation, whose angle table is rounded to 2⁻⁴⁸ turn, and a first-order step removes the
// angle that 36 iterations leave, so each entry is within about 10⁻¹³ of the exact value, which
// is the rounding of 36 table angles. That is two thousand times finer than the Fine that
// SinCos returns.
var sinTable, cosTable = buildTables()

func buildTables() (sin, cos [1 << tableBits]int64) {
	for i := range sin {
		sin[i], cos[i] = cordicRotate(int64(i) << (30 - tableBits))
	}
	return sin, cos
}

// twoPi60 is 2π×2⁶⁰ rounded to the nearest integer. A test checks it against math.Pi.
const twoPi60 uint64 = 7244019458077122842

// SinCos returns the sine and cosine of a as Fines in [−1, 1]. Each is within one unit of
// 2⁻³² of the exact value, and the values at multiples of a quarter turn are exact.
//
// It reads the nearest table entry at or below the angle, then turns by the small remainder
// d, below 1.5×10⁻³ radians, with sin(x+d) = sin x cos d + cos x sin d. The series for sin d
// and cos d stop at d³ and d⁴. The first omitted terms are below 10⁻¹⁶, and every product
// is kept in 128 bits, so the only visible rounding is the last one, to a Fine, and the table's
// 10⁻¹³.
func (a Angle) SinCos() (sin, cos Fine) {
	s, c := a.sinCosWide()
	return roundWide(s), roundWide(c)
}

// wideBits is the number of fractional bits of the sine and the cosine that sinCosWide
// returns: 56, which is 24 more than a Fine keeps.
const wideBits = 56

// sinCosWide returns the sine and cosine of a scaled by 2⁵⁶ and truncated, so that a caller
// can add a correction before it rounds once to a Fine. Its error is the table's 10⁻¹³, and
// it is zero at multiples of a quarter turn.
func (a Angle) sinCosWide() (sin, cos int64) {
	offset := uint64(a & (QuarterTurn - 1))
	i, rem := offset>>(30-tableBits), offset&(1<<(30-tableBits)-1)
	// d = rem × 2π ÷ 2³², scaled by 2⁶⁰. The product is below 2⁸³, so it needs 128 bits.
	hi, lo := bits.Mul64(rem, twoPi60)
	d := hi<<32 | lo>>32
	d2 := mul60(d, d)
	one := uint64(1) << 60
	sinD := d - mul60(d2, d)/6
	cosD := one - d2/2 + mul60(d2, d2)/24
	st, ct := uint64(
		sinTable[i],
	), uint64(
		cosTable[i],
	) // #nosec G115 -- the first quarter is not negative.
	// The first quarter turn has a sine and a cosine in [0, 1], which are at most 2⁵⁶ here.
	s := int64(min(sumHigh(st, cosD, ct, sinD, false), 1<<wideBits)) // #nosec G115 -- at most 2^56.
	c := int64(min(sumHigh(ct, cosD, st, sinD, true), 1<<wideBits))  // #nosec G115 -- at most 2^56.
	switch uint32(a) >> 30 {
	case 0:
		return s, c
	case 1:
		return c, -s
	case 2:
		return -s, -c
	}
	return -c, s
}

// roundWide returns v, scaled by 2⁵⁶, as a Fine rounded to the nearest unit with ties away
// from zero.
func roundWide(v int64) Fine {
	const half = 1 << (wideBits - FineFrac - 1)
	if v < 0 {
		return Fine(-((-v + half) >> (wideBits - FineFrac)))
	}
	return Fine((v + half) >> (wideBits - FineFrac))
}

// mul60 returns a×b÷2⁶⁰ for two values scaled by 2⁶⁰, without overflow. The result must fit
// in 64 bits, which holds for the small values it is used on.
func mul60(a, b uint64) uint64 {
	hi, lo := bits.Mul64(a, b)
	return hi<<4 | lo>>60
}

// sumHigh returns a×b + c×d, or a×b − c×d if subtract is set, scaled by 2⁵⁶ and truncated.
// All four are scaled by 2⁶⁰, so the exact result has 120 fractional bits and the high word
// of the 128-bit sum keeps 56 of them.
func sumHigh(a, b, c, d uint64, subtract bool) uint64 {
	hi1, lo1 := bits.Mul64(a, b)
	hi2, lo2 := bits.Mul64(c, d)
	// Only the high word survives, but the low words decide the carry or borrow.
	if subtract {
		_, borrow := bits.Sub64(lo1, lo2, 0)
		hi, out := bits.Sub64(hi1, hi2, borrow)
		if out != 0 {
			return 0 // Rounding pushed a value that is zero in theory below it.
		}
		return hi
	}
	_, carry := bits.Add64(lo1, lo2, 0)
	return hi1 + hi2 + carry
}

// Sin returns the sine of a. See SinCos. It is not exactly odd: for about 2 in 10,000 angles,
// a.Sin() differs by one unit from −(−a).Sin(), and Cos is likewise not exactly even, because
// the table lookup for a and for −a starts from different entries and rounds a value that is
// within 10⁻¹³ of a tie differently. Making it odd would change results that exist, which
// the stability promise forbids. FineSinCos is exactly odd and even.
func (a Angle) Sin() Fine {
	s, _ := a.SinCos()
	return s
}

// Cos returns the cosine of a. See SinCos.
func (a Angle) Cos() Fine {
	_, c := a.SinCos()
	return c
}

// Tan returns the tangent of a. It saturates at a quarter turn and three quarters, where the
// cosine is zero, toward the sign of the sine.
func (a Angle) Tan() Fine {
	s, c := a.SinCos()
	return s.Div(c)
}

// Atan2 returns the direction of the point (x, y) from the origin, as the angle that
// Vec2{x, y}.Angle gives. The result is within one Angle unit of the exact direction. The
// origin has no direction and gives 0.
func Atan2(y, x Num) Angle { return atan2Raw(int64(y), int64(x)) }

// atan2Raw returns the direction of (xx, yy) for coordinates below 2⁵² in magnitude, in
// any common unit. It is exact to CORDIC's rounding for every ratio the integers can express.
func atan2Raw(yy, xx int64) Angle {
	if xx == 0 && yy == 0 {
		return 0
	}
	var z int64 // The angle in turns times 2⁴⁸, relative to the half plane that holds the point.
	if xx < 0 {
		// Turn the point half a turn, so that it lies where CORDIC converges, and remember.
		xx, yy, z = -xx, -yy, 1<<47
	}
	if yy != 0 {
		// Scale up so that the shifts below keep their low bits. The growth of 1.65 stays in range.
		shift := 52 - bits.Len64(uint64(max(abs(xx), abs(yy)))) // #nosec G115 -- abs is non-negative.
		xx, yy = xx<<shift, yy<<shift
		for i, step := range cordicAngles {
			if yy >= 0 {
				xx, yy, z = xx+yy>>i, yy-xx>>i, z+step
			} else {
				xx, yy, z = xx-yy>>i, yy+xx>>i, z-step
			}
		}
	}
	return Angle(
		uint32((z + 1<<(anglePrecision-1)) >> anglePrecision),
	) // #nosec G115 -- the wrap is the intent.
}

// Angle returns the direction of v. See Atan2.
func (v Vec2) Angle() Angle { return Atan2(v.Y, v.X) }

// Rotate returns v turned by a, with the direction of increasing angles. The length is
// kept to within rounding. Each component is rounded once to the nearest unit.
func (v Vec2) Rotate(a Angle) Vec2 {
	s, c := a.SinCos()
	x, y := v.X.Fine(), v.Y.Fine()
	return Vec2{
		X: x.Mul(c).Sub(y.Mul(s)).Num(),
		Y: x.Mul(s).Add(y.Mul(c)).Num(),
	}
}

// Vec2 returns the vector of length n in the direction of a, rounded to the nearest unit. A
// negative n points the other way.
func (a Angle) Vec2(n Num) Vec2 {
	s, c := a.SinCos()
	f := n.Fine()
	return Vec2{X: f.Mul(c).Num(), Y: f.Mul(s).Num()}
}
