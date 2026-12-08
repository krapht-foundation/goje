package dynamics_test

import (
	"testing"

	"github.com/krapht-foundation/goje/engine/collide"
	"github.com/krapht-foundation/goje/engine/dynamics"
	"github.com/krapht-foundation/goje/engine/fixed"
)

func mustSupport(
	tb testing.TB,
	s *dynamics.Space,
	id uint64,
	kind dynamics.SupportKind,
	ref uint64,
) {
	tb.Helper()
	if k, r := s.Support(id); k != kind || r != ref {
		tb.Fatalf("tick %d: Support(%d) = %d, %d, want %d, %d", s.Tick(), id, k, r, kind, ref)
	}
}

func TestSupportNamesTheFloorASolidASurfaceAndABody(t *testing.T) {
	t.Parallel()

	solid := collide.Shape{
		ID: 7, Footprint: area(20, 20, 22, 22), Vertical: collide.Interval{Bottom: 0, Top: 16},
	}
	surface := collide.Surface{ID: 9, Footprint: area(30, 30, 32, 32), Low: 24, High: 24}
	s := terrain(t, []collide.Shape{solid}, []collide.Surface{surface}, dynamics.Config{
		Gravity: fine(-0.5), SleepTicks: 65535,
	})
	mustAdd(t, s,
		cube(1, 5, 5, 40),   // Falls to the floor.
		cube(2, 20, 20, 30), // Falls onto the solid.
		cube(3, 30, 30, 50), // Falls onto the surface.
		cube(4, 10, 10, 0),  // A crate on the floor.
		cube(5, 10, 10, 32), // A body on that crate, which is its first stack of one.
		cube(6, 15, 15, 0),
		cube(7, 15, 15, 32),
		cube(8, 15, 15, 64), // A body on a body on a body.
	)
	mustSupport(t, s, 1, dynamics.NoSupport, 0) // Still in the air.
	mustStep(t, s, 120)
	mustSupport(t, s, 1, dynamics.OnFloor, 0)
	mustSupport(t, s, 2, dynamics.OnSolid, 7)
	mustSupport(t, s, 3, dynamics.OnSurface, 9)
	mustSupport(t, s, 4, dynamics.OnFloor, 0)
	mustSupport(t, s, 5, dynamics.OnBody, 4)
	mustSupport(t, s, 7, dynamics.OnBody, 6)
	mustSupport(t, s, 8, dynamics.OnBody, 7)
	for _, id := range []uint64{5, 7, 8} {
		if body(t, s, id).Supported {
			t.Errorf("body %d stands on a body, which Supported does not count", id)
		}
	}
	mustSupport(t, s, 99, dynamics.NoSupport, 0) // No such body.

	// A body that jumps is rising, and so no longer stands on what it left.
	if err := s.SetVelocity(5, dynamics.Vec3{Z: fixed.FineFromInt(4)}); err != nil {
		t.Fatal(err)
	}
	mustSupport(t, s, 5, dynamics.NoSupport, 0)
	// Removing the crate leaves nothing under the body above it.
	s.Remove(4)
	mustSupport(t, s, 5, dynamics.NoSupport, 0)
}

func TestSupportKeepsTheRiderOfALiftOnTheLift(t *testing.T) {
	t.Parallel()

	// The lift, a body of infinite mass that the game moves, carries a character and the
	// crate that the character stands on, up, around, and down.
	s := newSpace(t, nil, dynamics.Config{Gravity: fine(-0.5), SleepTicks: 65535})
	mustAdd(t, s, platform(10), cube(2, 11, 11, 8), cube(3, 11, 11, 40))
	mustStep(t, s, 5)
	for range 400 {
		drive(t, s)
		mustStep(t, s, 1)
		mustSupport(t, s, 2, dynamics.OnBody, 1)
		mustSupport(t, s, 3, dynamics.OnBody, 2)
		mustSupport(t, s, 1, dynamics.OnFloor, 0)
	}
}

