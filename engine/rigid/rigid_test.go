package rigid

import (
	"errors"
	"math"
	"testing"

	"github.com/krapht-foundation/goje/engine/fixed"
)

func fi(n int) fine { return fixed.FineFromInt(n) }

// vec builds a vector from whole units, or from fractions through ratio.
func vec(x, y fine) Vec { return Vec{X: x, Y: y} }

// gravity is 0.3 units a tick squared, pulling down.
var gravity = ratio(-3, 10)

// wood is a density that gives a box of half size 8 the mass 0.256.
var wood = ratio(1, 1000)

func newWorld(t *testing.T) *World {
	t.Helper()
	w := New(Config{Gravity: gravity})
	// The ground: its top face is y = 0.
	mustAdd(
		t,
		w,
		Def{Shape: Box, Half: vec(fi(2000), fi(20)), Pos: vec(0, fi(-20)), Friction: ratio(6, 10)},
	)
	return w
}

func mustAdd(tb testing.TB, w *World, d Def) ID {
	tb.Helper()
	id, err := w.Add(d)
	if err != nil {
		tb.Fatalf("Add(%+v): %v", d, err)
	}
	return id
}

func addBox(t *testing.T, w *World, x, y, hw, hh fine) ID {
	t.Helper()
	return mustAdd(
		t,
		w,
		Def{Shape: Box, Half: vec(hw, hh), Pos: vec(x, y), Density: wood, Friction: ratio(5, 10)},
	)
}

func run(w *World, ticks int) {
	for range ticks {
		w.Step()
	}
}

func fl(f fine) float64 { return f.Float64() }

func TestBoxFallsAndRestsAtTheRightHeight(t *testing.T) {
	w := newWorld(t)
	id := addBox(t, w, 0, fi(100), fi(8), fi(8))
	run(w, 240)
	s := w.State(id)
	if !s.Asleep {
		t.Error("the box did not sleep")
	}
	// It may sink by the slop, 0.4, and no more.
	if y := fl(s.Pos.Y); y < 7.5 || y > 8.001 {
		t.Errorf("rests at y=%.3f, want 8 within the slop", y)
	}
	if math.Abs(fl(s.Angle)) > 0.001 || math.Abs(fl(s.Pos.X)) > 0.05 {
		t.Errorf("drifted: x=%.3f angle=%.4f", fl(s.Pos.X), fl(s.Angle))
	}
}

// slope puts a box on a static plank tilted by angle, and returns how far the box moved along it
// in 300 ticks, and how far in the last 150.
func slope(t *testing.T, angle float64) (total, late float64) {
	t.Helper()
	w := New(Config{Gravity: gravity})
	a, _ := fixed.FineFromFloat(angle)
	sin, cos := fixed.FineSinCos(a)
	mustAdd(
		t,
		w,
		Def{
			Shape:    Box,
			Half:     vec(fi(400), fi(10)),
			Pos:      vec(0, -fi(10)),
			Angle:    a,
			Friction: ratio(5, 10),
		},
	)
	// The surface passes through the origin with the normal (-sin, cos); the box sits on it.
	start := vec(-sin.Mul(fi(8)), cos.Mul(fi(8)))
	id := mustAdd(
		t,
		w,
		Def{
			Shape:    Box,
			Half:     vec(fi(8), fi(8)),
			Pos:      start,
			Angle:    a,
			Density:  wood,
			Friction: ratio(5, 10),
		},
	)
	run(w, 150)
	mid := w.State(id).Pos
	run(w, 150)
	end := w.State(id).Pos
	return math.Hypot(
			fl(end.X-start.X),
			fl(end.Y-start.Y),
		), math.Hypot(
			fl(end.X-mid.X),
			fl(end.Y-mid.Y),
		)
}

func TestFrictionOnASlope(t *testing.T) {
	// The friction angle is atan(0.5), 0.4636 rad.
	if total, late := slope(t, 0.40); total > 3 || late > 0.01 {
		t.Errorf(
			"below the friction angle the box slid %.2f, and %.3f in the last 150 ticks",
			total,
			late,
		)
	}
	if total, _ := slope(t, 0.53); total < 100 {
		t.Errorf("above the friction angle the box slid only %.2f", total)
	}
}

func TestRestitutionOfABall(t *testing.T) {
	w := newWorld(t)
	id := mustAdd(t, w, Def{
		Shape: Circle, Radius: fi(8), Pos: vec(0, fi(108)), Density: wood,
		Friction: ratio(5, 10), Restitution: ratio(5, 10),
	})
	// Falls 100 from rest onto the ground; with e = 0.5 it rises to e² of that, 25.
	rising, peak := false, 0.0
	for range 400 {
		w.Step()
		s := w.State(id)
		rising = rising || s.Vel.Y > 0
		if rising && s.Vel.Y <= 0 {
			peak = fl(s.Pos.Y) - 8
			break
		}
	}
	t.Logf("rebound height %.2f", peak)
	if peak < 22 || peak > 28 {
		t.Errorf("rebound height %.2f, want 25 within 3", peak)
	}
}

