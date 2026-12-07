package action_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/krapht-foundation/goje/engine"
	"github.com/krapht-foundation/goje/engine/action"
	"github.com/krapht-foundation/goje/engine/fixed"
)

func defs() []action.Def {
	key, pad := action.Key, action.PadButton
	return []action.Def{
		{
			Name: "attack",
			Sources: []action.Source{
				key(engine.KeySpace),
				pad(engine.GamepadSouth),
				pad(engine.GamepadWest),
			},
		},
		{Name: "dash", Sources: []action.Source{key(engine.KeyShift), pad(engine.GamepadEast)}},
		{
			Name:    "left",
			Sources: []action.Source{key(engine.KeyArrowLeft), key(engine.KeyA), pad(engine.GamepadLeft)},
		},
		{
			Name: "right",
			Sources: []action.Source{
				key(engine.KeyArrowRight),
				key(engine.KeyD),
				pad(engine.GamepadRight),
			},
		},
		{
			Name:    "up",
			Sources: []action.Source{key(engine.KeyArrowUp), key(engine.KeyW), pad(engine.GamepadUp)},
		},
		{
			Name:    "down",
			Sources: []action.Source{key(engine.KeyArrowDown), key(engine.KeyS), pad(engine.GamepadDown)},
		},
		{
			Name:  "move",
			Kind:  action.Axis,
			Left:  "left",
			Right: "right",
			Up:    "up",
			Down:  "down",
			Stick: action.UseLeftStick,
		},
	}
}

