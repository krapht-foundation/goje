//go:build wasm

package browser

import (
	"fmt"
	"syscall/js"

	"github.com/krapht-foundation/goje/internal/platform/driver"
)

// exposeDebug publishes window.gojeDebug when the page's address has the query parameter
// debug=1, and does nothing otherwise, so a page that does not ask changes nothing. The object has
// four read-only properties for a test to read with a browser driver: tick (the number of updates
// that have started), hash (the runtime's state hash as 16 lowercase hexadecimal digits, or ""
// when the scene has no hash), and width and height (the logical size). Each read asks the
// session, so the value is current whenever the page script runs. The callbacks run while the
// host loop waits for the next frame, as the event handlers that already touch the session do.
// The returned function removes the object.
func exposeDebug(window js.Value, session *driver.Session, width, height int) (remove func()) {
	if !driver.DebugRequested(window.Get("location").Get("search").String()) {
		return func() {}
	}
	object := js.Global().Get("Object")
	funcs := []js.Func{
		js.FuncOf(func(js.Value, []js.Value) any { return float64(session.Ticks()) }),
		js.FuncOf(func(js.Value, []js.Value) any {
			if hash, ok := session.StateHash(); ok {
				return fmt.Sprintf("%016x", hash)
			}
			return ""
		}),
		js.FuncOf(func(js.Value, []js.Value) any { return width }),
		js.FuncOf(func(js.Value, []js.Value) any { return height }),
	}
	debug := object.New()
	for i, name := range [...]string{"tick", "hash", "width", "height"} {
		object.Call("defineProperty", debug, name, map[string]any{"get": funcs[i], "enumerable": true})
	}
	// Configurable only so that remove can delete the property.
	object.Call("defineProperty", window, "gojeDebug", map[string]any{
		"value": object.Call("freeze", debug), "configurable": true, "enumerable": true,
	})
	return func() {
		window.Delete("gojeDebug")
		for _, f := range funcs {
			f.Release()
		}
	}
}
