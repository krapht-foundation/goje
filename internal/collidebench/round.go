package collidebench

import (
	"fmt"
	"runtime"

	"github.com/krapht-foundation/goje/engine/collide"
	"github.com/krapht-foundation/goje/engine/fixed"
)

// NewRound builds the round scene: the pillars of a board, and the same 2,048 bodies
// with the same velocities, now round. A pillar is a disc as wide as its tile, a capsule
// three quarters of a tile wide and a tile long, or a box of its tile, by tile number. A
// body is a disc or a capsule of the same width and a third longer, by number.
//
// With round false every shape is the box with the same footprint instead. That scene is
// the twin of the round one: it has the same layout, so the difference between their
// costs is what the outlines cost. Neither scene has the hash of New.
func NewRound(round bool) (*Scene, error) {
	kind := func(k collide.Kind) collide.Kind {
		if round {
			return k
		}
		return collide.Box
	}
	return build(
		34,
		func(cell, x, y int) collide.Shape {
			switch cell % 3 {
			case 0:
				return collide.Shape{Footprint: tileRect(x, y, x+1, y+1), Kind: kind(collide.Circle)}
			case 1:
				f := tileRect(x, y, x+1, y+1)
				f.Min.X, f.Max.X = f.Min.X+fixed.One/8, f.Max.X-fixed.One/8
				return collide.Shape{Footprint: f, Kind: kind(collide.Capsule)}
			}
			return collide.Shape{Footprint: tileRect(x, y, x+1, y+1)}
		},
		func(n int, x, y fixed.Num) collide.Shape {
			if n%2 == 0 {
				return collide.Shape{
					Footprint: bodyAt(x, y, bodySize, bodySize),
					Kind:      kind(collide.Circle),
				}
			}
			return collide.Shape{
				Footprint: bodyAt(x, y, bodySize, bodySize*4/3), Kind: kind(collide.Capsule),
			}
		},
	)
}

// RoundReport is the cost of a scene of round shapes, or of its box twin.
type RoundReport struct {
	// Tick is the per-tick cost of Step and Cast together, and Cast of Cast alone.
	Tick, Cast Stats
	// Mallocs counts heap allocations during the measured ticks.
	Mallocs uint64
	// Hash and CastHash are Scene.Hash and Scene.CastHash after warm-up and the
	// measured ticks.
	Hash     uint64 `json:",string"`
	CastHash uint64 `json:",string"`
}

func runRound(round bool, warmup, ticks int) (RoundReport, error) {
	scene, err := NewRound(round)
	if err != nil {
		return RoundReport{}, err
	}
	var cast float64 // The cost of Cast in the last tick.
	tick := func() (float64, error) {
		move, trigger, stepErr := scene.Step()
		if stepErr != nil {
			return 0, stepErr
		}
		c, castErr := scene.Cast()
		cast = micros(c)
		return micros(move+trigger) + cast, castErr
	}
	for range warmup {
		if _, tickErr := tick(); tickErr != nil {
			return RoundReport{}, fmt.Errorf("round scene: %w", tickErr)
		}
	}
	samples, casts := make([]float64, ticks), make([]float64, ticks)
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	for i := range ticks {
		if samples[i], err = tick(); err != nil {
			return RoundReport{}, fmt.Errorf("round scene: %w", err)
		}
		casts[i] = cast
	}
	runtime.ReadMemStats(&after)
	return RoundReport{
		Tick: percentiles(samples), Cast: percentiles(casts), Mallocs: after.Mallocs - before.Mallocs,
		Hash: scene.Hash(), CastHash: scene.CastHash(),
	}, nil
}
