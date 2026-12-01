// Package control turns the host's per-tick input into the hero's command. It is the
// input boundary of RFC 0021: keyboard, gamepad, and touch all produce the same
// move vector and the same attack and dash commands, and nothing past this package
// reads a device.
//
// The mapping uses integer arithmetic only. A replay stores Input, so a Controls
// value must reach the same command from the same history on every target; floating
// point could differ where a compiler fuses a multiplication and an addition.
package control

import (
	"slices"

	"github.com/krapht-foundation/goje/engine"
	"github.com/krapht-foundation/goje/engine/fixed"
	"github.com/krapht-foundation/goje/examples/hero/arena"
)

const (
	// StickRadius is how far, in logical pixels, a touch must travel from where it landed
	// for full speed.
	StickRadius = 24
	// StickDead is how far a touch can travel before the hero moves, in logical pixels,
	// so a finger that rests on the screen does not drift.
	StickDead = 4
)

// Rect is a rectangle in logical viewport pixels, measured from the top left.
type Rect struct{ X, Y, W, H float64 }

// Contains reports whether the point is inside r. The left and top edges are inside.
func (r Rect) Contains(x, y float64) bool {
	return x >= r.X && x < r.X+r.W && y >= r.Y && y < r.Y+r.H
}

// Layout says where the touch controls are. A finger that lands inside a button presses
// it, and a finger that lands left of StickZone, outside the buttons, steers.
type Layout struct {
	Attack, Dash Rect
	StickZone    float64
}

// Controls reads input one tick at a time and remembers what it needs to find edges:
// which gamepad buttons and which fingers were present on the previous tick. Create it
// with New, and make a new one after a restart. A Controls is for one goroutine.
type Controls struct {
	layout  Layout
	pad     engine.GamepadButtons
	seen    [engine.MaxTouches]uint32
	stick   uint32
	originX int
	originY int
}

// New returns a Controls for the given touch layout.
func New(layout Layout) *Controls { return &Controls{layout: layout} }

// Command returns the hero's command for one tick. Call it once per Update, because it
// advances the edge state.
//
// Movement comes from the first of these that is not zero: the keyboard (arrow keys or
// WASD, where opposing keys cancel), the left stick of the first connected gamepad,
// the gamepad's directional buttons, and the touch stick. The directions are those of
// the screen, so up moves the hero up the isometric view, and the vector's length
// is the stick's deflection, at most one. The host has already applied the gamepad's
// dead zone.
//
// Attack and Dash are edges: they are true on the tick a key or button goes down, a
// finger lands on a button, or the pointer presses one, and not while it is held.
// Space and a pad's south or west button attack. Shift and a pad's east button or right
// shoulder dash. A tick during a frame's catch-up sees the same pad state as the first
// one, so the pad's edge comes from comparing with the previous tick, not from the state.
func (c *Controls) Command(in engine.Input) arena.Command {
	pad := firstPad(&in)
	cmd := arena.Command{
		Attack: in.Pressed.Has(engine.KeySpace) ||
			c.edge(pad.Buttons, engine.GamepadSouth|engine.GamepadWest),
		Dash: in.Pressed.Has(engine.KeyShift) ||
			c.edge(pad.Buttons, engine.GamepadEast|engine.GamepadRightShoulder),
	}
	press := in.PrimaryPress
	if press.Valid {
		cmd.Attack = cmd.Attack || c.layout.Attack.Contains(press.X, press.Y)
		cmd.Dash = cmd.Dash || c.layout.Dash.Contains(press.X, press.Y)
	}
	c.pad = pad.Buttons
	cmd.Move = ground(keyboard(in.Held))
	if cmd.Move == (fixed.Vec2{}) {
		cmd.Move = ground(stickAxes(pad))
	}
	if cmd.Move == (fixed.Vec2{}) {
		cmd.Move = ground(dpad(pad.Buttons))
	}
	touch := c.touches(&in)
	cmd.Attack, cmd.Dash = cmd.Attack || touch.attack, cmd.Dash || touch.dash
	if cmd.Move == (fixed.Vec2{}) {
		cmd.Move = touch.move
	}
	return cmd
}

