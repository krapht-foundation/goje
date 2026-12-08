package engine_test

import (
	"testing"

	"github.com/krapht-foundation/goje/engine"
)

func TestKeyForCoversBothSets(t *testing.T) {
	for _, tc := range []struct {
		r    rune
		want engine.Key
	}{
		{'w', engine.Key{Keys: engine.KeyW}},
		{'W', engine.Key{Keys: engine.KeyW}},
		{'q', engine.Key{More: engine.KeyQ}},
		{'5', engine.Key{Keys: engine.Key5}},
		{'0', engine.Key{More: engine.Key0}},
		{' ', engine.Key{Keys: engine.KeySpace}},
		{'.', engine.Key{More: engine.KeyPeriod}},
		{'!', engine.Key{}},
		{0, engine.Key{}},
	} {
		if got := engine.KeyFor(tc.r); got != tc.want {
			t.Errorf("KeyFor(%q) = %+v, want %+v", tc.r, got, tc.want)
		}
	}
	for _, c := range "abcdefghijklmnopqrstuvwxyz" {
		if !engine.KeyFor(c).Valid() {
			t.Errorf("letter %q has no single key", c)
		}
	}
	if (engine.Key{Keys: engine.KeyA | engine.KeyD}).Valid() || (engine.Key{}).Valid() ||
		(engine.Key{Keys: engine.KeyA, More: engine.KeyB}).Valid() {
		t.Error("a set or an empty Key is Valid")
	}
}

func TestInputKeyHelpersIgnoreTheSet(t *testing.T) {
	var in engine.Input
	in.PressKey(engine.KeyFor('q'))
	in.HoldKey(engine.KeyFor('w'))
	if !in.KeyPressed(engine.KeyFor('q')) || !in.KeyHeld(engine.KeyFor('q')) ||
		!in.KeyHeld(engine.KeyFor('w')) || in.KeyPressed(engine.KeyFor('w')) {
		t.Fatalf("PressKey and HoldKey set the wrong edges: %+v", in)
	}
	if in.Held != engine.KeyW || in.MorePressed != engine.KeyQ {
		t.Fatalf("keys went to the wrong set: %v %v", in.Held, in.MorePressed)
	}
}

// typeOf steps a Typing over one pressed key and returns what it typed.
func typeOf(typing *engine.Typing, key rune, shift bool) engine.Typed {
	var in engine.Input
	in.PressKey(engine.KeyFor(key))
	if shift {
		in.PressKey(engine.Key{Keys: engine.KeyShift})
	}
	return typing.Step(&in, nil)
}

func TestTypingUsesTheUSLayout(t *testing.T) {
	for _, tc := range []struct {
		key   rune
		shift bool
		want  rune
	}{
		{'a', false, 'a'},
		{'a', true, 'A'},
		{'q', true, 'Q'},
		{'1', true, '!'},
		{'9', true, '('},
		{'0', true, ')'},
		{'-', true, '_'},
		{',', false, ','},
		{';', true, ':'},
		{' ', false, ' '},
		{'/', true, '?'},
	} {
		var typing engine.Typing
		got := typeOf(&typing, tc.key, tc.shift).Runes
		if len(got) != 1 || got[0] != tc.want {
			t.Errorf("key %q shift %v typed %q, want %q", tc.key, tc.shift, got, tc.want)
		}
	}
}

func TestTypingEditKeysAndRepeats(t *testing.T) {
	var typing engine.Typing
	typing.Repeater = engine.Repeater{Delay: 3, Rate: 2}
	var buf []rune
	enter := engine.Input{Pressed: engine.KeyEnter, Held: engine.KeyEnter}
	if got := typing.Step(&enter, buf); !got.Enter || got.Backspace || len(got.Runes) != 0 {
		t.Fatalf("Enter gave %+v", got)
	}
	// Held Enter is not a repeat.
	if got := typing.Step(&engine.Input{Held: engine.KeyEnter}, buf); got.Enter {
		t.Fatal("a held Enter repeated")
	}
	var acts []int
	for tick := range 8 {
		var in engine.Input
		if tick == 0 {
			in.PressKey(engine.Key{More: engine.KeyBackspace})
		} else {
			in.HoldKey(engine.Key{More: engine.KeyBackspace})
		}
		if typing.Step(&in, buf).Backspace {
			acts = append(acts, tick)
		}
	}
	if len(acts) != 4 || acts[0] != 0 || acts[1] != 3 || acts[2] != 5 || acts[3] != 7 {
		t.Fatalf("Backspace acted on %v, want [0 3 5 7]", acts)
	}
}

