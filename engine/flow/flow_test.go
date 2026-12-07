package flow_test

import (
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/krapht-foundation/goje/engine"
	"github.com/krapht-foundation/goje/engine/flow"
	"github.com/krapht-foundation/goje/engine/replay"
)

// log records the calls the scenes receive, in order.
type log []string

// fake is a scene that records its calls and returns the results it is given.
type fake struct {
	name        string
	log         *log
	results     []flow.Result // One per update; then flow.Result{}.
	enterErr    error
	transparent bool
	hash        uint64
	updates     int
}

func (f *fake) Enter() error {
	*f.log = append(*f.log, "enter "+f.name)
	return f.enterErr
}

func (f *fake) Update(engine.Tick) (flow.Result, error) {
	*f.log = append(*f.log, "update "+f.name)
	f.updates++
	if len(f.results) == 0 {
		return flow.Result{}, nil
	}
	r := f.results[0]
	f.results = f.results[1:]
	return r, nil
}

func (f *fake) Draw(engine.Canvas) { *f.log = append(*f.log, "draw "+f.name) }
func (f *fake) Exit()              { *f.log = append(*f.log, "exit "+f.name) }
func (f *fake) Transparent() bool  { return f.transparent }
func (f *fake) StateHash() uint64  { return f.hash }

func factory(f *fake) flow.Factory { return func() flow.Scene { return f } }

func start(t *testing.T, root *fake) engine.Scene {
	t.Helper()
	scene := flow.New(factory(root))()
	if err := scene.Enter(); err != nil {
		t.Fatal(err)
	}
	return scene
}

func want(t *testing.T, got *log, expected ...string) {
	t.Helper()
	if !slices.Equal(*got, expected) {
		t.Fatalf("calls %v, want %v", *got, expected)
	}
	*got = (*got)[:0]
}

func TestPushPopAndReplaceCallTheScenesInOrder(t *testing.T) {
	var calls log
	menu := &fake{name: "menu", log: &calls, transparent: true, results: []flow.Result{flow.Pop()}}
	other := &fake{name: "other", log: &calls}
	game := &fake{name: "game", log: &calls, results: []flow.Result{
		flow.Push(factory(menu)), {}, flow.Replace(factory(other)),
	}}
	scene := start(t, game)
	want(t, &calls, "enter game")

	if _, err := scene.Update(engine.Tick{}); err != nil { // The game pushes the menu.
		t.Fatal(err)
	}
	want(t, &calls, "update game", "enter menu")
	scene.Draw(nil)
	want(t, &calls, "draw game", "draw menu") // The menu is transparent.

	if _, err := scene.Update(engine.Tick{}); err != nil { // Only the menu updates, and pops.
		t.Fatal(err)
	}
	want(t, &calls, "update menu", "exit menu")
	if game.updates != 1 {
		t.Fatalf("the game updated %d times while paused", game.updates)
	}

	if _, err := scene.Update(engine.Tick{}); err != nil {
		t.Fatal(err)
	}
	want(t, &calls, "update game")
	if _, err := scene.Update(engine.Tick{}); err != nil { // Replace enters the new scene first.
		t.Fatal(err)
	}
	want(t, &calls, "update game", "enter other", "exit game")
	scene.Exit()
	want(t, &calls, "exit other")
}

func TestAnOpaqueSceneHidesWhatIsBelow(t *testing.T) {
	var calls log
	top := &fake{name: "top", log: &calls}
	game := &fake{name: "game", log: &calls, results: []flow.Result{flow.Push(factory(top))}}
	scene := start(t, game)
	_, _ = scene.Update(engine.Tick{})
	calls = calls[:0]
	scene.Draw(nil)
	want(t, &calls, "draw top")
}

func TestAFailedEnterLeavesTheStackAsItWas(t *testing.T) {
	var calls log
	boom := errors.New("boom")
	bad := &fake{name: "bad", log: &calls, enterErr: boom}
	game := &fake{
		name:    "game",
		log:     &calls,
		results: []flow.Result{flow.Push(factory(bad)), flow.Replace(factory(bad))},
	}
	scene := start(t, game)
	for range 2 {
		if _, err := scene.Update(engine.Tick{}); !errors.Is(err, boom) {
			t.Fatalf("error %v", err)
		}
	}
	calls = calls[:0]
	scene.Draw(nil)
	want(t, &calls, "draw game")
	scene.Exit()
	want(t, &calls, "exit game") // The scene that failed to enter was never exited.
}

func TestPoppingTheOnlySceneIsAnError(t *testing.T) {
	var calls log
	lone := &fake{name: "lone", log: &calls, results: []flow.Result{flow.Pop()}}
	if _, err := start(t, lone).Update(engine.Tick{}); !errors.Is(err, flow.ErrEmpty) {
		t.Fatalf("pop of the root: %v", err)
	}
}

