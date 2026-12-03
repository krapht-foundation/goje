package dynamics_test

import (
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/krapht-foundation/goje/engine/collide"
	"github.com/krapht-foundation/goje/engine/dynamics"
	"github.com/krapht-foundation/goje/engine/fixed"
)

const side = 40 // The board is side by side tiles.

// area returns the rectangle with the given corners, in tiles.
func area(x0, y0, x1, y1 int) fixed.Rect {
	return fixed.Rect{
		Min: fixed.Vec2{X: fixed.FromInt(x0), Y: fixed.FromInt(y0)},
		Max: fixed.Vec2{X: fixed.FromInt(x1), Y: fixed.FromInt(y1)},
	}
}

func fine(f float64) fixed.Fine { return fixed.Fine(math.Round(f * (1 << 32))) }

func newSpace(tb testing.TB, solids []collide.Shape, cfg dynamics.Config) *dynamics.Space {
	tb.Helper()
	world, err := collide.New(side, side, solids, nil)
	if err != nil {
		tb.Fatal(err)
	}
	space, err := dynamics.NewSpace(world, nil, cfg)
	if err != nil {
		tb.Fatal(err)
	}
	return space
}

// cube is a body one tile wide and 32 pixels tall with its corner at x, y tiles and its
// bottom at z pixels.
func cube(id uint64, x, y int, z int32) dynamics.BodyDef {
	return dynamics.BodyDef{
		ID: id,
		Shape: collide.Shape{
			Footprint: area(x, y, x+1, y+1),
			Vertical:  collide.Interval{Bottom: z, Top: z + 32},
		},
		Mass:     fixed.FineOne,
		Friction: fine(0.5),
	}
}

func mustAdd(tb testing.TB, s *dynamics.Space, defs ...dynamics.BodyDef) {
	tb.Helper()
	for _, d := range defs {
		if err := s.Add(d); err != nil {
			tb.Fatalf("Add(%d): %v", d.ID, err)
		}
	}
}

func mustStep(tb testing.TB, s *dynamics.Space, n int) {
	tb.Helper()
	for range n {
		if err := s.Step(); err != nil {
			tb.Fatalf("Step %d: %v", s.Tick(), err)
		}
	}
}

func body(tb testing.TB, s *dynamics.Space, id uint64) dynamics.Body {
	tb.Helper()
	b, ok := s.Body(id)
	if !ok {
		tb.Fatalf("body %d missing", id)
	}
	return b
}

func TestGravityIsOneSemiImplicitEulerStep(t *testing.T) {
	t.Parallel()

	s := newSpace(t, nil, dynamics.Config{Gravity: fine(-0.5)})
	mustAdd(t, s, cube(1, 10, 10, 100))
	mustStep(t, s, 1)
	b := body(t, s, 1)
	if b.Velocity.Z != fine(-0.5) || b.Z != fixed.FineFromInt(100)+fine(-0.5) {
		t.Errorf("after one tick: vz=%d z=%d", b.Velocity.Z, b.Z)
	}
	if b.Shape.Vertical.Bottom != 99 {
		t.Errorf("collide sees bottom %d, want the floor of 99.5", b.Shape.Vertical.Bottom)
	}
}

func TestDampingReachesZeroWhereRoundingToNearestStalls(t *testing.T) {
	t.Parallel()

	s := newSpace(t, nil, dynamics.Config{SleepTicks: 65535})
	def := cube(1, 10, 10, 0)
	def.Velocity.X, def.Damping = fixed.FineOne/4, fine(0.5)
	mustAdd(t, s, def)
	ticks := 0
	for ; body(t, s, 1).Velocity.X != 0; ticks++ {
		if ticks > 64 {
			t.Fatal("velocity never reached zero")
		}
		mustStep(t, s, 1)
	}
	// Halving 2^30 raw units takes 31 ticks to reach 0 when each product is truncated.
	if ticks != 31 {
		t.Errorf("reached zero after %d ticks, want 31", ticks)
	}
	// The same recurrence with Fine.Mul, which rounds to nearest, stalls at one unit.
	v := fixed.FineOne / 4
	for range 64 {
		v = v.Mul(fine(0.5))
	}
	if v == 0 {
		t.Error("the rounding reference no longer stalls, so this test proves nothing")
	}
}

