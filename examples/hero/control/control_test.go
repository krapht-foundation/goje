package control

import (
	"math/rand/v2"
	"testing"

	"github.com/krapht-foundation/goje/engine"
	"github.com/krapht-foundation/goje/engine/action"
	"github.com/krapht-foundation/goje/engine/fixed"
)

const one = fixed.One

var layout = Layout{
	Attack:    Rect{X: 250, Y: 120, W: 40, H: 40},
	Dash:      Rect{X: 200, Y: 130, W: 30, H: 30},
	StickZone: 160,
}

func held(keys engine.Keys) engine.Input { return engine.Input{Held: keys} }

func finger(id uint32, x, y float64) engine.Touch {
	return engine.Touch{ID: id, X: x, Y: y, Active: true}
}

func fingers(touches ...engine.Touch) (in engine.Input) {
	copy(in.Touches[:], touches)
	return in
}

func padInput(p engine.Gamepad) (in engine.Input) {
	in.Gamepads[0] = p
	return in
}

// length is the Euclidean length of a move, which the tests allow to be off by rounding.
func length(v fixed.Vec2) int64 { return int64(v.Length()) }

func near(t *testing.T, what string, got, want int64) {
	t.Helper()
	if got < want-1 || got > want+1 {
		t.Fatalf("%s is %d, want %d", what, got, want)
	}
}

func TestKeyboardMovesAlongTheScreenDirections(t *testing.T) {
	for name, tc := range map[string]struct {
		keys engine.Keys
		want fixed.Vec2 // The direction, not the length.
	}{
		"up":         {engine.KeyArrowUp, fixed.Vec2{X: -1, Y: -1}},
		"down":       {engine.KeyS, fixed.Vec2{X: 1, Y: 1}},
		"left":       {engine.KeyA, fixed.Vec2{X: -1, Y: 1}},
		"right":      {engine.KeyArrowRight, fixed.Vec2{X: 1, Y: -1}},
		"up-right":   {engine.KeyW | engine.KeyD, fixed.Vec2{X: -1, Y: -3}},
		"down-right": {engine.KeyS | engine.KeyD, fixed.Vec2{X: 3, Y: 1}},
	} {
		move := New(layout).Command(held(tc.keys)).Move
		if move.X*tc.want.Y != move.Y*tc.want.X || move.X*tc.want.X < 0 || move.Y*tc.want.Y < 0 {
			t.Errorf("%s moves %v, want the direction of %v", name, move, tc.want)
		}
		near(t, name+" length", length(move), int64(one))
	}
}

func TestOpposingKeysCancel(t *testing.T) {
	if m := New(layout).Command(held(engine.KeyA | engine.KeyD)).Move; m != (fixed.Vec2{}) {
		t.Fatalf("left and right moved the hero by %v", m)
	}
}

func TestEveryDeviceGivesTheSameMoveForTheSameIntent(t *testing.T) {
	keyboard := New(layout).Command(held(engine.KeyD)).Move
	stick := New(layout).Command(padInput(engine.Gamepad{Connected: true, LeftX: 127})).Move
	dpad := New(layout).Command(padInput(engine.Gamepad{
		Connected: true, Buttons: engine.GamepadRight,
	})).Move
	c := New(layout)
	c.Command(fingers(finger(1, 40, 100)))
	touch := c.Command(fingers(finger(1, 40+StickRadius, 100))).Move
	if keyboard == (fixed.Vec2{}) || stick != keyboard || dpad != keyboard || touch != keyboard {
		t.Fatalf("right gives keyboard %v, stick %v, d-pad %v, touch %v", keyboard, stick, dpad, touch)
	}
}

func TestStickScalesWithDeflection(t *testing.T) {
	half := New(layout).Command(padInput(engine.Gamepad{Connected: true, LeftY: 64})).Move
	near(t, "half deflection", length(half), 129)
	full := New(layout).Command(padInput(engine.Gamepad{
		Connected: true, LeftX: 127, LeftY: 127,
	})).Move
	near(t, "full diagonal deflection", length(full), int64(one))
	if m := New(layout).Command(padInput(engine.Gamepad{Connected: true})).Move; m != (fixed.Vec2{}) {
		t.Fatalf("a centered stick moved the hero by %v", m)
	}
}

