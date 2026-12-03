// Package dynamicsbench measures the dynamics package on a dense, repeatable scene. It
// is shared by the native and WebAssembly benchmark programs so both targets run the
// same simulation, and its result hashes show whether they produced the same state. See
// RFC 0035 for the acceptance criteria.
package dynamicsbench

import (
	"fmt"
	"math/rand/v2"
	"runtime"
	"slices"
	"time"

	"github.com/krapht-foundation/goje/engine/collide"
	"github.com/krapht-foundation/goje/engine/dynamics"
	"github.com/krapht-foundation/goje/engine/fixed"
)

const (
	// Side is the board size in tiles.
	Side = 64
	// Bodies is the number of dynamic bodies.
	Bodies = 2048

	pillarEvery = 6  // about one tile in six holds a solid pillar
	bodySize    = 96 // 3/8 of a tile, in units
	maxSpeed    = 24 // units per tick, under a tenth of a tile
	settleTicks = 60 // ticks that bring every body to rest, with margin
)

// New builds the benchmark space from a fixed seed. Bodies bounce without loss and never
// rest, so they stay awake until Calm stops them.
func New() (*dynamics.Space, error) {
	// A fixed seed makes the scene repeatable; this is not a security use.
	rng := rand.New(rand.NewPCG(2026, 35)) //nolint:gosec // see above
	var solids []collide.Shape
	blocked := make([]bool, Side*Side)
	for cell := range blocked {
		if rng.IntN(pillarEvery) != 0 {
			continue
		}
		blocked[cell] = true
		x, y := cell%Side, cell/Side
		solids = append(solids, collide.Shape{
			ID: uint64(cell) + 1,
			Footprint: fixed.Rect{
				Min: fixed.Vec2{X: fixed.FromInt(x), Y: fixed.FromInt(y)},
				Max: fixed.Vec2{X: fixed.FromInt(x + 1), Y: fixed.FromInt(y + 1)},
			},
			Vertical: collide.Interval{Bottom: 0, Top: 32},
		})
	}
	world, err := collide.New(Side, Side, solids, nil)
	if err != nil {
		return nil, fmt.Errorf("build benchmark world: %w", err)
	}
	space, err := dynamics.NewSpace(world, nil, dynamics.Config{})
	if err != nil {
		return nil, fmt.Errorf("build benchmark space: %w", err)
	}
	const unit = fixed.FineOne / 256 // One unit of 1/256 tile per tick.
	for id := uint64(1); id <= Bodies; {
		cell := rng.IntN(Side * Side)
		if blocked[cell] {
			continue
		}
		x := fixed.FromInt(cell%Side) + (fixed.One-bodySize)/2
		y := fixed.FromInt(cell/Side) + (fixed.One-bodySize)/2
		err := space.Add(dynamics.BodyDef{
			ID: id,
			Shape: collide.Shape{
				Footprint: fixed.Rect{
					Min: fixed.Vec2{X: x, Y: y}, Max: fixed.Vec2{X: x + bodySize, Y: y + bodySize},
				},
				Vertical: collide.Interval{Bottom: 0, Top: 20},
			},
			Velocity: dynamics.Vec3{
				X: fixed.Fine(rng.Int32N(2*maxSpeed+1)-maxSpeed) * unit,
				Y: fixed.Fine(rng.Int32N(2*maxSpeed+1)-maxSpeed) * unit,
			},
			Mass: fixed.FineOne, Restitution: fixed.FineOne,
		})
		if err != nil {
			return nil, fmt.Errorf("add body %d: %w", id, err)
		}
		id++
	}
	return space, nil
}

// Stats holds sorted-sample percentiles in microseconds.
type Stats struct{ Median, P95, P99 float64 }

// Report is the result of Run.
type Report struct {
	Bodies, Ticks int
	// Awake and Asleep are the per-tick costs of Step with every body moving and with
	// every body asleep.
	Awake, Asleep Stats
	// Terrain is the per-tick cost of Step in the terrain scene: bodies on ramps and stairs
	// with moving platforms, all awake.
	Terrain Stats
	// Mallocs counts heap allocations during the measured ticks of both phases.
	Mallocs uint64
	// Hash is Space.Hash after warm-up and the awake ticks, and SleepHash after the
	// asleep ticks. The ",string" option keeps all 64 bits when a browser parses the
	// JSON.
	Hash      uint64 `json:",string"`
	SleepHash uint64 `json:",string"`
	// TerrainHash is the hash of the terrain scene after warm-up and its measured ticks.
	TerrainHash uint64 `json:",string"`
}

// Run warms the scene up for warmup ticks, measures ticks awake ticks, stops every body
// and lets it fall asleep, and then measures ticks asleep ticks.
func Run(warmup, ticks int) (Report, error) {
	space, err := New()
	if err != nil {
		return Report{}, err
	}
	for range warmup {
		if stepErr := space.Step(); stepErr != nil {
			return Report{}, stepErr
		}
	}
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	awake, err := measure(space, ticks)
	if err != nil {
		return Report{}, err
	}
	runtime.ReadMemStats(&after)
	mallocs := after.Mallocs - before.Mallocs
	hash := space.Hash()

	for id := uint64(1); id <= Bodies; id++ {
		if stopErr := space.SetVelocity(id, dynamics.Vec3{}); stopErr != nil {
			return Report{}, stopErr
		}
	}
	for range settleTicks {
		if stepErr := space.Step(); stepErr != nil {
			return Report{}, stepErr
		}
	}
	for id := uint64(1); id <= Bodies; id++ {
		if b, _ := space.Body(id); !b.Asleep {
			return Report{}, fmt.Errorf("body %d is awake after %d ticks of rest", id, settleTicks)
		}
	}
	runtime.ReadMemStats(&before)
	asleep, err := measure(space, ticks)
	if err != nil {
		return Report{}, err
	}
	runtime.ReadMemStats(&after)
	mallocs += after.Mallocs - before.Mallocs
	sleepHash := space.Hash()

	terrain, err := NewTerrain()
	if err != nil {
		return Report{}, err
	}
	for range warmup {
		if stepErr := terrain.Step(); stepErr != nil {
			return Report{}, stepErr
		}
	}
	runtime.ReadMemStats(&before)
	samples := make([]float64, ticks)
	for i := range ticks {
		start := time.Now()
		if stepErr := terrain.Step(); stepErr != nil {
			return Report{}, stepErr
		}
		samples[i] = float64(time.Since(start).Nanoseconds()) / 1000
	}
	runtime.ReadMemStats(&after)
	return Report{
		Bodies: Bodies, Ticks: ticks, Awake: percentiles(awake), Asleep: percentiles(asleep),
		Terrain: percentiles(samples), Mallocs: mallocs + after.Mallocs - before.Mallocs,
		Hash: hash, SleepHash: sleepHash, TerrainHash: terrain.Space().Hash(),
	}, nil
}

func measure(space *dynamics.Space, ticks int) ([]float64, error) {
	samples := make([]float64, ticks)
	for i := range ticks {
		start := time.Now()
		if err := space.Step(); err != nil {
			return nil, err
		}
		samples[i] = float64(time.Since(start).Nanoseconds()) / 1000
	}
	return samples, nil
}

func percentiles(samples []float64) Stats {
	slices.Sort(samples)
	at := func(p float64) float64 { return samples[min(int(p*float64(len(samples))), len(samples)-1)] }
	return Stats{Median: at(0.5), P95: at(0.95), P99: at(0.99)}
}
