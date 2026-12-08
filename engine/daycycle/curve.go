package daycycle

import (
	"errors"
	"image/color"
)

// ErrCurve reports keys that cannot make a curve: none, a minute outside the day, or minutes
// that are not strictly ascending.
var ErrCurve = errors.New("daycycle: invalid curve keys")

// Key is a color at a minute of the day, from 0 to MinutesPerDay-1. Write a Key with field
// names, because an unkeyed literal in another package is a go vet complaint.
type Key struct {
	Minute int
	Color  color.NRGBA
}

// Curve is a color that changes over the day. It holds one color at each key's minute, mixes
// the neighbors in between, and wraps from the last key through midnight to the first, so a
// night color at the first and last keys holds across midnight. A Curve is read-only after
// NewCurve and is safe to share.
type Curve struct{ keys []Key }

// NewCurve returns the curve through keys, which it copies. It returns ErrCurve when there are
// no keys, a key's minute is outside 0 to MinutesPerDay-1, or the minutes are not strictly
// ascending. One key makes a constant color.
func NewCurve(keys ...Key) (Curve, error) {
	if len(keys) == 0 {
		return Curve{}, ErrCurve
	}
	for i, k := range keys {
		if k.Minute < 0 || k.Minute >= MinutesPerDay || (i > 0 && k.Minute <= keys[i-1].Minute) {
			return Curve{}, ErrCurve
		}
	}
	return Curve{keys: append([]Key(nil), keys...)}, nil
}

// At returns the color at a minute of the day. Any minute is taken modulo MinutesPerDay, so
// -60 is 11 PM. A key's own minute returns its color exactly. Between two keys each channel,
// alpha included, is the exact weighted mean of the two keys' channels, rounded to the nearest
// integer with halves rounded up, so a channel never leaves the range of its two keys and
// changes in one direction between them. The channels are not premultiplied by alpha. A curve
// made without NewCurve has no keys and returns the zero color. At allocates nothing.
func (cv Curve) At(minute int) color.NRGBA {
	ks := cv.keys
	if len(ks) == 0 {
		return color.NRGBA{}
	}
	minute = (minute%MinutesPerDay + MinutesPerDay) % MinutesPerDay
	// hi is the first key after the minute, or len(ks) when the minute is past the last key.
	lo, hi := 0, len(ks)
	for lo < hi {
		mid := int(uint(lo+hi) >> 1)
		if ks[mid].Minute <= minute {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	a, b := ks[(lo+len(ks)-1)%len(ks)], ks[lo%len(ks)]
	span, at := b.Minute-a.Minute, minute-a.Minute
	if span <= 0 { // The pair wraps through midnight, or the curve has one key.
		span += MinutesPerDay
	}
	if at < 0 {
		at += MinutesPerDay
	}
	return color.NRGBA{
		R: mix(a.Color.R, b.Color.R, at, span), G: mix(a.Color.G, b.Color.G, at, span),
		B: mix(a.Color.B, b.Color.B, at, span), A: mix(a.Color.A, b.Color.A, at, span),
	}
}

// mix is (x*(span-at) + y*at) / span rounded to the nearest integer, half up, for 0 <= at < span.
// The numerator is below 255*MinutesPerDay and nonnegative, so nothing overflows and the
// division rounds toward the nearest. A 16.16 fraction of the span would lose up to 1/65536 of
// the channel range at every minute and, with a shift that rounds down, would move a falling
// channel one step ahead of a rising one.
func mix(x, y uint8, at, span int) uint8 {
	return uint8(
		(int(x)*(span-at) + int(y)*at + span/2) / span,
	) // #nosec G115 -- A mean of two uint8.
}
