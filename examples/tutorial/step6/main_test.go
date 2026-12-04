package main

import (
	"image"
	"image/color"
	"io/fs"
	"testing"

	"github.com/krapht-foundation/goje/engine"
	"github.com/krapht-foundation/goje/engine/gmath"
	"github.com/krapht-foundation/goje/engine/replay"
	"github.com/krapht-foundation/goje/engine/save"
	"github.com/krapht-foundation/goje/platform"
)

// memory is a store that keeps its values in a map, in place of a file or local storage.
type memory map[string][]byte

func (m memory) Put(key string, value []byte) error {
	m[key] = append([]byte(nil), value...)
	return nil
}
func (m memory) Delete(key string) error { delete(m, key); return nil }

func (m memory) Get(key string) ([]byte, error) {
	value, ok := m[key]
	if !ok {
		return nil, platform.ErrNotFound
	}
	return append([]byte(nil), value...), nil
}

// nothing is a canvas that draws nothing, so that Draw can run without a window.
type nothing struct{}

func (nothing) Clear(color.NRGBA)                                                {}
func (nothing) Rect(_, _, _, _ float32, _ color.NRGBA)                           {}
func (nothing) Line(_, _, _, _, _ float32, _ color.NRGBA)                        {}
func (nothing) Image(_ image.Rectangle, _, _, _, _ float32)                      {}
func (nothing) ImageTinted(_ image.Rectangle, _, _, _, _ float32, _ color.NRGBA) {}
func (nothing) Push(gmath.Affine)                                                {}
func (nothing) Pop()                                                             {}
func (nothing) Layer(int)                                                        {}
func (nothing) Alpha() float64                                                   { return 1 }

// newFactory loads the game over a store.
func newFactory(tb testing.TB, store platform.Store) (engine.SceneFactory, replay.Meta) {
	tb.Helper()
	root, err := fs.Sub(files, "assets")
	if err != nil {
		tb.Fatal(err)
	}
	_, factory, err := load(root, store)
	if err != nil {
		tb.Fatal(err)
	}
	meta, err := metaOf(root)
	if err != nil {
		tb.Fatal(err)
	}
	return factory, meta
}

// run steps the game's whole stack of screens directly, so that a test can read its hash.
type run struct {
	tb    testing.TB
	scene engine.Scene
}

func newRun(tb testing.TB, factory engine.SceneFactory) run {
	tb.Helper()
	scene := factory()
	if err := scene.Enter(); err != nil {
		tb.Fatal(err)
	}
	tb.Cleanup(scene.Exit)
	return run{tb, scene}
}

func (r run) step(in engine.Input) {
	r.tb.Helper()
	if _, err := r.scene.Update(engine.Tick{Input: in}); err != nil {
		r.tb.Fatal(err)
	}
}

func (r run) hold(keys engine.Keys, ticks int) {
	r.tb.Helper()
	for range ticks {
		r.step(engine.Input{Held: keys})
	}
}

// press is one tick in which Enter goes down.
func (r run) press() { r.step(engine.Input{Pressed: engine.KeyEnter, Held: engine.KeyEnter}) }

func (r run) hash() uint64 {
	hasher, ok := r.scene.(engine.Hasher)
	if !ok {
		r.tb.Fatal("the screens have no state hash")
	}
	return hasher.StateHash()
}

// clear plays the level through: along the top row and down the east column to two
// tokens, then along the bottom row and up the west column to the third.
func (r run) clear() {
	r.hold(engine.KeyD, 200)
	r.hold(engine.KeyS, 120)
	r.hold(engine.KeyA, 200)
	r.hold(engine.KeyW, 60)
}

// saved is the best score in a store, or -1 when it has none.
func saved(tb testing.TB, store memory, meta replay.Meta) int {
	tb.Helper()
	data, ok := store[bestKey]
	if !ok {
		return -1
	}
	got, payload, err := save.Decode(data)
	if err != nil || got.Check(meta) != nil || len(payload) != 4 {
		tb.Fatalf("the stored best score is not a valid save: %v", err)
	}
	return int(payload[3])
}