func TestBounceNeedsMoreThanTheRestSpeed(t *testing.T) {
	t.Parallel()

	// RestSpeed is 1/64 tile per tick, which is half a pixel per tick at 32 pixels per tile.
	for name, test := range map[string]struct {
		closing fixed.Fine
		bounces bool
	}{
		"at the rest speed":    {fine(0.5), false},
		"just above it":        {fine(0.5) + 64, true},
		"well above the speed": {fixed.FineFromInt(4), true},
	} {
		s := newSpace(t, nil, dynamics.Config{})
		def := cube(1, 10, 10, 0)
		def.Restitution, def.Velocity.Z = fine(0.5), -test.closing
		mustAdd(t, s, def)
		mustStep(t, s, 1)
		b := body(t, s, 1)
		if (b.Velocity.Z > 0) != test.bounces || b.Z != 0 {
			t.Errorf("%s: vz=%d z=%d, want a bounce: %t", name, b.Velocity.Z, b.Z, test.bounces)
		}
		if test.bounces && b.Velocity.Z != test.closing.Mul(fine(0.5)) {
			t.Errorf(
				"%s: vz=%d, want half the closing speed %d",
				name,
				b.Velocity.Z,
				test.closing.Mul(fine(0.5)),
			)
		}
	}
}

func TestFrictionStopsASlideOnTheTickTheFormulaGives(t *testing.T) {
	t.Parallel()

	// With gravity of one pixel per tick² a landing closes at 1 px, or 1/32 tile, per tick,
	// so a friction of 0.5 takes 1/64 tile per tick off the slide.
	s := newSpace(t, nil, dynamics.Config{Gravity: -fixed.FineOne, SleepTicks: 65535})
	def := cube(1, 10, 10, 0)
	def.Velocity.X = 7 * fixed.FineOne / 64
	mustAdd(t, s, def)
	for tick := 1; tick <= 7; tick++ {
		mustStep(t, s, 1)
		want := fixed.Fine(7-tick) * fixed.FineOne / 64
		if got := body(t, s, 1).Velocity.X; got != want {
			t.Fatalf("tick %d: vx=%d, want %d", tick, got, want)
		}
	}
}

func TestABodyAtRestSleepsOnTheThirtiethTickAndWakesOnAnImpulse(t *testing.T) {
	t.Parallel()

	s := newSpace(t, nil, dynamics.Config{Gravity: -fixed.FineOne})
	mustAdd(t, s, cube(1, 10, 10, 0))
	mustStep(t, s, 29)
	if body(t, s, 1).Asleep {
		t.Fatal("asleep after 29 calm ticks")
	}
	mustStep(t, s, 1)
	if !body(t, s, 1).Asleep {
		t.Fatal("awake after 30 calm ticks")
	}
	if err := s.ApplyImpulse(1, dynamics.Vec3{X: fixed.FineOne}); err != nil {
		t.Fatal(err)
	}
	if b := body(t, s, 1); b.Asleep || b.Velocity.X != fixed.FineOne {
		t.Errorf("after the impulse: asleep=%t vx=%d", b.Asleep, b.Velocity.X)
	}
}

func TestABodyDoesNotTunnelThroughAWall(t *testing.T) {
	t.Parallel()

	wall := collide.Shape{
		ID:        1,
		Footprint: area(20, 0, 21, side),
		Vertical:  collide.Interval{Bottom: 0, Top: 64},
	}
	s := newSpace(t, []collide.Shape{wall}, dynamics.Config{})
	def := cube(1, 2, 10, 0)
	def.Velocity.X = fixed.FineFromInt(50) // Faster than the wall is thick, many times over.
	mustAdd(t, s, def)
	mustStep(t, s, 3)
	b := body(t, s, 1)
	if b.Shape.Footprint.Max.X > wall.Footprint.Min.X || b.Velocity.X != 0 {
		t.Errorf("body at %v with vx=%d, want it stopped at the wall", b.Shape.Footprint, b.Velocity.X)
	}
}

func TestElasticHeadOnCollisionKeepsMomentum(t *testing.T) {
	t.Parallel()

	s := newSpace(t, nil, dynamics.Config{})
	a, b := cube(1, 10, 10, 0), cube(2, 15, 10, 0)
	a.Velocity.X, b.Velocity.X = fine(0.4), fine(-0.1)
	a.Restitution, b.Restitution = fixed.FineOne, fixed.FineOne
	a.Friction, b.Friction = 0, 0
	mustAdd(t, s, a, b)
	mustStep(t, s, 40)
	va, vb := body(t, s, 1).Velocity.X, body(t, s, 2).Velocity.X
	if diff := (va + vb) - (fine(0.4) + fine(-0.1)); diff < -fixed.FineOne/256 ||
		diff > fixed.FineOne/256 {
		t.Errorf("momentum changed by %d raw units: %d and %d", diff, va, vb)
	}
	if va >= vb {
		t.Errorf("the bodies did not bounce apart: %d, %d", va, vb)
	}
}

