package dynamics_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/krapht-foundation/goje/engine/collide"
	"github.com/krapht-foundation/goje/engine/dynamics"
	"github.com/krapht-foundation/goje/engine/fixed"
)

// terrain makes a space over a world of solids and a ground of surfaces.
func terrain(
	tb testing.TB,
	solids []collide.Shape,
	surfaces []collide.Surface,
	cfg dynamics.Config,
) *dynamics.Space {
	tb.Helper()
	world, err := collide.New(side, side, solids, nil)
	if err != nil {
		tb.Fatal(err)
	}
	ground, err := collide.NewGround(side, side, surfaces)
	if err != nil {
		tb.Fatal(err)
	}
	space, err := dynamics.NewSpace(world, ground, cfg)
	if err != nil {
		tb.Fatal(err)
	}
	return space
}

func walker(id uint64, x, y int, vx, vy float64) dynamics.BodyDef {
	def := cube(id, x, y, 0)
	def.Friction = 0
	def.Velocity = dynamics.Vec3{X: fine(vx), Y: fine(vy)}
	return def
}

func TestABodyFollowsARampUpAndDown(t *testing.T) {
	t.Parallel()

	// A ramp over ten tiles that rises 80 pixels, which is 8 pixels a tile, and a step height
	// of 8 pixels, so each tick's rise of under a pixel is far below the step.
	ramp := collide.Surface{
		ID:        1,
		Footprint: area(5, 5, 15, 8),
		Kind:      collide.RampPosX,
		Low:       0,
		High:      80,
	}
	s := terrain(
		t,
		nil,
		[]collide.Surface{ramp},
		dynamics.Config{Gravity: fine(-0.5), StepHeight: 8, SleepTicks: 65535},
	)
	mustAdd(t, s, walker(1, 2, 6, 0.1, 0))
	var peak fixed.Fine
	for s.Tick() < 130 {
		// A controller sets the velocity every tick, since the ramp pulls a body that is not held.
		if err := s.SetVelocity(1, dynamics.Vec3{X: fine(0.1)}); err != nil {
			t.Fatal(err)
		}
		mustStep(t, s, 1)
		b := body(t, s, 1)
		if s.Tick() < 30 {
			continue
		}
		if b.Shape.Footprint.Max.X > ramp.Footprint.Max.X {
			break
		}
		if want := ramp.HeightUnder(b.Shape.Footprint); b.Z != want {
			t.Fatalf(
				"tick %d: bottom %d, want the ramp's height %d under %v",
				s.Tick(),
				b.Z,
				want,
				b.Shape.Footprint,
			)
		}
		peak = max(peak, b.Z)
	}
	if peak < fixed.FineFromInt(70) {
		t.Fatalf("the body only reached %.1f pixels", float64(peak)/(1<<32))
	}
	// Turn around at the top and walk back down: the bottom follows the ramp and never leaves it.
	for body(t, s, 1).Shape.Footprint.Min.X > ramp.Footprint.Min.X+fixed.FromInt(1) {
		if err := s.SetVelocity(1, dynamics.Vec3{X: fine(-0.1)}); err != nil {
			t.Fatal(err)
		}
		mustStep(t, s, 1)
		b := body(t, s, 1)
		if want := ramp.HeightUnder(b.Shape.Footprint); b.Z != want {
			t.Fatalf(
				"tick %d going down: bottom %d, want %d under %v",
				s.Tick(),
				b.Z,
				want,
				b.Shape.Footprint,
			)
		}
	}
}

func TestABodyThatWalksOffAHighEdgeFalls(t *testing.T) {
	t.Parallel()

	deck := collide.Surface{ID: 1, Footprint: area(5, 5, 9, 8), Low: 40, High: 40}
	s := terrain(t, nil, []collide.Surface{deck}, dynamics.Config{Gravity: fine(-0.5), StepHeight: 8})
	def := walker(1, 5, 6, 0.1, 0)
	def.Shape.Vertical = collide.Interval{Bottom: 40, Top: 72}
	mustAdd(t, s, def)
	var fell bool
	for range 100 {
		mustStep(t, s, 1)
		b := body(t, s, 1)
		fell = fell || (b.Velocity.Z < 0 && b.Z < fixed.FineFromInt(40) && !b.Supported)
	}
	if b := body(t, s, 1); !fell || b.Z != 0 {
		t.Errorf(
			"a 40 pixel drop with a step of 8 must be a fall to the floor: fell=%t z=%d",
			fell,
			b.Z,
		)
	}
}

