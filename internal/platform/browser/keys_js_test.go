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
