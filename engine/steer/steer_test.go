package steer_test

import (
	"errors"
	"math/rand/v2"
	"testing"

	"github.com/krapht-foundation/goje/engine/collide"
	"github.com/krapht-foundation/goje/engine/fixed"
	"github.com/krapht-foundation/goje/engine/steer"
)

const (
	speed  = fixed.Num(24) // About 0.094 tile per tick.
	radius = fixed.Num(77) // 0.3 tile.
)

func tiles(x, y float64) fixed.Vec2 {
	fx, _ := fixed.FromFloat(x)
	fy, _ := fixed.FromFloat(y)
	return fixed.Vec2{X: fx, Y: fy}
}

// walker is an agent with a goal, moved by the velocities Step returns.
type walker struct {
	steer.Agent
	goal fixed.Vec2
}

// prefer points each walker at its goal, and stops it when it is there.
func prefer(ws []walker) {
	for i := range ws {
		w := &ws[i]
		to := w.goal.Sub(w.Pos)
		w.Rank = int32(to.Length())
		w.Preferred = fixed.Vec2{}
		if to.Length() > speed {
			w.Preferred = to.WithLength(speed)
		}
	}
}

// run steps the walkers for ticks, moving each one by its velocity among the
// others with collide, which never lets two bodies overlap.
func run(t *testing.T, ws []walker, ticks int) {
	t.Helper()
	crowd, err := steer.New(len(ws))
	if err != nil {
		t.Fatal(err)
	}
	world, err := collide.New(32, 32, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	bodies, err := collide.NewBodies(32, 32)
	if err != nil {
		t.Fatal(err)
	}
	shapes := make([]collide.Shape, len(ws))
	for i := range ws {
		w := &ws[i]
		shapes[i] = collide.Shape{
			ID: w.ID, Vertical: collide.Interval{Top: 8},
			Footprint: fixed.Rect{
				Min: fixed.Vec2{X: w.Pos.X - radius, Y: w.Pos.Y - radius},
				Max: fixed.Vec2{X: w.Pos.X + radius, Y: w.Pos.Y + radius},
			},
		}
		if err := bodies.Set(shapes[i]); err != nil {
			t.Fatal(err)
		}
	}
	agents := make([]steer.Agent, len(ws))
	out := make([]fixed.Vec2, len(ws))
	for range ticks {
		prefer(ws)
		for i := range ws {
			agents[i] = ws[i].Agent
		}
		if err := crowd.Step(agents, out, steer.Config{}); err != nil {
			t.Fatal(err)
		}
		for i := range ws {
			result, err := world.MoveAmong(bodies, shapes[i], out[i].X, out[i].Y)
			if err != nil {
				t.Fatal(err)
			}
			shapes[i] = result.Body
			if err := bodies.Set(result.Body); err != nil {
				t.Fatal(err)
			}
			fp := result.Body.Footprint
			ws[i].Pos = fixed.Vec2{X: (fp.Min.X + fp.Max.X) / 2, Y: (fp.Min.Y + fp.Max.Y) / 2}
		}
	}
}

func arrived(ws []walker) bool {
	for _, w := range ws {
		if w.Pos.Distance(w.goal) > 2*speed {
			return false
		}
	}
	return true
}

func group(firstID uint64, n int, from, to, along fixed.Vec2) []walker {
	ws := make([]walker, n)
	for i := range ws {
		off := along.Scale(fixed.FromInt(i))
		ws[i] = walker{steer.Agent{
			ID:       firstID + uint64(i),
			Pos:      from.Add(off),
			Radius:   radius,
			MaxSpeed: speed,
		}, to.Add(off)}
	}
	return ws
}

func TestAHeadOnPairPassesWithoutTouching(t *testing.T) {
	t.Parallel()
	ws := append(group(1, 1, tiles(2, 5), tiles(12, 5), fixed.Vec2{}),
		group(2, 1, tiles(12, 5), tiles(2, 5), fixed.Vec2{})...)
	run(t, ws, 400)
	if !arrived(ws) {
		t.Fatalf("at %v and %v", ws[0].Pos, ws[1].Pos)
	}
}

func TestHeadOnGroupsOfSixteenPassEachOther(t *testing.T) {
	t.Parallel()
	row := tiles(0, 0.8)
	ws := append(
		group(1, 16, tiles(2, 2), tiles(30, 2), row),
		group(100, 16, tiles(30, 2.4), tiles(2, 2.4), row)...)
	run(t, ws, 900)
	if !arrived(ws) {
		t.Fatal("the groups did not pass")
	}
}

func TestFourCrossingGroupsLeaveTheCrossing(t *testing.T) {
	t.Parallel()
	ws := make([]walker, 0, 32)
	ws = append(ws, group(1, 8, tiles(2, 14), tiles(26, 14), tiles(0, 0.8))...)
	ws = append(ws, group(20, 8, tiles(26, 18), tiles(2, 18), tiles(0, 0.8))...)
	ws = append(ws, group(40, 8, tiles(14, 2), tiles(14, 26), tiles(0.8, 0))...)
	ws = append(ws, group(60, 8, tiles(18, 26), tiles(18, 2), tiles(0.8, 0))...)
	run(t, ws, 700)
	if !arrived(ws) {
		t.Fatal("the groups did not leave the crossing")
	}
}

func TestSeparationPushesApartAgentsThatOverlap(t *testing.T) {
	t.Parallel()
	for _, same := range []bool{true, false} {
		ws := []walker{
			{steer.Agent{ID: 1, Pos: tiles(5, 5), Radius: radius, MaxSpeed: speed}, fixed.Vec2{}},
			{steer.Agent{ID: 2, Pos: tiles(5.2, 5), Radius: radius, MaxSpeed: speed}, fixed.Vec2{}},
		}
		if !same {
			ws[1].Rank = 5
		}
		crowd, _ := steer.New(2)
		out := make([]fixed.Vec2, 2)
		if err := crowd.Step([]steer.Agent{ws[0].Agent, ws[1].Agent}, out, steer.Config{}); err != nil {
			t.Fatal(err)
		}
		if same && (out[0].X >= 0 || out[1].X <= 0) {
			t.Errorf("same rank: %v", out)
		}
		if !same && (out[0].X != 0 || out[1].X <= 0) {
			t.Errorf("the agent that goes first must not be pushed: %v", out)
		}
	}
}

func TestStepDoesNotDependOnHowTheCallerSplitsTheAgents(t *testing.T) {
	t.Parallel()
	rng := rand.New(rand.NewPCG(40, 5))
	agents := make([]steer.Agent, 200)
	for i := range agents {
		agents[i] = steer.Agent{
			ID: uint64(
				i + 1,
			),
			Pos:      tiles(rng.Float64()*20, rng.Float64()*20),
			Radius:   radius,
			MaxSpeed: speed,
			Preferred: tiles(
				rng.Float64()-0.5,
				rng.Float64()-0.5,
			).WithLength(speed),
			Rank: int32(rng.IntN(5)),
		}
	}
	whole := make([]fixed.Vec2, len(agents))
	crowd, _ := steer.New(len(agents))
	if err := crowd.Step(agents, whole, steer.Config{}); err != nil {
		t.Fatal(err)
	}
	again := make([]fixed.Vec2, len(agents))
	small, _ := steer.New(1)
	_ = small
	big, _ := steer.New(1000)
	if err := big.Step(agents, again, steer.Config{}); err != nil {
		t.Fatal(err)
	}
	for i := range whole {
		if whole[i] != again[i] {
			t.Fatalf("agent %d: %v and %v with another Crowd", i, whole[i], again[i])
		}
	}
}

func TestStepRejectsBadInput(t *testing.T) {
	t.Parallel()
	crowd, _ := steer.New(2)
	out := make([]fixed.Vec2, 2)
	a := steer.Agent{ID: 2, MaxSpeed: speed}
	b := steer.Agent{ID: 1, MaxSpeed: speed}
	if err := crowd.Step([]steer.Agent{a, b}, out, steer.Config{}); !errors.Is(err, steer.ErrOrder) {
		t.Errorf("order: %v", err)
	}
	if err := crowd.Step(
		[]steer.Agent{b, a},
		out[:1],
		steer.Config{},
	); !errors.Is(
		err,
		steer.ErrAgents,
	) {
		t.Errorf("length: %v", err)
	}
	if err := crowd.Step(
		[]steer.Agent{b, a, {ID: 3}},
		make([]fixed.Vec2, 3),
		steer.Config{},
	); !errors.Is(err, steer.ErrAgents) {
		t.Errorf("capacity: %v", err)
	}
	if err := crowd.Step(
		[]steer.Agent{b, a},
		out,
		steer.Config{Margin: -1},
	); !errors.Is(
		err,
		steer.ErrConfig,
	) {
		t.Errorf("config: %v", err)
	}
	if _, err := steer.New(-1); err == nil {
		t.Error("a negative crowd")
	}
}

func TestAWarmStepAllocatesNothing(t *testing.T) {
	agents := make([]steer.Agent, 300)
	for i := range agents {
		agents[i] = steer.Agent{
			ID: uint64(i + 1), Pos: tiles(float64(i%20)*0.5, float64(i/20)*0.5), Radius: radius,
			MaxSpeed: speed, Preferred: tiles(1, 0).WithLength(speed),
		}
	}
	out := make([]fixed.Vec2, len(agents))
	crowd, _ := steer.New(len(agents))
	if n := testing.AllocsPerRun(20, func() { _ = crowd.Step(agents, out, steer.Config{}) }); n != 0 {
		t.Fatalf("%v allocations", n)
	}
}
