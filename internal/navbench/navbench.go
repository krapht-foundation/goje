package navbench

import (
	"fmt"
	"math/rand/v2"
	"runtime"
	"slices"
	"time"

	"github.com/krapht-foundation/goje/engine/grid"
)

const (
	// FieldSide is the side of the board that the field-build phase measures.
	FieldSide = 128
	// CrowdAgents is the number of agents in the crowd phase.
	CrowdAgents = 1024

	crowdSide = 64 // The crowd phase's board, in tiles; its door is 4 tiles wide.
	crowdDoor = 4
)

// Stats holds sorted-sample percentiles in microseconds.
type Stats struct{ Median, P95, P99 float64 }

// Report is the result of Run.
type Report struct {
	// Field is the cost of one Field.Build on a 128 × 128 board with scattered walls and weights.
	Field Stats
	// Crowd is the cost of one Doorway.Step with 1,024 agents: reading the field, steering, and
	// moving.
	Crowd   Stats
	Agents  int
	Ticks   int
	Arrived int
	// Mallocs counts heap allocations during the measured ticks of both phases.
	Mallocs uint64
	// FieldHash is a digest of the field after the last build, and CrowdHash is Doorway.Hash after
	// the crowd phase. The ",string" option keeps all 64 bits when a browser parses the JSON.
	FieldHash uint64 `json:",string"`
	CrowdHash uint64 `json:",string"`
}

// Run measures ticks field builds and then warmup plus ticks steps of the crowd.
func Run(warmup, ticks int) (Report, error) {
	field, err := grid.NewField(FieldSide, FieldSide)
	if err != nil {
		return Report{}, err
	}
	// A fixed seed makes the board repeatable; this is not a security use.
	rng := rand.New(rand.NewPCG(2026, 40)) //nolint:gosec // see above
	costs := make([]int, FieldSide*FieldSide)
	for i := range costs {
		switch r := rng.IntN(10); {
		case r == 0:
			costs[i] = 0
		case r < 4:
			costs[i] = 1 + rng.IntN(8)
		default:
			costs[i] = 1
		}
	}
	for _, g := range []int{0, FieldSide*FieldSide - 1} { // The goals are never walls.
		costs[g] = 1
	}
	cost := func(x, y int) int { return costs[y*FieldSide+x] }
	goals := []grid.Cell{{X: FieldSide - 1, Y: FieldSide - 1}, {X: 0, Y: 0}}
	field.Build(goals, cost) // Warm.
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	fieldSamples := make([]float64, ticks)
	for i := range ticks {
		start := time.Now()
		field.Build(goals, cost)
		fieldSamples[i] = float64(time.Since(start).Nanoseconds()) / 1000
	}
	runtime.ReadMemStats(&after)
	mallocs := after.Mallocs - before.Mallocs
	hash := uint64(14695981039346656037)
	for y := range FieldSide {
		for x := range FieldSide {
			d, _ := field.Distance(grid.Cell{X: x, Y: y})
			hash = (hash ^ uint64(uint32(d))) * 1099511628211 // #nosec G115 -- the bits are kept.
		}
	}

	crowd, err := NewDoorway(crowdSide, crowdSide, crowdDoor, CrowdAgents/2, CrowdAgents/2)
	if err != nil {
		return Report{}, err
	}
	for range warmup {
		if stepErr := crowd.Step(); stepErr != nil {
			return Report{}, stepErr
		}
	}
	runtime.ReadMemStats(&before)
	crowdSamples := make([]float64, ticks)
	for i := range ticks {
		start := time.Now()
		if stepErr := crowd.Step(); stepErr != nil {
			return Report{}, stepErr
		}
		crowdSamples[i] = float64(time.Since(start).Nanoseconds()) / 1000
	}
	runtime.ReadMemStats(&after)
	if crowd.Arrived() == 0 && ticks+warmup > 1000 {
		return Report{}, fmt.Errorf("navbench: no agent crossed in %d ticks", ticks+warmup)
	}
	return Report{
		Field: percentiles(fieldSamples), Crowd: percentiles(crowdSamples),
		Agents: CrowdAgents, Ticks: ticks, Arrived: crowd.Arrived(),
		Mallocs: mallocs + after.Mallocs - before.Mallocs, FieldHash: hash, CrowdHash: crowd.Hash(),
	}, nil
}

func percentiles(samples []float64) Stats {
	slices.Sort(samples)
	at := func(p float64) float64 { return samples[min(int(p*float64(len(samples))), len(samples)-1)] }
	return Stats{Median: at(0.5), P95: at(0.95), P99: at(0.99)}
}
