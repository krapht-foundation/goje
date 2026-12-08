package flow_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/krapht-foundation/goje/engine"
	"github.com/krapht-foundation/goje/engine/flow"
	"github.com/krapht-foundation/goje/engine/replay"
)

// receiver is a fake that also takes the value of a screen above it.
type receiver struct {
	fake
	got []any
}

func (r *receiver) Returned(v any) {
	*r.log = append(*r.log, fmt.Sprintf("returned %s %v", r.name, v))
	r.got = append(r.got, v)
}

func update(t *testing.T, scene engine.Scene) {
	t.Helper()
	if _, err := scene.Update(engine.Tick{}); err != nil {
		t.Fatal(err)
	}
}

func TestPopWithGivesTheValueToTheSceneBelowAfterTheExit(t *testing.T) {
	var calls log
	dialog := &fake{name: "dialog", log: &calls, results: []flow.Result{flow.PopWith(42)}}
	game := &receiver{
		name: "game", log: &calls, results: []flow.Result{flow.Push(factory(dialog))},
	}
	scene := start2(t, game)
	update(t, scene)
	calls = calls[:0]
	update(t, scene)
	want(t, &calls, "update dialog", "exit dialog", "returned game 42")
	if flow.Top(scene) != flow.Scene(game) {
		t.Fatal("the game is not on top after the pop")
	}
}

func TestPopGivesNoValueAndASceneWithoutReceiverIgnoresOne(t *testing.T) {
	var calls log
	dialog := &fake{name: "dialog", log: &calls, results: []flow.Result{flow.Pop()}}
	game := &receiver{
		name: "game", log: &calls, results: []flow.Result{flow.Push(factory(dialog))},
	}
	scene := start2(t, game)
	update(t, scene)
	update(t, scene)
	if len(game.got) != 0 {
		t.Fatalf("a plain Pop gave %v", game.got)
	}
	plain := &fake{name: "plain", log: &calls, results: []flow.Result{flow.Push(factory(&fake{
		name: "top", log: &calls, results: []flow.Result{flow.PopWith("ignored")},
	}))}}
	scene = start(t, plain)
	update(t, scene)
	update(t, scene) // No Receiver: nothing to call and no error.
	if flow.Top(scene) != flow.Scene(plain) {
		t.Fatal("the plain scene is not on top")
	}
}

func TestPopWithOnTheOnlySceneIsAnError(t *testing.T) {
	var calls log
	scene := start(t, &fake{name: "only", log: &calls, results: []flow.Result{flow.PopWith(1)}})
	if _, err := scene.Update(engine.Tick{}); !errors.Is(err, flow.ErrEmpty) {
		t.Fatalf("error %v, want ErrEmpty", err)
	}
}

func TestResetExitsEverySceneTopDownAndLeavesTheNewRoot(t *testing.T) {
	var calls log
	title := &fake{name: "title", log: &calls, hash: 9}
	pause := &fake{name: "pause", log: &calls, results: []flow.Result{flow.Reset(factory(title))}}
	options := &fake{name: "options", log: &calls, results: []flow.Result{flow.Push(factory(pause))}}
	game := &fake{name: "game", log: &calls, results: []flow.Result{flow.Push(factory(options))}}
	scene := start(t, game)
	update(t, scene)
	update(t, scene)
	if _, err := scene.Update(engine.Tick{}); err != nil {
		t.Fatal(err)
	}
	// The pause screen updated last. The title is entered before anything exits.
	want(t, &calls, "enter game", "update game", "enter options", "update options", "enter pause",
		"update pause", "enter title", "exit pause", "exit options", "exit game")
	if flow.Top(scene) != flow.Scene(title) {
		t.Fatal("the title is not on top")
	}
	// One scene is left: a pop is an error, and the hash is the depth of one with the title's.
	title.results = []flow.Result{flow.Pop()}
	if _, err := scene.Update(engine.Tick{}); !errors.Is(err, flow.ErrEmpty) {
		t.Fatalf("a pop after Reset gave %v, want ErrEmpty", err)
	}
	fresh := start(t, &fake{name: "x", log: &calls, hash: 9})
	if scene.(engine.Hasher).StateHash() != fresh.(engine.Hasher).StateHash() {
		t.Fatal("a reset stack does not hash as a stack of its root alone")
	}
}

func TestAFailedResetLeavesTheStackAsItWas(t *testing.T) {
	var calls log
	boom := errors.New("boom")
	bad := &fake{name: "bad", log: &calls, enterErr: boom}
	top := &fake{name: "top", log: &calls, results: []flow.Result{flow.Reset(factory(bad))}}
	game := &fake{name: "game", log: &calls, results: []flow.Result{flow.Push(factory(top))}}
	scene := start(t, game)
	update(t, scene)
	calls = calls[:0]
	if _, err := scene.Update(engine.Tick{}); !errors.Is(err, boom) {
		t.Fatalf("error %v, want the Enter error", err)
	}
	want(t, &calls, "update top", "enter bad")
	if flow.Top(scene) != flow.Scene(top) {
		t.Fatal("the stack changed after a failed Reset")
	}
}