func TestSteepRampPullsAndShallowRampHolds(t *testing.T) {
	t.Parallel()

	// A ramp of slope 1, so g·s/(1+s²) is a quarter of a pixel per tick squared, which is
	// 1/128 tile per tick squared, and landing friction of 0.25 takes 1/256 tile per tick
	// back, so the speed after n ticks is n/256 tile per tick, uphill being the other way.
	steep := collide.Surface{
		ID:        1,
		Footprint: area(10, 10, 14, 13),
		Kind:      collide.RampPosX,
		Low:       0,
		High:      128,
	}
	shallow := collide.Surface{
		ID:        2,
		Footprint: area(20, 10, 40, 13),
		Kind:      collide.RampPosX,
		Low:       0,
		High:      160,
	}
	s := terrain(
		t,
		nil,
		[]collide.Surface{steep, shallow},
		dynamics.Config{Gravity: fine(-0.5), StepHeight: 8},
	)
	a, b := walker(1, 12, 11, 0, 0), walker(2, 30, 11, 0, 0)
	a.Friction, b.Friction = fine(0.25), fine(0.5)
	// Start both on their ramps, at the height the ramp gives them.
	for _, def := range []*dynamics.BodyDef{&a, &b} {
		surface := steep
		if def.ID == 2 {
			surface = shallow
		}
		def.Shape.Vertical = collide.Interval{
			Bottom: int32(float64(surface.HeightUnder(def.Shape.Footprint)) / (1 << 32)),
			Top:    0,
		}
		def.Shape.Vertical.Top = def.Shape.Vertical.Bottom + 32
	}
	mustAdd(t, s, a, b)
	// Settle: the first ticks put each body exactly on its ramp.
	mustStep(t, s, 2)
	startA, startB := body(t, s, 1).Position.X, body(t, s, 2).Position.X
	mustStep(t, s, 40)
	if got := body(t, s, 1).Position.X; got >= startA-fixed.FineOne/10 {
		t.Errorf("the steep ramp did not pull the body downhill: x %d to %d", startA, got)
	}
	if got := body(t, s, 2).Position.X; got != startB {
		t.Errorf("the shallow ramp moved the body: x %d to %d", startB, got)
	}
	if !body(t, s, 2).Asleep || body(t, s, 1).Asleep {
		t.Errorf(
			"sleep: shallow %t, steep %t, want true and false",
			body(t, s, 2).Asleep,
			body(t, s, 1).Asleep,
		)
	}
}

func TestPullMatchesTheFormulaExactly(t *testing.T) {
	t.Parallel()

	// Slope 1 exactly: 128 pixels over 4 tiles of 32 pixels. g·s/(1+s²) = 0.5/2 = 1/4 pixel per
	// tick², which is 1/128 tile per tick² in the plane. Landing friction is 0.25·0.5/32 = 1/256
	// tile per tick.
	ramp := collide.Surface{
		ID:        1,
		Footprint: area(10, 10, 14, 13),
		Kind:      collide.RampPosX,
		Low:       0,
		High:      128,
	}
	s := terrain(t, nil, []collide.Surface{ramp}, dynamics.Config{Gravity: fine(-0.5), StepHeight: 8})
	def := walker(1, 12, 11, 0, 0)
	def.Friction = fine(0.25)
	def.Shape.Vertical = collide.Interval{Bottom: 96, Top: 128}
	mustAdd(t, s, def)
	mustStep(t, s, 3) // Lands on the ramp and starts to slide.
	v0 := body(t, s, 1).Velocity.X
	mustStep(t, s, 10)
	if d := body(t, s, 1).Velocity.X - v0; d != -10*fixed.FineOne/256 {
		t.Errorf("ten ticks changed vx by %d, want %d", d, -10*fixed.FineOne/256)
	}
}