// reference integrates a ball dropped on the floor in floating point with the same
// semi-implicit scheme and returns the apex of each bounce.
func reference(height, gravity, e float64, bounces int) []float64 {
	var apexes []float64
	z, v, apex := height, 0.0, height
	for len(apexes) < bounces {
		v += gravity
		z += v
		apex = max(apex, z)
		if z < 0 {
			z, v = 0, -v*e
			apexes, apex = append(apexes, apex), 0
		}
	}
	return apexes
}

func TestBouncingBallFollowsAFloatingPointReference(t *testing.T) {
	t.Parallel()

	s := newSpace(t, nil, dynamics.Config{Gravity: fine(-0.5)})
	def := cube(1, 10, 10, 200)
	def.Restitution = fine(0.8)
	mustAdd(t, s, def)
	want := reference(200, -0.5, 0.8, 6)
	var got []float64
	apex, rising := 0.0, false
	for len(got) < 5 {
		mustStep(t, s, 1)
		b := body(t, s, 1)
		z := float64(b.Z) / (1 << 32)
		apex = max(apex, z)
		if b.Z == 0 && b.Velocity.Z > 0 {
			rising, apex = true, 0
		}
		if rising && b.Velocity.Z <= 0 {
			got, apex, rising = append(got, apex), 0, false
		}
		if s.Tick() > 5000 {
			t.Fatalf("only %d bounces", len(got))
		}
	}
	// The reference lists the drop height first, and got starts with the first bounce.
	for i := range got {
		if w := want[i+1]; math.Abs(got[i]-w)/w > 0.02 {
			t.Errorf("bounce %d apex %.3f, reference %.3f", i+1, got[i], want[i+1])
		}
	}
}

func TestStacksStandAndDoNotCreep(t *testing.T) {
	t.Parallel()

	for _, iterations := range []int{2, 4, 8, 16} {
		for n := 1; n <= 12; n++ {
			s := newSpace(t, nil, dynamics.Config{Gravity: fine(-0.5), Iterations: iterations})
			for i := range n {
				mustAdd(t, s, cube(uint64(i+1), 10, 10, int32(i)*32))
			}
			mustStep(t, s, 600)
			top := body(t, s, uint64(n))
			drift := fixed.FineFromInt((n-1)*32) - top.Z
			if drift < -fixed.FineOne || drift > fixed.FineOne {
				t.Errorf(
					"%d bodies at %d iterations: the top is off by %.2f px",
					n,
					iterations,
					float64(drift)/(1<<32),
				)
			}
		}
	}
}

// scatter builds a scene of mixed bodies in a walled board from a seed.
func scatter(tb testing.TB, seed uint64, n int, order func([]dynamics.BodyDef)) *dynamics.Space {
	tb.Helper()
	rng := rand.New(rand.NewPCG(seed, 1))
	solids := make([]collide.Shape, 0, 6)
	for i := range 6 {
		x, y := 4+rng.IntN(side-12), 4+rng.IntN(side-12)
		solids = append(solids, collide.Shape{
			ID: uint64(i + 1), Footprint: area(x, y, x+2+rng.IntN(4), y+1+rng.IntN(3)),
			Vertical: collide.Interval{Bottom: 0, Top: int32(16 + rng.IntN(48))},
		})
	}
	s := newSpace(tb, solids, dynamics.Config{Gravity: fine(-0.25), Substeps: 2})
	defs := make([]dynamics.BodyDef, 0, n)
	for i := range n {
		def := cube(uint64(i+1), 0, 0, 0)
		x, y := rng.IntN(side-2), rng.IntN(side-2)
		def.Shape.Footprint = area(x, y, x+1, y+1)
		switch rng.IntN(3) {
		case 1:
			def.Shape.Kind = collide.Circle
		case 2:
			def.Shape.Kind = collide.Capsule
			def.Shape.Footprint = area(x, y, x+1, y+2)
		}
		def.Shape.Vertical = collide.Interval{Bottom: int32(rng.IntN(120)), Top: 0}
		def.Shape.Vertical.Top = def.Shape.Vertical.Bottom + 24
		def.Velocity = dynamics.Vec3{X: fine(rng.Float64()*2 - 1), Y: fine(rng.Float64()*2 - 1)}
		def.Restitution, def.Damping = fine(rng.Float64()*0.8), fine(0.01)
		defs = append(defs, def)
	}
	order(defs)
	for _, def := range defs {
		// Bodies that start inside a solid are not part of the scene.
		if err := s.Add(def); err != nil && !errors.Is(err, dynamics.ErrEmbedded) {
			tb.Fatal(err)
		}
	}
	return s
}

