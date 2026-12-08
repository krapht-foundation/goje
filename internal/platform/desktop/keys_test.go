//go:build cgo && (darwin || linux || windows)

package desktop

import (
	"testing"

	"github.com/go-gl/glfw/v3.3/glfw"

	"github.com/krapht-foundation/goje/engine"
)

func TestEngineKeyFunctionKeys(t *testing.T) {
	for key, want := range map[glfw.Key]engine.Keys{
		glfw.KeyF1: engine.KeyF1, glfw.KeyF2: engine.KeyF2, glfw.KeyF3: engine.KeyF3,
		glfw.KeyF4: engine.KeyF4, glfw.KeyF5: engine.KeyF5, glfw.KeyF6: engine.KeyF6,
		glfw.KeyF7: 0, glfw.KeyF11: 0, glfw.KeyF12: 0, glfw.KeyF: engine.KeyF, glfw.KeyTab: engine.KeyTab,
	} {
		if got := engineKey(key); got != want {
			t.Errorf("engineKey(%v) = %#x, want %#x", key, got, want)
		}
	}
}

func TestEngineMoreKey(t *testing.T) {
	for key, want := range map[glfw.Key]engine.MoreKeys{
		glfw.KeyB: engine.KeyB, glfw.KeyE: engine.KeyE, glfw.KeyN: engine.KeyN, glfw.KeyZ: engine.KeyZ,
		glfw.KeyA: 0, glfw.KeyF: 0, glfw.KeyS: 0, glfw.Key0: engine.Key0, glfw.Key1: 0,
		glfw.KeyMinus: engine.KeyMinus, glfw.KeyEqual: engine.KeyEqual, glfw.KeyKPAdd: engine.KeyNumpadAdd,
		glfw.KeyKPSubtract: engine.KeyNumpadSubtract, glfw.KeyBackspace: engine.KeyBackspace,
		glfw.KeyDelete: engine.KeyDelete, glfw.KeyPageDown: engine.KeyPageDown,
		glfw.KeyGraveAccent: engine.KeyBackquote, glfw.KeyApostrophe: engine.KeyQuote,
		glfw.KeyLeftBracket: engine.KeyBracketLeft, glfw.KeyF6: 0, glfw.KeyF7: engine.KeyF7,
		glfw.KeyF10: engine.KeyF10, glfw.KeyF11: 0, glfw.KeyF12: 0, glfw.KeyTab: 0,
	} {
		if got := engineMoreKey(key); got != want {
			t.Errorf("engineMoreKey(%v) = %#x, want %#x", key, got, want)
		}
	}
	// No physical key is in both key sets.
	for key := glfw.KeyA; key <= glfw.KeyZ; key++ {
		if (engineKey(key) != 0) == (engineMoreKey(key) != 0) {
			t.Errorf("key %v is in both key sets or neither", key)
		}
	}
}
