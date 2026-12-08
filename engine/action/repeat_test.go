package action_test

import (
	"bytes"
	"testing"

	"github.com/krapht-foundation/goje/engine"
	"github.com/krapht-foundation/goje/engine/action"
)

func TestAnyKeyAndCharKeyNeedNoPerLetterKnowledge(t *testing.T) {
	if got := action.CharKey('w'); got != action.Key(engine.KeyW) {
		t.Fatalf("w is %v", got.Label())
	}
	if got := action.CharKey('Q'); got != action.MoreKey(engine.KeyQ) {
		t.Fatalf("Q is %v", got.Label())
	}
	if action.CharKey('!').Valid() ||
		action.AnyKey(engine.Key{Keys: engine.KeyA | engine.KeyD}).Valid() {
		t.Fatal("a rune with no key or a set of keys is a valid source")
	}
	// A table built from letters reads the right keys in an Input built from letters.
	m, err := action.New([]action.Def{
		{Name: "build", Sources: []action.Source{action.CharKey('q')}},
		{Name: "sell", Sources: []action.Source{action.CharKey('s')}},
	})
	if err != nil {
		t.Fatal(err)
	}
	var in engine.Input
	in.PressKey(engine.KeyFor('q'))
	m.Update(in)
	if !m.Button("build").Pressed || m.Button("sell").Held {
		t.Fatalf("build %+v sell %+v", m.Button("build"), m.Button("sell"))
	}
}

