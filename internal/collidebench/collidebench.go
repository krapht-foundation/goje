// Package collidebench measures the collision package on a dense, repeatable
// scene. It is shared by the native and WebAssembly benchmark programs so both
// targets run the same simulation, and its result hash shows whether they
// produced the same state. See RFC 0013 for the acceptance criteria.
package collidebench

import (
	"fmt"
	"math"
	"math/rand/v2"
	"runtime"
	"slices"
	"time"

	"github.com/krapht-foundation/goje/engine/collide"
	"github.com/krapht-foundation/goje/engine/fixed"
)

const (
	// Side is the board size in tiles.
	Side = 64
	// Bodies is the number of moving bodies.
	Bodies = 2048
	// Triggers is the number of trigger zones.
	Triggers = 64

	pillarEvery = 6  // about one tile in six holds a solid pillar
	bodySize    = 96 // 3/8 of a tile
	maxSpeed    = 24 // units per tick, under a tenth of a tile
)

// Scene is a world with moving bodies. Create it with New and advance it with
// Step. It is deterministic: the same seed produces the same history on every
// target.
type Scene struct {
	world   *collide.World
	tracker *collide.Tracker
	bodies  []collide.Shape
	speeds  []fixed.Vec2
	events  []collide.Event
	hits    uint64
	casts   uint64
	// circleCast makes Cast sweep a circle of each body's size, whatever the body is.
	circleCast bool
	// Solids is the number of solid pillars in the scene.
	Solids int
}

// New builds the benchmark scene from a fixed seed.
func New() (*Scene, error) {
	scene, err := build(
		12,
		func(_, x, y int) collide.Shape {
			return collide.Shape{Footprint: tileRect(x, y, x+1, y+1)}
		},
		func(_ int, x, y fixed.Num) collide.Shape {
			return collide.Shape{Footprint: bodyAt(x, y, bodySize, bodySize)}
		},
	)
	if scene != nil {
		scene.circleCast = true
	}
	return scene, err
}

// bodyAt returns a footprint of size w by h with its lower corner at (x, y).
func bodyAt(x, y, w, h fixed.Num) fixed.Rect {
	return fixed.Rect{Min: fixed.Vec2{X: x, Y: y}, Max: fixed.Vec2{X: x + w, Y: y + h}}
}

// build makes a scene from a fixed seed: pillars on about one tile in six, as the shape
// that pillar returns for the tile, Triggers trigger zones, and Bodies bodies of the
// shape that body returns for the body's number and its lower corner, centered in a
// free tile. The footprints that body returns must fit a tile. Both shapes get their
// ID and height here.
func build(
	stream uint64,
	pillar func(cell, x, y int) collide.Shape,
	body func(n int, x, y fixed.Num) collide.Shape,
) (*Scene, error) {
	// A fixed seed makes the scene repeatable; this is not a security use.
	rng := rand.New(rand.NewPCG(2026, stream)) //nolint:gosec // see above
	height := collide.Interval{Bottom: 0, Top: 32}
	var solids []collide.Shape
	blocked := make([]bool, Side*Side)
	for cell := range blocked {
		if rng.IntN(pillarEvery) != 0 {
			continue
		}
		blocked[cell] = true
		x, y := cell%Side, cell/Side
		shape := pillar(cell, x, y)
		shape.ID, shape.Vertical = uint64(cell)+1, height
		solids = append(solids, shape)
	}
	triggers := make([]collide.Shape, Triggers)
	for i := range triggers {
		x, y := rng.IntN(Side-2), rng.IntN(Side-2)
		triggers[i] = collide.Shape{
			ID:        uint64(i) + 1,
			Footprint: tileRect(x, y, x+2, y+2),
			Vertical:  height,
		}
	}
	world, err := collide.New(Side, Side, solids, triggers)
	if err != nil {
		return nil, fmt.Errorf("build benchmark world: %w", err)
	}

	scene := &Scene{
		world: world, tracker: collide.NewTracker(world),
		bodies: make([]collide.Shape, 0, Bodies), speeds: make([]fixed.Vec2, 0, Bodies),
		events: make([]collide.Event, 0, 4*Bodies), Solids: len(solids),
	}
	for len(scene.bodies) < Bodies {
		cell := rng.IntN(Side * Side)
		if blocked[cell] {
			continue
		}
		// Center the body in a free tile so it never starts inside a pillar.
		x, y := fixed.FromInt(cell%Side)+(fixed.One-bodySize)/2,
			fixed.FromInt(cell/Side)+(fixed.One-bodySize)/2
		shape := body(len(scene.bodies), x, y)
		shape.ID, shape.Vertical = uint64(len(scene.bodies))+1, collide.Interval{Bottom: 0, Top: 20}
		scene.bodies = append(scene.bodies, shape)
		scene.speeds = append(scene.speeds, fixed.Vec2{
			X: fixed.Num(rng.Int32N(2*maxSpeed+1) - maxSpeed),
			Y: fixed.Num(rng.Int32N(2*maxSpeed+1) - maxSpeed),
		})
	}
	return scene, nil
}

