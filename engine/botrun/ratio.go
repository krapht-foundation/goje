package botrun

import "strconv"

func itoa(v int64) string { return strconv.FormatInt(v, 10) }

// Ratio formats num/den as a decimal with the given number of places (0 to 9), rounded half
// away from zero, using integer arithmetic only. Floating point is not involved, so the text
// is the same on every target and a half is never rounded the wrong way by a representation
// error: Ratio(1, 8, 2) is "0.13" and Ratio(-1, 8, 2) is "-0.13". A result that rounds to
// zero has no sign. It returns "-" when den is not positive, for a mean of no values.
//
// A game uses Ratio to print its own columns, such as a mean over the won runs, in the same
// way that Table prints its own.
func Ratio(num, den int64, places int) string {
	if den <= 0 {
		return "-"
	}
	places = max(0, min(places, 9))
	scale := int64(1)
	for range places {
		scale *= 10
	}
	neg := num < 0
	// Work with the magnitude as unsigned so that the most negative int64 is safe.
	mag := uint64(num) //nolint:gosec // G115: two's complement, negated below when num is negative.
	if neg {
		mag = -mag
	}
	d := uint64(den)
	whole, rem := mag/d, mag%d
	// rem < den, so rem*scale cannot overflow for a den under 2^54, far beyond a run count.
	frac := (rem*uint64(scale) + d/2) / d
	if frac >= uint64(scale) {
		whole++
		frac -= uint64(scale)
	}
	out := strconv.FormatUint(whole, 10)
	if places > 0 {
		f := strconv.FormatUint(frac, 10)
		for len(f) < places {
			f = "0" + f
		}
		out += "." + f
	}
	if neg && (whole != 0 || frac != 0) {
		out = "-" + out
	}
	return out
}
