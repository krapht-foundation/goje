package flow_test

import (
	"errors"
	"testing"

	"github.com/krapht-foundation/goje/engine"
	"github.com/krapht-foundation/goje/engine/flow"
)

// plain is an engine scene with a hash and a snapshot that asks for the transition it holds.
type plain struct {
	updates, exits int
	next           engine.Transition
}

func (*plain) Enter() error { return nil }
func (p *plain) Update(engine.Tick) (engine.Transition, error) {
	p.updates++
	return p.next, nil
}
func (*plain) Draw(engine.Canvas)          {}
func (p *plain) Exit()                     { p.exits++ }
func (p *plain) StateHash() uint64         { return uint64(p.updates) + 100 }
func (p *plain) Snapshot() ([]byte, error) { return []byte{byte(p.updates)}, nil }
func (p *plain) Restore(b []byte) error {
	if len(b) != 1 {
		return errors.New("bad snapshot")
	}
	p.updates = int(b[0])
	return nil
}

func TestWrapForwardsHashAndSnapshotAndExit(t *testing.T) {
	game := &plain{}
	root := flow.Wrap(func() engine.Scene { return game })
	scene := flow.New(root)()
	if err := scene.Enter(); err != nil {
		t.Fatal(err)
	}
	if _, err := scene.Update(engine.Tick{}); err != nil || game.updates != 1 {
		t.Fatalf("after one update: %d updates, error %v", game.updates, err)
	}
	// The wrapped scene's hash is mixed into the stack's, so a replay checkpoint sees it.
	before := scene.(engine.Hasher).StateHash()
	if _, err := scene.Update(engine.Tick{}); err != nil {
		t.Fatal(err)
	}
	if scene.(engine.Hasher).StateHash() == before {
		t.Error("the stack's hash ignored the wrapped scene's state")
	}
	snap, err := scene.(engine.Snapshotter).Snapshot()
	if err != nil || len(snap) != 1 || snap[0] != 2 {
		t.Fatalf("Snapshot = %v, %v", snap, err)
	}
	game.updates = 0
	if err = scene.(engine.Snapshotter).Restore(snap); err != nil || game.updates != 2 {
		t.Fatalf("Restore: %d updates, error %v", game.updates, err)
	}
	scene.Exit()
	if game.exits != 1 {
		t.Errorf("Exit called %d times, want 1", game.exits)
	}
}

func TestWrapPassesAReplacementToTheRuntime(t *testing.T) {
	next := func() engine.Scene { return &plain{} }
	game := &plain{next: engine.Replace(next)}
	scene := flow.New(flow.Wrap(func() engine.Scene { return game }))()
	if err := scene.Enter(); err != nil {
		t.Fatal(err)
	}
	got, err := scene.Update(engine.Tick{})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := got.Replacement(); !ok {
		t.Fatal("a wrapped Replace did not reach the runtime")
	}
}

func TestWrapRejectsANilSceneAndReportsASceneThatCannotSnapshot(t *testing.T) {
	scene := flow.New(flow.Wrap(func() engine.Scene { return nil }))()
	if err := scene.Enter(); err == nil {
		t.Error("Enter accepted a nil engine scene")
	}
	scene = flow.New(flow.Wrap(func() engine.Scene { return struct{ engine.Scene }{&plain{}} }))()
	if err := scene.Enter(); err != nil {
		t.Fatal(err)
	}
	if _, err := scene.(engine.Snapshotter).Snapshot(); err == nil {
		t.Error("Snapshot succeeded for a scene that cannot snapshot")
	}
}

func TestWrapRestartMakesTheGameAgain(t *testing.T) {
	made := 0
	game := func() engine.Scene {
		made++
		return &plain{next: engine.Restart()}
	}
	runtime, err := engine.Start(flow.New(flow.Wrap(game)))
	if err != nil {
		t.Fatal(err)
	}
	if err = runtime.Step(engine.Input{}); err != nil {
		t.Fatal(err)
	}
	if made != 2 {
		t.Errorf("the game was made %d times after a restart, want 2", made)
	}
	if err = runtime.Stop(); err != nil {
		t.Fatal(err)
	}
}

// devPlain adds overlay lines to plain.
type devPlain struct{ plain }

func (*devPlain) DevLines() []string { return []string{"ROOM 3"} }

func TestRuntimeDevLinesComeFromTheTopScreen(t *testing.T) {
	rt, err := engine.Start(flow.New(flow.Wrap(func() engine.Scene { return &plain{} })))
	if err != nil {
		t.Fatal(err)
	}
	defer rt.Stop()
	if got := rt.DevLines(); got != nil {
		t.Fatalf("a screen without lines gave %q", got)
	}
	rt, err = engine.Start(flow.New(flow.Wrap(func() engine.Scene { return &devPlain{} })))
	if err != nil {
		t.Fatal(err)
	}
	defer rt.Stop()
	if got := rt.DevLines(); len(got) != 1 || got[0] != "ROOM 3" {
		t.Fatalf("DevLines = %q; want the wrapped scene's ROOM 3", got)
	}
}
