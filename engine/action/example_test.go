package action_test

import (
	"fmt"

	"github.com/krapht-foundation/goje/engine"
	"github.com/krapht-foundation/goje/engine/action"
	"github.com/krapht-foundation/goje/engine/fixed"
)

// A map with a jump button and a move axis. A scene calls Update once per tick with the tick's
// input, and then reads actions by name. Rebinding changes the sources and not the code that
// reads the action, and the bindings round-trip through bytes for a settings store.
func Example() {
	m, err := action.New([]action.Def{
		{
			Name:    "jump",
			Kind:    action.Button,
			Sources: []action.Source{action.Key(engine.KeySpace), action.PadButton(engine.GamepadSouth)},
		},
		{Name: "left", Kind: action.Button, Sources: []action.Source{action.Key(engine.KeyArrowLeft)}},
		{
			Name:    "right",
			Kind:    action.Button,
			Sources: []action.Source{action.Key(engine.KeyArrowRight)},
		},
		{Name: "up", Kind: action.Button},
		{Name: "down", Kind: action.Button},
		{
			Name:  "move",
			Kind:  action.Axis,
			Left:  "left",
			Right: "right",
			Up:    "up",
			Down:  "down",
			Stick: action.UseLeftStick,
		},
	})
	if err != nil {
		fmt.Println(err)
		return
	}

	m.Update(engine.Input{Held: engine.KeySpace | engine.KeyArrowRight, Pressed: engine.KeySpace})
	fmt.Println(
		"jump pressed:",
		m.Button("jump").Pressed,
		"moving right:",
		m.Axis("move").X == fixed.One,
	)

	// Rebind jump to the W key, as an options screen does with the source that a Capture returns.
	if err := m.Bind("jump", 0, action.Key(engine.KeyW)); err != nil {
		fmt.Println(err)
		return
	}
	m.Update(engine.Input{Held: engine.KeySpace})
	fmt.Println("space still jumps:", m.Button("jump").Held)
	m.Update(engine.Input{Held: engine.KeyW})
	fmt.Println("W jumps:", m.Button("jump").Held, "default bindings:", m.IsDefault())

	// Save the bindings and load them into a fresh map.
	saved := m.AppendBytes(nil)
	fresh := m.Clone()
	fresh.ResetAll()
	if err := fresh.Load(saved); err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(
		"jump sources:",
		len(fresh.Sources("jump")),
		"first:",
		fresh.Sources("jump")[0].Label(),
	)
	// Output:
	// jump pressed: true moving right: true
	// space still jumps: false
	// W jumps: true default bindings: false
	// jump sources: 2 first: Key W
}

// A Capture waits for the next key the player presses, so an options screen can rebind an action.
// It first waits for every key to be released, so the press that opened the screen is not taken.
func ExampleCapture() {
	var c action.Capture
	ticks := []engine.Input{
		{Held: engine.KeyEnter}, // The key that opened the screen is still down.
		{},
		{Held: engine.KeyF, Pressed: engine.KeyF},
	}
	for _, in := range ticks {
		src, state := c.Update(in)
		if state == action.Captured {
			fmt.Println("captured:", src.Label())
		}
	}
	// Output: captured: Key F
}
