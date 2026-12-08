//go:build wasm

package browser

import (
	"testing"

	"github.com/krapht-foundation/goje/engine"
)

func TestGameKeyFunctionKeys(t *testing.T) {
	for code, want := range map[string]engine.Keys{
		"F1": engine.KeyF1, "F2": engine.KeyF2, "F3": engine.KeyF3,
		"F4": engine.KeyF4, "F5": engine.KeyF5, "F6": engine.KeyF6,
		"F7": 0, "F11": 0, "F12": 0, "KeyF": engine.KeyF, "Tab": engine.KeyTab,
	} {
		if got := gameKey(code); got != want {
			t.Errorf("gameKey(%q) = %#x, want %#x", code, got, want)
		}
	}
}

func TestMoreKeyMapping(t *testing.T) {
	for code, want := range map[string]engine.MoreKeys{
		"KeyB": engine.KeyB, "KeyE": engine.KeyE, "KeyN": engine.KeyN, "KeyZ": engine.KeyZ,
		"KeyA": 0, "KeyF": 0, "KeyS": 0, "Key": 0, "KeyBB": 0, "Digit0": engine.Key0, "Digit1": 0,
		"Minus": engine.KeyMinus, "Equal": engine.KeyEqual, "NumpadAdd": engine.KeyNumpadAdd,
		"NumpadSubtract": engine.KeyNumpadSubtract, "Backspace": engine.KeyBackspace,
		"Delete": engine.KeyDelete, "PageDown": engine.KeyPageDown, "Backquote": engine.KeyBackquote,
		"F6": 0, "F7": engine.KeyF7, "F10": engine.KeyF10, "F11": 0, "F12": 0, "Tab": 0,
	} {
		if got := moreKey(code); got != want {
			t.Errorf("moreKey(%q) = %#x, want %#x", code, got, want)
		}
	}
	// No physical key is in both key sets.
	for _, c := range "ABCDEFGHIJKLMNOPQRSTUVWXYZ" {
		code := "Key" + string(c)
		if gameKey(code) != 0 && moreKey(code) != 0 || gameKey(code) == 0 && moreKey(code) == 0 {
			t.Errorf("%s is in both key sets or neither", code)
		}
	}
}

func TestWheelNotches(t *testing.T) {
	for _, tc := range []struct {
		mode        int
		delta, want float64
	}{{0, 100, 1}, {0, -50, -0.5}, {1, 3, 1}, {1, -1, -1.0 / 3}, {2, 1, 3}} {
		if got := wheelNotches(tc.mode, tc.delta); got != tc.want {
			t.Errorf("wheelNotches(%d, %v) = %v, want %v", tc.mode, tc.delta, got, tc.want)
		}
	}
}