// stairs builds steps one tile wide that lead away from (20, 20) in the direction (dx, dy),
// with the given tops, and returns the solids.
func stairs(dx, dy int, tops ...int32) []collide.Shape {
	solids := make([]collide.Shape, 0, len(tops))
	for k, top := range tops {
		x, y := 20+dx*(2+k), 20+dy*(2+k)
		solids = append(solids, collide.Shape{
			ID: uint64(
				k + 1,
			),
			Footprint: area(x, y, x+1, y+1),
			Vertical:  collide.Interval{Bottom: 0, Top: top},
		})
	}
	return solids
}

func TestStairsAreClimbedByStepsOfTheStepHeightAndNotByOnePixelMore(t *testing.T) {
	t.Parallel()

	for _, dir := range [][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
		dx, dy := dir[0], dir[1]
		cfg := dynamics.Config{Gravity: fine(-0.5), StepHeight: 8}
		// Each step is 8 pixels higher than the one before, so the whole stair is climbed.
		s := newSpace(t, stairs(dx, dy, 8, 16, 24), cfg)
		mustAdd(t, s, walker(1, 20, 20, 0.1*float64(dx), 0.1*float64(dy)))
		var top fixed.Fine
		for range 60 {
			mustStep(t, s, 1)
			top = max(top, body(t, s, 1).Z)
		}
		if top != fixed.FineFromInt(24) {
			t.Errorf("direction %v: the body reached %.2f pixels, want 24", dir, float64(top)/(1<<32))
		}
		// The second step is one pixel too high: the body stops at its foot, on the first step.
		s = newSpace(t, stairs(dx, dy, 8, 17, 25), cfg)
		mustAdd(t, s, walker(1, 20, 20, 0.1*float64(dx), 0.1*float64(dy)))
		mustStep(t, s, 60)
		b := body(t, s, 1)
		if b.Z != fixed.FineFromInt(8) {
			t.Errorf("direction %v: blocked body at %.2f pixels, want 8", dir, float64(b.Z)/(1<<32))
		}
		if b.Velocity.X != 0 || b.Velocity.Y != 0 {
			t.Errorf("direction %v: blocked body still moves: %+v", dir, b.Velocity)
		}
	}
}

func TestAStairIsWalkedDownWithoutAHop(t *testing.T) {
	t.Parallel()

	// Steps of 8 pixels from 24 down to 0, as a body walks toward lower ground.
	solids := make([]collide.Shape, 0, 3)
	for k, top := range []int32{24, 16, 8} {
		solids = append(solids, collide.Shape{
			ID: uint64(
				k + 1,
			),
			Footprint: area(20+k, 20, 21+k, 21),
			Vertical:  collide.Interval{Bottom: 0, Top: top},
		})
	}
	s := newSpace(t, solids, dynamics.Config{Gravity: fine(-0.5), StepHeight: 8})
	def := walker(1, 20, 20, 0.1, 0)
	def.Shape.Vertical = collide.Interval{Bottom: 24, Top: 56}
	mustAdd(t, s, def)
	for range 60 {
		mustStep(t, s, 1)
		b := body(t, s, 1)
		// The bottom is on a step top the whole way, and never between two of them.
		if h := b.Z; h != 0 && h != fixed.FineFromInt(8) && h != fixed.FineFromInt(16) &&
			h != fixed.FineFromInt(24) {
			t.Fatalf("tick %d: the body is at %.3f pixels, between steps", s.Tick(), float64(h)/(1<<32))
		}
	}
	if b := body(t, s, 1); b.Z != 0 {
		t.Errorf("the body ended at %d, want the floor", b.Z)
	}
}