func tileRect(x0, y0, x1, y1 int) fixed.Rect {
	return fixed.Rect{
		Min: fixed.Vec2{X: fixed.FromInt(x0), Y: fixed.FromInt(y0)},
		Max: fixed.Vec2{X: fixed.FromInt(x1), Y: fixed.FromInt(y1)},
	}
}

// Step moves every body once and then reports trigger events. A body that is
// stopped on an axis reverses that axis, so bodies keep bouncing between walls.
// It returns the time spent moving and the time spent on events.
func (s *Scene) Step() (move, trigger time.Duration, err error) {
	start := time.Now()
	for i := range s.bodies {
		result, moveErr := s.world.Move(s.bodies[i], s.speeds[i].X, s.speeds[i].Y)
		if moveErr != nil {
			return 0, 0, fmt.Errorf("move body %d: %w", s.bodies[i].ID, moveErr)
		}
		s.bodies[i] = result.Body
		if result.X.Blocked {
			s.speeds[i].X = s.speeds[i].X.Neg()
		}
		if result.Y.Blocked {
			s.speeds[i].Y = s.speeds[i].Y.Neg()
		}
	}
	moved := time.Now()
	s.events = s.tracker.Update(s.events[:0], s.bodies)
	for _, event := range s.events {
		s.hits = s.hits*1099511628211 ^ event.Trigger<<33 ^ event.Body<<1
		if event.Enter {
			s.hits ^= 1
		}
	}
	return moved.Sub(start), time.Since(moved), nil
}

// castReach is how many ticks of its own speed each body looks ahead.
const castReach = 16

// Cast looks ahead of every body twice: a ray from its center, and a sweep of the body
// itself, or in the first scene a circle of its size, each along its own velocity for castReach
// ticks, against
// the pillars. It folds what each finds into CastHash and returns the time spent.
// It reads the bodies and never moves them, so it does not change Hash.
func (s *Scene) Cast() (time.Duration, error) {
	start := time.Now()
	reach := fixed.FromInt(castReach)
	for i := range s.bodies {
		body := s.bodies[i]
		delta := s.speeds[i].Scale(reach)
		ray, rayHit, err := s.world.Raycast(nil, collide.Ray{
			Origin: body.Footprint.Center(), Delta: delta, Vertical: body.Vertical,
		})
		if err != nil {
			return 0, fmt.Errorf("cast from body %d: %w", body.ID, err)
		}
		if s.circleCast {
			body.Kind = collide.Circle
		}
		sweep, sweepHit, err := s.world.Sweep(nil, body, delta)
		if err != nil {
			return 0, fmt.Errorf("sweep body %d: %w", body.ID, err)
		}
		for _, h := range []struct {
			hit collide.Hit
			ok  bool
		}{{ray, rayHit}, {sweep, sweepHit}} {
			s.casts = s.casts*1099511628211 ^ h.hit.ID<<20 ^ uint64(h.hit.Fraction)<<1
			if h.ok {
				s.casts ^= 1
			}
		}
	}
	return time.Since(start), nil
}

