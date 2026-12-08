package engine

import "math"

// MoreKeys is a bit set of the keyboard keys that Keys has no room for, 64 bits
// wide. A key is in exactly one of the two sets: the letters A, D, F, H, R, S,
// and W, the digits 1 to 9, and F1 to F6 are Keys; every other key below is
// MoreKeys. Input.MoreHeld and Input.MorePressed carry them with the rules of
// Input.Held and Input.Pressed. Combine keys with the | operator.
//
// Keys are physical positions named as on a US layout, so KeyZ is the key that
// types Z on a US keyboard and another letter on other layouts. A game that
// shows a key to the player must use the names of the layout, which the engine
// does not report.
type MoreKeys uint64

// The letters below are the ones that Keys lacks. Their bits are in alphabetical
// order, which the hosts rely on.
const (
	// KeyB is the B key.
	KeyB MoreKeys = 1 << iota
	// KeyC is the C key.
	KeyC
	// KeyE is the E key.
	KeyE
	// KeyG is the G key.
	KeyG
	// KeyI is the I key.
	KeyI
	// KeyJ is the J key.
	KeyJ
	// KeyK is the K key.
	KeyK
	// KeyL is the L key.
	KeyL
	// KeyM is the M key.
	KeyM
	// KeyN is the N key.
	KeyN
	// KeyO is the O key.
	KeyO
	// KeyP is the P key.
	KeyP
	// KeyQ is the Q key.
	KeyQ
	// KeyT is the T key.
	KeyT
	// KeyU is the U key.
	KeyU
	// KeyV is the V key.
	KeyV
	// KeyX is the X key.
	KeyX
	// KeyY is the Y key.
	KeyY
	// KeyZ is the Z key.
	KeyZ
	// Key0 is the digit 0 on the main row.
	Key0
	// KeyMinus is the minus key next to 0 on the main row.
	KeyMinus
	// KeyEqual is the key with equals and, with Shift, plus on a US layout.
	KeyEqual
	// KeyComma is the comma key.
	KeyComma
	// KeyPeriod is the period key.
	KeyPeriod
	// KeySlash is the slash key.
	KeySlash
	// KeyBackslash is the backslash key.
	KeyBackslash
	// KeyBracketLeft is the left square bracket key.
	KeyBracketLeft
	// KeyBracketRight is the right square bracket key.
	KeyBracketRight
	// KeySemicolon is the semicolon key.
	KeySemicolon
	// KeyQuote is the apostrophe and quotation mark key.
	KeyQuote
	// KeyBackquote is the key with the backquote and tilde.
	KeyBackquote
	// KeyBackspace is the Backspace key.
	KeyBackspace
	// KeyDelete is the Delete key.
	KeyDelete
	// KeyInsert is the Insert key.
	KeyInsert
	// KeyHome is the Home key.
	KeyHome
	// KeyEnd is the End key.
	KeyEnd
	// KeyPageUp is the Page Up key.
	KeyPageUp
	// KeyPageDown is the Page Down key.
	KeyPageDown
	// KeyF7 is the F7 function key. F11 and F12 are not keys, because the
	// browser keeps them.
	KeyF7
	// KeyF8 is the F8 function key.
	KeyF8
	// KeyF9 is the F9 function key.
	KeyF9
	// KeyF10 is the F10 function key.
	KeyF10
	// KeyNumpadAdd is the plus key on the numeric keypad.
	KeyNumpadAdd
	// KeyNumpadSubtract is the minus key on the numeric keypad.
	KeyNumpadSubtract
)

// MoreKeyLetters lists the letters that are MoreKeys, in the order of their
// bits from KeyB.
const MoreKeyLetters = "BCEGIJKLMNOPQTUVXYZ"

// Has reports whether all the specified keys are in the set.
func (k MoreKeys) Has(keys MoreKeys) bool { return k&keys == keys }

// WheelNotch is the Wheel value of one notch of a mouse wheel. A smooth
// trackpad reports fractions of it.
const WheelNotch = 120

// Wheel is the scrolling of the mouse wheel or trackpad during one tick, summed
// over the events the host buffered since the previous tick and consumed by one
// tick, like a press edge. Units are 1/WheelNotch of a notch, so a smooth device
// does not lose its fractions and a notch is a whole number. Positive X is to
// the right and positive Y is away from the user, which scrolls a page up; a
// game that zooms in on scrolling up adds Y. Hosts supply it only while the
// pointer is inside the viewport. A browser leaves Control with the wheel,
// which is how it reports a pinch on a trackpad, to the browser's own zoom.
type Wheel struct {
	X, Y int32
}

// Repeat timing, in ticks, of a Repeater whose Delay or Rate is zero. At 60
// ticks per second a key repeats after half a second and then 15 times a second.
const (
	RepeatDelay = 30
	RepeatRate  = 4
)