func TestATallSurfaceStopsABodyAndLetsItSlideAlongItsFoot(t *testing.T) {
	t.Parallel()

	cliff := collide.Surface{ID: 1, Footprint: area(10, 10, 14, 14), Low: 20, High: 20}
	s := terrain(
		t,
		nil,
		[]collide.Surface{cliff},
		dynamics.Config{Gravity: fine(-0.5), StepHeight: 8},
	)
	mustAdd(t, s, walker(1, 11, 7, 0.05, 0.1))
	var slid fixed.Fine
	for range 80 {
		before := body(t, s, 1).Position.X
		mustStep(t, s, 1)
		b := body(t, s, 1)
		if b.Shape.Footprint.Max.Y > cliff.Footprint.Min.Y &&
			b.Shape.Footprint.Min.X < cliff.Footprint.Max.X &&
			b.Shape.Footprint.Max.X > cliff.Footprint.Min.X {
			t.Fatalf(
				"tick %d: the body at %v is inside the cliff %v",
				s.Tick(),
				b.Shape.Footprint,
				cliff.Footprint,
			)
		}
		slid += b.Position.X - before
	}
	b := body(t, s, 1)
	// It stops at the foot with a gap of less than one tick of its motion, 0.1 tile, and slides.
	if gap := cliff.Footprint.Min.Y - b.Shape.Footprint.Max.Y; gap < 0 ||
		gap > fixed.FromInt(1)/10+1 {
		t.Errorf("the gap to the cliff is %d units, want at most a tenth of a tile", gap)
	}
	if slid <= 0 || b.Velocity.Y != 0 || b.Velocity.X == 0 {
		t.Errorf(
			"the body should slide on X and be stopped on Y: slid=%d velocity=%+v",
			slid,
			b.Velocity,
		)
	}
}

func TestAOneWayLedgeIsPassedFromBelowAndStoodOnFromAbove(t *testing.T) {
	t.Parallel()

	ledge := collide.Surface{ID: 1, Footprint: area(10, 10, 14, 14), Low: 40, High: 40, OneWay: true}
	s := terrain(
		t,
		nil,
		[]collide.Surface{ledge},
		dynamics.Config{Gravity: fine(-0.5), StepHeight: 8},
	)
	def := cube(1, 11, 11, 0)
	def.Velocity.Z = fixed.FineFromInt(10)
	mustAdd(t, s, def)
	var apex fixed.Fine
	for range 200 {
		mustStep(t, s, 1)
		apex = max(apex, body(t, s, 1).Z)
	}
	if b := body(
		t,
		s,
		1,
	); apex < fixed.FineFromInt(80) || b.Z != fixed.FineFromInt(40) ||
		!b.Supported {
		t.Fatalf(
			"the body should rise through the ledge and land on it: apex %.1f, z %.2f, supported %t",
			float64(apex)/(1<<32),
			float64(b.Z)/(1<<32),
			b.Supported,
		)
	}
	// Dropping through: the body ignores the ledge for 60 ticks and ends on the floor.
	if err := s.DropThrough(1, 60); err != nil {
		t.Fatal(err)
	}
	mustStep(t, s, 100)
	if b := body(t, s, 1); b.Z != 0 {
		t.Errorf("after DropThrough the body is at %.2f, want the floor", float64(b.Z)/(1<<32))
	}
	if err := s.DropThrough(1, 0); !errors.Is(err, dynamics.ErrInvalid) {
		t.Errorf("DropThrough with no ticks: err = %v", err)
	}
	if err := s.DropThrough(9, 1); !errors.Is(err, dynamics.ErrNotFound) {
		t.Errorf("DropThrough of an unknown body: err = %v", err)
	}
	// A body at the floor walks under the ledge, and the ledge does not block it.
	mustStep(t, s, 1)
	if err := s.SetVelocity(1, dynamics.Vec3{X: fine(0.1)}); err != nil {
		t.Fatal(err)
	}
	mustStep(t, s, 60)
	if b := body(t, s, 1); b.Z != 0 || b.Shape.Footprint.Min.X <= ledge.Footprint.Min.X {
		t.Errorf("the ledge blocked a body walking under it: %v z=%d", b.Shape.Footprint, b.Z)
	}
}

func platform(y int) dynamics.BodyDef {
	return dynamics.BodyDef{
		ID: 1,
		Shape: collide.Shape{
			Footprint: area(10, y, 13, y+3), Vertical: collide.Interval{Bottom: 0, Top: 8},
		},
	}
}

// drive moves a platform around a square of 40 ticks a side, on X and then Y and back.
func drive(tb testing.TB, s *dynamics.Space) {
	tb.Helper()
	v := [4]dynamics.Vec3{{X: fine(0.05)}, {Y: fine(0.05)}, {X: fine(-0.05)}, {Y: fine(-0.05)}}
	if err := s.SetVelocity(1, v[s.Tick()/40%4]); err != nil {
		tb.Fatal(err)
	}
}