func TestSupportPrefersWhatStaysAndRespectsLayers(t *testing.T) {
	t.Parallel()

	// A surface at the floor's height is named before the floor. A body whose mask excludes
	// the crate under it does not stand on the crate, and one whose mask admits it does.
	surface := collide.Surface{ID: 4, Footprint: area(5, 5, 9, 9), Low: 0, High: 0}
	s := terrain(t, nil, []collide.Surface{surface}, dynamics.Config{})
	crate := cube(2, 5, 5, 0)
	crate.Shape.Layer = 2
	excluded := cube(1, 5, 5, 32)
	excluded.Shape.Mask = 1
	admitted := cube(3, 7, 7, 32)
	underAdmitted := cube(4, 7, 7, 0)
	underAdmitted.Shape.Layer = 2
	mustAdd(t, s, crate, excluded, admitted, underAdmitted)
	mustSupport(t, s, 2, dynamics.OnSurface, 4)
	mustSupport(t, s, 1, dynamics.NoSupport, 0)
	mustSupport(t, s, 3, dynamics.OnBody, 4)
}

func TestSupportAgreesWithSupportedAndLeavesTheStateAlone(t *testing.T) {
	t.Parallel()

	probed := terraceScene(t, func([]dynamics.BodyDef) {})
	plain := terraceScene(t, func([]dynamics.BodyDef) {})
	var onBody int
	for range 400 {
		drive(t, probed)
		drive(t, plain)
		mustStep(t, probed, 1)
		mustStep(t, plain, 1)
		for id := uint64(1); id <= 15; id++ {
			kind, _ := probed.Support(id)
			if body(t, probed, id).Supported && (kind == dynamics.NoSupport || kind == dynamics.OnBody) {
				t.Fatalf("tick %d: body %d is Supported but Support says %d", probed.Tick(), id, kind)
			}
			if kind == dynamics.OnBody {
				onBody++
			}
		}
		if probed.Hash() != plain.Hash() {
			t.Fatalf("tick %d: asking for the support changed the state", probed.Tick())
		}
	}
	if onBody == 0 {
		t.Error("no body stood on a body in the scene, so the check proved nothing")
	}
}

func TestSupportAllocatesNothing(t *testing.T) {
	s := terraceScene(t, func([]dynamics.BodyDef) {})
	for range 100 {
		drive(t, s)
		mustStep(t, s, 1)
	}
	if n := testing.AllocsPerRun(20, func() {
		for id := uint64(1); id <= 15; id++ {
			s.Support(id)
		}
	}); n != 0 {
		t.Errorf("Support allocates %v times", n)
	}
}

// TestSupportOfBodiesAgreesWithSupportedInRandomScenes checks 256 bodies of every kind,
// bouncing, sliding, and stacking among solids, for 1,500 ticks. A body that Supported
// reports and that is not rising stands on a solid, a surface, or the floor.
func TestSupportOfBodiesAgreesWithSupportedInRandomScenes(t *testing.T) {
	t.Parallel()

	var counts [dynamics.OnBody + 1]int
	for seed := uint64(1); seed <= 3; seed++ {
		s := scatter(t, seed, 256, func([]dynamics.BodyDef) {})
		for range 1500 {
			mustStep(t, s, 1)
			for id := uint64(1); id <= 256; id++ {
				b, ok := s.Body(id)
				if !ok {
					continue
				}
				kind, _ := s.Support(id)
				counts[kind]++
				if b.Supported && b.Velocity.Z <= 0 &&
					(kind == dynamics.NoSupport || kind == dynamics.OnBody) {
					t.Fatalf("seed %d tick %d: body %d is Supported but Support says %d",
						seed, s.Tick(), id, kind)
				}
			}
		}
	}
	for kind := dynamics.NoSupport; kind <= dynamics.OnBody; kind++ {
		if kind != dynamics.OnSurface && counts[kind] == 0 { // The scene has no surface.
			t.Errorf("no body ever had support kind %d, so the check proved nothing", kind)
		}
	}
}
