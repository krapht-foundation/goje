package synth

import "math"

// sine returns sin(2π·f) for a phase f in [0, 1). It folds f to a quarter cycle, [-¼, ¼], and
// sums the Taylor series of the sine to u¹³, whose error on |u| ≤ π/2 is under 7×10⁻¹⁰. The
// products are converted so that they round before the sums, see the package documentation.
func sine(f float64) float64 {
	t := f
	switch {
	case f >= 0.75:
		t = f - 1
	case f >= 0.25:
		t = 0.5 - f
	}
	u := 2 * math.Pi * t
	u2 := float64(u * u)
	p := sinCoef[len(sinCoef)-1]
	for k := len(sinCoef) - 2; k >= 0; k-- {
		p = sinCoef[k] + float64(p*u2)
	}
	return float64(u * p)
}

// sinCoef are the coefficients of u⁰, u², … in sin(u)/u.
var sinCoef = [...]float64{
	1, -1.0 / 6, 1.0 / 120, -1.0 / 5040, 1.0 / 362880, -1.0 / 39916800, 1.0 / 6227020800,
}

// expNeg returns e^x for x in [-700, 0], and 0 below. It writes x = k·ln 2 + r with |r| ≤ ½ ln 2,
// sums the Taylor series of e^r to r¹⁴, and scales by 2^k exactly.
func expNeg(x float64) float64 {
	if !(x > -700) { // Also NaN.
		return 0
	}
	x = min(x, 0)
	k := math.Floor(float64(x*(1/math.Ln2)) + 0.5)
	r := x - float64(k*math.Ln2)
	p := 1.0
	for i := 14; i >= 1; i-- {
		p = 1 + float64(p*r)/float64(i)
	}
	return math.Ldexp(p, int(k))
}