func TestAPlatformCarriesAStackOfThree(t *testing.T) {
	t.Parallel()

	s := newSpace(t, nil, dynamics.Config{Gravity: fine(-0.5)})
	mustAdd(t, s, platform(10))
	for i := range 3 {
		def := cube(uint64(i+2), 11, 11, 8+int32(i)*32)
		mustAdd(t, s, def)
	}
	start := body(t, s, 1)
	var offsets [3]fixed.FineVec2
	for i := range 3 {
		b := body(t, s, uint64(i+2))
		offsets[i] = fixed.FineVec2{
			X: b.Position.X - start.Position.X,
			Y: b.Position.Y - start.Position.Y,
		}
	}
	for range 640 {
		drive(t, s)
		mustStep(t, s, 1)
		p := body(t, s, 1)
		for i := range 3 {
			b := body(t, s, uint64(i+2))
			got := fixed.FineVec2{X: b.Position.X - p.Position.X, Y: b.Position.Y - p.Position.Y}
			if got != offsets[i] || b.Z != fixed.FineFromInt(8+i*32) {
				t.Fatalf(
					"tick %d: rider %d offset %+v z=%d, want %+v z=%d",
					s.Tick(),
					i+2,
					got,
					b.Z,
					offsets[i],
					fixed.FineFromInt(8+i*32),
				)
			}
		}
	}
	// A closed path of four legs of 40 ticks brings the platform back.
	if p := body(t, s, 1); p.Position != start.Position {
		t.Errorf("the platform ended at %+v, want %+v", p.Position, start.Position)
	}
}

func TestALiftCarriesItsRidersUpAndDown(t *testing.T) {
	t.Parallel()

	// With a step height, a rider on a platform whose top is within a step of the floor
	// must not follow the floor down into the platform.
	for _, step := range []int32{0, 8} {
		testLift(t, step)
	}
}

func testLift(t *testing.T, step int32) {
	t.Helper()
	s := newSpace(t, nil, dynamics.Config{Gravity: fine(-0.5), StepHeight: step})
	mustAdd(t, s, platform(10), cube(2, 11, 11, 8))
	for tick := range 120 {
		vz := fixed.FineOne
		if tick >= 60 {
			vz = -fixed.FineOne
		}
		if err := s.SetVelocity(1, dynamics.Vec3{Z: vz}); err != nil {
			t.Fatal(err)
		}
		mustStep(t, s, 1)
		p, r := body(t, s, 1), body(t, s, 2)
		if r.Z != p.Z+fixed.FineFromInt(8) {
			t.Fatalf(
				"tick %d: the rider is at %d and the platform's top at %d",
				s.Tick(),
				r.Z,
				p.Z+fixed.FineFromInt(8),
			)
		}
	}
}

func TestAPlatformDoesNotCarryARiderIntoAWall(t *testing.T) {
	t.Parallel()

	wall := collide.Shape{
		ID:        1,
		Footprint: area(16, 0, 17, side),
		Vertical:  collide.Interval{Bottom: 0, Top: 64},
	}
	s := newSpace(t, []collide.Shape{wall}, dynamics.Config{Gravity: fine(-0.5)})
	mustAdd(t, s, platform(10), cube(2, 12, 11, 8))
	if err := s.SetVelocity(1, dynamics.Vec3{X: fine(0.1)}); err != nil {
		t.Fatal(err)
	}
	mustStep(t, s, 100)
	r := body(t, s, 2)
	if r.Shape.Footprint.Max.X > wall.Footprint.Min.X {
		t.Errorf("the rider is in the wall: %v", r.Shape.Footprint)
	}
}

func TestACarriedSleeperWakes(t *testing.T) {
	t.Parallel()

	s := newSpace(t, nil, dynamics.Config{Gravity: fine(-0.5)})
	mustAdd(t, s, platform(10), cube(2, 11, 11, 8))
	mustStep(t, s, 60)
	if !body(t, s, 2).Asleep {
		t.Fatal("the rider did not fall asleep on the platform")
	}
	if err := s.SetVelocity(1, dynamics.Vec3{X: fine(0.05)}); err != nil {
		t.Fatal(err)
	}
	before := body(t, s, 2).Position.X
	mustStep(t, s, 10)
	if r := body(t, s, 2); r.Asleep || r.Position.X <= before {
		t.Errorf(
			"the rider should be awake and carried: asleep=%t x %d to %d",
			r.Asleep,
			before,
			r.Position.X,
		)
	}
}

