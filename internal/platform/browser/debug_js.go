//go:build wasm

package browser

import (
	"fmt"
	"syscall/js"

	"github.com/krapht-foundation/goje/internal/platform/driver"
)

// exposeDebug publishes window.gojeDebug when the page's address has the query parameter
// debug=1, and does nothing otherwise, so a page that does not ask changes nothing. The object has
// five read-only properties for a test to read with a browser driver: tick (the number of updates
// that have started), hash (the runtime's state hash as 16 lowercase hexadecimal digits, or ""
// when the scene has no hash), width and height (the logical size), and values (an object of the
// text values that the game's Config.Debug returns, empty without one). Each read asks the
// session, so the value is current whenever the page script runs. The callbacks run while the
// host loop waits for the next frame, as the event handlers that already touch the session do.
// The returned function removes the object.
func exposeDebug(
	window js.Value,
	session *driver.Session,
	width, height int,
	values func() map[string]string,
) (remove func()) {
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
		js.FuncOf(func(js.Value, []js.Value) any {
			out := map[string]any{}
			if values != nil {
				for k, v := range values() {
					out[k] = v
				}
			}
			return out
		}),
	}
	debug := object.New()
	for i, name := range [...]string{"tick", "hash", "width", "height", "values"} {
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
