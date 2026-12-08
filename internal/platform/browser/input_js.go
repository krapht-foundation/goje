//go:build wasm

package browser

import (
	"syscall/js"

	"github.com/krapht-foundation/goje/engine"
	"github.com/krapht-foundation/goje/internal/platform/loop"
)

// touchEvent applies one Pointer Event whose pointerType is "touch". The
// caller has already called preventDefault, which together with the canvas's
// touch-action of none keeps the page from scrolling or zooming and stops the
// compatibility mouse events that would otherwise repeat the touch. Fingers
// that land outside the viewport, including its letterbox bars, are ignored,
// as mouse presses there are.
func (r *renderer) touchEvent(kind string, window, canvas, e js.Value, l *loop.Loop) {
	id := e.Get("pointerId").Int()
	switch kind {
	case "pointerdown":
		if x, y, ok := r.logicalPointer(window, canvas, e); ok {
			l.TouchDown(id, x, y)
		}
	case "pointermove":
		x, y, ok := r.logicalPointer(window, canvas, e)
		l.TouchMove(id, x, y, ok)
	case "pointerup":
		l.TouchUp(id)
	case "pointercancel":
		l.TouchCancel(id)
	}
}

// gamepadReader polls the Gamepad API once per animation frame. Pads whose
// mapping is not "standard" are reported as disconnected.
type gamepadReader struct {
	navigator js.Value
	standard  js.Value
	// available is false when the browser has no Gamepad API or the page's
	// permissions policy blocks it, in which case every slot stays empty.
	available bool
}

func newGamepadReader(window js.Value) gamepadReader {
	g := gamepadReader{navigator: window.Get("navigator"), standard: js.ValueOf("standard")}
	g.available = g.navigator.Truthy() &&
		g.navigator.Get("getGamepads").Type() == js.TypeFunction && g.probe()
	return g
}

// probe calls getGamepads once, because a blocking permissions policy makes it
// throw rather than return an empty list.
func (g *gamepadReader) probe() (ok bool) {
	defer func() {
		if failure := recover(); failure != nil {
			if _, isJS := failure.(js.Error); !isJS {
				panic(failure) //nolint:forbidigo // Only a JavaScript exception is expected here.
			}
			ok = false
		}
	}()
	g.navigator.Call("getGamepads")
	return true
}

func (g *gamepadReader) poll(l *loop.Loop) {
	if !g.available {
		return
	}
	pads := g.navigator.Call("getGamepads")
	for slot := range engine.MaxGamepads {
		var pad engine.Gamepad
		if p := pads.Index(slot); p.Truthy() && p.Get("connected").Bool() &&
			p.Get("mapping").Equal(g.standard) {
			pad = readGamepad(p)
		}
		l.SetGamepad(slot, pad)
	}
}

// readGamepad reads a standard-layout pad. Buttons 0 to 15 are the engine's
// bits, and buttons 6 and 7 also carry the analog trigger values.
func readGamepad(p js.Value) engine.Gamepad {
	buttons, axes := p.Get("buttons"), p.Get("axes")
	var bits engine.GamepadButtons
	var leftTrigger, rightTrigger float64
	for i := range min(buttons.Length(), 16) {
		button := buttons.Index(i)
		if button.Get("pressed").Bool() {
			bits |= 1 << i
		}
		switch i {
		case 6:
			leftTrigger = button.Get("value").Float()
		case 7:
			rightTrigger = button.Get("value").Float()
		}
	}
	var sticks [4]float64
	for i := range min(axes.Length(), len(sticks)) {
		sticks[i] = axes.Index(i).Float()
	}
	return loop.NormalizeGamepad(bits, sticks[0], sticks[1], sticks[2], sticks[3],
		leftTrigger, rightTrigger)
}

// moreKey maps a KeyboardEvent code to a key of engine.MoreKeys, or 0 for a
// key that is in engine.Keys or that the game cannot read. F11 and F12 are left
// to the browser.
func moreKey(code string) engine.MoreKeys {
	switch code {
	case "Digit0":
		return engine.Key0
	case "Minus":
		return engine.KeyMinus
	case "Equal":
		return engine.KeyEqual
	case "Comma":
		return engine.KeyComma
	case "Period":
		return engine.KeyPeriod
	case "Slash":
		return engine.KeySlash
	case "Backslash":
		return engine.KeyBackslash
	case "BracketLeft":
		return engine.KeyBracketLeft
	case "BracketRight":
		return engine.KeyBracketRight
	case "Semicolon":
		return engine.KeySemicolon
	case "Quote":
		return engine.KeyQuote
	case "Backquote":
		return engine.KeyBackquote
	case "Backspace":
		return engine.KeyBackspace
	case "Delete":
		return engine.KeyDelete
	case "Insert":
		return engine.KeyInsert
	case "Home":
		return engine.KeyHome
	case "End":
		return engine.KeyEnd
	case "PageUp":
		return engine.KeyPageUp
	case "PageDown":
		return engine.KeyPageDown
	case "F7":
		return engine.KeyF7
	case "F8":
		return engine.KeyF8
	case "F9":
		return engine.KeyF9
	case "F10":
		return engine.KeyF10
	case "NumpadAdd":
		return engine.KeyNumpadAdd
	case "NumpadSubtract":
		return engine.KeyNumpadSubtract
	}
	if len(code) == len("KeyA") && code[:3] == "Key" {
		return loop.MoreLetter(code[3])
	}
	return 0
}

// wheelNotches converts a wheel event's delta in the unit of its deltaMode,
// which is pixels (0), lines (1), or pages (2), to notches of a wheel: a notch is
// 100 pixels as Chromium reports it, 3 lines as Firefox does, and a page is 3 notches.
func wheelNotches(mode int, delta float64) float64 {
	switch mode {
	case 1:
		return delta / 3
	case 2:
		return delta * 3
	default:
		return delta / 100
	}
}
