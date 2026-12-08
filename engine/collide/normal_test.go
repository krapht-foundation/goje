package collide_test

import (
	"math"
	"math/rand/v2"
	"testing"

	"github.com/krapht-foundation/goje/engine/collide"
	"github.com/krapht-foundation/goje/engine/fixed"
)

// normalBound is the largest angle, in radians, between the normal of a cast against a
// curve and the floating-point normal at the exact moment of first contact. A normal is a
// Num of length one, so each component has a resolution of 1/256 and the angle is at most
// about 1/256 rad (0.22°) from rounding alone. The measured maximum is below the bound;
// see docs/collision.md.
const normalBound = 0.006

// placedGap and placedOverlap are the largest distances, in units of 1/256 tile, that a
// body placed with Fraction.Of stands off a curve it was cast against and sinks into it.
// Fraction rounds toward the start, but Of truncates each axis toward zero, which moves
// the point sideways by under a unit, so on a curve the body can overlap by under a unit.
const (
	placedGap     = 2.0
	placedOverlap = 1.0
)

// coreGap returns the gap vector from the obstacle's core rectangle to the mover's, per
// axis zero where the extents overlap, and the length of that vector.
func coreGap(m, o fgeom) (gx, gy, dist float64) {
	axis := func(mlo, mhi, olo, ohi float64) float64 {
		switch {
		case mhi < olo:
			return mhi - olo
		case mlo > ohi:
			return mlo - ohi
		}
		return 0
	}
	gx, gy = axis(m.x0, m.x1, o.x0, o.x1), axis(m.y0, m.y1, o.y0, o.y1)
	return gx, gy, math.Hypot(gx, gy)
}

// firstContact returns the time in [0, 1] at which the mover, moving by delta, first has
// the gap between its core and the obstacle's equal to the summed radii, found by sampling
// and bisection.
func firstContact(mover, obstacle collide.Shape, delta fixed.Vec2) (float64, bool) {
	o := floatShape(obstacle, 0, 0)
	at := func(t float64) float64 {
		m := floatShape(mover, float64(delta.X)*t, float64(delta.Y)*t)
		_, _, d := coreGap(m, o)
		return d - (m.r + o.r)
	}
	const samples = 4096
	for k := 1; k <= samples; k++ {
		if at(float64(k)/samples) < 0 {
			lo, hi := float64(k-1)/samples, float64(k)/samples
			for range 60 {
				mid := (lo + hi) / 2
				if at(mid) < 0 {
					hi = mid
				} else {
					lo = mid
				}
			}
			return hi, true
		}
	}
	return 0, false
}

// TestCastNormalsOnCurvesAgreeWithFloatingPoint compares the normal and the placement of
// sweeps of circles against circles and capsules with a floating-point reference that
// finds the exact time of contact and the direction between the two cores.
func TestCastNormalsOnCurvesAgreeWithFloatingPoint(t *testing.T) {
	t.Parallel()

	rng := rand.New(rand.NewPCG(34, 17))
	var compared int
	var worstAngle, worstGap, worstOverlap float64
	for range 20000 {
		obstacle := randomKinded(rng, 1)
		if obstacle.Kind == collide.Box {
			continue
		}
		mover := randomKinded(rng, 100)
		if mover.Kind != collide.Circle {
			continue
		}
		world := mustWorld(t, boardSide, boardSide, []collide.Shape{obstacle}, nil)
		if h, _ := world.Query(nil, nil, mover); len(h) > 0 {
			continue
		}
		// Aim past the obstacle's center, off by up to 40 units, so that most casts hit.
		mc, oc := mover.Footprint.Center(), obstacle.Footprint.Center()
		delta := fixed.Vec2{
			X: (oc.X-mc.X)*3/2 + fixed.Num(rng.IntN(81)-40),
			Y: (oc.Y-mc.Y)*3/2 + fixed.Num(rng.IntN(81)-40),
		}
		if !inside(mover.Footprint.Translate(delta)) {
			continue
		}
		hit, ok, err := world.Sweep(nil, mover, delta)
		if err != nil {
			t.Fatal(err)
		}
		tc, found := firstContact(mover, obstacle, delta)
		if ok != found {
			continue // A graze that the reference and the exact cast decide differently.
		}
		if !ok || hit.Normal == (fixed.Vec2{}) {
			continue
		}
		o := floatShape(obstacle, 0, 0)
		m := floatShape(mover, float64(delta.X)*tc, float64(delta.Y)*tc)
		gx, gy, dist := coreGap(m, o)
		if dist == 0 {
			continue
		}
		got := math.Atan2(float64(hit.Normal.Y), float64(hit.Normal.X))
		want := math.Atan2(gy, gx)
		angle := math.Abs(math.Remainder(got-want, 2*math.Pi))
		if length := math.Hypot(
			float64(hit.Normal.X),
			float64(hit.Normal.Y),
		); math.Abs(
			length-256,
		) > 2 {
			t.Fatalf("normal %v has length %.2f units, want 256", hit.Normal, length)
		}
		// Where Fraction.Of puts the mover.
		placed := mover.Footprint.Translate(hit.Fraction.Of(delta))
		pm := floatShape(collide.Shape{Kind: mover.Kind, Footprint: placed}, 0, 0)
		_, _, pd := coreGap(pm, o)
		gap := pd - (pm.r + o.r)
		compared++
		worstAngle = max(worstAngle, angle)
		worstGap = max(worstGap, gap)
		worstOverlap = max(worstOverlap, -gap)
	}
	t.Logf("%d sweeps: worst normal error %.5f rad, worst gap %.3f units, worst overlap %.3f units",
		compared, worstAngle, worstGap, worstOverlap)
	if compared < 1000 {
		t.Fatalf("only %d sweeps were compared", compared)
	}
	if worstAngle > normalBound {
		t.Errorf("the worst normal is %.5f rad off, want at most %v", worstAngle, normalBound)
	}
	if worstGap > placedGap || worstOverlap >= placedOverlap {
		t.Errorf("a placed body is %.3f units off the curve and %.3f inside it, want within %v and %v",
			worstGap, worstOverlap, placedGap, placedOverlap)
	}
}
