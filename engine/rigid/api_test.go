package rigid

import (
	"errors"
	"math"
	"testing"

	"github.com/krapht-foundation/goje/engine/fixed"
)

func TestAddRejectsInvalidDefs(t *testing.T) {
	ok := Def{Shape: Box, Half: vec(fi(8), fi(8)), Density: wood}
	huge := fixed.Fine(math.MaxInt64)
	for _, tc := range []struct {
		name string
		edit func(*Def)
		want error
	}{
		{"unknown shape", func(d *Def) { d.Shape = 9 }, ErrShape},
		{"zero half width", func(d *Def) { d.Half.X = 0 }, ErrShape},
		{"negative half height", func(d *Def) { d.Half.Y = -fi(1) }, ErrShape},
		{"tiny half width", func(d *Def) { d.Half.X = 1 }, ErrShape},
		{"huge half width", func(d *Def) { d.Half.X = huge }, ErrShape},
		{"zero radius", func(d *Def) { d.Shape, d.Radius = Circle, 0 }, ErrShape},
		{"negative radius", func(d *Def) { d.Shape, d.Radius = Circle, -fi(3) }, ErrShape},
		{"minimum fine radius", func(d *Def) { d.Shape, d.Radius = Circle, fixed.Fine(math.MinInt64) }, ErrShape},
		{"negative density", func(d *Def) { d.Density = -wood }, ErrDensity},
		{"density that rounds the mass away", func(d *Def) { d.Density = 1 }, ErrDensity},
		{"density that overflows the mass", func(d *Def) { d.Density = fi(1000000) }, ErrDensity},
		{"a box too big to carry a moment of inertia", func(d *Def) { d.Half = vec(fi(1<<20), fi(1<<20)) }, ErrDensity},
		{"position beyond the world", func(d *Def) { d.Pos.X = fi(1 << 25) }, ErrRange},
		{"position at the minimum", func(d *Def) { d.Pos.Y = fixed.Fine(math.MinInt64) }, ErrRange},
		{"speed beyond the limit", func(d *Def) { d.Vel.Y = -fi(1 << 17) }, ErrRange},
		{"spin beyond the limit", func(d *Def) { d.Spin = fi(1 << 13) }, ErrRange},
		{"negative friction", func(d *Def) { d.Friction = -1 }, ErrRange},
		{"restitution above one", func(d *Def) { d.Restitution = fixed.FineOne + 1 }, ErrRange},
	} {
		w := New(Config{MaxBodies: 4})
		d := ok
		tc.edit(&d)
		id, err := w.Add(d)
		if !errors.Is(err, tc.want) || id != None {
			t.Errorf("%s: Add returned (%d, %v), want (None, %v)", tc.name, id, err, tc.want)
		}
		if w.State(0).Alive {
			t.Errorf("%s: a rejected Add left a body behind", tc.name)
		}
	}
	// The limits themselves are valid.
	w := New(Config{MaxBodies: 4})
	for _, d := range []Def{
		{Shape: Box, Half: vec(fi(1<<20), ratio(1, 256))}, // Static, so no mass limit.
		{Shape: Circle, Radius: ratio(1, 256), Pos: vec(fi(1<<24), -fi(1<<24)), Vel: vec(fi(1<<16), -fi(1<<16)), Spin: fi(1 << 12), Density: fi(1 << 12)},
		{Shape: Box, Half: vec(fi(8), fi(8)), Angle: fixed.Fine(math.MaxInt64), Density: wood, Restitution: fixed.FineOne, Friction: fi(1 << 10)},
	} {
		if _, err := w.Add(d); err != nil {
			t.Errorf("Add(%+v) at a limit: %v", d, err)
		}
	}
	if s := w.State(2); s.Angle < -fixed.FinePi || s.Angle >= fixed.FinePi {
		t.Errorf("a huge angle was stored as %v, want it in [-π, π)", s.Angle)
	}
}

func TestAddFillsAndReusesTheLowestSlot(t *testing.T) {
	w := New(Config{MaxBodies: 3})
	ids := make([]ID, 3)
	for k := range ids {
		ids[k] = addBox(t, w, fi(40*k), fi(8), fi(8), fi(8))
	}
	if ids[0] != 0 || ids[1] != 1 || ids[2] != 2 {
		t.Fatalf("IDs %v, want 0, 1, 2", ids)
	}
	if _, err := w.Add(Def{Shape: Circle, Radius: fi(1), Density: wood}); !errors.Is(err, ErrFull) {
		t.Fatalf("Add to a full world returned %v, want ErrFull", err)
	}
	w.Remove(1)
	w.Remove(1) // A second Remove does nothing.
	if s := w.State(1); s.Alive {
		t.Error("a removed body is alive")
	}
	again, err := w.Add(Def{Shape: Circle, Radius: fi(1), Density: wood, Tag: 77})
	if err != nil || again != 1 {
		t.Fatalf("Add after Remove returned (%d, %v), want slot 1", again, err)
	}
	if s := w.State(1); !s.Alive || s.Shape != Circle || s.Tag != 77 {
		t.Errorf("the reused slot holds %+v", s)
	}
	run(w, 5)
}