// Repeater turns held keys into repeat edges for a text field or a list, the
// way an operating system repeats a typed key, but from Input alone: the same
// recorded input gives the same repeats on every target, and the operating
// system's repeat is never used. A Repeater is a value a scene keeps, and the
// zero value is ready. Its counters are part of the state a rollback must save.
//
// By default the tick a key is pressed is also an edge, so a key that both acts
// on its press and repeats while held acts twice on the press tick if the game
// handles Pressed and the repeat separately. Set RepeatsOnly to get the edges
// after the delay alone, and read the press from Input.Pressed.
type Repeater struct {
	// Delay is the number of ticks from a press to the first repeat, and Rate
	// the number of ticks between repeats after it. Zero selects RepeatDelay and
	// RepeatRate.
	Delay, Rate uint16
	// RepeatsOnly leaves the press tick out of the result, so only the repeats
	// after Delay act.
	RepeatsOnly bool
	keys        [32]RepeatCounter
	more        [64]RepeatCounter
}

// Step reads one tick and returns the keys that act this tick: the keys
// pressed, plus the held keys whose delay or rate has run out. With
// RepeatsOnly it returns only the second group. Call it exactly once per
// Update with the tick's input. A key that is held without a press edge, such
// as one held when the scene began, starts counting at its first tick and does
// not act on it. A key that was only pressed, with no tick that saw it held,
// acts once, unless RepeatsOnly is set.
func (r *Repeater) Step(in *Input) (Keys, MoreKeys) {
	keys := stepRepeat(r.keys[:], uint64(in.Held), uint64(in.Pressed), r)
	more := stepRepeat(r.more[:], uint64(in.MoreHeld), uint64(in.MorePressed), r)
	return Keys(keys), MoreKeys(more) // #nosec G115 -- keys has 32 counters, so at most 32 bits.
}

// stepRepeat advances one counter per key.
func stepRepeat(counts []RepeatCounter, held, pressed uint64, r *Repeater) uint64 {
	var acts uint64
	for i := range counts {
		bit := uint64(1) << i
		if counts[i].Step(held&bit != 0, pressed&bit != 0, r.Delay, r.Rate) ||
			pressed&bit != 0 && !r.RepeatsOnly {
			acts |= bit
		}
	}
	return acts
}

// RepeatCounter is the repeat timing of one button, for a game that repeats
// something other than the keys of an Input, as action.Map does for an action.
// The zero value is a button that is up, and the value is the ticks left until
// the next repeat, so a rollback saves it by value.
type RepeatCounter uint16

// Step advances the counter by one tick and reports whether the button repeats
// on it. held and pressed say whether the button is down and whether it went
// down this tick; the press tick itself is never a repeat, so the caller adds
// it if it wants it. A button that is held without a press starts counting at
// its first tick. Zero delay and rate select RepeatDelay and RepeatRate.
func (c *RepeatCounter) Step(held, pressed bool, delay, rate uint16) (repeat bool) {
	if delay == 0 {
		delay = RepeatDelay
	}
	if rate == 0 {
		rate = RepeatRate
	}
	switch {
	case pressed:
		*c = RepeatCounter(delay)
	case !held:
		*c = 0
	case *c == 0:
		*c = RepeatCounter(delay)
	default:
		*c--
		if *c == 0 {
			*c = RepeatCounter(rate)
			return true
		}
	}
	return false
}

// Pinch compares two samples of Input.Touches and reports how two fingers moved:
// scale is the new distance between them divided by the old one, and dx and dy
// are how far the point halfway between them moved, in logical pixels. The
// fingers are the first two active touches of now that are also active in prev,
// matched by ID. ok is false when fewer than two fingers are in both samples or
// the fingers were on one point before. The result is floating point, computed
// without fused operations so that it is the same on every target, but use it for the
// view and the camera, and keep it out of simulation state.
func Pinch(prev, now *[MaxTouches]Touch) (scale, dx, dy float64, ok bool) {
	var old, cur [2]Touch
	n := 0
	for _, t := range now {
		if !t.Active {
			break
		}
		for _, p := range prev {
			if p.Active && p.ID == t.ID {
				old[n], cur[n] = p, t
				n++
				break
			}
		}
		if n == 2 {
			break
		}
	}
	if n < 2 {
		return 0, 0, 0, false
	}
	before, after := distance(old[0], old[1]), distance(cur[0], cur[1])
	if before == 0 {
		return 0, 0, 0, false
	}
	dx = (cur[0].X+cur[1].X)/2 - (old[0].X+old[1].X)/2
	dy = (cur[0].Y+cur[1].Y)/2 - (old[0].Y+old[1].Y)/2
	return after / before, dx, dy, true
}

// distance is the distance between two touches. The conversions keep the
// compiler from fusing the multiplications with the addition, which some
// targets do and others do not.
func distance(a, b Touch) float64 {
	dx, dy := a.X-b.X, a.Y-b.Y
	return math.Sqrt(float64(dx*dx) + float64(dy*dy))
}
