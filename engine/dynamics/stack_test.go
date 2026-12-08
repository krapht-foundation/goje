package dynamics_test

import (
	"math"
	"testing"

	"github.com/krapht-foundation/goje/engine/collide"
	"github.com/krapht-foundation/goje/engine/dynamics"
	"github.com/krapht-foundation/goje/engine/fixed"
)

// Stack-and-bounce scene IDs. The scene is the reference for G27: stacks of bodies of
// different masses that fall and settle, one of them on a pedestal, a ball that bounces
// on the floor, and a body that bounces between a wall and a stack.
const (
	stackFirst  = 1 // Five bodies, IDs 1 to 5, bottom to top.
	towerFirst  = 6 // Three bodies on the pedestal, IDs 6 to 8.
	ballID      = 9
	sliderID    = 10
	pedestalTop = 16
)

// stackScene builds the scene on a board of 40 by 40 tiles with gravity and a floor.
func stackScene(tb testing.TB) *dynamics.Space {
	tb.Helper()
	solids := []collide.Shape{
		{ID: 1, Footprint: area(12, 5, 13, 6), Vertical: collide.Interval{Bottom: 0, Top: pedestalTop}},
		{ID: 2, Footprint: area(30, 20, 31, 21), Vertical: collide.Interval{Bottom: 0, Top: 96}},
	}
	s := newSpace(tb, solids, dynamics.Config{Gravity: fine(-0.5)})
	for i, mass := range []float64{1, 2, 1, 4, 1} {
		def := cube(
			uint64(stackFirst+i),
			5,
			5,
			int32(i)*36,
		) // Each starts 4 pixels above the one below.
		def.Mass = fine(mass)
		mustAdd(tb, s, def)
	}
	for i := range 3 {
		def := cube(uint64(towerFirst+i), 12, 5, pedestalTop+int32(i)*36)
		def.Mass = fine(1 + float64(i))
		mustAdd(tb, s, def)
	}
	ball := cube(ballID, 20, 5, 150)
	ball.Shape.Kind = collide.Circle
	ball.Restitution = fine(0.8)
	ball.Friction = 0
	mustAdd(tb, s, ball)
	// The slider goes at the wall, bounces off it without loss, and comes back along the floor.
	slider := cube(sliderID, 24, 20, 0)
	slider.Velocity.X = fine(0.1)
	slider.Restitution, slider.Friction = fixed.FineOne, 0
	mustAdd(tb, s, slider)
	return s
}

// TestStackAndBounceScene runs the scene and checks what it shows: the stacks stand on
// their supports and sleep, the ball's bounces follow a floating-point reference, and the
// slider returns from the wall at the speed it arrived. Its state hash at tick 150 and at
// tick 600 is pinned, and holds on every target, so that a change to the solver of M35
// shows here whether or not it breaks one of those properties.
func TestStackAndBounceScene(t *testing.T) {
	t.Parallel()

	s := stackScene(t)
	var apexes []float64
	apex, rising := 0.0, false
	var hashes [2]uint64
	var returned float64
	for s.Tick() < 600 {
		mustStep(t, s, 1)
		ball := body(t, s, ballID)
		apex = max(apex, fl(ball.Z))
		if ball.Z == 0 && ball.Velocity.Z > 0 {
			rising, apex = true, 0
		}
		if rising && ball.Velocity.Z <= 0 {
			apexes, apex, rising = append(apexes, apex), 0, false
		}
		if v := fl(body(t, s, sliderID).Velocity.X); v < 0 && returned == 0 {
			returned = v
		}
		switch s.Tick() {
		case 150:
			hashes[0] = s.Hash()
		case 600:
			hashes[1] = s.Hash()
		}
	}
	for i := range 5 {
		b := body(t, s, uint64(stackFirst+i))
		if d := fl(b.Z) - float64(i*32); math.Abs(d) > 1 || !b.Asleep {
			t.Errorf("stack body %d rests %.3f px off its place, asleep=%v", i+1, d, b.Asleep)
		}
	}
	for i := range 3 {
		b := body(t, s, uint64(towerFirst+i))
		if d := fl(b.Z) - float64(pedestalTop+i*32); math.Abs(d) > 1 || !b.Asleep {
			t.Errorf("tower body %d rests %.3f px off its place, asleep=%v", i+6, d, b.Asleep)
		}
	}
	want := reference(150, -0.5, 0.8, len(apexes)+1)
	if len(apexes) < 4 {
		t.Fatalf("the ball bounced %d times, want at least 4", len(apexes))
	}
	for i, got := range apexes[:4] {
		if w := want[i+1]; math.Abs(got-w)/w > 0.02 {
			t.Errorf("bounce %d apex %.2f, reference %.2f", i+1, got, w)
		}
	}
	if math.Abs(returned+0.1) > 1.0/256 {
		t.Errorf("the slider came back at %.4f tile per tick, want -0.1 within 1/256", returned)
	}
	if want := [2]uint64{5258146017420353739, 6463848569980886422}; hashes != want {
		t.Errorf("state hashes %d and %d at ticks 150 and 600, want %d and %d",
			hashes[0], hashes[1], want[0], want[1])
	}
}