func TestUnknownIDsAreIgnored(t *testing.T) {
	w := newWorld(t)
	h := w.Hash()
	for _, id := range []ID{None, -7, 1, 255, 256, 1 << 30, math.MaxInt32, math.MinInt32} {
		w.Remove(id)
		w.Wake(id)
		w.SetVelocity(id, vec(fi(1), fi(1)))
		w.SetPosition(id, vec(fi(1), fi(1)))
		w.ApplyImpulse(id, vec(fi(1), fi(1)), Vec{})
		if s := w.State(id); s != (State{}) {
			t.Errorf("State(%d) = %+v, want the zero State", id, s)
		}
	}
	if w.PointQuery(vec(fi(1<<30), 0)) != None {
		t.Error("PointQuery found a body far outside the world")
	}
	if w.Hash() != h {
		t.Error("an unknown ID changed the world")
	}
	// A static body ignores the calls that would move it.
	w.SetVelocity(0, vec(fi(5), 0))
	w.ApplyImpulse(0, vec(fi(5), 0), Vec{})
	run(w, 10)
	if s := w.State(0); s.Vel != (Vec{}) || s.Pos.X != 0 {
		t.Errorf("a static body moved: %+v", s)
	}
}

func TestApplyImpulse(t *testing.T) {
	w := New(Config{})
	id := mustAdd(t, w, Def{Shape: Box, Half: vec(fi(8), fi(4)), Pos: vec(0, fi(100)), Density: wood})
	m := fl(w.State(id).Mass)
	// Through the center: the velocity changes by J÷m and the spin does not.
	w.ApplyImpulse(id, vec(fi(2), fi(-1)), w.State(id).Pos)
	s := w.State(id)
	if !near(fl(s.Vel.X), 2/m, 0.001) || !near(fl(s.Vel.Y), -1/m, 0.001) || s.Spin != 0 {
		t.Errorf(
			"velocity (%.4f, %.4f) spin %v, want (%.4f, %.4f) and 0",
			fl(s.Vel.X),
			fl(s.Vel.Y),
			s.Spin,
			2/m,
			-1/m,
		)
	}
	// Off the center: the spin is the moment of the impulse over the moment of inertia.
	w.SetVelocity(id, Vec{})
	w.ApplyImpulse(id, vec(0, fi(1)), vec(fi(6), fi(100)))
	inertia := m * (64 + 16) / 3
	if s := w.State(id); !near(fl(s.Spin), 6/inertia, 0.001) || !near(fl(s.Vel.Y), 1/m, 0.001) {
		t.Errorf("spin %.4f velocity %.4f, want %.4f and %.4f", fl(s.Spin), fl(s.Vel.Y), 6/inertia, 1/m)
	}
	// A saturated impulse stays in the world's limits.
	w.ApplyImpulse(id, vec(fi(1<<30), -fi(1<<30)), vec(fi(1<<20), 0))
	if s := w.State(
		id,
	); s.Vel.X.Abs() > maxSpeed || s.Vel.Y.Abs() > maxSpeed ||
		s.Spin.Abs() > maxSpin {
		t.Errorf("an impulse of 2³⁰ left the velocity %v and spin %v beyond the limits", s.Vel, s.Spin)
	}
}

func TestApplyImpulseWakesASleepingStack(t *testing.T) {
	w := newWorld(t)
	low := addBox(t, w, 0, fi(8), fi(8), fi(8))
	high := addBox(t, w, 0, fi(24), fi(8), fi(8))
	run(w, 150)
	if !w.State(low).Asleep || !w.State(high).Asleep {
		t.Fatal("the stack did not sleep")
	}
	w.ApplyImpulse(high, vec(fi(1), 0), w.State(high).Pos)
	if w.State(high).Asleep || w.State(low).Asleep {
		t.Error("an impulse did not wake the body and the one under it")
	}
	run(w, 30)
	if w.State(high).Pos.X < fi(1) {
		t.Errorf("the pushed box is at x=%.2f", fl(w.State(high).Pos.X))
	}
}