func TestStackOfTenStandsForTenSeconds(t *testing.T) {
	w := newWorld(t)
	ids := make([]ID, 0, 10)
	for k := range 10 {
		ids = append(ids, addBox(t, w, 0, fi(8+16*k), fi(8), fi(8)))
	}
	run(w, 600)
	for k, id := range ids {
		s := w.State(id)
		if math.Abs(fl(s.Pos.X)) > 2 || math.Abs(fl(s.Pos.Y)-float64(8+16*k)) > 3 ||
			math.Abs(fl(s.Angle)) > 0.05 {
			t.Errorf(
				"box %d moved to (%.2f, %.2f) at angle %.3f",
				k,
				fl(s.Pos.X),
				fl(s.Pos.Y),
				fl(s.Angle),
			)
		}
	}
	if w.Dropped() != 0 {
		t.Errorf("%d contacts did not fit", w.Dropped())
	}
}

func TestPlankOnTwoSupportsHolds(t *testing.T) {
	w := newWorld(t)
	addBox(t, w, fi(-24), fi(16), fi(8), fi(16))
	addBox(t, w, fi(24), fi(16), fi(8), fi(16))
	plank := addBox(t, w, 0, fi(36), fi(40), fi(4))
	load := addBox(t, w, 0, fi(48), fi(8), fi(8))
	run(w, 600)
	if y := fl(w.State(plank).Pos.Y); y < 35 || y > 36.1 {
		t.Errorf("plank at y=%.2f, want 36", y)
	}
	if y := fl(w.State(load).Pos.Y); y < 46.5 {
		t.Errorf("load at y=%.2f, want about 48", y)
	}
}

func TestHeavyBallKnocksATowerOver(t *testing.T) {
	w := newWorld(t)
	tower := make([]ID, 0, 6)
	for k := range 6 {
		tower = append(tower, addBox(t, w, fi(100), fi(8+16*k), fi(8), fi(8)))
	}
	mustAdd(t, w, Def{
		Shape: Circle, Radius: fi(12), Pos: vec(0, fi(60)), Vel: vec(fi(12), 0),
		Density: ratio(4, 1000), Friction: ratio(5, 10),
	})
	run(w, 400)
	if y := fl(w.State(tower[5]).Pos.Y); y > 30 {
		t.Errorf("the top block is still at y=%.1f", y)
	}
	if x := fl(w.State(tower[0]).Pos.X); x < 101 {
		t.Errorf("the bottom block was not pushed: x=%.1f", x)
	}
}

// room is a closed room without gravity, with bouncy walls, holding balls and boxes.
func room(t *testing.T) (*World, []ID) {
	t.Helper()
	w := New(Config{})
	wall := func(x, y, hw, hh int) {
		mustAdd(
			t,
			w,
			Def{
				Shape:       Box,
				Half:        vec(fi(hw), fi(hh)),
				Pos:         vec(fi(x), fi(y)),
				Friction:    ratio(3, 10),
				Restitution: ratio(7, 10),
			},
		)
	}
	wall(0, -110, 100, 10)
	wall(0, 110, 100, 10)
	wall(-110, 0, 10, 100)
	wall(110, 0, 10, 100)
	ids := make([]ID, 0, 10)
	for k := range 5 {
		x, y := fi(-60+30*k), fi(-40+20*k)
		ids = append(ids,
			mustAdd(t, w, Def{
				Shape: Circle, Radius: fi(9), Pos: vec(x, y), Vel: vec(fi(2-k), fi(1+k%2)),
				Density: wood, Friction: ratio(3, 10), Restitution: ratio(7, 10),
			}),
			mustAdd(t, w, Def{
				Shape: Box, Half: vec(fi(7), fi(5)), Pos: vec(x, y+fi(25)), Vel: vec(fi(-1), fi(1)),
				Spin: ratio(1, 20), Density: wood, Friction: ratio(3, 10), Restitution: ratio(7, 10),
			}))
	}
	return w, ids
}