func TestRandomScenesKeepTheirInvariants(t *testing.T) {
	t.Parallel()

	for seed := uint64(1); seed <= 3; seed++ {
		s := scatter(t, seed, 256, func([]dynamics.BodyDef) {})
		for tick := range 3000 {
			if err := s.Step(); err != nil {
				t.Fatalf("seed %d tick %d: %v", seed, tick, err)
			}
			for id := uint64(1); id <= 256; id++ {
				b, ok := s.Body(id)
				if !ok {
					continue
				}
				f := b.Shape.Footprint
				if f.Min.X < 0 || f.Min.Y < 0 || f.Max.X > fixed.FromInt(side) ||
					f.Max.Y > fixed.FromInt(side) {
					t.Fatalf("seed %d tick %d: body %d left the board: %v", seed, tick, id, f)
				}
				if b.Z < 0 {
					t.Fatalf("seed %d tick %d: body %d below the floor: %d", seed, tick, id, b.Z)
				}
			}
		}
	}
}

func TestHashIsIndependentOfInsertionOrderAndSurvivesRestore(t *testing.T) {
	t.Parallel()

	forward := scatter(t, 3, 100, func([]dynamics.BodyDef) {})
	reversed := scatter(t, 3, 100, func(d []dynamics.BodyDef) { slices.Reverse(d) })
	if forward.Hash() != reversed.Hash() {
		t.Fatal("insertion order changed the hash")
	}
	var snapshots [][]byte
	var hashes []uint64
	for range 120 {
		mustStep(t, forward, 1)
		mustStep(t, reversed, 1)
		if forward.Hash() != reversed.Hash() {
			t.Fatalf("tick %d: hashes differ", forward.Tick())
		}
		if forward.Tick()%30 == 0 {
			snapshots = append(snapshots, forward.AppendState(nil))
			hashes = append(hashes, forward.Hash())
		}
	}
	// Restoring any snapshot and stepping on reaches the same final state.
	final := forward.Hash()
	for i, snap := range snapshots {
		clone := scatter(t, 3, 10, func([]dynamics.BodyDef) {})
		if err := clone.Restore(snap); err != nil {
			t.Fatalf("snapshot %d: %v", i, err)
		}
		if clone.Hash() != hashes[i] {
			t.Fatalf("snapshot %d: restored hash differs", i)
		}
		mustStep(t, clone, 120-(i+1)*30)
		if clone.Hash() != final {
			t.Errorf("snapshot %d: stepping on reached another state", i)
		}
	}
}

func TestRestoreRefusesBadStateAndChangesNothing(t *testing.T) {
	t.Parallel()

	s := scatter(t, 4, 20, func([]dynamics.BodyDef) {})
	mustStep(t, s, 10)
	good := s.AppendState(nil)
	before := s.Hash()
	mutate := func(f func([]byte) []byte) []byte { return f(slices.Clone(good)) }
	for name, data := range map[string][]byte{
		"empty":              nil,
		"truncated":          good[:len(good)-1],
		"trailing":           append(slices.Clone(good), 0),
		"bad magic":          mutate(func(b []byte) []byte { b[0] = 'X'; return b }),
		"bad version":        mutate(func(b []byte) []byte { b[4] = 9; return b }),
		"other config":       mutate(func(b []byte) []byte { b[6] ^= 1; return b }),
		"bad sleep flag":     mutate(func(b []byte) []byte { b[len(b)-4] = 2; return b }),
		"bad supported flag": mutate(func(b []byte) []byte { b[len(b)-3] = 2; return b }),
		"count too large":    mutate(func(b []byte) []byte { b[66] = 0xff; return b }),
		"zeroed first ID":    mutate(func(b []byte) []byte { clear(b[82:90]); return b }),
		"descending IDs":     mutate(func(b []byte) []byte { b[82] = 0xff; return b }),
	} {
		if err := s.Restore(
			data,
		); !errors.Is(err, dynamics.ErrInvalid) && !errors.Is(err, dynamics.ErrOutside) &&
			!errors.Is(err, dynamics.ErrEmbedded) {
			t.Errorf("%s: err = %v", name, err)
		}
		if s.Hash() != before {
			t.Fatalf("%s: a refused restore changed the space", name)
		}
	}
}