func TestPointQuery(t *testing.T) {
	w := newWorld(t)
	block := addBox(t, w, fi(10), fi(8), fi(8), fi(8))
	ball := mustAdd(t, w, Def{Shape: Circle, Radius: fi(5), Pos: vec(fi(40), fi(5)), Density: wood})
	slab := mustAdd(
		t,
		w,
		Def{
			Shape:   Box,
			Half:    vec(fi(10), fi(2)),
			Pos:     vec(fi(-30), fi(30)),
			Angle:   fixed.FineHalfPi / 2,
			Density: wood,
		},
	)
	for _, tc := range []struct {
		name string
		p    Vec
		want ID
	}{
		{"inside the block", vec(fi(10), fi(8)), block},
		{"block corner just inside", vec(fi(18)-1, fi(16)-1), block},
		{"just outside the block", vec(fi(18)+1, fi(16)+1), None},
		{"inside the block and the ground picks the block", vec(fi(10), 0), block},
		{"ground", vec(fi(100), -fi(5)), 0},
		{"inside the ball", vec(fi(42), fi(7)), ball},
		{"near the ball but outside", vec(fi(44), fi(9)), None},
		{"on the rotated slab's axis", vec(fi(-30)+fi(7)*7/10, fi(30)+fi(7)*7/10), slab},
		{"beside the rotated slab, inside its unrotated box", vec(fi(-30)+fi(9), fi(30)+fi(1)), None},
		{"far away", vec(fi(1<<30), -fi(1<<30)), None},
	} {
		if got := w.PointQuery(tc.p); got != tc.want {
			t.Errorf("%s: PointQuery returned %d, want %d", tc.name, got, tc.want)
		}
	}
	if n := testing.AllocsPerRun(10, func() { w.PointQuery(vec(fi(10), fi(8))) }); n != 0 {
		t.Errorf("PointQuery allocates %v times", n)
	}
	// Among dynamic bodies the lowest ID wins.
	twin := addBox(t, w, fi(10), fi(8), fi(8), fi(8))
	if got := w.PointQuery(vec(fi(10), fi(8))); got != block || twin < block {
		t.Errorf("with two overlapping blocks PointQuery returned %d, want %d", got, block)
	}
}

func TestSetPosition(t *testing.T) {
	w := newWorld(t)
	low := addBox(t, w, 0, fi(8), fi(8), fi(8))
	high := addBox(t, w, 0, fi(24), fi(8), fi(8))
	other := addBox(t, w, fi(200), fi(8), fi(8), fi(8))
	run(w, 150)
	if !w.State(high).Asleep || !w.State(other).Asleep {
		t.Fatal("the bodies did not sleep")
	}
	// Move the lower box away: the one on top is woken and falls.
	w.SetPosition(low, vec(fi(-100), fi(8)))
	if w.State(high).Asleep {
		t.Error("the body that rested on the moved one is still asleep")
	}
	if !w.State(other).Asleep {
		t.Error("a body far away was woken")
	}
	run(w, 60)
	if y := fl(w.State(high).Pos.Y); y > 8.5 {
		t.Errorf("the top box is at y=%.2f, want it on the ground", y)
	}
	// Moved into a sleeping body, it wakes it.
	w.SetPosition(low, vec(fi(200), fi(22)))
	if w.State(other).Asleep {
		t.Error("a box placed on a sleeping one did not wake it")
	}
	// A position beyond the world saturates.
	w.SetPosition(low, vec(fi(1<<30), -fi(1<<30)))
	if p := w.State(low).Pos; p.X != maxCoord || p.Y != -maxCoord {
		t.Errorf("position %v, want it clamped to the world", p)
	}
	run(w, 3)
}

func TestWakeKeepsTheImpulsesOfTheIsland(t *testing.T) {
	w := newWorld(t)
	addBox(t, w, 0, fi(8), fi(8), fi(8))
	top := addBox(t, w, 0, fi(24), fi(8), fi(8))
	run(w, 150)
	if w.Awake() != 0 {
		t.Fatal("the stack did not sleep")
	}
	if len(w.cur) != 0 || len(w.frozen) != 2 {
		t.Fatalf("contacts: %d awake, %d frozen, want 0 and 2", len(w.cur), len(w.frozen))
	}
	load := w.frozen[0].p[0].pn
	if load == 0 {
		t.Fatal("a resting contact carries no impulse")
	}
	// Waking between two ticks hands the impulses to the next substep as its warm start.
	w.Wake(top)
	if len(w.cur) != 2 || len(w.frozen) != 0 {
		t.Fatalf(
			"after the wake: %d awake contacts, %d frozen, want 2 and 0",
			len(w.cur),
			len(w.frozen),
		)
	}
	for k := range w.cur {
		if w.cur[k].key > w.cur[min(k+1, len(w.cur)-1)].key {
			t.Error("the contacts are not sorted by key")
		}
	}
	w.Step()
	if w.State(top).Vel.Y.Abs() > ratio(1, 100) {
		t.Errorf(
			"the box moves at %.4f one tick after a wake, so the warm start was lost",
			fl(w.State(top).Vel.Y),
		)
	}
}

