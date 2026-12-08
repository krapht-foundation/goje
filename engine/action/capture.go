package action

import (
	"math/bits"

	"github.com/krapht-foundation/goje/engine"
)

// CaptureState is the progress of a Capture.
type CaptureState uint8

const (
	// Waiting means no source has been pressed yet.
	Waiting CaptureState = iota
	// Captured means Update returned the source the player pressed.
	Captured
	// Cancelled means the player pressed Escape or the gamepad's East button.
	Cancelled
)

// Capture waits for the next key or gamepad button the player presses, so an
// options screen can rebind an action. It first waits until no key is held and
// no gamepad button is down, so the press that opened the screen is not taken.
// Start a new Capture for each rebind. Call Update once per tick.
type Capture struct {
	settled bool
	prevPad engine.GamepadButtons
	done    bool
}

// Update reads one tick. It returns Captured and the source on the tick the
// player presses a key or a gamepad button that an action may use. Escape and
// the East button cancel, and the Start button is ignored. Stick directions are
// not captured. After Captured or Cancelled it returns the same state.
func (c *Capture) Update(in engine.Input) (Source, CaptureState) {
	if c.done {
		return Source{}, Cancelled
	}
	var pad engine.GamepadButtons
	for _, p := range in.Gamepads {
		if p.Connected {
			pad = p.Buttons
			break
		}
	}
	prev := c.prevPad
	c.prevPad = pad
	if !c.settled {
		c.settled = in.Held == 0 && in.MoreHeld == 0 && pad == 0
		return Source{}, Waiting
	}
	if in.Pressed.Has(engine.KeyEscape) || pad&^prev&engine.GamepadEast != 0 {
		c.done = true
		return Source{}, Cancelled
	}
	// The lowest key first, Keys before MoreKeys, so that two presses in one tick give one answer.
	for keys := in.Pressed; keys != 0; keys &= keys - 1 {
		if s := Key(engine.Keys(1) << bits.TrailingZeros32(uint32(keys))); s.Valid() && !s.Reserved() {
			c.done = true
			return s, Captured
		}
	}
	for keys := in.MorePressed; keys != 0; keys &= keys - 1 {
		if s := MoreKey(engine.MoreKeys(1) << bits.TrailingZeros64(uint64(keys))); s.Valid() {
			c.done = true
			return s, Captured
		}
	}
	for fresh := pad &^ prev; fresh != 0; fresh &= fresh - 1 {
		if s := PadButton(
			engine.GamepadButtons(1) << bits.TrailingZeros16(uint16(fresh)),
		); !s.Reserved() {
			c.done = true
			return s, Captured
		}
	}
	return Source{}, Waiting
}
