package action

import (
	"fmt"
	"math/bits"

	"github.com/krapht-foundation/goje/engine"
)

// SourceKind says which device a Source reads.
type SourceKind uint8

const (
	// None is the zero value: a Source that reads nothing.
	None SourceKind = iota
	// KeySource reads one keyboard key.
	KeySource
	// PadButtonSource reads one button of the first connected gamepad.
	PadButtonSource
	// StickSource reads one direction of one analog stick of that gamepad.
	StickSource
	// MoreKeySource reads one key of engine.MoreKeys.
	MoreKeySource
)

// Stick names an analog stick.
type Stick uint8

// The two analog sticks of the standard layout.
const (
	LeftStick Stick = iota
	RightStick
)

// Direction names a direction on a stick. Y grows downward, as on the screen.
type Direction uint8

// The four directions of a stick.
const (
	Left Direction = iota
	Right
	Up
	Down
)

// stickThreshold is how far a stick must be pushed, out of 127, to count as a
// direction held.
const stickThreshold = 64

// Source is one physical input that can trigger a button action: a key, a
// gamepad button, or a stick direction. Its zero value reads nothing. Sources
// compare with ==.
type Source struct {
	kind  SourceKind
	value uint8
}

// Key returns the source for a key. It reads nothing unless k is exactly one key.
func Key(k engine.Keys) Source {
	if bits.OnesCount32(uint32(k)) != 1 {
		return Source{}
	}
	return Source{
		kind:  KeySource,
		value: uint8(bits.TrailingZeros32(uint32(k))),
	} // #nosec G115 -- at most 31.
}

// MoreKey returns the source for a key of engine.MoreKeys. It reads nothing
// unless k is exactly one key.
func MoreKey(k engine.MoreKeys) Source {
	if bits.OnesCount64(uint64(k)) != 1 {
		return Source{}
	}
	return Source{
		kind:  MoreKeySource,
		value: uint8(bits.TrailingZeros64(uint64(k))),
	} // #nosec G115 -- at most 63.
}

// AnyKey returns the source for a key of either set, so a binding table need not
// know whether a letter is in engine.Keys or engine.MoreKeys. It reads nothing
// unless k is exactly one key.
func AnyKey(k engine.Key) Source {
	switch {
	case !k.Valid():
		return Source{}
	case k.Keys != 0:
		return Key(k.Keys)
	}
	return MoreKey(k.More)
}

// CharKey returns the source for the key that types r on a US layout, see
// engine.KeyFor. It reads nothing for a rune that no key types.
func CharKey(r rune) Source { return AnyKey(engine.KeyFor(r)) }

// PadButton returns the source for a gamepad button. It reads nothing unless b is exactly one
// button.
func PadButton(b engine.GamepadButtons) Source {
	if bits.OnesCount16(uint16(b)) != 1 {
		return Source{}
	}
	return Source{
		kind:  PadButtonSource,
		value: uint8(bits.TrailingZeros16(uint16(b))),
	} // #nosec G115 -- at most 15.
}

// StickDir returns the source for a direction of a stick.
func StickDir(s Stick, d Direction) Source {
	if s > RightStick || d > Down {
		return Source{}
	}
	return Source{kind: StickSource, value: uint8(s)*4 + uint8(d)}
}

// Kind returns which device the source reads.
func (s Source) Kind() SourceKind { return s.kind }

// Key returns the key the source reads, from either engine.Keys or
// engine.MoreKeys, or the zero engine.Key for a source that reads a pad or
// nothing. It is how a game that moves a camera with keys asks which keys the
// player bound, and how a test finds the key to press.
func (s Source) Key() engine.Key {
	switch {
	case !s.Valid():
	case s.kind == KeySource:
		return engine.Key{Keys: 1 << s.value}
	case s.kind == MoreKeySource:
		return engine.Key{More: 1 << s.value}
	}
	return engine.Key{}
}

