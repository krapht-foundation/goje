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

func TestKeyMovesTomatoBySpeed(t *testing.T) {
	hold, current := start(t)
	before := current().pos
	hold(engine.KeyD, 3)
	if got, want := current().pos.X-before.X, 3*speed; got != want {
		t.Fatalf("moved %d units in 3 ticks, want %d", got, want)
	}
}

func TestWallStopsTomatoFlush(t *testing.T) {
	hold, current := start(t)
	// The room is 14 cells wide and 9 high, with a wall one cell thick all round.
	hold(engine.KeyD, 300)
	if got, want := current().body().Footprint.Max.X, fixed.FromInt(13); got != want {
		t.Fatalf("right edge is %d after walking into the east wall, want exactly %d", got, want)
	}
	// Holding down as well slides along the wall to the corner.
	hold(engine.KeyD|engine.KeyS, 300)
	if got, want := current().body().
		Footprint.Max, (fixed.Vec2{X: fixed.FromInt(13), Y: fixed.FromInt(8)}); got != want {
		t.Fatalf("corner is %v, want %v", got, want)
	}
}

func TestInnerWallStopsTomato(t *testing.T) {
	hold, current := start(t)
	// Twenty ticks down put the tomato in the row of the wall block that spans x=2..4.
	hold(engine.KeyS, 20)
	hold(engine.KeyD, 100)
	if got, want := current().body().Footprint.Max.X, fixed.FromInt(2); got != want {
		t.Fatalf("right edge is %d next to the wall block, want exactly %d", got, want)
	}
}
