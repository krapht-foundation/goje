package main

import (
	"io/fs"
	"testing"

	"github.com/krapht-foundation/goje/engine"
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

func TestKeyMovesTomatoOnePixelPerTick(t *testing.T) {
	hold, current := start(t)
	x := current().x
	hold(engine.KeyD, 5)
	if got := current().x; got != x+5 {
		t.Fatalf("x is %d after five ticks to the right, want %d", got, x+5)
	}
}

func TestWallStopsTomato(t *testing.T) {
	hold, current := start(t)
	hold(engine.KeyA, 300)
	// The wall column ends at x=cell, and the tomato's left foot stops at it.
	if got, want := current().x-halfFoot, cell; got != want {
		t.Fatalf("left foot is at %d after walking into the wall, want %d", got, want)
	}
}