func TestSourceKeyFollowsRebinding(t *testing.T) {
	m, err := action.New([]action.Def{
		{Name: "up", Sources: []action.Source{
			action.Key(engine.KeyW), action.PadButton(engine.GamepadUp),
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := m.Keys("up"); got != (engine.Key{Keys: engine.KeyW}) {
		t.Fatalf("default keys %+v", got)
	}
	if err := m.Bind("up", 1, action.MoreKey(engine.KeyK)); err != nil {
		t.Fatal(err)
	}
	if err := m.Bind("up", 0, action.CharKey('i')); err != nil {
		t.Fatal(err)
	}
	if got := m.Keys("up"); got != (engine.Key{More: engine.KeyI | engine.KeyK}) {
		t.Fatalf("rebound keys %+v", got)
	}
	var in engine.Input
	in.HoldKey(m.Keys("up"))
	if !in.KeyHeld(m.Keys("up")) {
		t.Fatal("the bound keys are not held")
	}
	if got := action.PadButton(engine.GamepadUp).Key(); got != (engine.Key{}) {
		t.Fatalf("a pad button reads key %+v", got)
	}
	if got := m.Keys("missing"); got != (engine.Key{}) {
		t.Fatalf("an unknown action reads %+v", got)
	}
}

func repeatMap(t *testing.T) *action.Map {
	t.Helper()
	m, err := action.New([]action.Def{
		{
			Name:        "step",
			Repeat:      true,
			RepeatDelay: 3,
			RepeatRate:  2,
			Sources:     []action.Source{action.CharKey('k')},
		},
		{Name: "open", Sources: []action.Source{action.CharKey('i')}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// heldTicks runs a key held from tick 0 and lists the ticks where read is true.
func heldTicks(m *action.Map, name string, key rune, n int, read func(action.State) bool) []int {
	var ticks []int
	for tick := range n {
		var in engine.Input
		if tick == 0 {
			in.PressKey(engine.KeyFor(key))
		} else {
			in.HoldKey(engine.KeyFor(key))
		}
		m.Update(in)
		if read(m.Button(name)) {
			ticks = append(ticks, tick)
		}
	}
	return ticks
}

func TestRepeatFollowsTheBoundKeyAndOnlyRepeatingActions(t *testing.T) {
	m := repeatMap(t)
	got := heldTicks(m, "step", 'k', 8, func(s action.State) bool { return s.Repeated })
	if want := []int{0, 3, 5, 7}; !equalInts(got, want) {
		t.Fatalf("step repeated on %v, want %v", got, want)
	}
	// Rebinding moves the repeat to the new key.
	m = repeatMap(t)
	if err := m.Bind("step", 0, action.CharKey('x')); err != nil {
		t.Fatal(err)
	}
	got = heldTicks(m, "step", 'x', 6, func(s action.State) bool { return s.Repeated && !s.Pressed })
	if want := []int{3, 5}; !equalInts(got, want) {
		t.Fatalf("rebound step repeated on %v, want %v", got, want)
	}
	// A command key held a long time never repeats.
	m = repeatMap(t)
	got = heldTicks(m, "open", 'i', 40, func(s action.State) bool { return s.Repeated })
	if want := []int{0}; !equalInts(got, want) {
		t.Fatalf("open repeated on %v, want %v", got, want)
	}
}

func equalInts(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestRepeatCountersJoinTheState(t *testing.T) {
	m := repeatMap(t)
	idle := m.AppendState(nil)
	if len(idle) != 7 {
		t.Fatalf("an idle state is %d bytes, want 7", len(idle))
	}
	// Run 4 ticks, save, then continue on a restored copy and on the original.
	run := func(m *action.Map, from, to int) []int {
		var ticks []int
		for tick := from; tick < to; tick++ {
			var in engine.Input
			if tick == 0 {
				in.PressKey(engine.KeyFor('k'))
			} else {
				in.HoldKey(engine.KeyFor('k'))
			}
			m.Update(in)
			if m.Button("step").Repeated {
				ticks = append(ticks, tick)
			}
		}
		return ticks
	}
	run(m, 0, 4)
	saved := m.AppendState(nil)
	if len(saved) != 15+1+2 {
		t.Fatalf("a running state is %d bytes, want 18", len(saved))
	}
	restored := repeatMap(t)
	if err := restored.LoadState(saved); err != nil {
		t.Fatal(err)
	}
	if got, want := run(restored, 4, 12), run(m, 4, 12); !equalInts(got, want) {
		t.Fatalf("restored repeated on %v, original on %v", got, want)
	}
	if !bytes.Equal(restored.AppendState(nil), m.AppendState(nil)) {
		t.Fatal("restored state differs after the same ticks")
	}
	// A Map with no repeating action refuses the counters, and a state with
	// only empty counters is refused.
	plain, err := action.New(
		[]action.Def{{Name: "a", Sources: []action.Source{action.Key(engine.KeyA)}}},
	)
	if err != nil || plain.LoadState(saved) == nil {
		t.Fatalf("a map without repeating actions took repeat counters: %v", err)
	}
	empty := append(append([]byte(nil), saved[:15]...), 1, 0, 0)
	if repeatMap(t).LoadState(empty) == nil {
		t.Fatal("a state of empty counters was accepted")
	}
	if repeatMap(t).LoadState(append(append([]byte(nil), saved[:15]...), 2, 3, 0)) == nil {
		t.Fatal("a state with a bad marker was accepted")
	}
}

func FuzzLoadStateWithRepeat(f *testing.F) {
	f.Add([]byte{0, 0, 0, 0, 0, 0, 0, 1, 3, 0})
	f.Add(make([]byte, 7))
	f.Fuzz(func(t *testing.T, data []byte) {
		m := repeatMap(t)
		if m.LoadState(data) != nil {
			return
		}
		if got := m.AppendState(nil); !bytes.Equal(got, data) {
			t.Fatalf("state %x re-encodes as %x", data, got)
		}
	})
}

func TestRepeatsOnlyLeavesThePressTickOut(t *testing.T) {
	m, err := action.New([]action.Def{{
		Name: "scroll", Repeat: true, RepeatsOnly: true, RepeatDelay: 3, RepeatRate: 2,
		Sources: []action.Source{action.CharKey('k')},
	}})
	if err != nil {
		t.Fatal(err)
	}
	got := heldTicks(m, "scroll", 'k', 8, func(s action.State) bool { return s.Repeated })
	if want := []int{3, 5, 7}; !equalInts(got, want) {
		t.Fatalf("scroll repeated on %v, want %v", got, want)
	}
	// A tap is never a repeat.
	var in engine.Input
	in.PressKey(engine.KeyFor('k'))
	m.Update(in)
	m.Update(engine.Input{})
	if m.Button("scroll").Repeated {
		t.Fatal("a tap repeated")
	}
}
