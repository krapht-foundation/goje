package control

import (
	"github.com/krapht-foundation/goje/engine"
	"github.com/krapht-foundation/goje/engine/fixed"
	"github.com/krapht-foundation/goje/examples/hero/arena"
)

// legacy is the hero's input mapping from before it read an action map. The tests keep it
// so that the default bindings are shown to give the same command, tick for tick, on any input.
type legacy struct{ pad engine.GamepadButtons }

func (c *legacy) Command(in engine.Input) arena.Command {
	pad := firstPad(&in)
	cmd := arena.Command{
		Attack: in.Pressed.Has(engine.KeySpace) ||
			c.edge(pad.Buttons, engine.GamepadSouth|engine.GamepadWest),
		Dash: in.Pressed.Has(engine.KeyShift) ||
			c.edge(pad.Buttons, engine.GamepadEast|engine.GamepadRightShoulder),
	}
	c.pad = pad.Buttons
	cmd.Move = ground(keyboard(in.Held))
	if cmd.Move == (fixed.Vec2{}) {
		cmd.Move = ground(stickAxes(pad))
	}
	if cmd.Move == (fixed.Vec2{}) {
		cmd.Move = ground(dpad(pad.Buttons))
	}
	return cmd
}

// edge reports whether any button in mask went down since the previous tick.
func (c *legacy) edge(now, mask engine.GamepadButtons) bool {
	return now&mask&^c.pad != 0
}

func firstPad(in *engine.Input) engine.Gamepad {
	for _, p := range in.Gamepads {
		if p.Connected {
			return p
		}
	}
	return engine.Gamepad{}
}

// keyboard returns the screen direction of the held keys, one unit on each axis.
func keyboard(held engine.Keys) (x, y fixed.Num) {
	return axis(held, engine.KeyArrowLeft|engine.KeyA, engine.KeyArrowRight|engine.KeyD),
		axis(held, engine.KeyArrowUp|engine.KeyW, engine.KeyArrowDown|engine.KeyS)
}

func axis(held, negative, positive engine.Keys) fixed.Num {
	var v fixed.Num
	if held&negative != 0 {
		v -= fixed.One
	}
	if held&positive != 0 {
		v += fixed.One
	}
	return v
}

func dpad(b engine.GamepadButtons) (x, y fixed.Num) {
	if b.Has(engine.GamepadLeft) {
		x -= fixed.One
	}
	if b.Has(engine.GamepadRight) {
		x += fixed.One
	}
	if b.Has(engine.GamepadUp) {
		y -= fixed.One
	}
	if b.Has(engine.GamepadDown) {
		y += fixed.One
	}
	return x, y
}

// stickAxes scales the left stick, from -127 to 127, to the range of one tile.
func stickAxes(p engine.Gamepad) (x, y fixed.Num) {
	return fixed.Num(int32(p.LeftX) * int32(fixed.One) / 127),
		fixed.Num(int32(p.LeftY) * int32(fixed.One) / 127)
}
