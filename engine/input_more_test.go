package engine_test

import (
	"math"
	"math/bits"
	"testing"

	"github.com/krapht-foundation/goje/engine"
)

// press is the input of a tick on which space goes down, and held a tick on
// which it stays down.
func press() *engine.Input {
	return &engine.Input{Held: engine.KeySpace, Pressed: engine.KeySpace}
}

func held() *engine.Input { return &engine.Input{Held: engine.KeySpace} }

func TestRepeaterTiming(t *testing.T) {
	var r engine.Repeater
	var acts []int
	for tick := range 60 {
		in := held()
		if tick == 0 {
			in = press()
		}
		if keys, _ := r.Step(in); keys.Has(engine.KeySpace) {
			acts = append(acts, tick)
		}
	}
	// The press, the first repeat after RepeatDelay ticks, then one every RepeatRate.
	want := []int{0, 30, 34, 38, 42, 46, 50, 54, 58}
	if len(acts) != len(want) {
		t.Fatalf("acted on ticks %v, want %v", acts, want)
	}
	for i := range want {
		if acts[i] != want[i] {
			t.Fatalf("acted on ticks %v, want %v", acts, want)
		}
	}
}

func TestRepeaterReleaseAndShortPress(t *testing.T) {
	r := engine.Repeater{Delay: 3, Rate: 2}
	step := func(in *engine.Input) engine.Keys { keys, _ := r.Step(in); return keys }
	// A press that is gone by the next tick acts once and leaves no counter.
	if !step(press()).Has(engine.KeySpace) || step(&engine.Input{}) != 0 {
		t.Fatal("a short press did not act exactly once")
	}
	// A key held when the scene began counts from its first tick without acting on it.
	var acts []int
	for tick := range 8 {
		if step(held()) != 0 {
			acts = append(acts, tick)
		}
	}
	if len(acts) != 3 || acts[0] != 3 || acts[1] != 5 || acts[2] != 7 {
		t.Fatalf("held key acted on %v, want [3 5 7]", acts)
	}
	// A release resets the delay.
	step(&engine.Input{})
	if step(press()) != engine.KeySpace || step(held()) != 0 || step(held()) != 0 ||
		step(held()) != engine.KeySpace {
		t.Fatal("a second press did not wait the delay again")
	}
}

func TestRepeaterMoreKeysAreIndependent(t *testing.T) {
	var r engine.Repeater
	in := &engine.Input{
		Held: engine.KeyArrowLeft, Pressed: engine.KeyArrowLeft,
		MoreHeld: engine.KeyBackspace | engine.KeyF10, MorePressed: engine.KeyBackspace,
	}
	keys, more := r.Step(in)
	if keys != engine.KeyArrowLeft || more != engine.KeyBackspace {
		t.Fatalf("first tick acted %#x, %#x", keys, more)
	}
	in = &engine.Input{MoreHeld: engine.KeyBackspace | engine.KeyF10}
	for range engine.RepeatDelay {
		keys, more = r.Step(in)
	}
	// F10 was held without a press edge, so it counted from its first tick like the press.
	if keys != 0 || more != engine.KeyBackspace|engine.KeyF10 {
		t.Fatalf("after the delay acted %#x, %#x", keys, more)
	}
}

func TestMoreKeysAreDistinctSingleBitsAndFit(t *testing.T) {
	all := []engine.MoreKeys{
		engine.KeyB, engine.KeyC, engine.KeyE, engine.KeyG, engine.KeyI, engine.KeyJ, engine.KeyK,
		engine.KeyL, engine.KeyM, engine.KeyN, engine.KeyO, engine.KeyP, engine.KeyQ, engine.KeyT,
		engine.KeyU, engine.KeyV, engine.KeyX, engine.KeyY, engine.KeyZ, engine.Key0, engine.KeyMinus,
		engine.KeyEqual, engine.KeyComma, engine.KeyPeriod, engine.KeySlash, engine.KeyBackslash,
		engine.KeyBracketLeft, engine.KeyBracketRight, engine.KeySemicolon, engine.KeyQuote,
		engine.KeyBackquote, engine.KeyBackspace, engine.KeyDelete, engine.KeyInsert, engine.KeyHome,
		engine.KeyEnd, engine.KeyPageUp, engine.KeyPageDown, engine.KeyF7, engine.KeyF8, engine.KeyF9,
		engine.KeyF10, engine.KeyNumpadAdd, engine.KeyNumpadSubtract,
	}
	var seen engine.MoreKeys
	for i, k := range all {
		if bits.OnesCount64(uint64(k)) != 1 || seen&k != 0 {
			t.Fatalf("key %d (%#x) is not a new single bit", i, k)
		}
		seen |= k
	}
	// The letters are the first bits in the order of MoreKeyLetters.
	for i, c := range engine.MoreKeyLetters {
		if all[i] != engine.KeyB<<i {
			t.Fatalf("letter %c is not bit %d", c, i)
		}
	}
	if len(engine.MoreKeyLetters) != 19 {
		t.Fatalf("%d letters", len(engine.MoreKeyLetters))
	}
}

func fingers(touches ...engine.Touch) *[engine.MaxTouches]engine.Touch {
	var out [engine.MaxTouches]engine.Touch
	copy(out[:], touches)
	return &out
}

func TestPinch(t *testing.T) {
	a := engine.Touch{ID: 1, X: 100, Y: 100, Active: true}
	b := engine.Touch{ID: 2, X: 200, Y: 100, Active: true}
	scale, dx, dy, ok := engine.Pinch(fingers(a, b), fingers(
		engine.Touch{ID: 1, X: 50, Y: 120, Active: true},
		engine.Touch{ID: 2, X: 250, Y: 120, Active: true}))
	if !ok || scale != 2 || dx != 0 || dy != 20 {
		t.Fatalf("spread: %v %v %v %v", scale, dx, dy, ok)
	}
	// Fingers are matched by ID, not by position in the list, and a third
	// finger that was not there before is ignored.
	scale, dx, dy, ok = engine.Pinch(fingers(a, b), fingers(
		engine.Touch{ID: 3, X: 0, Y: 0, Active: true},
		engine.Touch{ID: 2, X: 190, Y: 100, Active: true},
		engine.Touch{ID: 1, X: 110, Y: 100, Active: true}))
	if !ok || math.Abs(scale-0.8) > 1e-12 || dx != 0 || dy != 0 {
		t.Fatalf("pinch in: %v %v %v %v", scale, dx, dy, ok)
	}
	for name, tc := range map[string]struct {
		prev, now *[engine.MaxTouches]engine.Touch
	}{
		"one finger":  {fingers(a, b), fingers(a)},
		"new fingers": {fingers(a, b), fingers(engine.Touch{ID: 8, Active: true}, engine.Touch{ID: 9, Active: true})},
		"no fingers":  {fingers(a, b), fingers()},
		"one carried": {fingers(a, b), fingers(a, engine.Touch{ID: 9, X: 5, Active: true})},
		"one point": {
			fingers(a, engine.Touch{ID: 2, X: 100, Y: 100, Active: true}),
			fingers(a, b),
		},
	} {
		if _, _, _, ok := engine.Pinch(tc.prev, tc.now); ok {
			t.Errorf("%s: reported a pinch", name)
		}
	}
}