func TestTitleWaitsForConfirmation(t *testing.T) {
	factory, _ := newFactory(t, nil)
	r := newRun(t, factory)
	title := r.hash()
	r.hold(engine.KeyD|engine.KeyS, 30)
	if r.hash() != title {
		t.Fatal("the title reacted to movement keys")
	}
	r.press()
	started := r.hash()
	if started == title {
		t.Fatal("Enter did not start the level")
	}
	r.hold(0, 10)
	if r.hash() == started {
		t.Fatal("the level does not run: the chaser stands still")
	}
}

func TestBestScoreIsSavedAndRestored(t *testing.T) {
	store := memory{}
	factory, meta := newFactory(t, store)
	r := newRun(t, factory)
	r.press()
	if got := saved(t, store, meta); got != -1 {
		t.Fatalf("a score is saved before any token: %d", got)
	}
	r.clear()
	if got := saved(t, store, meta); got != 3 {
		t.Fatalf("saved best score is %d after clearing the level, want 3", got)
	}
	// A new process reads the store again.
	if got := newSession(store, meta).best; got != 3 {
		t.Fatalf("best score is %d after a restart of the game, want 3", got)
	}
	// A save made for other content is not taken as this game's.
	other := replay.Meta{Game: gameName, Content: meta.Content + 1}
	if got := newSession(store, other).best; got != 0 {
		t.Fatalf("a foreign save gave the best score %d, want 0", got)
	}
	store[bestKey][len(store[bestKey])-1] ^= 1
	if got := newSession(store, meta).best; got != 0 {
		t.Fatalf("a damaged save gave the best score %d, want 0", got)
	}
}

func TestClearedLevelReturnsToTitle(t *testing.T) {
	factory, _ := newFactory(t, nil)
	r := newRun(t, factory)
	title := r.hash()
	r.press()
	r.clear()
	r.hold(0, 5)
	if r.hash() == title {
		t.Fatal("the level ended before the player confirmed")
	}
	r.press()
	if r.hash() != title {
		t.Fatal("Enter after the cleared message did not return to the title")
	}
}

func TestTouchingTheChaserRestartsAndKeepsTheBestScore(t *testing.T) {
	store := memory{}
	factory, meta := newFactory(t, store)
	r := newRun(t, factory)
	r.press()
	fresh := r.hash()
	// Take the first token, go down to the chaser's row, and walk into it.
	r.hold(engine.KeyD, 200)
	r.hold(engine.KeyS, 32)
	for range 100 {
		r.hold(engine.KeyA, 1)
		if r.hash() == fresh {
			break
		}
	}
	if r.hash() != fresh {
		t.Fatal("touching the chaser did not restart the level")
	}
	if got := saved(t, store, meta); got != 1 {
		t.Fatalf("saved best score is %d after losing with one token, want 1", got)
	}
}

func TestRecordedRunPlaysTheSameTwice(t *testing.T) {
	factory, meta := newFactory(t, memory{})
	recorder, err := replay.NewRecorder(meta, nil, 1000)
	if err != nil {
		t.Fatal(err)
	}
	runtime, err := engine.Start(replay.Record(factory, recorder))
	if err != nil {
		t.Fatal(err)
	}
	steps := []struct {
		in    engine.Input
		ticks int
	}{
		{engine.Input{Pressed: engine.KeyEnter}, 1},
		{engine.Input{Held: engine.KeyD}, 200},
		{engine.Input{Held: engine.KeyS}, 120},
		{engine.Input{Held: engine.KeyA}, 200},
		{engine.Input{Held: engine.KeyW}, 60},
	}
	for _, s := range steps {
		for range s.ticks {
			if err := runtime.Step(s.in); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := runtime.Draw(nothing{}); err != nil {
		t.Fatal(err)
	}
	if err := runtime.Stop(); err != nil {
		t.Fatal(err)
	}
	recording := recorder.Finish()
	// Each pass plays the recording from a fresh start and compares the hash of the state at
	// every checkpoint with the one that the recording holds.
	for pass := 1; pass <= 2; pass++ {
		if err := replay.Verify(factory, recording, meta); err != nil {
			t.Fatalf("pass %d: %v", pass, err)
		}
	}
}

func TestScreensDraw(t *testing.T) {
	factory, _ := newFactory(t, nil)
	runtime, err := engine.Start(factory)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = runtime.Stop() }()
	for range 2 {
		if err := runtime.Draw(nothing{}); err != nil {
			t.Fatal(err)
		}
		if err := runtime.Step(engine.Input{Pressed: engine.KeyEnter}); err != nil {
			t.Fatal(err)
		}
	}
}