func TestConfigIsNormalized(t *testing.T) {
	w := New(Config{
		MaxBodies:  math.MaxInt,
		Substeps:   math.MaxInt,
		Iterations: math.MaxInt,
		SleepTicks: math.MaxInt,
		Gravity: fixed.Fine(
			math.MinInt64,
		),
		Slop:           fixed.Fine(math.MaxInt64),
		Margin:         fixed.Fine(math.MaxInt64),
		LinearDamping:  fi(50),
		AngularDamping: -fi(5),
	})
	if w.cfg.MaxBodies != MaxBodies || w.cfg.Substeps != 64 || w.cfg.Iterations != 64 ||
		w.cfg.SleepTicks != math.MaxInt32 {
		t.Errorf(
			"sizes %d %d %d %d",
			w.cfg.MaxBodies,
			w.cfg.Substeps,
			w.cfg.Iterations,
			w.cfg.SleepTicks,
		)
	}
	if w.cfg.Gravity != -maxSpeed || w.cfg.Slop != maxExtent ||
		w.cfg.LinearDamping != fixed.FineOne ||
		w.cfg.AngularDamping != 0 {
		t.Errorf(
			"fields %v %v %v %v",
			w.cfg.Gravity,
			w.cfg.Slop,
			w.cfg.LinearDamping,
			w.cfg.AngularDamping,
		)
	}
	neg := New(
		Config{MaxBodies: -1, Substeps: -1, Iterations: -4, Slop: -1, EventFloor: -1, SleepTicks: -3},
	)
	if neg.cfg != New(Config{}).cfg {
		t.Error("negative fields did not take their defaults")
	}
}

func TestBodiesAddedAsleepStayAsleep(t *testing.T) {
	w := New(Config{Gravity: gravity})
	mustAdd(
		t,
		w,
		Def{Shape: Box, Half: V(fi(200), fi(10)), Pos: V(0, fi(-10)), Friction: ratio(6, 10)},
	)
	ids := make([]ID, 0, 15)
	for k := range 15 {
		ids = append(ids, mustAdd(t, w, Def{
			Shape: Box, Half: V(fi(8), fi(8)), Pos: V(0, fi(8+16*k)), Density: wood,
			Friction: ratio(5, 10), Asleep: true,
		}))
	}
	if w.Awake() != 0 {
		t.Fatalf("%d bodies are awake after adding them asleep", w.Awake())
	}
	h := w.Hash()
	run(w, 20)
	if w.Awake() != 0 || w.Hash() != h {
		t.Fatalf("the placed stack moved: awake %d", w.Awake())
	}
	// A ball that reaches the bottom wakes the bodies it touches, and the stack above it, and
	// a ball far away wakes nothing.
	mustAdd(t, w, Def{Shape: Circle, Radius: fi(4), Pos: V(fi(150), fi(20)), Density: wood})
	if w.Awake() != 1 {
		t.Errorf("a far ball woke %d bodies, want only itself", w.Awake()-1)
	}
	mustAdd(t, w, Def{Shape: Circle, Radius: fi(4), Pos: V(fi(-12), fi(8)), Density: wood})
	if w.State(ids[0]).Asleep || w.Awake() < 3 {
		t.Errorf("a ball against the bottom box woke %d bodies in all", w.Awake())
	}
	if w.State(ids[14]).Asleep {
		t.Log("the top box wakes with the island")
	}
	// Removing the bottom body wakes what rested on it.
	v := New(Config{Gravity: gravity})
	mustAdd(t, v, Def{Shape: Box, Half: V(fi(200), fi(10)), Pos: V(0, fi(-10))})
	low := mustAdd(
		t,
		v,
		Def{Shape: Box, Half: V(fi(8), fi(8)), Pos: V(0, fi(8)), Density: wood, Asleep: true},
	)
	top := mustAdd(
		t,
		v,
		Def{Shape: Box, Half: V(fi(8), fi(8)), Pos: V(0, fi(24)), Density: wood, Asleep: true},
	)
	v.Remove(low)
	if v.State(top).Asleep {
		t.Error("removing the support did not wake the box above")
	}
}
