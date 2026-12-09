package flow

import (
	"errors"

	"github.com/krapht-foundation/goje/engine"
)

// Wrap returns the factory of a screen that runs an engine.Scene, so that a game written
// for the runtime can sit in a stack, such as the root under a pause menu, before its own
// scenes are ported to Scene.
//
// The screen is opaque and updates as the engine scene does. What Update returns passes to
// the runtime as flow.Engine does, so engine.Restart and engine.Replace act on the whole
// game and not on the screen: they discard the stack and every screen above the wrapped
// one. Port a scene to flow.Replace when it should change only its own screen.
//
// The screen forwards StateHash, Snapshot, and Restore. A scene that is not an
// engine.Hasher adds 0 to the stack's hash, and one that is not an engine.Snapshotter makes
// Snapshot and Restore fail, as a root that cannot snapshot does.
func Wrap(factory engine.SceneFactory) Factory {
	return func() Scene {
		if factory == nil {
			return nil
		}
		scene := factory()
		if scene == nil {
			return nil
		}
		return &wrapped{scene}
	}
}

type wrapped struct{ engine.Scene }

func (w *wrapped) Update(tick engine.Tick) (Result, error) {
	transition, err := w.Scene.Update(tick)
	return Engine(transition), err
}

func (w *wrapped) StateHash() uint64 {
	if hasher, ok := w.Scene.(engine.Hasher); ok {
		return hasher.StateHash()
	}
	return 0
}

func (w *wrapped) DevLines() []string {
	if l, ok := w.Scene.(interface{ DevLines() []string }); ok {
		return l.DevLines()
	}
	return nil
}

func (w *wrapped) Snapshot() ([]byte, error) {
	if snap, ok := w.Scene.(engine.Snapshotter); ok {
		return snap.Snapshot()
	}
	return nil, errors.New("flow: the wrapped scene cannot snapshot")
}

func (w *wrapped) Restore(data []byte) error {
	if snap, ok := w.Scene.(engine.Snapshotter); ok {
		return snap.Restore(data)
	}
	return errors.New("flow: the wrapped scene cannot restore")
}
