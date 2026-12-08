package desync_test

import (
	"fmt"
	"strings"

	"github.com/krapht-foundation/goje/engine"
	"github.com/krapht-foundation/goje/engine/desync"
	"github.com/krapht-foundation/goje/engine/replay"
)

// pair has two fields of state. The walker lists both unless it is built with hidden omitted.
type pair struct {
	x, hidden  int
	omitHidden bool
}

func (s *pair) StateHash() uint64 { return uint64(s.x)<<32 | uint64(s.hidden) }
func (s *pair) StateFields(visit func(path string, value uint64)) {
	visit("x", uint64(s.x))
	if !s.omitHidden {
		visit("hidden", uint64(s.hidden))
	}
}

// capture is a desync.TB that keeps the message instead of stopping a test.
type capture struct{ msg string }

func (*capture) Helper() {}
func (f *capture) Fatalf(format string, args ...any) {
	f.msg = fmt.Sprintf(format, args...)
}

// CheckState runs a scripted simulation and checks that its field list agrees with its hash. A
// state whose hash covers a field that the walker leaves out would make a desync report blind to
// that field, and the check finds it at the first tick on which only that field differs. In a
// test, pass the *testing.T.
func ExampleCheckState() {
	run := func(omit bool) *capture {
		var f capture
		s := &pair{omitHidden: omit}
		desync.CheckState(&f, 4, func(tick int) desync.Described {
			s.hidden += tick // The state changes on every tick, in a field only the hash covers.
			return s
		})
		return &f
	}
	fmt.Printf("complete walker: %q\n", run(false).msg)
	fmt.Println("walker without a field:", strings.HasSuffix(run(true).msg, "the walker omits"))
	// Output:
	// complete walker: ""
	// walker without a field: true
}

// stepper moves right while the right arrow is held. A refactored copy has a bug on its fourth
// tick.
type stepper struct {
	x, n  int
	buggy bool
}

func (*stepper) Enter() error { return nil }
func (w *stepper) Update(t engine.Tick) (engine.Transition, error) {
	w.n++
	if t.Input.Held.Has(engine.KeyArrowRight) && (!w.buggy || w.n != 4) {
		w.x++
	}
	return engine.Transition{}, nil
}
func (*stepper) Draw(engine.Canvas)  {}
func (*stepper) Exit()               {}
func (w *stepper) StateHash() uint64 { return uint64(w.x) }

// Trace plays one recording through a factory and returns the state hash after each tick. Trace
// the code before and after a refactor with the same recording, and FirstDifference names the
// tick on which they parted. The refactored scene also fails the recording's last checkpoint,
// which ends its trace with an error after the ticks that it did play.
func ExampleFirstDifference() {
	meta := replay.Meta{Game: "stepper"}
	rec, _ := replay.NewRecorder(meta, nil, 10)
	rt, _ := engine.Start(replay.Record(func() engine.Scene { return &stepper{} }, rec))
	for range 10 {
		rt.Step(engine.Input{Held: engine.KeyArrowRight})
	}
	rt.Stop()
	recording := rec.Finish()

	hashes := func(buggy bool) []uint64 {
		states, _ := desync.Trace(
			func() engine.Scene { return &stepper{buggy: buggy} },
			recording,
			meta,
			1,
			10,
		)
		out := make([]uint64, len(states))
		for i, s := range states {
			out[i] = s.Hash
		}
		return out
	}
	before, after := hashes(false), hashes(true)
	i := desync.FirstDifference(before, after)
	fmt.Println("ticks traced:", len(before), len(after), "first difference at tick", i+1)
	// Output: ticks traced: 10 9 first difference at tick 4
}