// edge reports whether any button in mask went down since the previous tick.
func (c *Controls) edge(now, mask engine.GamepadButtons) bool {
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

type touched struct {
	move         fixed.Vec2
	attack, dash bool
}

// touches finds the fingers that landed on a button this tick, and the one that steers.
func (c *Controls) touches(in *engine.Input) touched {
	var out touched
	var now [engine.MaxTouches]uint32
	if c.stick != 0 && !slices.ContainsFunc(in.Touches[:], func(t engine.Touch) bool {
		return t.Active && t.ID == c.stick
	}) {
		c.stick = 0
	}
	for i, t := range in.Touches {
		if !t.Active {
			continue
		}
		now[i] = t.ID
		if slices.Contains(c.seen[:], t.ID) {
			continue
		}
		switch {
		case c.layout.Attack.Contains(t.X, t.Y):
			out.attack = true
		case c.layout.Dash.Contains(t.X, t.Y):
			out.dash = true
		case c.stick == 0 && t.X < c.layout.StickZone:
			c.stick, c.originX, c.originY = t.ID, int(t.X), int(t.Y)
		}
	}
	c.seen = now
	if c.stick == 0 {
		return out
	}
	for _, t := range in.Touches {
		if t.Active && t.ID == c.stick {
			out.move = ground(touchAxes(int(t.X)-c.originX, int(t.Y)-c.originY))
		}
	}
	return out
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

// touchAxes turns a finger's travel in pixels into a deflection: zero inside the dead
// zone, then rising to full length at StickRadius. The direction is the finger's.
func touchAxes(dx, dy int) (x, y fixed.Num) {
	dist := int(isqrt(int64(dx)*int64(dx) + int64(dy)*int64(dy)))
	if dist <= StickDead {
		return 0, 0
	}
	length := min(dist-StickDead, StickRadius-StickDead) * int(fixed.One) / (StickRadius - StickDead)
	// length/dist is at most one, so the components stay inside the range of Num.
	// #nosec G115 -- |dx*length/dist| is at most length, which is at most one tile.
	return fixed.Num(dx * length / dist), fixed.Num(dy * length / dist)
}

// ground turns a screen-space deflection, with each component in [-1, 1], into a move
// on the ground plane. Up on the screen is the ground direction (-1, -1) in the 2:1
// isometric view of the reference games. The result has the deflection's length, but
// never more than one, so a diagonal key is no faster than an axis key.
func ground(sx, sy fixed.Num) fixed.Vec2 {
	length := min(isqrt(int64(sx)*int64(sx)+int64(sy)*int64(sy)), int64(fixed.One))
	if length == 0 {
		return fixed.Vec2{}
	}
	// #nosec G115 -- length was clamped to one tile above.
	return fixed.Vec2{X: sx + 2*sy, Y: 2*sy - sx}.WithLength(fixed.Num(length))
}

// isqrt returns the integer square root of n, rounded down.
func isqrt(n int64) int64 {
	if n <= 0 {
		return 0
	}
	x := n
	for y := (x + 1) / 2; y < x; y = (x + n/x) / 2 {
		x = y
	}
	return x
}

// Digest returns a hash of the state that later commands can depend on: the previous
// pad buttons, the fingers on the screen, and the steering finger. A scene folds it into
// its state hash, so a replay that has lost track of a finger is caught.
func (c *Controls) Digest() uint64 {
	h := uint64(14695981039346656037)
	mix := func(v uint64) { h = (h ^ v) * 1099511628211 }
	mix(uint64(c.pad))
	mix(uint64(c.stick))
	mix(uint64(int64(c.originX))) // #nosec G115 -- only the bit pattern matters.
	mix(uint64(int64(c.originY))) // #nosec G115 -- only the bit pattern matters.
	for _, id := range c.seen {
		mix(uint64(id))
	}
	return h
}