// snapper is a root with a snapshot, so that Reset's new root can be told from the old one.
type snapper struct {
	fake
	data string
}

func (s *snapper) Snapshot() ([]byte, error) { return []byte(s.data), nil }
func (s *snapper) Restore([]byte) error      { return nil }

func TestSnapshotAfterResetIsTheNewRoots(t *testing.T) {
	var calls log
	next := &snapper{name: "next", log: &calls, data: "new"}
	game := &snapper{data: "old"}
	game.fake = fake{name: "game", log: &calls, results: []flow.Result{
		flow.Reset(func() flow.Scene { return next }),
	}}
	scene := start2(t, game)
	if data, _ := scene.(engine.Snapshotter).Snapshot(); string(data) != "old" {
		t.Fatalf("snapshot %q before Reset", data)
	}
	update(t, scene)
	if data, _ := scene.(engine.Snapshotter).Snapshot(); string(data) != "new" {
		t.Fatalf("snapshot %q after Reset, want the new root's", data)
	}
}

func start2(t *testing.T, root flow.Scene) engine.Scene {
	t.Helper()
	scene := flow.New(func() flow.Scene { return root })()
	if err := scene.Enter(); err != nil {
		t.Fatal(err)
	}
	return scene
}

func TestRestoreDropsScenesWithoutGivingThemAValue(t *testing.T) {
	var calls log
	dialog := &fake{name: "dialog", log: &calls}
	game := &snapper{}
	game.fake = fake{name: "game", log: &calls, results: []flow.Result{flow.Push(factory(dialog))}}
	rcv := &receiverSnapper{snapper: game}
	scene := start2(t, rcv)
	update(t, scene)
	if err := scene.(engine.Snapshotter).Restore(nil); err != nil {
		t.Fatal(err)
	}
	if len(rcv.got) != 0 {
		t.Fatalf("Restore gave the root %v", rcv.got)
	}
}

type receiverSnapper struct {
	*snapper
	got []any
}

func (r *receiverSnapper) Returned(v any) { r.got = append(r.got, v) }

// picker is a root that opens a chooser and keeps what the chooser returns in state that it hashes.
type picker struct {
	choice  int
	pending bool
}

func (p *picker) Enter() error       { return nil }
func (p *picker) Exit()              {}
func (p *picker) Draw(engine.Canvas) {}

func (p *picker) StateHash() uint64 { return uint64(p.choice)<<1 | b2u(p.pending) } // #nosec G115 -- small.
func (p *picker) Returned(v any)    { p.choice, p.pending = v.(int), false }
func (p *picker) Update(tick engine.Tick) (flow.Result, error) {
	if tick.Input.Pressed.Has(engine.KeyEnter) && !p.pending {
		p.pending = true
		return flow.Push(func() flow.Scene { return &chooser{} }), nil
	}
	return flow.Result{}, nil
}

func b2u(b bool) uint64 {
	if b {
		return 1
	}
	return 0
}

// chooser picks 1 for 1 and 2 for 2, and returns it.
type chooser struct{}

func (*chooser) Enter() error       { return nil }
func (*chooser) Exit()              {}
func (*chooser) Draw(engine.Canvas) {}
func (*chooser) Update(tick engine.Tick) (flow.Result, error) {
	switch {
	case tick.Input.Pressed.Has(engine.Key1):
		return flow.PopWith(1), nil
	case tick.Input.Pressed.Has(engine.Key2):
		return flow.PopWith(2), nil
	}
	return flow.Result{}, nil
}

func TestARecordedRunWithAReturnedValueReplaysToTheSameHash(t *testing.T) {
	game := replay.Meta{Game: "flowreturn", Content: 1}
	var last *picker
	root := func() flow.Scene { last = &picker{}; return last }
	inputs := []engine.Keys{engine.KeyEnter, 0, engine.Key2, engine.KeyEnter, engine.Key1}
	recorder, err := replay.NewRecorder(game, nil, len(inputs))
	if err != nil {
		t.Fatal(err)
	}
	runtime, err := engine.Start(replay.Record(flow.New(root), recorder))
	if err != nil {
		t.Fatal(err)
	}
	for i, keys := range inputs {
		if err := runtime.Step(engine.Input{Pressed: keys, Held: keys}); err != nil {
			t.Fatalf("tick %d: %v", i, err)
		}
	}
	recording := recorder.Finish()
	if err := runtime.Stop(); err != nil {
		t.Fatal(err)
	}
	if last.choice != 1 || last.pending {
		t.Fatalf("the picker holds choice %d, pending %v, want 1 and false", last.choice, last.pending)
	}
	if err := replay.Verify(flow.New(root), recording, game); err != nil {
		t.Fatal(err)
	}
}