// Valid reports whether the source reads a device.
func (s Source) Valid() bool {
	switch s.kind {
	case None:
		return false
	case KeySource:
		return s.value < 32
	case MoreKeySource:
		return s.value < 64
	case PadButtonSource:
		return s.value < 16
	case StickSource:
		return s.value < 8
	}
	return false
}

// Reserved reports whether the source is one that no action may use: the key
// Escape and the gamepad's Start button, which are the way out of every screen.
func (s Source) Reserved() bool {
	return s == Key(engine.KeyEscape) || s == PadButton(engine.GamepadStart)
}

var keyNames = map[engine.Keys]string{
	engine.KeyArrowLeft:  "Arrow Left",
	engine.KeyArrowRight: "Arrow Right",
	engine.KeyArrowUp:    "Arrow Up",
	engine.KeyArrowDown:  "Arrow Down",
	engine.KeyA:          "A",
	engine.KeyD:          "D",
	engine.KeyW:          "W",
	engine.KeyS:          "S",
	engine.KeyR:          "R",
	engine.KeySpace:      "Space",
	engine.KeyShift:      "Shift",
	engine.KeyControl:    "Control",
	engine.KeyEscape:     "Escape",
	engine.KeyEnter:      "Enter",
	engine.KeyH:          "H",
	engine.KeyF:          "F",
	engine.Key1:          "1",
	engine.Key2:          "2",
	engine.Key3:          "3",
	engine.Key4:          "4",
	engine.Key5:          "5",
	engine.Key6:          "6",
	engine.Key7:          "7",
	engine.Key8:          "8",
	engine.Key9:          "9",
	engine.KeyTab:        "Tab",
	engine.KeyF1:         "F1",
	engine.KeyF2:         "F2",
	engine.KeyF3:         "F3",
	engine.KeyF4:         "F4",
	engine.KeyF5:         "F5",
	engine.KeyF6:         "F6",
}

// moreKeyNames names the bits of engine.MoreKeys in order.
var moreKeyNames = [...]string{
	"B", "C", "E", "G", "I", "J", "K", "L", "M", "N", "O", "P", "Q", "T", "U", "V", "X", "Y", "Z",
	"0", "Minus", "Equal", "Comma", "Period", "Slash", "Backslash", "Bracket Left", "Bracket Right",
	"Semicolon", "Quote", "Backquote", "Backspace", "Delete", "Insert", "Home", "End", "Page Up",
	"Page Down", "F7", "F8", "F9", "F10", "Numpad Add", "Numpad Subtract",
}

var padNames = [16]string{
	"South",
	"East",
	"West",
	"North",
	"Left Shoulder",
	"Right Shoulder",
	"Left Trigger",
	"Right Trigger",
	"Back",
	"Start",
	"Left Stick Press",
	"Right Stick Press",
	"Up",
	"Down",
	"Left",
	"Right",
}

var directionNames = [4]string{"Left", "Right", "Up", "Down"}

// Label returns an English name for the source, such as "Key Space", "Pad South",
// or "Left Stick Up". A game that is translated writes its own.
func (s Source) Label() string {
	switch {
	case !s.Valid():
		return "None"
	case s.kind == MoreKeySource:
		if int(s.value) < len(moreKeyNames) {
			return "Key " + moreKeyNames[s.value]
		}
		return fmt.Sprintf("Key %d", 32+int(s.value))
	case s.kind == KeySource:
		if name, ok := keyNames[engine.Keys(1)<<s.value]; ok {
			return "Key " + name
		}
		return fmt.Sprintf("Key %d", s.value)
	case s.kind == PadButtonSource:
		return "Pad " + padNames[s.value]
	}
	stick := "Left"
	if s.value >= 4 {
		stick = "Right"
	}
	return stick + " Stick " + directionNames[s.value%4]
}

// isKey reports whether the source reads the keyboard.
func (s Source) isKey() bool { return s.kind == KeySource || s.kind == MoreKeySource }
