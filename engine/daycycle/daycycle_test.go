package daycycle

import (
	"bytes"
	"errors"
	"fmt"
	"image/color"
	"math"
	"math/big"
	"testing"

	"github.com/krapht-foundation/goje/engine/rng"
)

func mustClock(tb testing.TB, perMinute, start, end int) Clock {
	tb.Helper()
	c, err := NewClock(perMinute, start, end)
	if err != nil {
		tb.Fatal(err)
	}
	return c
}

func mustCurve(tb testing.TB, keys ...Key) Curve {
	tb.Helper()
	cv, err := NewCurve(keys...)
	if err != nil {
		tb.Fatal(err)
	}
	return cv
}

func TestNewClockRejectsWhatCannotRun(t *testing.T) {
	for name, a := range map[string][3]int{
		"zero rate": {0, 0, 10}, "negative rate": {-1, 0, 10}, "rate beyond int32": {math.MaxInt32 + 1, 0, 10},
		"negative start": {1, -1, 10}, "empty day": {1, 5, 5}, "backward day": {1, 5, 4},
		"end beyond tomorrow": {1, 0, 2*MinutesPerDay + 1},
	} {
		if _, err := NewClock(a[0], a[1], a[2]); !errors.Is(err, ErrClock) {
			t.Errorf("%s: err = %v, want ErrClock", name, err)
		}
	}
	for name, a := range map[string][3]int{
		"largest rate": {math.MaxInt32, 0, 1}, "whole two days": {1, 0, 2 * MinutesPerDay}, "one minute": {1, 7, 8},
	} {
		if _, err := NewClock(a[0], a[1], a[2]); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// TestAdvanceMatchesTickByTick checks the arithmetic of Advance against one tick at a time for
// every small clock, every first step, and every second step, which covers each carry.
func TestAdvanceMatchesTickByTick(t *testing.T) {
	for per := 1; per <= 4; per++ {
		for start := range 3 {
			for end := start + 1; end <= start+4; end++ {
				for first := range 10 {
					for second := range 10 {
						got := mustClock(t, per, start, end)
						want := got
						ended := got.Advance(first)
						ended = got.Advance(second) || ended
						for range first + second {
							want.Advance(1)
						}
						if got != want || ended != want.Ended() || !got.valid() {
							t.Fatalf("per %d [%d,%d) advance %d then %d: got %+v ended %v, want %+v",
								per, start, end, first, second, got, ended, want)
						}
					}
				}
			}
		}
	}
}

func TestAdvanceEdges(t *testing.T) {
	c := mustClock(t, 20, 6*60, 26*60)
	if c.Advance(19) || c.Minute != 360 || c.Tick != 19 {
		t.Fatalf("after 19 ticks: %+v", c)
	}
	c.Advance(1)
	if c.Minute != 361 || c.Tick != 0 {
		t.Fatalf("after 20 ticks: %+v", c)
	}
	before := c
	for _, n := range []int{0, -1, math.MinInt} {
		if c.Advance(n) || c != before {
			t.Fatalf("Advance(%d) moved the clock to %+v", n, c)
		}
	}
	// A playable day takes (26-6)*60*20 ticks, and the clock stops there.
	if !c.Advance(20*60*20 - 20) {
		t.Fatalf("the day did not end: %+v", c)
	}
	if c.Minute != 26*60 || c.Tick != 0 || c.Hour() != 2 || c.OfDay() != 120 ||
		c.Label() != "2:00 AM" ||
		!c.Ended() {
		t.Fatalf("end of day: %+v %s", c, c.Label())
	}
	if !c.Advance(1) || c.Minute != 26*60 {
		t.Fatalf("the clock passed its end: %+v", c)
	}
	c.NewDay()
	if c.Day != 2 || c.Minute != 360 || c.Tick != 0 || c.Label() != "6:00 AM" || c.Ended() {
		t.Fatalf("new day: %+v", c)
	}

	// The largest step and the largest rate must not overflow.
	huge := mustClock(t, math.MaxInt32, 0, 2*MinutesPerDay)
	const dayTicks = int64(math.MaxInt32) * 2 * MinutesPerDay
	if huge.Advance(int(dayTicks-1)) || huge.Minute != huge.End-1 || huge.Tick != math.MaxInt32-1 {
		t.Fatalf("one tick short of the end: %+v", huge)
	}
	if !huge.Advance(1) || huge.Minute != huge.End || huge.Tick != 0 {
		t.Fatalf("the last tick did not end the day: %+v", huge)
	}
	over := mustClock(t, math.MaxInt32, 0, 2*MinutesPerDay)
	if !over.Advance(math.MaxInt) || over.Minute != over.End {
		t.Fatalf("a step of MaxInt did not end the day: %+v", over)
	}
	c = Clock{Day: math.MaxInt32, Minute: 1, PerMinute: 1, Start: 0, End: 5}
	c.NewDay()
	if c.Day != math.MaxInt32 {
		t.Fatalf("day = %d, want it to stop at MaxInt32", c.Day)
	}
	var zero Clock
	if !zero.Advance(5) || zero != (Clock{}) {
		t.Fatalf("the zero clock must report the end and stay as it is: %+v", zero)
	}
}

// TestLabelsOfEveryMinute checks all 2,880 minutes of a day and the next against fmt.
func TestLabelsOfEveryMinute(t *testing.T) {
	buf := make([]byte, 0, 8)
	for m := range maxEnd {
		c := Clock{Day: 1, Minute: int32(m), PerMinute: 1, End: maxEnd}
		h12 := c.Hour() % 12
		if h12 == 0 {
			h12 = 12
		}
		suffix := "AM"
		if c.Hour() >= 12 {
			suffix = "PM"
		}
		want := fmt.Sprintf("%d:%02d %s", h12, m%60, suffix)
		if got := string(c.AppendLabel(buf[:0])); got != want || c.Label() != want {
			t.Fatalf("minute %d: %q and %q, want %q", m, got, c.Label(), want)
		}
	}
	if c := (Clock{Minute: 12 * 60}); c.Label() != "12:00 PM" {
		t.Fatalf("noon = %q", c.Label())
	}
	if c := (Clock{Minute: 0}); c.Label() != "12:00 AM" {
		t.Fatalf("midnight = %q", c.Label())
	}
}

func TestClockEncodingIsStableAndChecked(t *testing.T) {
	c := mustClock(t, 24, 6*60, 26*60)
	c.Advance(24*90 + 5)
	c.NewDay()
	c.Advance(24*10 + 7)
	got, err := c.AppendBinary([]byte{0xAA})
	if err != nil {
		t.Fatal(err)
	}
	want := []byte{
		0xAA,       // The prefix that AppendBinary keeps.
		2, 0, 0, 0, // Day.
		0x72, 1, 0, 0, // Minute 370.
		7, 0, 0, 0, // Tick.
		24, 0, 0, 0, // PerMinute.
		0x68, 1, 0, 0, // Start 360.
		0x18, 6, 0, 0, // End 1,440 + 120 = 1,560.
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("encoding = % x, want % x", got, want)
	}
	var back Clock
	if err := back.UnmarshalBinary(got[1:]); err != nil || back != c || back.Hash() != c.Hash() {
		t.Fatalf("round trip: %+v, %v", back, err)
	}

	good := got[1:]
	set := func(field int, v int32) []byte {
		b := bytes.Clone(good)
		b[4*field], b[4*field+1], b[4*field+2], b[4*field+3] = byte(
			v,
		), byte(
			v>>8,
		), byte(
			v>>16,
		), byte(
			v>>24,
		)
		return b
	}
	for name, data := range map[string][]byte{
		"short": good[:23], "long": append(bytes.Clone(good), 0), "empty": nil,
		"day 0": set(0, 0), "negative day": set(0, -1),
		"minute before start": set(1, 359), "minute after end": set(1, 1561),
		"negative tick": set(2, -1), "tick at the rate": set(2, 24),
		"rate 0": set(3, 0), "negative start": set(4, -1), "start at end": set(4, 1560),
		"end beyond tomorrow": set(5, 2*MinutesPerDay+1),
	} {
		keep := c
		if err := keep.UnmarshalBinary(data); !errors.Is(err, ErrClock) || keep != c {
			t.Errorf("%s: err = %v, clock %+v", name, err, keep)
		}
	}
	// At the end the tick is always 0, so a clock cannot have two encodings.
	var e Clock
	if err := e.UnmarshalBinary(set(1, 1560)); !errors.Is(err, ErrClock) {
		t.Errorf("an ended clock with a tick was accepted: %v", err)
	}
	// Every clock that Advance reaches must decode.
	r := rng.New(7)
	for range 2000 {
		x := mustClock(t, 1+r.IntN(30), r.IntN(100), 100+r.IntN(1000))
		x.Advance(r.IntN(30000))
		b, _ := x.AppendBinary(nil)
		var y Clock
		if err := y.UnmarshalBinary(b); err != nil || y != x {
			t.Fatalf("clock %+v: %v", x, err)
		}
	}
}

func TestCurveInterpolatesAndWraps(t *testing.T) {
	night, day := color.NRGBA{A: 255}, color.NRGBA{R: 200, G: 100, B: 50, A: 255}
	cv := mustCurve(t, Key{6 * 60, night}, Key{18 * 60, day})
	mid := color.NRGBA{R: 100, G: 50, B: 25, A: 255}
	if got := cv.At(12 * 60); got != mid {
		t.Fatalf("midpoint = %+v", got)
	}
	// Midnight is halfway from the last key to the first, through the wrap.
	if got := cv.At(0); got != mid {
		t.Fatalf("midnight = %+v", got)
	}
	if cv.At(6*60) != night || cv.At(18*60) != day {
		t.Fatal("keys must be exact")
	}
	for _, m := range []int{-1, -MinutesPerDay, MinutesPerDay + 360, math.MaxInt, math.MinInt} {
		want := cv.At(((m % MinutesPerDay) + MinutesPerDay) % MinutesPerDay)
		if got := cv.At(m); got != want {
			t.Errorf("At(%d) = %+v, want %+v", m, got, want)
		}
	}
	if cv.At(-6*60) != cv.At(18*60) || cv.At(-1) != cv.At(MinutesPerDay-1) {
		t.Fatal("a negative minute must wrap from the end of the day")
	}
}

func TestNewCurveRejectsBadKeys(t *testing.T) {
	c := color.NRGBA{}
	for name, keys := range map[string][]Key{
		"none": nil, "equal minutes": {{5, c}, {5, c}}, "descending": {{9, c}, {5, c}},
		"negative": {{-1, c}}, "past the day": {{MinutesPerDay, c}},
	} {
		if _, err := NewCurve(keys...); !errors.Is(err, ErrCurve) {
			t.Errorf("%s: err = %v, want ErrCurve", name, err)
		}
	}
	keys := []Key{{0, color.NRGBA{R: 1}}, {MinutesPerDay - 1, color.NRGBA{R: 9}}}
	cv := mustCurve(t, keys...)
	keys[0].Color.R = 200
	if cv.At(0).R != 1 {
		t.Fatal("the curve shares the caller's keys")
	}
	one := mustCurve(t, Key{500, color.NRGBA{R: 7, G: 8, B: 9, A: 10}})
	for m := range MinutesPerDay {
		if one.At(m) != (color.NRGBA{R: 7, G: 8, B: 9, A: 10}) {
			t.Fatalf("one key must be constant, minute %d = %+v", m, one.At(m))
		}
	}
	if got := (Curve{}).At(100); got != (color.NRGBA{}) {
		t.Fatalf("the zero curve = %+v", got)
	}
}

// TestCurveIsExactMonotoneAndNearest checks every minute of random curves: a key returns its
// own color, each channel stays between the two keys' channels and moves in one direction, and
// the value is the true weighted mean rounded to the nearest integer, halves up, computed with
// big rationals.
func TestCurveIsExactMonotoneAndNearest(t *testing.T) {
	r := rng.New(2026)
	for range 200 {
		n := 1 + r.IntN(8)
		var keys []Key
		for m := r.IntN(300); m < MinutesPerDay && len(keys) < n; m += 1 + r.IntN(400) {
			keys = append(keys, Key{m, color.NRGBA{
				R: uint8(r.IntN(256)), G: uint8(r.IntN(256)), B: uint8(r.IntN(256)), A: uint8(r.IntN(256)),
			}})
		}
		cv := mustCurve(t, keys...)
		for _, k := range keys {
			if cv.At(k.Minute) != k.Color {
				t.Fatalf("key %+v is not exact: %+v", k, cv.At(k.Minute))
			}
		}
		for i, a := range keys {
			b := keys[(i+1)%len(keys)]
			span := b.Minute - a.Minute
			if span <= 0 {
				span += MinutesPerDay
			}
			var prev [4]int
			for at := range span {
				got := cv.At(a.Minute + at)
				ch := [4]int{int(got.R), int(got.G), int(got.B), int(got.A)}
				from := [4]int{int(a.Color.R), int(a.Color.G), int(a.Color.B), int(a.Color.A)}
				to := [4]int{int(b.Color.R), int(b.Color.G), int(b.Color.B), int(b.Color.A)}
				for c := range ch {
					x := big.NewRat(int64(from[c]*(span-at)+to[c]*at), int64(span))
					x.Add(x, big.NewRat(1, 2))
					want := int(new(big.Int).Div(x.Num(), x.Denom()).Int64()) // The floor of x plus a half.
					if ch[c] != want {
						t.Fatalf(
							"keys %+v %+v at %d/%d channel %d = %d, want %d",
							a,
							b,
							at,
							span,
							c,
							ch[c],
							want,
						)
					}
					if ch[c] < min(from[c], to[c]) || ch[c] > max(from[c], to[c]) {
						t.Fatalf("channel %d left its range: %d", c, ch[c])
					}
					if at > 0 && (to[c]-from[c])*(ch[c]-prev[c]) < 0 {
						t.Fatalf("channel %d moved against its direction at %d/%d", c, at, span)
					}
				}
				prev = ch
			}
		}
	}
}

// TestCurveGoldenHash pins a sweep of a curve and of a clock. The same value must come out
// natively, as WebAssembly, and on linux/amd64.
func TestCurveGoldenHash(t *testing.T) {
	const want = 0x25db127b173d68b1
	r := rng.New(99)
	var keys []Key
	for m := 0; m < MinutesPerDay-100 && len(keys) < 12; m += 40 + r.IntN(100) {
		keys = append(keys, Key{m, color.NRGBA{
			R: uint8(r.IntN(256)), G: uint8(r.IntN(256)), B: uint8(r.IntN(256)), A: uint8(r.IntN(256)),
		}})
	}
	cv := mustCurve(t, keys...)
	h := uint64(14695981039346656037)
	put := func(v uint64) { h = (h ^ v) * 1099511628211 }
	for m := -MinutesPerDay; m < 2*MinutesPerDay; m++ {
		c := cv.At(m)
		put(uint64(c.R)<<24 | uint64(c.G)<<16 | uint64(c.B)<<8 | uint64(c.A))
	}
	clk := mustClock(t, 3, 6*60, 26*60)
	for range 3 {
		for !clk.Advance(1 + r.IntN(40)) {
			put(clk.Hash())
		}
		put(clk.Hash())
		clk.NewDay()
	}
	if h != want {
		t.Fatalf("golden hash = %#x, want %#x", h, uint64(want))
	}
}

func TestHotPathsDoNotAllocate(t *testing.T) {
	c := mustClock(t, 24, 6*60, 26*60)
	cv := mustCurve(
		t,
		Key{0, color.NRGBA{R: 1}},
		Key{700, color.NRGBA{R: 200}},
		Key{1300, color.NRGBA{B: 9}},
	)
	buf := make([]byte, 0, 64)
	var sink uint64
	if n := testing.AllocsPerRun(100, func() {
		c.Advance(5)
		sink += uint64(cv.At(int(c.Minute)).R) + c.Hash()
		buf, _ = c.AppendBinary(buf[:0])
		buf = c.AppendLabel(buf[:0])
	}); n != 0 {
		t.Fatalf("%v allocations", n)
	}
	_ = sink
}

func BenchmarkAdvance(b *testing.B) {
	c := mustClock(b, 24, 0, 2*MinutesPerDay)
	b.ReportAllocs()
	for range b.N {
		if c.Advance(1) {
			c.NewDay()
		}
	}
}

func BenchmarkCurveAt(b *testing.B) {
	keys := []Key{
		{0, color.NRGBA{R: 88, G: 96, B: 160, A: 255}},
		{270, color.NRGBA{R: 88, G: 96, B: 160, A: 255}},
		{360, color.NRGBA{R: 196, G: 160, B: 160, A: 255}},
		{450, color.NRGBA{R: 255, G: 236, B: 210, A: 255}},
		{540, color.NRGBA{R: 255, G: 255, B: 255, A: 255}},
		{1020, color.NRGBA{R: 255, G: 255, B: 250, A: 255}},
		{1110, color.NRGBA{R: 255, G: 208, B: 160, A: 255}},
		{1170, color.NRGBA{R: 214, G: 140, B: 130, A: 255}},
		{1260, color.NRGBA{R: 120, G: 110, B: 170, A: 255}},
		{1350, color.NRGBA{R: 88, G: 96, B: 160, A: 255}},
	}
	cv := mustCurve(b, keys...)
	var sink color.NRGBA
	b.ReportAllocs()
	for i := range b.N {
		sink = cv.At(i % MinutesPerDay)
	}
	_ = sink
}

func BenchmarkClockHash(b *testing.B) {
	c := mustClock(b, 24, 0, MinutesPerDay)
	var sink uint64
	b.ReportAllocs()
	for range b.N {
		sink += c.Hash()
	}
	_ = sink
}

func BenchmarkAppendLabel(b *testing.B) {
	c := mustClock(b, 24, 0, MinutesPerDay)
	buf := make([]byte, 0, 8)
	b.ReportAllocs()
	for range b.N {
		buf = c.AppendLabel(buf[:0])
	}
}