// terraceScene builds a scene with a ramp, a stair, a one-way ledge, a platform, and balls.
func terraceScene(tb testing.TB, order func([]dynamics.BodyDef)) *dynamics.Space {
	tb.Helper()
	solids := stairs(1, 0, 8, 16, 24)
	surfaces := []collide.Surface{
		{ID: 1, Footprint: area(2, 2, 8, 5), Kind: collide.RampPosY, Low: 0, High: 24},
		{ID: 2, Footprint: area(28, 28, 34, 34), Low: 32, High: 32, OneWay: true},
	}
	s := terrain(
		tb,
		solids,
		surfaces,
		dynamics.Config{Gravity: fine(-0.5), StepHeight: 8, Substeps: 2},
	)
	defs := make([]dynamics.BodyDef, 0, 15)
	defs = append(defs, platform(30), cube(2, 11, 31, 8), cube(3, 11, 31, 40))
	for i := range 12 {
		def := walker(uint64(4+i), 3+i%5, 3+i/5, 0.02*float64(i%3-1), 0.03)
		def.Restitution, def.Friction = fine(0.3), fine(0.3)
		defs = append(defs, def)
	}
	order(defs)
	for _, def := range defs {
		if err := s.Add(def); err != nil {
			tb.Fatal(err)
		}
	}
	return s
}

func TestTerraceHashIsIndependentOfOrderAndSurvivesRestoreDuringARide(t *testing.T) {
	t.Parallel()

	forward := terraceScene(t, func([]dynamics.BodyDef) {})
	reversed := terraceScene(t, func(d []dynamics.BodyDef) { slices.Reverse(d) })
	var snapshot []byte
	for range 200 {
		drive(t, forward)
		drive(t, reversed)
		mustStep(t, forward, 1)
		mustStep(t, reversed, 1)
		if forward.Hash() != reversed.Hash() {
			t.Fatalf("tick %d: insertion order changed the hash", forward.Tick())
		}
		if forward.Tick() == 90 { // Mid-ride, with the platform moving along Y.
			snapshot = forward.AppendState(nil)
		}
	}
	clone := terraceScene(t, func([]dynamics.BodyDef) {})
	if err := clone.Restore(snapshot); err != nil {
		t.Fatal(err)
	}
	for clone.Tick() < 200 {
		drive(t, clone)
		mustStep(t, clone, 1)
	}
	if clone.Hash() != forward.Hash() {
		t.Error("a snapshot restored during a ride stepped on to another state")
	}
	// A snapshot of version 1 is refused.
	old := slices.Clone(snapshot)
	old[4] = 1
	if err := clone.Restore(old); !errors.Is(err, dynamics.ErrInvalid) {
		t.Errorf("version 1: err = %v, want ErrInvalid", err)
	}
}

func TestWarmTerrainStepAllocatesNothing(t *testing.T) {
	s := terraceScene(t, func([]dynamics.BodyDef) {})
	for range 100 {
		drive(t, s)
		mustStep(t, s, 1)
	}
	if n := testing.AllocsPerRun(20, func() { _ = s.Step() }); n != 0 {
		t.Errorf("Step with ground allocates %v times", n)
	}
}

func TestNewSpaceRefusesAGroundOfAnotherSize(t *testing.T) {
	t.Parallel()

	world, _ := collide.New(8, 8, nil, nil)
	ground, _ := collide.NewGround(9, 8, nil)
	if _, err := dynamics.NewSpace(
		world,
		ground,
		dynamics.Config{},
	); !errors.Is(
		err,
		dynamics.ErrInvalid,
	) {
		t.Errorf("err = %v, want ErrInvalid", err)
	}
	if _, err := dynamics.NewSpace(
		world,
		nil,
		dynamics.Config{StepHeight: -1},
	); !errors.Is(
		err,
		dynamics.ErrInvalid,
	) {
		t.Errorf("negative step height: err = %v", err)
	}
}