func newMap(t *testing.T) *action.Map {
	t.Helper()
	m, err := action.New(defs())
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func padIn(b engine.GamepadButtons) engine.Input {
	var in engine.Input
	in.Gamepads[0] = engine.Gamepad{Connected: true, Buttons: b}
	return in
}

func TestPadEdgesComeOnceAcrossRepeatedTicks(t *testing.T) {
	m := newMap(t)
	in := padIn(engine.GamepadSouth)
	var pressed, released int
	for range 4 { // Catch-up ticks see the same pad state.
		m.Update(in)
		if m.Button("attack").Pressed {
			pressed++
		}
		if !m.Button("attack").Held {
			t.Fatal("not held")
		}
	}
	m.Update(padIn(0))
	if m.Button("attack").Released {
		released++
	}
	m.Update(padIn(0))
	if m.Button("attack").Released {
		released++
	}
	if pressed != 1 || released != 1 {
		t.Fatalf("pressed %d, released %d", pressed, released)
	}
}

func TestPressingASecondSourceIsAPress(t *testing.T) {
	m := newMap(t)
	m.Update(padIn(engine.GamepadSouth))
	m.Update(padIn(engine.GamepadSouth | engine.GamepadWest))
	if !m.Button("attack").Pressed {
		t.Fatal("a second button down while the first is held is a press")
	}
}

func TestAKeyTapShorterThanATickIsAPress(t *testing.T) {
	m := newMap(t)
	m.Update(engine.Input{Pressed: engine.KeySpace})
	if s := m.Button("attack"); !s.Pressed || s.Held {
		t.Fatalf("state %+v", s)
	}
}

func TestAxisPrefersKeysThenStickThenPadButtons(t *testing.T) {
	m := newMap(t)
	in := padIn(engine.GamepadLeft)
	in.Gamepads[0].LeftX = 127
	in.Held = engine.KeyD
	m.Update(in)
	if got := m.Axis("move"); got != (fixed.Vec2{X: fixed.One}) {
		t.Fatalf("keys: %v", got)
	}
	in.Held = 0
	m.Update(in)
	if got := m.Axis("move"); got != (fixed.Vec2{X: fixed.One}) {
		t.Fatalf("stick: %v", got)
	}
	in.Gamepads[0].LeftX = 0
	m.Update(in)
	if got := m.Axis("move"); got != (fixed.Vec2{X: -fixed.One}) {
		t.Fatalf("buttons: %v", got)
	}
	in.Held = engine.KeyA | engine.KeyD // Opposing keys cancel, and the next group answers.
	m.Update(in)
	if got := m.Axis("move"); got != (fixed.Vec2{X: -fixed.One}) {
		t.Fatalf("opposed keys: %v", got)
	}
}

func TestRebindingChangesOnlyThatAction(t *testing.T) {
	m := newMap(t)
	if err := m.Bind("attack", 0, action.Key(engine.KeyF)); err != nil {
		t.Fatal(err)
	}
	m.Update(engine.Input{Held: engine.KeyF, Pressed: engine.KeyF})
	if !m.Button("attack").Pressed || m.Button("dash").Held {
		t.Fatal("F should attack and nothing else")
	}
	m.Update(engine.Input{Held: engine.KeySpace, Pressed: engine.KeySpace})
	if m.Button("attack").Held {
		t.Fatal("the old key still attacks")
	}
	if m.IsDefault() {
		t.Fatal("IsDefault after a rebind")
	}
	if err := m.Reset("attack"); err != nil || !m.IsDefault() {
		t.Fatalf("reset: %v", err)
	}
}

func TestFunctionKeyCanBeBound(t *testing.T) {
	m := newMap(t)
	if err := m.Bind("attack", 0, action.Key(engine.KeyF3)); err != nil {
		t.Fatal(err)
	}
	m.Update(engine.Input{Held: engine.KeyF3, Pressed: engine.KeyF3})
	if !m.Button("attack").Pressed {
		t.Fatal("F3 should attack")
	}
	m.Update(engine.Input{Held: engine.KeyF2, Pressed: engine.KeyF2})
	if m.Button("attack").Held {
		t.Fatal("F2 attacks")
	}
}

func TestBindRefusals(t *testing.T) {
	m := newMap(t)
	for _, s := range []action.Source{action.Key(engine.KeyEscape), action.PadButton(engine.GamepadStart), {}} {
		if err := m.Bind("attack", 0, s); !errors.Is(err, action.ErrReserved) {
			t.Errorf("%q: %v", s.Label(), err)
		}
	}
	if err := m.Bind("nope", 0, action.Key(engine.KeyF)); !errors.Is(err, action.ErrUnknown) {
		t.Error(err)
	}
	if err := m.Bind("move", 0, action.Key(engine.KeyF)); !errors.Is(err, action.ErrUnknown) {
		t.Errorf("an axis is not rebound directly: %v", err)
	}
	if err := m.Bind("attack", 9, action.Key(engine.KeyF)); !errors.Is(err, action.ErrUnknown) {
		t.Error(err)
	}
	for i := range 5 {
		if err := m.Bind("attack", 3+i, action.Key(engine.Key1<<i)); err != nil {
			t.Fatal(err)
		}
	}
	if err := m.Bind("attack", 8, action.Key(engine.KeyH)); !errors.Is(err, action.ErrFull) {
		t.Errorf("a ninth source: %v", err)
	}
}

func TestConflictsListTheActionsSharingASource(t *testing.T) {
	m := newMap(t)
	if err := m.Bind("dash", 0, action.Key(engine.KeySpace)); err != nil {
		t.Fatal(err)
	}
	if got := m.Conflicts(
		action.Key(engine.KeySpace),
	); !slices.Equal(
		got,
		[]string{"attack", "dash"},
	) {
		t.Fatalf("conflicts %v", got)
	}
}

func TestBindingsRoundTripAndRefuseDamage(t *testing.T) {
	m := newMap(t)
	if err := errors.Join(
		m.Bind("attack", 0, action.Key(engine.KeyF)),
		m.Unbind("dash", 1),
	); err != nil {
		t.Fatal(err)
	}
	data := m.AppendBytes(nil)
	other := newMap(t)
	if err := other.Load(data); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(other.AppendBytes(nil), data) {
		t.Fatal("the round trip changed the bytes")
	}
	if !slices.Equal(other.Sources("dash"), []action.Source{action.Key(engine.KeyShift)}) {
		t.Fatal("dash was not restored")
	}
	// Every truncation and a flipped version are refused, and a refused load changes nothing.
	pristine := newMap(t).AppendBytes(nil)
	for n := range data {
		target := newMap(t)
		if err := target.Load(data[:n]); err == nil {
			t.Fatalf("a load of %d of %d bytes succeeded", n, len(data))
		}
		if !slices.Equal(target.AppendBytes(nil), pristine) {
			t.Fatalf("a refused load of %d bytes changed the map", n)
		}
	}
	if err := newMap(t).Load(append(slices.Clone(data), 0)); err == nil {
		t.Fatal("trailing byte accepted")
	}
	bad := slices.Clone(data)
	bad[0] = 2
	if err := newMap(t).Load(bad); err == nil {
		t.Fatal("version 2 accepted")
	}
}

func TestLoadKeepsDefaultsOfActionsItDoesNotName(t *testing.T) {
	small, err := action.New(defs()[:1:1])
	if err != nil {
		t.Fatal(err)
	}
	if err := small.Bind("attack", 0, action.Key(engine.KeyF)); err != nil {
		t.Fatal(err)
	}
	m := newMap(t)
	if err := m.Load(small.AppendBytes(nil)); err != nil {
		t.Fatal(err)
	}
	if got := m.Sources("attack")[0]; got != action.Key(engine.KeyF) {
		t.Fatal("attack not loaded")
	}
	if got := m.Sources("dash"); len(got) != 2 {
		t.Fatalf("dash %v", got)
	}
}

func TestLoadRefusesANameTheMapDoesNotDefine(t *testing.T) {
	other, err := action.New([]action.Def{{Name: "jump"}})
	if err != nil {
		t.Fatal(err)
	}
	if err := newMap(t).Load(other.AppendBytes(nil)); !errors.Is(err, action.ErrUnknown) {
		t.Fatal(err)
	}
}

func TestStateRoundTripKeepsEdges(t *testing.T) {
	m := newMap(t)
	m.Update(padIn(engine.GamepadSouth))
	state := m.AppendState(nil)
	restored := newMap(t)
	if err := restored.LoadState(state); err != nil {
		t.Fatal(err)
	}
	restored.Update(padIn(engine.GamepadSouth))
	if restored.Button("attack").Pressed {
		t.Fatal("a restore in the middle of a hold reported a press")
	}
	if err := restored.LoadState(state[:3]); err == nil {
		t.Fatal("short state accepted")
	}
}

func TestCaptureIgnoresTheOpeningPressAndTakesTheNext(t *testing.T) {
	var c action.Capture
	for range 2 { // The key that opened the screen is still down.
		if _, st := c.Update(
			engine.Input{Held: engine.KeyEnter, Pressed: engine.KeyEnter},
		); st != action.Waiting {
			t.Fatal(st)
		}
	}
	if _, st := c.Update(engine.Input{}); st != action.Waiting {
		t.Fatal(st)
	}
	if _, st := c.Update(padIn(engine.GamepadStart)); st != action.Waiting {
		t.Fatalf("start is ignored: %v", st)
	}
	if _, st := c.Update(padIn(0)); st != action.Waiting {
		t.Fatal(st)
	}
	src, st := c.Update(padIn(engine.GamepadNorth))
	if st != action.Captured || src != action.PadButton(engine.GamepadNorth) {
		t.Fatalf("%v %v", src.Label(), st)
	}
}

func TestCaptureTakesAKeyAndCancels(t *testing.T) {
	var c action.Capture
	c.Update(engine.Input{})
	if src, st := c.Update(
		engine.Input{Pressed: engine.KeyF, Held: engine.KeyF},
	); st != action.Captured ||
		src != action.Key(engine.KeyF) {
		t.Fatalf("%v %v", src.Label(), st)
	}
	for _, in := range []engine.Input{{Pressed: engine.KeyEscape}, padIn(engine.GamepadEast)} {
		var c action.Capture
		c.Update(engine.Input{})
		if _, st := c.Update(in); st != action.Cancelled {
			t.Fatalf("%v", st)
		}
	}
}

func TestNewRefusesBadDefinitions(t *testing.T) {
	bad := [][]action.Def{
		{{Name: "Up"}},
		{{Name: "a"}, {Name: "a"}},
		{{Name: "a", Sources: []action.Source{action.Key(engine.KeyEscape)}}},
		{{Name: "m", Kind: action.Axis, Left: "x", Right: "x", Up: "x", Down: "x"}},
	}
	for i, d := range bad {
		if _, err := action.New(d); err == nil {
			t.Errorf("definition set %d accepted", i)
		}
	}
}

func TestLabels(t *testing.T) {
	for s, want := range map[action.Source]string{
		action.Key(engine.KeySpace):                     "Key Space",
		action.Key(engine.KeyF1):                        "Key F1",
		action.Key(engine.KeyF3):                        "Key F3",
		action.Key(engine.KeyF6):                        "Key F6",
		action.PadButton(engine.GamepadSouth):           "Pad South",
		action.StickDir(action.LeftStick, action.Up):    "Left Stick Up",
		action.StickDir(action.RightStick, action.Down): "Right Stick Down",
		{}: "None",
	} {
		if s.Label() != want {
			t.Errorf("%q, want %q", s.Label(), want)
		}
	}
}
