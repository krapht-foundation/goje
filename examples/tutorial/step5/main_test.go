package main

import (
	"io/fs"
	"testing"

	"github.com/krapht-foundation/goje/engine"
)

// cues records the sounds that the game asks for, in place of a speaker.
type cues []int

func (c *cues) Play(cue int, _, _ float32) { *c = append(*c, cue) }
func (*cues) Clear()                       {}

// start runs the game headlessly and returns a function that holds keys for a number of
// ticks, one that reads the current scene, and the sounds that the game has played.
func start(
	tb testing.TB,
) (hold func(keys engine.Keys, ticks int), current func() *scene, played *cues) {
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
	played = new(cues)
	runtime.SetSoundOutput(played)
	tb.Cleanup(func() { _ = runtime.Stop() })
	hold = func(keys engine.Keys, ticks int) {
		for range ticks {
			if err := runtime.Step(engine.Input{Held: keys}); err != nil {
				tb.Fatal(err)
			}
		}
	}
	return hold, func() *scene { return latest }, played
}

func TestTokenPlaysItsSound(t *testing.T) {
	hold, _, played := start(t)
	hold(engine.KeyD, 100)
	if len(*played) != 0 {
		t.Fatalf("sounds %v played before any token", *played)
	}
	hold(engine.KeyD, 100)
	if len(*played) != 1 || (*played)[0] != popCue {
		t.Fatalf("sounds %v after one token, want one pop", *played)
	}
}

func TestClipFollowsTheState(t *testing.T) {
	hold, current, _ := start(t)
	hold(0, 1)
	idle, _ := current().player.Frame()
	hold(engine.KeyD, 1)
	walking, _ := current().player.Frame()
	if walking.Source == idle.Source {
		t.Fatal("the tomato shows its idle frame while it walks")
	}
	hold(0, 1)
	if again, _ := current().player.Frame(); again.Source != idle.Source {
		t.Fatalf(
			"the tomato shows %v after stopping, want the first idle frame %v",
			again.Source,
			idle.Source,
		)
	}
	// The chaser always walks.
	if chase, _ := current().chaser.player.Frame(); chase.Source == idle.Source {
		t.Fatal("the chaser shows an idle frame")
	}
}

func TestScoreAfterTwoTokens(t *testing.T) {
	hold, current, _ := start(t)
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
	hold, current, _ := start(t)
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
