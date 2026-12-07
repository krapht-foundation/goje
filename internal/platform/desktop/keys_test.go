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