func TestOnlyAConnectedPadCounts(t *testing.T) {
	var in engine.Input
	in.Gamepads[0] = engine.Gamepad{LeftX: 127, Buttons: engine.GamepadSouth}
	in.Gamepads[1] = engine.Gamepad{Connected: true, LeftY: -127}
	cmd := New(layout).Command(in)
	if cmd.Attack || cmd.Move == (fixed.Vec2{}) {
		t.Fatalf("command %+v used the disconnected pad", cmd)
	}
}

func TestPadButtonsAreEdgesAcrossCatchUpTicks(t *testing.T) {
	c := New(layout)
	south := padInput(engine.Gamepad{Connected: true, Buttons: engine.GamepadSouth})
	got := make([]bool, 0, 5)
	// One frame's catch-up ticks all see the same pad state.
	for range 3 {
		got = append(got, c.Command(south).Attack)
	}
	got = append(got, c.Command(padInput(engine.Gamepad{Connected: true})).Attack,
		c.Command(south).Attack)
	want := []bool{true, false, false, false, true}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("attack on ticks %v, want %v", got, want)
		}
	}
	dash := padInput(engine.Gamepad{Connected: true, Buttons: engine.GamepadEast})
	if !c.Command(dash).Dash || c.Command(dash).Dash {
		t.Fatal("a held dash button must dash once")
	}
}

func TestKeysUsePressesNotHolds(t *testing.T) {
	c := New(layout)
	if cmd := c.Command(
		engine.Input{Held: engine.KeySpace | engine.KeyShift},
	); cmd.Attack ||
		cmd.Dash {
		t.Fatalf("held keys gave %+v", cmd)
	}
	if cmd := c.Command(
		engine.Input{Pressed: engine.KeySpace | engine.KeyShift},
	); !cmd.Attack ||
		!cmd.Dash {
		t.Fatalf("pressed keys gave %+v", cmd)
	}
	// A press shorter than a tick is in Pressed but not in Held, and must still count.
	if !c.Command(engine.Input{Pressed: engine.KeySpace}).Attack {
		t.Fatal("a short press was lost")
	}
}

func TestTouchButtonsPressOncePerLanding(t *testing.T) {
	c := New(layout)
	on := fingers(finger(1, 260, 130))
	if !c.Command(on).Attack {
		t.Fatal("landing on the attack button did not attack")
	}
	if c.Command(on).Attack {
		t.Fatal("holding the attack button attacked again")
	}
	c.Command(engine.Input{})
	if !c.Command(on).Attack {
		t.Fatal("landing again did not attack")
	}
	if cmd := New(layout).Command(fingers(finger(1, 210, 140))); !cmd.Dash || cmd.Attack {
		t.Fatalf("landing on the dash button gave %+v", cmd)
	}
}

func TestPointerPressOnAButtonCounts(t *testing.T) {
	in := engine.Input{PrimaryPress: engine.MousePress{X: 260, Y: 130, Valid: true}}
	if !New(layout).Command(in).Attack {
		t.Fatal("a click on the attack button did not attack")
	}
	in.PrimaryPress.X, in.PrimaryPress.Y = 20, 20
	if cmd := New(layout).Command(in); cmd.Attack || cmd.Dash {
		t.Fatalf("a click elsewhere gave %+v", cmd)
	}
}