func TestEnergyDoesNotGrow(t *testing.T) {
	w, ids := room(t)
	energy := func() float64 {
		e := 0.0
		for _, id := range ids {
			s := w.State(id)
			m := fl(s.Mass)
			e += 0.5 * m * (fl(s.Vel.X)*fl(s.Vel.X) + fl(s.Vel.Y)*fl(s.Vel.Y))
			inertia := m * (fl(s.Half.X)*fl(s.Half.X) + fl(s.Half.Y)*fl(s.Half.Y)) / 3
			if s.Shape == Circle {
				inertia = m * fl(s.Radius) * fl(s.Radius) / 2
			}
			e += 0.5 * inertia * fl(s.Spin) * fl(s.Spin)
		}
		return e
	}
	e0, worst := energy(), 0.0
	for range 1200 {
		w.Step()
		worst = math.Max(worst, energy()/e0)
	}
	t.Logf("peak energy %.4f of the start, final %.4f", worst, energy()/e0)
	if worst > 1.02 {
		t.Errorf("energy rose to %.3f of its start", worst)
	}
}

func TestSleepAndWake(t *testing.T) {
	w := newWorld(t)
	id := addBox(t, w, 0, fi(8), fi(8), fi(8))
	run(w, 120)
	if !w.State(id).Asleep || w.Awake() != 0 {
		t.Fatal("the box at rest did not sleep")
	}
	h := w.Hash()
	run(w, 30)
	if w.Hash() != h {
		t.Error("a sleeping world changed")
	}
	mustAdd(t, w, Def{
		Shape: Circle, Radius: fi(6), Pos: vec(fi(-40), fi(8)), Vel: vec(fi(5), 0),
		Density: ratio(2, 1000), Friction: ratio(5, 10),
	})
	run(w, 20)
	s := w.State(id)
	if s.Asleep || s.Pos.X < fi(1) {
		t.Errorf("the box was not woken by the ball: asleep=%v x=%.2f", s.Asleep, fl(s.Pos.X))
	}
}

func TestRemovingASupportWakesWhatItCarried(t *testing.T) {
	w := newWorld(t)
	post := addBox(t, w, 0, fi(8), fi(8), fi(8))
	top := addBox(t, w, 0, fi(24), fi(8), fi(8))
	run(w, 120)
	if !w.State(top).Asleep {
		t.Fatal("the stack did not sleep")
	}
	w.Remove(post)
	run(w, 60)
	if y := fl(w.State(top).Pos.Y); y > 9 {
		t.Errorf("the block stayed in the air at y=%.2f", y)
	}
}

func TestProjectileFollowsTheParabola(t *testing.T) {
	// The scheme adds gravity before it moves, so the ball is lower than the parabola by
	// g·dt·t/2, which is 0.019 a tick, and x is exact. That puts the range within
	// 0.019·T/tan(landing)
	// of the analytic one, under 2 for these flights.
	const g = 0.3
	for _, tc := range [...]struct{ speed, angle float64 }{{14, 0.6}, {18, 0.78}, {10, 1.2}, {20, 0.3}} {
		w := newWorld(t)
		sin, cos := math.Sincos(tc.angle)
		vx, _ := fixed.FineFromFloat(tc.speed * cos)
		vy, _ := fixed.FineFromFloat(tc.speed * sin)
		id := mustAdd(
			t,
			w,
			Def{Shape: Circle, Radius: fi(7), Pos: vec(0, fi(50)), Vel: vec(vx, vy), Density: wood},
		)
		landing := (tc.speed*sin + math.Sqrt(tc.speed*sin*tc.speed*sin+2*g*43)) / g
		var worstX, worstY float64
		for tick := 1; float64(tick) < landing-1; tick++ {
			w.Step()
			s := w.State(id)
			tt := float64(tick)
			worstX = math.Max(worstX, math.Abs(fl(s.Pos.X)-tc.speed*cos*tt))
			worstY = math.Max(worstY, math.Abs(fl(s.Pos.Y)-(50+tc.speed*sin*tt-g*tt*tt/2)))
		}
		t.Logf(
			"speed %v angle %v: flight %.0f ticks, worst error (%.4f, %.3f)",
			tc.speed,
			tc.angle,
			landing,
			worstX,
			worstY,
		)
		if worstX > 0.001 || worstY > g*landing/16+0.05 {
			t.Errorf(
				"speed %v angle %v: off by (%.4f, %.3f) from the parabola",
				tc.speed,
				tc.angle,
				worstX,
				worstY,
			)
		}
	}
}

func TestStepAllocatesNothing(t *testing.T) {
	w := newWorld(t)
	for k := range 8 {
		addBox(t, w, fi(100), fi(8+16*k), fi(8), fi(8))
	}
	mustAdd(t, w, Def{
		Shape: Circle, Radius: fi(12), Pos: vec(0, fi(30)), Vel: vec(fi(14), 0),
		Density: ratio(4, 1000), Friction: ratio(5, 10),
	})
	if n := testing.AllocsPerRun(100, w.Step); n != 0 {
		t.Errorf("Step allocates %v times while bodies collide", n)
	}
	// A sleeping island is the other path: wake and sleep move contacts between the tables.
	run(w, 900)
	if n := testing.AllocsPerRun(100, w.Step); n != 0 {
		t.Errorf("Step allocates %v times at rest", n)
	}
	w.SetVelocity(ID(1), vec(fi(3), 0))
	if n := testing.AllocsPerRun(100, w.Step); n != 0 {
		t.Errorf("Step allocates %v times while an island wakes and sleeps", n)
	}
}

