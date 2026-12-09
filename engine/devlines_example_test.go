package engine_test

import (
	"fmt"

	"github.com/krapht-foundation/goje/engine"
)

type roomScene struct{ room int }

func (*roomScene) Enter() error                                  { return nil }
func (*roomScene) Update(engine.Tick) (engine.Transition, error) { return engine.Transition{}, nil }
func (*roomScene) Draw(engine.Canvas)                            {}
func (*roomScene) Exit()                                         {}

// DevLines is the method that the development overlay of a host shows below its own figures.
func (s *roomScene) DevLines() []string { return []string{fmt.Sprintf("ROOM %d", s.room)} }

// A scene gives the development overlay its own lines with a DevLines method, and the runtime
// finds it by interface, so the game needs no closure over its state.
func ExampleRuntime_DevLines() {
	rt, err := engine.Start(func() engine.Scene { return &roomScene{room: 3} })
	if err != nil {
		panic(err)
	}
	defer rt.Stop()
	fmt.Println(rt.DevLines())
	// Output: [ROOM 3]
}
