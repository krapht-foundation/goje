package replay_test

import (
	"errors"
	"fmt"

	"github.com/krapht-foundation/goje/engine"
	"github.com/krapht-foundation/goje/engine/replay"
)

// walker moves right while the right arrow is held. Its whole state is one integer, derived from
// the input alone, which is what makes a scene replayable. The step is a parameter only so that
// the example can show a changed rule being caught.
type walker struct {
	x, step int
}

func (*walker) Enter() error { return nil }
func (w *walker) Update(t engine.Tick) (engine.Transition, error) {
	if t.Input.Held.Has(engine.KeyArrowRight) {
		w.x += w.step
	}
	return engine.Transition{}, nil
}
func (*walker) Draw(engine.Canvas) {}
func (*walker) Exit()              {}

// StateHash makes the recording carry checkpoints. Without it Verify would play every tick and
// check nothing.
func (w *walker) StateHash() uint64 { return uint64(w.x) }

func newWalker(step int) engine.SceneFactory {
	return func() engine.Scene { return &walker{step: step} }
}

// A session is recorded through replay.Record, encoded to bytes as a game would store it, and
// checked later with replay.Verify. A scene whose rules changed fails at the first checkpoint
// that differs, with a *replay.DivergenceError that names the tick.
func Example() {
	meta := replay.Meta{Game: "walker", Content: replay.ContentHash([]byte("level 1"))}

	rec, err := replay.NewRecorder(meta, nil, 130)
	if err != nil {
		fmt.Println(err)
		return
	}
	rt, err := engine.Start(replay.Record(newWalker(2), rec))
	if err != nil {
		fmt.Println(err)
		return
	}
	for tick := range 130 {
		in := engine.Input{}
		if tick < 100 {
			in.Held = engine.KeyArrowRight
		}
		if err = rt.Step(in); err != nil {
			fmt.Println(err)
			return
		}
	}
	rt.Stop()

	data, err := replay.Encode(rec.Finish())
	if err != nil {
		fmt.Println(err)
		return
	}
	got, err := replay.Decode(data)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println("ticks:", got.Ticks(), "checkpoints:", len(got.Checkpoints))

	fmt.Println("same rules:", replay.Verify(newWalker(2), got, meta))

	var div *replay.DivergenceError
	err = replay.Verify(newWalker(3), got, meta)
	fmt.Println("changed rules:", errors.As(err, &div), "at tick", div.Tick)

	err = replay.Verify(newWalker(2), got, replay.Meta{Game: "walker", Content: 1})
	fmt.Println("other content:", errors.Is(err, replay.ErrContentMismatch))
	// Output:
	// ticks: 130 checkpoints: 3
	// same rules: <nil>
	// changed rules: true at tick 60
	// other content: true
}