func tower(t *testing.T, twist bool) *World {
	t.Helper()
	w := newWorld(t)
	for k := range 12 {
		x := fine(0)
		if twist && k == 5 {
			x = ratio(1, 4)
		}
		addBox(t, w, x, fi(8+16*k), fi(8), fi(8))
	}
	return w
}

func TestTowerOfTwelveSettlesAndSleeps(t *testing.T) {
	w := tower(t, false)
	run(w, 900)
	if w.Awake() != 0 {
		t.Errorf("%d bodies are still awake after 15 s", w.Awake())
	}
	top := w.State(12)
	t.Logf("tower of 12: top at (%.3f, %.3f), hash %#x", fl(top.Pos.X), fl(top.Pos.Y), w.Hash())
	// Every contact may sink by the slop, 0.4, and a little more under a load.
	if math.Abs(fl(top.Pos.X)) > 1 || fl(top.Pos.Y) < 188-12*0.6 || fl(top.Pos.Y) > 188 {
		t.Errorf(
			"the top block is at (%.2f, %.2f), want (0, 188) less the slop",
			fl(top.Pos.X),
			fl(top.Pos.Y),
		)
	}
	for k := range 12 {
		if s := w.State(ID(k + 1)); math.Abs(fl(s.Angle)) > 0.01 || math.Abs(fl(s.Pos.X)) > 1 {
			t.Errorf("box %d drifted to x=%.3f angle=%.4f", k, fl(s.Pos.X), fl(s.Angle))
		}
	}
}

func TestTowerHashIsRepeatable(t *testing.T) {
	a, b, c := tower(t, false), tower(t, false), tower(t, true)
	run(a, 300)
	run(b, 300)
	run(c, 300)
	if a.Hash() != b.Hash() {
		t.Error("the same history gave two hashes")
	}
	if a.Hash() == c.Hash() {
		t.Error("a different history gave the same hash")
	}
}

func TestEventsReportImpactAndNotResting(t *testing.T) {
	w := newWorld(t)
	id := addBox(t, w, 0, fi(40), fi(8), fi(8))
	var impact, rest float64
	var at Vec
	for tick := range 300 {
		w.Step()
		for _, e := range w.Events() {
			if e.A != 0 || e.B != id {
				t.Fatalf("event between %d and %d, want the ground and the box", e.A, e.B)
			}
			if tick < 60 && fl(e.Impulse) > impact {
				impact, at = fl(e.Impulse), e.Point
			} else if tick > 120 {
				rest = math.Max(rest, fl(e.Impulse))
			}
		}
	}
	// The box falls 40 at 0.3 a tick squared, so it lands at 4.9 a tick with the mass 0.256.
	t.Logf("impact %.3f at (%.2f, %.2f), resting %.3f", impact, fl(at.X), fl(at.Y), rest)
	if impact < 1 || impact > 1.6 || rest != 0 {
		t.Errorf("impact %.3f, want about 1.25, and resting %.3f, want 0", impact, rest)
	}
	if math.Abs(fl(at.Y)) > 0.5 || math.Abs(fl(at.X)) > 8.5 {
		t.Errorf(
			"the impact is reported at (%.2f, %.2f), want on the ground under the box",
			fl(at.X),
			fl(at.Y),
		)
	}
}

func TestCopyFromContinuesIdentically(t *testing.T) {
	a := tower(t, false)
	mustAdd(
		t,
		a,
		Def{
			Shape:   Circle,
			Radius:  fi(10),
			Pos:     vec(fi(-60), fi(100)),
			Vel:     vec(fi(9), 0),
			Density: ratio(3, 1000),
		},
	)
	run(a, 50)
	b := New(a.cfg)
	if err := b.CopyFrom(a); err != nil {
		t.Fatal(err)
	}
	if a.Hash() != b.Hash() {
		t.Fatal("the copy differs from its source")
	}
	run(a, 200)
	run(b, 200)
	if a.Hash() != b.Hash() {
		t.Error("the copy went another way")
	}
	if err := New(Config{MaxBodies: 7}).CopyFrom(a); !errors.Is(err, ErrConfig) {
		t.Errorf("CopyFrom a world of another Config returned %v, want ErrConfig", err)
	}
	if n := testing.AllocsPerRun(20, func() { _ = b.CopyFrom(a) }); n != 0 {
		t.Errorf("CopyFrom allocates %v times", n)
	}
}
