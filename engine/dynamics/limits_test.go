package dynamics_test

import (
	"math"
	"testing"

	"github.com/krapht-foundation/goje/engine/collide"
	"github.com/krapht-foundation/goje/engine/dynamics"
	"github.com/krapht-foundation/goje/engine/fixed"
)

// fl returns a Fine as a float, for the references only.
func fl(f fixed.Fine) float64 { return float64(f) / (1 << 32) }

// TestElasticCollisionsOfUnequalMassesFollowTheFormulas hits a body at rest with another
// whose mass is up to 65,536 times larger or smaller. The speeds after an elastic head-on
// collision are (m1-m2)/(m1+m2)·u and 2·m1/(m1+m2)·u, and the engine matches them to
// 1e-6 tile per tick, at one substep and at eight.
func TestElasticCollisionsOfUnequalMassesFollowTheFormulas(t *testing.T) {
	t.Parallel()

	const bound = 1e-6 // Measured: 2.6e-8.
	var worst float64
	for _, m1 := range []float64{1.0 / 256, 0.1, 1, 10, 1000, 65536} {
		for _, m2 := range []float64{1.0 / 256, 0.1, 1, 10, 1000, 65536} {
			for _, sub := range []int{1, 8} {
				s := newSpace(t, nil, dynamics.Config{Substeps: sub, SleepTicks: 65535})
				a, b := cube(1, 10, 10, 0), cube(2, 15, 10, 0)
				a.Mass, b.Mass = fine(m1), fine(m2)
				a.Velocity.X = fine(0.2)
				a.Restitution, b.Restitution = fixed.FineOne, fixed.FineOne
				a.Friction, b.Friction = 0, 0
				mustAdd(t, s, a, b)
				mustStep(t, s, 60)
				va, vb := fl(body(t, s, 1).Velocity.X), fl(body(t, s, 2).Velocity.X)
				wantA, wantB := (m1-m2)/(m1+m2)*0.2, 2*m1/(m1+m2)*0.2
				err := math.Max(math.Abs(va-wantA), math.Abs(vb-wantB))
				worst = max(worst, err)
				if err > bound {
					t.Errorf("m1 %v, m2 %v, %d substeps: speeds %.6f and %.6f, want %.6f and %.6f",
						m1, m2, sub, va, vb, wantA, wantB)
				}
			}
		}
	}
	t.Logf("worst speed error %.2e tiles per tick", worst)
}

// TestStacksOfVeryDifferentMassesSettleAndSleep drops stacks in which a body is up to
// 10,000 times heavier or lighter than the one below it, from gaps of 6 and of 40 pixels,
// and checks that each rests at its height, calm, and asleep, and that no body sank
// into the one below it by more than a measured bound while it landed.
func TestStacksOfVeryDifferentMassesSettleAndSleep(t *testing.T) {
	t.Parallel()

	const maxSink = 13.0 // Pixels. Measured: 12.5 for nine light bodies under a heavy one.
	for _, tc := range []struct {
		name   string
		masses []float64
	}{
		{"heavy on light", []float64{0.01, 100}},
		{"light on heavy", []float64{100, 0.01}},
		{"extremes", []float64{1.0 / 256, 65536}},
		{"heavy between light", []float64{1, 1000, 1}},
		{"alternating", []float64{100, 0.1, 100, 0.1, 100}},
		{"nine light under a heavy", []float64{1, 1, 1, 1, 1, 1, 1, 1, 1, 1000}},
	} {
		for _, gap := range []int32{6, 40} {
			for _, iterations := range []int{4, 16} {
				s := newSpace(
					t,
					nil,
					dynamics.Config{Gravity: fine(-0.5), Iterations: iterations},
				)
				for i, m := range tc.masses {
					def := cube(uint64(i+1), 10, 10, int32(i)*(32+gap))
					def.Mass = fine(m)
					mustAdd(t, s, def)
				}
				var sink float64
				for range 600 {
					mustStep(t, s, 1)
					for i := 1; i < len(tc.masses); i++ {
						lower, upper := body(t, s, uint64(i)), body(t, s, uint64(i+1))
						sink = max(sink, fl(lower.Z)+32-fl(upper.Z))
					}
				}
				for i := range tc.masses {
					b := body(t, s, uint64(i+1))
					if d := fl(b.Z) - float64(i*32); math.Abs(d) > 1 || !b.Asleep {
						t.Errorf("%s, gap %d, %d iterations: body %d is %.3f px off and asleep=%v",
							tc.name, gap, iterations, i+1, d, b.Asleep)
					}
				}
				if sink > maxSink {
					t.Errorf("%s, gap %d, %d iterations: a body sank %.2f px into the one below",
						tc.name, gap, iterations, sink)
				}
			}
		}
	}
}