func TestPushPastTheDepthLimitIsAnError(t *testing.T) {
	var calls log
	var next flow.Factory
	level := 0
	next = func() flow.Scene {
		level++
		return &fake{
			name:    fmt.Sprint("level", level),
			log:     &calls,
			results: []flow.Result{flow.Push(next)},
		}
	}
	scene := flow.New(next)()
	if err := scene.Enter(); err != nil {
		t.Fatal(err)
	}
	var err error
	for range flow.MaxDepth + 1 {
		if _, err = scene.Update(engine.Tick{}); err != nil {
			break
		}
	}
	if !errors.Is(err, flow.ErrDepth) {
		t.Fatalf("error %v after %d scenes", err, level)
	}
}

func TestAnEngineTransitionPassesThrough(t *testing.T) {
	var calls log
	game := &fake{name: "game", log: &calls, results: []flow.Result{flow.Engine(engine.Restart())}}
	scene := start(t, game)
	transition, err := scene.Update(engine.Tick{})
	if err != nil {
		t.Fatal(err)
	}
	// A restart has no replacement factory, and the zero transition is neither; Restart must reach
	// the runtime.
	runtime, err := engine.Start(flow.New(func() flow.Scene {
		return &fake{name: "game", log: &calls, results: []flow.Result{flow.Engine(engine.Restart())}}
	}))
	if err != nil {
		t.Fatal(err)
	}
	calls = calls[:0]
	if err := runtime.Step(engine.Input{}); err != nil {
		t.Fatal(err)
	}
	want(t, &calls, "update game", "exit game", "enter game")
	_ = transition
}

func TestTheStackHashesEveryScene(t *testing.T) {
	var calls log
	menu := &fake{name: "menu", log: &calls, hash: 7}
	game := &fake{
		name:    "game",
		log:     &calls,
		hash:    5,
		results: []flow.Result{flow.Push(factory(menu))},
	}
	scene := start(t, game)
	before := scene.(engine.Hasher).StateHash()
	_, _ = scene.Update(engine.Tick{})
	if scene.(engine.Hasher).StateHash() == before {
		t.Fatal("the hash ignores a pushed scene")
	}
}

// counter is a replayable root scene: it counts the presses of Space and pushes a pause scene on
// Escape.
type counter struct {
	count  int
	paused *pause
}

type pause struct{}

func (c *counter) Enter() error       { return nil }
func (c *counter) Exit()              {}
func (c *counter) Draw(engine.Canvas) {}
func (c *counter) StateHash() uint64  { return uint64(c.count) } // #nosec G115 -- small.
func (c *counter) Update(tick engine.Tick) (flow.Result, error) {
	if tick.Input.Pressed.Has(engine.KeyEscape) {
		c.paused = &pause{}
		return flow.Push(func() flow.Scene { return c.paused }), nil
	}
	if tick.Input.Pressed.Has(engine.KeySpace) {
		c.count++
	}
	return flow.Result{}, nil
}

func (p *pause) Enter() error       { return nil }
func (p *pause) Exit()              {}
func (p *pause) Draw(engine.Canvas) {}
func (p *pause) Transparent() bool  { return true }
func (p *pause) Update(tick engine.Tick) (flow.Result, error) {
	if tick.Input.Pressed.Has(engine.KeyEscape) {
		return flow.Pop(), nil
	}
	return flow.Result{}, nil
}

func TestARecordedRunThatPausesReplaysToTheSameHash(t *testing.T) {
	game := replay.Meta{Game: "flowtest", Content: 1}
	root := func() flow.Scene { return &counter{} }
	inputs := []engine.Keys{
		engine.KeySpace,
		0,
		engine.KeyEscape,
		engine.KeySpace,
		engine.KeySpace,
		engine.KeyEscape,
		engine.KeySpace,
	}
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
	if err := replay.Verify(flow.New(root), recording, game); err != nil {
		t.Fatal(err)
	}
	// The pause froze the count: three presses of Space outside it.
	if n := recording.Ticks(); n != len(inputs) {
		t.Fatalf("%d ticks recorded", n)
	}
}

func TestTopNamesTheScreenOnTopOfTheStack(t *testing.T) {
	var calls log
	game := &fake{name: "game", log: &calls, results: []flow.Result{flow.Pop()}}
	title := &fake{name: "title", log: &calls, results: []flow.Result{flow.Push(factory(game))}}
	scene := start(t, title)
	if flow.Top(scene) != flow.Scene(title) {
		t.Fatalf("Top = %v, want the title", flow.Top(scene))
	}
	if _, err := scene.Update(engine.Tick{}); err != nil {
		t.Fatal(err)
	}
	if flow.Top(scene) != flow.Scene(game) {
		t.Fatalf("after a push Top = %v, want the game", flow.Top(scene))
	}
	if _, err := scene.Update(engine.Tick{}); err != nil {
		t.Fatal(err)
	}
	if flow.Top(scene) != flow.Scene(title) {
		t.Fatalf("after the game pops Top = %v, want the title", flow.Top(scene))
	}
	if flow.Top(nil) != nil {
		t.Error("Top of a scene that is not a stack should be nil")
	}
}
