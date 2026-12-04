package main

import (
	"io/fs"
	"testing"

	"github.com/krapht-foundation/goje/engine"
	"github.com/krapht-foundation/goje/engine/fixed"
)

// start runs the game headlessly and returns a function that holds keys for a number of
// ticks, and one that reads the current scene.
func start(tb testing.TB) (hold func(keys engine.Keys, ticks int), current func() *scene) {
	tb.Helper()
	root, err := fs.Sub(files, "assets")
	if err != nil {
		tb.Fatal(err)
	}
	_, factory, err := load(root)
	if err != nil {
		tb.Fatal(err)
	}
	var latest *scene
	runtime, err := engine.Start(func() engine.Scene {
		latest, _ = factory().(*scene)
		return latest
	})
	if err != nil {
		tb.Fatal(err)
	}
	tb.Cleanup(func() { _ = runtime.Stop() })
	hold = func(keys engine.Keys, ticks int) {
		for range ticks {
			if err := runtime.Step(engine.Input{Held: keys}); err != nil {
				tb.Fatal(err)
			}
		}
	}
	return hold, func() *scene { return latest }
}

func TestWalkingOverATokenCollectsIt(t *testing.T) {
	hold, current := start(t)
	if got := len(current().tokens); got != 3 {
		t.Fatalf("the level starts with %d tokens, want 3", got)
	}
	// The token at the east end of the top row is 11 cells away, 176 ticks at two pixels each.
	hold(engine.KeyD, 200)
	if got := len(current().tokens); got != 2 {
		t.Fatalf("%d tokens are left after walking over one, want 2", got)
	}
	// Walking back over the spot does not collect anything again.
	hold(engine.KeyA, 40)
	if got := len(current().tokens); got != 2 {
		t.Fatalf("%d tokens are left after walking back, want 2", got)
	}
}

func TestChaserFollowsItsWaypoints(t *testing.T) {
	hold, current := start(t)
	first := current().chaser.pos
	hold(0, 40)
	if got, want := current().chaser.pos.X-first.X, 40*chaserSpeed; got != want {
		t.Fatalf("the chaser moved %d units in 40 ticks, want %d", got, want)
	}
	// The next waypoint is 9 cells from the first, which is 288 ticks of one pixel.
	hold(0, 300)
	if got := current().chaser.next; got != 2 {
		t.Fatalf("the chaser walks to waypoint %d, want 2", got)
	}
}

func TestTouchingTheChaserRestartsTheLevel(t *testing.T) {
	hold, current := start(t)
	old := current()
	// Walk down to the chaser's row, then right until the faster tomato catches it from behind.
	hold(engine.KeyS, 32)
	for range 300 {
		hold(engine.KeyD, 1)
		if current() != old {
			break
		}
	}
	if current() == old {
		t.Fatal("the level did not restart")
	}
	// The new scene has the tomato back in the middle of cell 1, 1.
	middle := fixed.One + fixed.One/2
	if got, want := current().pos, (fixed.Vec2{X: middle, Y: middle}); got != want {
		t.Fatalf("the tomato is at %v after the restart, want %v", got, want)
	}
}