// wallScene has a wall tile at x = 20 and a body A flush against it with another body B,
// of the given mass, coming at 0.2 tile per tick from the left. Without friction the
// impulse goes through A into the wall, which is a solid met by a sweep and not a contact.
func wallScene(t *testing.T, mass float64) *dynamics.Space {
	t.Helper()
	wall := collide.Shape{
		ID: 1, Footprint: area(20, 0, 21, side), Vertical: collide.Interval{Bottom: 0, Top: 64},
	}
	s := newSpace(t, []collide.Shape{wall}, dynamics.Config{})
	a, b := cube(1, 19, 10, 0), cube(2, 14, 10, 0)
	b.Velocity.X, b.Mass = fine(0.2), fine(mass)
	a.Friction, b.Friction = 0, 0
	mustAdd(t, s, a, b)
	return s
}

// TestABodyPressedAgainstAWallIsBoundedForPushersUpToFourTimesItsMass measures the
// weakness of RFC 0035 that a wall is met by a sweep and not as a contact. The impulse
// that a pusher gives A is not taken by the wall until A's next move, so A keeps a velocity
// into the wall for a few ticks, and the pusher, whose share of the position correction is
// the inverse of its mass, sinks into A. The test pins the size of that effect for pushers
// from a quarter to four times A's mass: A never enters the wall, its velocity into the
// wall never exceeds the pusher's speed and is under 1/64 tile per tick after 40 ticks, the
// pusher sinks by at most 0.65 tile, and it is out again to within 4 units after 400.
//
// The defect is open for heavier pushers. Measured with the same scene, a pusher 16 times
// as heavy sinks a whole tile and never comes out, because A cannot move and the pusher
// gets only a sixteenth of each correction. Fixing it means giving the pusher the whole
// correction when the other body is blocked, which changes every pinned benchmark hash.
func TestABodyPressedAgainstAWallIsBoundedForPushersUpToFourTimesItsMass(t *testing.T) {
	t.Parallel()

	for _, mass := range []float64{0.25, 1, 4} {
		s := wallScene(t, mass)
		var peak, sink float64
		for tick := range 400 {
			mustStep(t, s, 1)
			a, b := body(t, s, 1), body(t, s, 2)
			if a.Shape.Footprint.Max.X > fixed.FromInt(20) {
				t.Fatalf("mass %v tick %d: A is inside the wall", mass, tick)
			}
			peak = max(peak, fl(a.Velocity.X))
			sink = max(sink, 1-(fl(a.Position.X)-fl(b.Position.X)))
			if tick == 40 && fl(a.Velocity.X) >= 1.0/64 {
				t.Errorf("mass %v: A still has %.4f tile per tick into the wall after 40 ticks",
					mass, fl(a.Velocity.X))
			}
		}
		a, b := body(t, s, 1), body(t, s, 2)
		if left := 1 - (fl(a.Position.X) - fl(b.Position.X)); peak > 0.2 || sink > 0.65 ||
			left > 4.0/256 {
			t.Errorf(
				"mass %v: A's velocity into the wall peaked at %.3f, the pusher sank %.3f tile and was "+
					"still %.4f tile inside after 400 ticks",
				mass,
				peak,
				sink,
				left,
			)
		}
	}
}

// TestPlanarContactHasFrictionAlongZ presses a falling body against a tall body of
// infinite mass. Each planar contact limits the slide along Z by the friction times the
// normal impulse, in the same units as the slide along the contact, so a body with
// friction that presses hard enough does not accelerate, and one without friction falls
// freely. See specs/dynamics-m35.md.
func TestPlanarContactHasFrictionAlongZ(t *testing.T) {
	t.Parallel()

	const closing = 0.02 // Tiles per tick that the body is pressed into the wall.
	fall := func(friction float64) float64 {
		s := newSpace(t, nil, dynamics.Config{Gravity: fine(-0.5), SleepTicks: 65535})
		wall := cube(1, 10, 10, 0)
		wall.Mass, wall.Friction = 0, fine(friction)
		wall.Shape.Vertical.Top = 400
		b := cube(2, 11, 10, 300)
		b.Friction = fine(friction)
		mustAdd(t, s, wall, b)
		for range 20 {
			vz := body(t, s, 2).Velocity.Z
			if err := s.SetVelocity(2, dynamics.Vec3{X: fine(-closing), Z: vz}); err != nil {
				t.Fatal(err)
			}
			mustStep(t, s, 1)
		}
		return fl(body(t, s, 2).Velocity.Z)
	}
	// Free fall: -0.5 pixel per tick². With friction μ the impulse limit per tick is
	// μ·closing·32 pixels per tick, so the speed after 20 ticks is -20·max(0, 0.5-μ·0.64).
	if v := fall(0); math.Abs(v+10) > 1e-6 {
		t.Errorf("no friction: vz = %.6f, want free fall at -10", v)
	}
	if v := fall(0.5); math.Abs(v+20*(0.5-0.5*closing*32)) > 0.01 {
		t.Errorf("friction 0.5: vz = %.4f, want %.4f", v, -20*(0.5-0.5*closing*32))
	}
	if v := fall(1); math.Abs(v) > 1e-6 {
		t.Errorf("friction 1: vz = %.6f, want the body held", v)
	}
}