func TestTypingOrdersSimultaneousKeys(t *testing.T) {
	var typing engine.Typing
	var in engine.Input
	in.PressKey(engine.KeyFor('q'))
	in.PressKey(engine.KeyFor('w'))
	in.PressKey(engine.KeyFor('a'))
	if got := string(typing.Step(&in, nil).Runes); got != "awq" {
		t.Fatalf("typed %q, want %q", got, "awq")
	}
}

func TestTypingReusesTheBuffer(t *testing.T) {
	var typing engine.Typing
	buf := make([]rune, 0, 4)
	var in engine.Input
	in.PressKey(engine.KeyFor('a'))
	got := typing.Step(&in, buf)
	if &got.Runes[0] != &buf[:1][0] {
		t.Fatal("Step did not reuse the buffer")
	}
}

func TestWheelAccumulatorKeepsFractions(t *testing.T) {
	var a engine.WheelAccumulator
	// A trackpad gesture of 50 units per tick: a notch on the third tick.
	got := make([]int, 0, 7)
	for range 7 {
		_, y := a.Notches(engine.Wheel{Y: 50})
		got = append(got, y)
	}
	want := []int{0, 0, 1, 0, 1, 0, 0}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("notches %v, want %v", got, want)
		}
	}
	// 110 is kept; a delta the other way pays it back first.
	if x, y := a.Notches(engine.Wheel{X: -170, Y: -50}); x != -1 || y != 0 {
		t.Fatalf("reverse gave %d, %d", x, y)
	}
	if _, y := a.Notches(engine.Wheel{Y: -120 * 3}); y != -2 {
		t.Fatalf("whole notches gave %d", y)
	}
	if _, y := a.Notches(engine.Wheel{Y: 2147483647}); y != 17895696 {
		t.Fatalf("a huge delta gave %d", y)
	}
}

func TestRepeaterRepeatsOnly(t *testing.T) {
	r := engine.Repeater{Delay: 3, Rate: 2, RepeatsOnly: true}
	var acts []int
	for tick := range 8 {
		in := held()
		if tick == 0 {
			in = press()
		}
		if keys, _ := r.Step(in); keys.Has(engine.KeySpace) {
			acts = append(acts, tick)
		}
	}
	if len(acts) != 3 || acts[0] != 3 || acts[1] != 5 || acts[2] != 7 {
		t.Fatalf("acted on %v, want [3 5 7]", acts)
	}
	if keys, _ := r.Step(&engine.Input{Held: engine.KeyA, Pressed: engine.KeyA}); keys != 0 {
		t.Fatal("RepeatsOnly reported a press")
	}
}

func TestTypingOnlyFiltersByClass(t *testing.T) {
	press := func(shift bool, keys ...engine.Key) engine.Input {
		var in engine.Input
		for _, k := range keys {
			in.PressKey(k)
		}
		if shift {
			in.PressKey(engine.Key{Keys: engine.KeyShift})
		}
		return in
	}
	all := []engine.Key{
		engine.KeyFor(
			'a',
		),
		engine.KeyFor('1'),
		engine.KeyFor('0'),
		engine.KeyFor(' '),
		engine.KeyFor('.'),
	}
	for _, tc := range []struct {
		name  string
		only  engine.RuneClass
		shift bool
		keys  []engine.Key
		want  string
	}{
		{"zero is permissive", 0, false, all, "a 10."},
		{"letters", engine.Letters, false, all, "a"},
		{"capital letters", engine.Letters, true, all, "A"},
		{"digits", engine.Digits, false, all, "10"},
		{"shifted digits are symbols", engine.Digits, true, all, ""},
		{"letters and space", engine.Letters | engine.Spaces, false, all, "a "},
		{"symbols", engine.Symbols, true, all, "!)>"},
	} {
		var ty engine.Typing
		ty.Only = tc.only
		in := press(tc.shift, tc.keys...)
		if got := string(ty.Step(&in, nil).Runes); got != tc.want {
			t.Errorf("%s: typed %q, want %q", tc.name, got, tc.want)
		}
	}
	// Backspace and Enter are not filtered.
	ty := engine.Typing{Only: engine.Letters}
	in := press(false, engine.Key{More: engine.KeyBackspace}, engine.Key{Keys: engine.KeyEnter})
	if got := ty.Step(&in, nil); !got.Backspace || !got.Enter || len(got.Runes) != 0 {
		t.Errorf("filtered step = %+v", got)
	}
}
