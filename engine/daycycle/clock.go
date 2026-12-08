// Package daycycle is a deterministic game clock and a light curve for games with a day and a
// night.
//
// The Clock counts simulation ticks into game minutes with integers only, so it can live in a
// state that is hashed, saved, and replayed. The Curve interpolates keyed colors over the day
// in integer arithmetic, so a tint, a wash, or a sky color is the same on every desktop and
// browser target. Neither type reads a clock, draws a random number, or uses a float. The
// guide is docs/lifesim.md and the contract is specs/daycycle-v1.md.
package daycycle

import (
	"encoding/binary"
	"errors"
	"math"
	"strconv"
)

// MinutesPerDay is the length of a calendar day in game minutes.
const MinutesPerDay = 24 * 60

// maxEnd is the latest End that a Clock accepts: the end of the day after the first.
const maxEnd = 2 * MinutesPerDay

// ErrClock reports a clock whose rate or range cannot run, and bytes that do not encode a
// clock in a state that Advance can reach.
var ErrClock = errors.New("daycycle: invalid clock")

// Clock counts ticks into the minutes of one playable day that runs from Start to End, in
// minutes since the midnight that opens the day. End may be after midnight: 26*60 is two
// o'clock in the morning of the next calendar day. The fields are plain data so that a game can
// read them, hash them with Hash, and save them with AppendBinary; build a Clock with NewClock
// and move it only with Advance and NewDay, which keep the state one that Advance can reach.
type Clock struct {
	Day       int32 // The day number, counted from 1.
	Minute    int32 // Minutes since the midnight that opens the day, from Start to End.
	Tick      int32 // Ticks into the current minute, from 0 to PerMinute-1.
	PerMinute int32 // Ticks in a game minute, at least 1.
	Start     int32 // The minute at which each day starts.
	End       int32 // The minute at which each day ends, after Start and at most 2*MinutesPerDay.
}

// NewClock returns a clock on day 1 at start, with perMinute ticks in a game minute and a day
// that ends at end. It returns ErrClock for a rate below 1 or above the largest int32, a start
// below 0, or an end that is not after the start or is beyond 2*MinutesPerDay.
func NewClock(perMinute, start, end int) (Clock, error) {
	if perMinute < 1 || perMinute > math.MaxInt32 || start < 0 || end <= start || end > maxEnd {
		return Clock{}, ErrClock
	}
	// The checks above keep every conversion inside int32.
	return Clock{
		Day: 1, Minute: int32(start), PerMinute: int32(perMinute), // #nosec G115 -- Checked above.
		Start: int32(start), End: int32(end), // #nosec G115 -- Checked above.
	}, nil
}

// Advance moves the clock by n ticks and reports whether the day has reached End. The clock
// stops at End, with Tick 0, and stays there until NewDay: ticks that would pass End are
// dropped. An n of 0 or less moves nothing, and a very large n stops at End without overflow.
// A clock that was not made by NewClock with a rate below 1 reports the end and moves nothing.
func (c *Clock) Advance(n int) (ended bool) {
	if c.PerMinute < 1 || c.Minute >= c.End {
		return true
	}
	if n <= 0 {
		return false
	}
	per := int64(c.PerMinute)
	if int64(n) >= (int64(c.End)-int64(c.Minute))*per-int64(c.Tick) {
		c.Minute, c.Tick = c.End, 0
		return true
	}
	t := int64(c.Tick) + int64(n)
	// The sum stays below End*PerMinute, so both results fit in int32.
	c.Minute += int32(t / per) // #nosec G115 -- Below End.
	c.Tick = int32(t % per)    // #nosec G115 -- Below PerMinute.
	return false
}

// Ended reports whether the clock has reached End.
func (c Clock) Ended() bool { return c.Minute >= c.End }

// NewDay starts the next day at Start. The day number stops at the largest int32.
func (c *Clock) NewDay() {
	if c.Day < math.MaxInt32 {
		c.Day++
	}
	c.Minute, c.Tick = c.Start, 0
}

// Hour is the hour of the day from 0 to 23.
func (c Clock) Hour() int { return int(c.Minute) / 60 % 24 }

// OfDay is the minute since midnight from 0 to MinutesPerDay-1, which is what Curve.At takes.
func (c Clock) OfDay() int { return int(c.Minute) % MinutesPerDay }

// Label formats the time of day as "6:30 AM". It allocates the string; use AppendLabel in a
// frame that must not.
func (c Clock) Label() string {
	var buf [8]byte
	return string(c.AppendLabel(buf[:0]))
}

// AppendLabel appends the text that Label returns to b, without allocating when b has room for
// the eight bytes of the longest label.
func (c Clock) AppendLabel(b []byte) []byte {
	h, m := c.Hour(), int(c.Minute)%60
	suffix := " AM"
	if h >= 12 {
		suffix = " PM"
	}
	if h %= 12; h == 0 {
		h = 12
	}
	b = strconv.AppendInt(b, int64(h), 10)
	b = append(b, ':', byte('0'+m/10), byte('0'+m%10))
	return append(b, suffix...)
}

// clockSize is the length of the encoding of a Clock.
const clockSize = 6 * 4

// AppendBinary appends the 24-byte encoding of the clock to b, which is the six fields in the
// order Day, Minute, Tick, PerMinute, Start, End, each as a little-endian int32. The encoding
// is stable: specs/daycycle-v1.md pins it. It never fails and implements
// encoding.BinaryAppender.
func (c Clock) AppendBinary(b []byte) ([]byte, error) { return c.appendTo(b), nil }

func (c Clock) appendTo(b []byte) []byte {
	for _, v := range [...]int32{c.Day, c.Minute, c.Tick, c.PerMinute, c.Start, c.End} {
		b = binary.LittleEndian.AppendUint32(b, uint32(v)) // #nosec G115 -- The bit pattern is wanted.
	}
	return b
}

// UnmarshalBinary replaces the clock with the one that data encodes. It returns ErrClock, and
// leaves the clock unchanged, for data of another length and for a clock that NewClock, Advance,
// and NewDay could not have made: a rate below 1, a range outside the limits of NewClock, a
// minute outside the range, a tick outside the minute or after the end, or a day below 1. It
// implements encoding.BinaryUnmarshaler.
func (c *Clock) UnmarshalBinary(data []byte) error {
	if len(data) != clockSize {
		return ErrClock
	}
	var v [6]int32
	for i := range v {
		v[i] = int32(
			binary.LittleEndian.Uint32(data[4*i:]),
		) // #nosec G115 -- The bit pattern is wanted.
	}
	next := Clock{Day: v[0], Minute: v[1], Tick: v[2], PerMinute: v[3], Start: v[4], End: v[5]}
	if !next.valid() {
		return ErrClock
	}
	*c = next
	return nil
}

// valid reports whether c is a state that NewClock, Advance, and NewDay can reach.
func (c Clock) valid() bool {
	return c.Day >= 1 && c.PerMinute >= 1 && c.Start >= 0 && c.End > c.Start && c.End <= maxEnd &&
		c.Minute >= c.Start && c.Minute <= c.End && c.Tick >= 0 && c.Tick < c.PerMinute &&
		(c.Minute < c.End || c.Tick == 0)
}

// Hash returns a 64-bit FNV-1a digest of the encoding of the clock, for a scene's StateHash.
func (c Clock) Hash() uint64 {
	var buf [clockSize]byte
	h := uint64(14695981039346656037)
	for _, x := range c.appendTo(buf[:0]) {
		h = (h ^ uint64(x)) * 1099511628211
	}
	return h
}