func TestTouchStickHasADeadZoneAndFollowsItsFinger(t *testing.T) {
	c := New(layout)
	if m := c.Command(fingers(finger(1, 40, 100))).Move; m != (fixed.Vec2{}) {
		t.Fatalf("landing moved the hero by %v", m)
	}
	if m := c.Command(fingers(finger(1, 40+StickDead-1, 100))).Move; m != (fixed.Vec2{}) {
		t.Fatalf("a finger inside the dead zone moved the hero by %v", m)
	}
	// Ten pixels past the dead zone is half of the way to full speed.
	m := c.Command(fingers(finger(1, 40+StickDead+10, 100))).Move
	near(t, "half deflection", length(m), int64(one)/2)
	// A second finger does not take over the stick, and lifting the first stops the hero.
	m2 := c.Command(fingers(finger(1, 40+StickDead+10, 100), finger(2, 100, 100))).Move
	if m2 != m {
		t.Fatalf("a second finger changed the move from %v to %v", m, m2)
	}
	if m := c.Command(fingers(finger(2, 100, 100))).Move; m != (fixed.Vec2{}) {
		t.Fatalf("after the stick finger lifted, the hero moved by %v", m)
	}
	// The second finger landed before the stick was free, so it does not steer. A new one does.
	c.Command(engine.Input{})
	c.Command(fingers(finger(3, 100, 100)))
	if m := c.Command(fingers(finger(3, 100, 100+StickRadius))).Move; m == (fixed.Vec2{}) {
		t.Fatal("a new finger could not steer")
	}
}

func TestFingersRightOfTheStickZoneDoNotSteer(t *testing.T) {
	c := New(layout)
	c.Command(fingers(finger(1, 170, 40)))
	if m := c.Command(fingers(finger(1, 170+StickRadius, 40))).Move; m != (fixed.Vec2{}) {
		t.Fatalf("a finger outside the stick zone moved the hero by %v", m)
	}
}

func TestKeyboardOutranksTheTouchStick(t *testing.T) {
	c := New(layout)
	c.Command(fingers(finger(1, 40, 100)))
	in := fingers(finger(1, 40, 100+StickRadius))
	in.Held = engine.KeyD
	if got, want := c.Command(in).Move, New(layout).Command(held(engine.KeyD)).Move; got != want {
		t.Fatalf("move %v, want the keyboard's %v", got, want)
	}
}

// randomInput is an input with keys, pointer-free pad state, and up to two gamepads, in a
// small set of values so that edges and ties come up often.
func randomInput(r *rand.Rand) engine.Input {
	var in engine.Input
	in.Held = engine.Keys(
		r.Uint32(),
	) & (engine.KeyArrowLeft | engine.KeyArrowRight | engine.KeyArrowUp |
		engine.KeyArrowDown | engine.KeyA | engine.KeyD | engine.KeyW | engine.KeyS | engine.KeySpace | engine.KeyShift)
	in.Pressed = in.Held & engine.Keys(r.Uint32())
	if r.IntN(8) == 0 {
		in.Pressed |= engine.KeySpace | engine.KeyShift
	}
	for i := range 2 {
		if r.IntN(3) == 0 {
			continue
		}
		stick := func() int8 {
			if r.IntN(2) == 0 {
				return 0
			}
			return int8(r.IntN(255) - 127) // #nosec G115 -- in range.
		}
		in.Gamepads[i] = engine.Gamepad{
			Connected: r.IntN(
				5,
			) != 0,
			Buttons: engine.GamepadButtons(r.Uint32() & r.Uint32()),
			LeftX:   stick(),
			LeftY:   stick(),
			RightX:  stick(),
			RightY:  stick(),
		}
	}
	return in
}

func TestDefaultBindingsGiveTheCommandsOfTheOldMapping(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	controls, old := New(layout), &legacy{}
	for i := range 10000 {
		in := randomInput(r)
		got, want := controls.Command(in), old.Command(in)
		if got != want {
			t.Fatalf("input %d: command %+v, want %+v", i, got, want)
		}
		// The digest mixes the pad buttons of the last tick, as it did before the map.
		if controls.bind.Pad().Buttons != old.pad {
			t.Fatalf("input %d: pad buttons %v, want %v", i, controls.bind.Pad().Buttons, old.pad)
		}
	}
}

func TestARebindingMovesTheCommand(t *testing.T) {
	m, err := NewBindings(nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := m.Bind("attack", 0, action.Key(engine.KeyF)); err != nil {
		t.Fatal(err)
	}
	c := NewWith(layout, m)
	if !c.Command(engine.Input{Pressed: engine.KeyF}).Attack {
		t.Fatal("F does not attack")
	}
	if c.Command(engine.Input{Pressed: engine.KeySpace}).Attack {
		t.Fatal("Space still attacks")
	}
}