// CastHash summarizes everything Cast has found so far.
func (s *Scene) CastHash() uint64 { return s.casts }

// Hash summarizes every body position and every trigger event so far. Equal
// hashes after equal tick counts mean two runs produced the same state.
func (s *Scene) Hash() uint64 {
	hash := s.hits
	for _, body := range s.bodies {
		for _, v := range []fixed.Num{body.Footprint.Min.X, body.Footprint.Min.Y} {
			// Float64 is exact for a Num, so its bits identify the value.
			hash = hash*1099511628211 ^ math.Float64bits(v.Float64())
		}
	}
	return hash
}

// Stats holds sorted-sample percentiles in microseconds.
type Stats struct{ Median, P95, P99 float64 }

// Report is the result of Run.
type Report struct {
	Bodies, Solids, Triggers, Ticks int
	// Move, Trigger, and Tick are per-tick costs of moving, of events, and of both.
	Move, Trigger, Tick Stats
	// Cast is the per-tick cost of Cast, which is separate from Tick.
	Cast Stats
	// Mallocs counts heap allocations during the measured ticks.
	Mallocs uint64
	// Hash is Scene.Hash after warm-up and the measured ticks.
	// The ",string" option keeps all 64 bits when a browser parses the JSON.
	Hash uint64 `json:",string"`
	// CastHash is Scene.CastHash after the same ticks, in the same form.
	CastHash uint64 `json:",string"`
	// Round is the round scene of NewRound, and Boxes its twin of boxes.
	Round, Boxes RoundReport
}

// Run warms the scene up for warmup ticks and then measures ticks ticks.
func Run(warmup, ticks int) (Report, error) {
	scene, err := New()
	if err != nil {
		return Report{}, err
	}
	for range warmup {
		if _, _, stepErr := scene.Step(); stepErr != nil {
			return Report{}, stepErr
		}
		if _, castErr := scene.Cast(); castErr != nil {
			return Report{}, castErr
		}
	}
	moves, triggers, totals := make([]float64, ticks), make([]float64, ticks), make([]float64, ticks)
	casts := make([]float64, ticks)
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	for i := range ticks {
		move, trigger, stepErr := scene.Step()
		if stepErr != nil {
			return Report{}, stepErr
		}
		moves[i], triggers[i], totals[i] = micros(move), micros(trigger), micros(move+trigger)
		cast, castErr := scene.Cast()
		if castErr != nil {
			return Report{}, castErr
		}
		casts[i] = micros(cast)
	}
	runtime.ReadMemStats(&after)
	round, err := runRound(true, warmup, ticks)
	if err != nil {
		return Report{}, err
	}
	boxes, err := runRound(false, warmup, ticks)
	if err != nil {
		return Report{}, err
	}
	return Report{
		Bodies:   Bodies,
		Solids:   scene.Solids,
		Triggers: Triggers,
		Ticks:    ticks,
		Move: percentiles(
			moves,
		),
		Trigger:  percentiles(triggers),
		Tick:     percentiles(totals),
		Cast:     percentiles(casts),
		Mallocs:  after.Mallocs - before.Mallocs,
		Hash:     scene.Hash(),
		CastHash: scene.CastHash(),
		Round:    round,
		Boxes:    boxes,
	}, nil
}

func micros(d time.Duration) float64 { return float64(d.Nanoseconds()) / 1000 }

func percentiles(samples []float64) Stats {
	slices.Sort(samples)
	at := func(p float64) float64 { return samples[min(int(p*float64(len(samples))), len(samples)-1)] }
	return Stats{Median: at(0.5), P95: at(0.95), P99: at(0.99)}
}