func TestWarmStepAllocatesNothing(t *testing.T) {
	s := scatter(t, 5, 200, func([]dynamics.BodyDef) {})
	mustStep(t, s, 50)
	buf := s.AppendState(nil)
	for name, f := range map[string]func(){
		"Step":        func() { _ = s.Step() },
		"Hash":        func() { _ = s.Hash() },
		"AppendState": func() { buf = s.AppendState(buf[:0]) },
		"Events":      func() { _ = s.Events() },
		"ApplyForce":  func() { _ = s.ApplyForce(1, dynamics.Vec3{X: 1}) },
	} {
		if n := testing.AllocsPerRun(20, f); n != 0 {
			t.Errorf("%s allocates %v times", name, n)
		}
	}
}

func TestAddRefusesWhatCannotBeKept(t *testing.T) {
	t.Parallel()

	wall := collide.Shape{
		ID:        1,
		Footprint: area(5, 5, 8, 8),
		Vertical:  collide.Interval{Bottom: 0, Top: 64},
	}
	s := newSpace(t, []collide.Shape{wall}, dynamics.Config{})
	mustAdd(t, s, cube(1, 1, 1, 0))
	bad := cube(0, 1, 1, 0)
	huge := cube(9, 1, 1, 0)
	huge.Mass = fixed.FineFromInt(1 << 20)
	for name, test := range map[string]struct {
		def  dynamics.BodyDef
		want error
	}{
		"zero ID":       {bad, dynamics.ErrInvalid},
		"duplicate ID":  {cube(1, 3, 3, 0), dynamics.ErrInvalid},
		"too heavy":     {huge, dynamics.ErrInvalid},
		"outside":       {cube(2, side, 1, 0), dynamics.ErrOutside},
		"inside a wall": {cube(3, 6, 6, 10), dynamics.ErrEmbedded},
	} {
		if err := s.Add(test.def); !errors.Is(err, test.want) {
			t.Errorf("%s: err = %v, want %v", name, err, test.want)
		}
	}
	if s.Len() != 1 {
		t.Errorf("Len = %d after refused adds", s.Len())
	}
	_ = fmt.Sprint
}

func TestDroppedStackSettles(t *testing.T) {
	t.Parallel()

	// Bodies spaced 10 pixels apart fall onto the floor and each other.
	s := newSpace(t, nil, dynamics.Config{Gravity: fine(-0.5)})
	for i := range 8 {
		mustAdd(t, s, cube(uint64(i+1), 10, 10, int32(i)*42))
	}
	mustStep(t, s, 600)
	for i := range 8 {
		b := body(t, s, uint64(i+1))
		if d := b.Z - fixed.FineFromInt(i*32); d < -fixed.FineFromInt(1) || d > fixed.FineFromInt(1) {
			t.Errorf("body %d rests at %.2f, want %d", i+1, float64(b.Z)/(1<<32), i*32)
		}
	}
}

func TestEnergyDoesNotGrowInAnElasticScene(t *testing.T) {
	t.Parallel()

	rng := rand.New(rand.NewPCG(8, 9))
	s := newSpace(t, nil, dynamics.Config{Substeps: 2})
	for i := range 40 {
		def := cube(uint64(i+1), 2+(i%8)*4, 2+(i/8)*4, 0)
		def.Velocity = dynamics.Vec3{X: fine(rng.Float64() - 0.5), Y: fine(rng.Float64() - 0.5)}
		def.Restitution, def.Friction = fixed.FineOne, 0
		mustAdd(t, s, def)
	}
	energy := func() float64 {
		var sum float64
		for i := range 40 {
			v := body(t, s, uint64(i+1)).Velocity
			x, y := float64(v.X)/(1<<32), float64(v.Y)/(1<<32)
			sum += x*x + y*y
		}
		return sum
	}
	start := energy()
	for range 400 {
		mustStep(t, s, 1)
		if e := energy(); e > start*1.05 {
			t.Fatalf("tick %d: energy %.4f exceeds the start %.4f by more than 5%%", s.Tick(), e, start)
		}
	}
}

func TestRemovingASupportWakesWhatRestedOnIt(t *testing.T) {
	t.Parallel()

	s := newSpace(t, nil, dynamics.Config{Gravity: -fixed.FineOne})
	mustAdd(t, s, cube(1, 10, 10, 0), cube(2, 10, 10, 32), cube(3, 20, 20, 0))
	mustStep(t, s, 60)
	if !body(t, s, 2).Asleep || !body(t, s, 3).Asleep {
		t.Fatal("the bodies did not fall asleep")
	}
	if !s.Remove(1) {
		t.Fatal("Remove(1) found no body")
	}
	if body(t, s, 2).Asleep || !body(t, s, 3).Asleep {
		t.Error("removing the support must wake the body above it and nothing else")
	}
	mustStep(t, s, 10)
	if b := body(t, s, 2); b.Z != 0 {
		t.Errorf("the body above did not fall to the floor: z=%d", b.Z)
	}
}
