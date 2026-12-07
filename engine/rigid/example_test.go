package rigid_test

import (
	"fmt"

	"github.com/krapht-foundation/goje/engine/fixed"
	"github.com/krapht-foundation/goje/engine/rigid"
)

func whole(n int) fixed.Fine { return fixed.FineFromInt(n) }

// A box dropped on the ground comes to rest on it and falls asleep. The ground is a static
// box, which is a body with no density, whose top face is y = 0.
func Example() {
	w := rigid.New(rigid.Config{Gravity: fixed.FineFromRatio(-3, 10)})
	if _, err := w.Add(rigid.Def{
		Shape: rigid.Box, Half: rigid.Vec{X: whole(200), Y: whole(10)},
		Pos: rigid.Vec{X: 0, Y: whole(-10)}, Friction: fixed.FineFromRatio(6, 10),
	}); err != nil {
		fmt.Println(err)
		return
	}
	crate, err := w.Add(rigid.Def{
		Shape: rigid.Box, Half: rigid.Vec{X: whole(8), Y: whole(8)}, Pos: rigid.Vec{X: 0, Y: whole(60)},
		Density: fixed.FineFromRatio(1, 1000), Friction: fixed.FineFromRatio(5, 10),
	})
	if err != nil {
		fmt.Println(err)
		return
	}
	for range 200 {
		w.Step()
	}
	s := w.State(crate)
	fmt.Printf("y %.1f, asleep %v\n", s.Pos.Y.Float64(), s.Asleep)
	// Output: y 8.0, asleep true
}

// A block breaks when something hits it hard. The game reads the impacts after a Step and
// removes the block before the next one, never inside the loop that reads them.
func ExampleWorld_Events() {
	w := rigid.New(rigid.Config{Gravity: fixed.FineFromRatio(-3, 10)})
	_, _ = w.Add(rigid.Def{
		Shape: rigid.Box, Half: rigid.Vec{X: whole(200), Y: whole(10)},
		Pos: rigid.Vec{X: 0, Y: whole(-10)}, Friction: fixed.FineFromRatio(6, 10),
	})
	glass, _ := w.Add(rigid.Def{
		Shape: rigid.Box, Half: rigid.Vec{X: whole(8), Y: whole(8)}, Pos: rigid.Vec{X: 0, Y: whole(8)},
		Density: fixed.FineFromRatio(1, 1000), Friction: fixed.FineFromRatio(5, 10),
	})
	_, _ = w.Add(rigid.Def{
		Shape: rigid.Circle, Radius: whole(6), Pos: rigid.Vec{X: whole(-40), Y: whole(8)},
		Vel: rigid.Vec{X: whole(12), Y: 0}, Density: fixed.FineFromRatio(8, 1000),
		Friction: fixed.FineFromRatio(5, 10),
	})
	// A block of mass 0.26 that falls 40 units lands with an impulse of about 1.2, so 1.5 spares it.
	breakAt := fixed.FineFromRatio(3, 2)
	for tick := range 60 {
		w.Step()
		var broken []rigid.ID
		for _, e := range w.Events() {
			if (e.A == glass || e.B == glass) && e.Impulse > breakAt {
				broken = append(broken, glass)
				fmt.Printf("tick %d: impact of %.2f breaks the block\n", tick, e.Impulse.Float64())
			}
		}
		for _, id := range broken {
			w.Remove(id)
		}
		if len(broken) > 0 {
			break
		}
	}
	// Output: tick 2: impact of 2.51 breaks the block
}
