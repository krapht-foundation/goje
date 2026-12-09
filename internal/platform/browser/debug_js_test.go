//go:build wasm

package browser

import (
	"syscall/js"
	"testing"

	"github.com/krapht-foundation/goje/engine"
	"github.com/krapht-foundation/goje/internal/platform/driver"
)

type debugScene struct{}

func (debugScene) Enter() error                                  { return nil }
func (debugScene) Exit()                                         {}
func (debugScene) Draw(engine.Canvas)                            {}
func (debugScene) Update(engine.Tick) (engine.Transition, error) { return engine.Transition{}, nil }

// fakeWindow is a window object with a location, which is all that exposeDebug reads.
func fakeWindow(search string) js.Value {
	window := js.Global().Get("Object").New()
	location := js.Global().Get("Object").New()
	location.Set("search", search)
	window.Set("location", location)
	return window
}

func TestExposeDebugValues(t *testing.T) {
	session, err := driver.Start(
		t.Context(),
		func() engine.Scene { return debugScene{} },
		driver.Config{Width: 8, Height: 8},
	)
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	values := func() map[string]string { calls++; return map[string]string{"score": "7", "name": "a b"} }

	off := fakeWindow("?room=a")
	remove := exposeDebug(off, session, 8, 8, values)
	if !off.Get("gojeDebug").IsUndefined() {
		t.Error("the hook exists without debug=1")
	}
	remove()
	if calls != 0 {
		t.Errorf("Config.Debug ran %d times without debug=1", calls)
	}

	on := fakeWindow("?debug=1")
	remove = exposeDebug(on, session, 8, 8, values)
	hook := on.Get("gojeDebug")
	if hook.IsUndefined() || calls != 0 {
		t.Fatalf("hook %v, %d calls before the first read; want the hook and none", hook, calls)
	}
	got := hook.Get("values")
	if got.Get("score").String() != "7" || got.Get("name").String() != "a b" || calls != 1 {
		t.Errorf("values read %v after %d calls, want score 7 and name %q after 1", got, calls, "a b")
	}
	remove()
	if !on.Get("gojeDebug").IsUndefined() {
		t.Error("the hook stayed after remove")
	}
}

func TestExposeDebugNoValues(t *testing.T) {
	session, err := driver.Start(
		t.Context(),
		func() engine.Scene { return debugScene{} },
		driver.Config{Width: 8, Height: 8},
	)
	if err != nil {
		t.Fatal(err)
	}
	window := fakeWindow("?debug=1")
	defer exposeDebug(window, session, 8, 8, nil)()
	if keys := js.Global().
		Get("Object").
		Call("keys", window.Get("gojeDebug").Get("values")); keys.Length() != 0 {
		t.Errorf("a game with no Config.Debug published %d values", keys.Length())
	}
}
