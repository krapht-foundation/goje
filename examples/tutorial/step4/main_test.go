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

func TestScoreAfterTwoTokens(t *testing.T) {
	hold, current := start(t)
	if got := current().score; got != 0 {
		t.Fatalf("score starts at %d, want 0", got)
	}
	// Along the top row to the first token, then down the east column to the second.
	hold(engine.KeyD, 200)
	if got := current().score; got != 1 {
		t.Fatalf("score is %d after one token, want 1", got)
	}
	hold(engine.KeyS, 120)
	if got := current().score; got != 2 {
		t.Fatalf("score is %d after two tokens, want 2", got)
	}
	if current().cleared() {
		t.Fatal("the level is cleared with a token left")
	}
}

func TestCollectingEveryTokenClearsTheLevel(t *testing.T) {
	hold, current := start(t)
	hold(engine.KeyD, 200)
	hold(engine.KeyS, 120)
	// Along the bottom row to the west column, and up it to the third token.
	hold(engine.KeyA, 200)
	hold(engine.KeyW, 60)
	if !current().cleared() || current().score != 3 {
		t.Fatalf(
			"cleared is %v with score %d, want a cleared level with 3",
			current().cleared(),
			current().score,
		)
	}
}
