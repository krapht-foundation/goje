package action_test

import (
	"slices"
	"testing"

	"github.com/krapht-foundation/goje/engine"
	"github.com/krapht-foundation/goje/engine/action"
)

func TestMoreKeyCanBeBoundAndReportsEdges(t *testing.T) {
	m := newMap(t)
	if err := m.Bind("attack", 0, action.MoreKey(engine.KeyE)); err != nil {
		t.Fatal(err)
	}
	m.Update(engine.Input{MoreHeld: engine.KeyE, MorePressed: engine.KeyE})
	if s := m.Button("attack"); !s.Held || !s.Pressed {
		t.Fatalf("E down: %+v", s)
	}
	m.Update(engine.Input{MoreHeld: engine.KeyE})
	if s := m.Button("attack"); !s.Held || s.Pressed {
		t.Fatalf("E held: %+v", s)
	}
	m.Update(engine.Input{})
	if s := m.Button("attack"); s.Held || !s.Released {
		t.Fatalf("E up: %+v", s)
	}
	// A tap shorter than a tick is a press, as for Keys.
	m.Update(engine.Input{MorePressed: engine.KeyE})
	if s := m.Button("attack"); s.Held || !s.Pressed {
		t.Fatalf("E tap: %+v", s)
	}
	// Bit 2 of Keys is another key than bit 2 of MoreKeys.
	m.Update(engine.Input{Held: engine.KeyArrowUp, Pressed: engine.KeyArrowUp})
	if s := m.Button("attack"); s.Held {
		t.Fatalf("an arrow key attacks: %+v", s)
	}
}

func TestMoreKeysDriveAnAxis(t *testing.T) {
	m := newMap(t)
	if err := m.Bind("right", 0, action.MoreKey(engine.KeyPageDown)); err != nil {
		t.Fatal(err)
	}
	m.Update(engine.Input{MoreHeld: engine.KeyPageDown})
	if v := m.Axis("move"); v.X <= 0 {
		t.Fatalf("axis = %+v", v)
	}
}

func TestMoreKeyBindingsRoundTripAndLabels(t *testing.T) {
	m := newMap(t)
	if err := m.Bind("dash", 1, action.MoreKey(engine.KeyBackspace)); err != nil {
		t.Fatal(err)
	}
	restored := newMap(t)
	if err := restored.Load(m.AppendBytes(nil)); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(restored.Sources("dash"), m.Sources("dash")) {
		t.Fatalf("sources %v, want %v", restored.Sources("dash"), m.Sources("dash"))
	}
	for s, want := range map[action.Source]string{
		action.MoreKey(engine.KeyB):               "Key B",
		action.MoreKey(engine.Key0):               "Key 0",
		action.MoreKey(engine.KeyBackspace):       "Key Backspace",
		action.MoreKey(engine.KeyF10):             "Key F10",
		action.MoreKey(engine.KeyBracketLeft):     "Key Bracket Left",
		action.MoreKey(engine.KeyE | engine.KeyB): "None",
		action.MoreKey(0):                         "None",
	} {
		if s.Label() != want {
			t.Errorf("%q, want %q", s.Label(), want)
		}
	}
}

func TestStateKeepsItsBytesWithoutMoreKeys(t *testing.T) {
	m := newMap(t)
	m.Update(engine.Input{Held: engine.KeyArrowLeft})
	if got := len(m.AppendState(nil)); got != 7 {
		t.Fatalf("state of %d bytes without more keys, want 7", got)
	}
	m.Update(engine.Input{MoreHeld: engine.KeyE})
	state := m.AppendState(nil)
	if len(state) != 15 {
		t.Fatalf("state of %d bytes with a more key, want 15", len(state))
	}
	restored := newMap(t)
	if err := restored.Bind("attack", 0, action.MoreKey(engine.KeyE)); err != nil {
		t.Fatal(err)
	}
	if err := restored.LoadState(state); err != nil {
		t.Fatal(err)
	}
	restored.Update(engine.Input{MoreHeld: engine.KeyE})
	if restored.Button("attack").Pressed {
		t.Fatal("a restore in the middle of a hold reported a press")
	}
	if err := restored.LoadState(append(state[:7:7], make([]byte, 8)...)); err == nil {
		t.Fatal("a state with an empty more keys field was accepted")
	}
	if err := restored.LoadState(state[:10]); err == nil {
		t.Fatal("a state of 10 bytes was accepted")
	}
}

func TestCaptureTakesAMoreKey(t *testing.T) {
	var c action.Capture
	// A more key that is down when the screen opens is not taken.
	c.Update(engine.Input{MoreHeld: engine.KeyE, MorePressed: engine.KeyE})
	if _, st := c.Update(engine.Input{MoreHeld: engine.KeyE}); st != action.Waiting {
		t.Fatal(st)
	}
	c.Update(engine.Input{})
	src, st := c.Update(
		engine.Input{
			MoreHeld:    engine.KeyDelete | engine.KeyG,
			MorePressed: engine.KeyDelete | engine.KeyG,
		},
	)
	if st != action.Captured || src != action.MoreKey(engine.KeyG) {
		t.Fatalf("%v %v", src.Label(), st)
	}
}
