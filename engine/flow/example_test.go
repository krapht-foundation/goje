package flow_test

import (
	"fmt"

	"github.com/krapht-foundation/goje/engine"
	"github.com/krapht-foundation/goje/engine/flow"
)

// screen is a flow.Scene that draws nothing and asks the stack for what its update function says.
type screen struct {
	name   string
	update func(in engine.Input) flow.Result
}

func (*screen) Enter() error { return nil }
func (s *screen) Update(t engine.Tick) (flow.Result, error) {
	return s.update(t.Input), nil
}
func (*screen) Draw(engine.Canvas) {}
func (*screen) Exit()              {}

// A title that replaces itself with the game on Enter, and a game that pushes a pause screen on
// Escape. The pause is pushed over the game, so the game stops updating until the pause pops.
// A test steps the stack directly and asks flow.Top which screen is on top.
func Example() {
	var pause, game, title flow.Factory
	pause = func() flow.Scene {
		return &screen{name: "pause", update: func(in engine.Input) flow.Result {
			if in.Pressed.Has(engine.KeyEscape) {
				return flow.Pop()
			}
			return flow.Result{}
		}}
	}
	game = func() flow.Scene {
		return &screen{name: "game", update: func(in engine.Input) flow.Result {
			if in.Pressed.Has(engine.KeyEscape) {
				return flow.Push(pause)
			}
			return flow.Result{}
		}}
	}
	title = func() flow.Scene {
		return &screen{name: "title", update: func(in engine.Input) flow.Result {
			if in.Pressed.Has(engine.KeyEnter) {
				return flow.Replace(game)
			}
			return flow.Result{}
		}}
	}

	scene := flow.New(title)()
	if err := scene.Enter(); err != nil {
		fmt.Println(err)
		return
	}
	defer scene.Exit()

	for _, key := range []engine.Keys{0, engine.KeyEnter, engine.KeyEscape, engine.KeyEscape} {
		in := engine.Input{Pressed: key}
		if _, err := scene.Update(engine.Tick{Input: in}); err != nil {
			fmt.Println(err)
			return
		}
		fmt.Println(flow.Top(scene).(*screen).name)
	}
	// Output:
	// title
	// game
	// pause
	// game
}

// asker pushes a picker and receives the picker's answer through flow.Receiver.
type asker struct {
	screen
	choice int
}

func (a *asker) Returned(value any) { a.choice = value.(int) }

// A picker hands its answer to the screen below it with PopWith. The stack calls Returned after
// the picker's Exit, and a plain Pop would hand over nothing.
func ExamplePopWith() {
	picker := func() flow.Scene {
		return &screen{update: func(engine.Input) flow.Result { return flow.PopWith(2) }}
	}
	a := &asker{}
	a.update = func(engine.Input) flow.Result { return flow.Push(picker) }

	scene := flow.New(func() flow.Scene { return a })()
	if err := scene.Enter(); err != nil {
		fmt.Println(err)
		return
	}
	defer scene.Exit()

	scene.Update(engine.Tick{}) // The asker pushes the picker.
	scene.Update(engine.Tick{}) // The picker pops with its answer.
	fmt.Println("choice:", a.choice)
	// Output: choice: 2
}
