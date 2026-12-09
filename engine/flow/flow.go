// Package flow gives a game a stack of screens inside one scene: a title that
// replaces itself with the game, a pause menu that is pushed over a frozen game
// and pops itself, an options screen. The stack is a single engine.Scene, so the
// runtime, the replay recorder, and the hosts see no difference. See
// specs/game-flow-m43.md.
package flow

import (
	"errors"
	"fmt"

	"github.com/krapht-foundation/goje/engine"
)

// MaxDepth is the most scenes a stack holds.
const MaxDepth = 8

var (
	// ErrDepth is returned when a push would pass MaxDepth scenes.
	ErrDepth = errors.New("flow: the stack is full")
	// ErrEmpty is returned when a scene pops the only scene.
	ErrEmpty = errors.New("flow: popped the only scene")
)

// Scene is a screen in a stack. It has the lifecycle of engine.Scene: Exit is
// called only after a successful Enter. Update returns what the stack should do
// next.
type Scene interface {
	Enter() error
	Update(engine.Tick) (Result, error)
	Draw(engine.Canvas)
	Exit()
}

// Factory creates a fresh scene for each entry. It must not return nil.
type Factory func() Scene

// Receiver is an optional interface of a Scene. When the scene above it leaves with PopWith, the
// stack calls Returned with the value, after the popped scene's Exit. It is how a dialog, a picker,
// or an options screen hands its answer to the screen that opened it. A scene without it
// ignores the value, and Pop hands over none. The stack neither hashes nor snapshots the value:
// a Returned that changes what the game decides must change state that the scene hashes, and
// must depend only on the value, which a replay reproduces because the popped scene chose it
// from the recorded input.
type Receiver interface{ Returned(value any) }

// Transparent is an optional interface of a Scene. A scene that returns true
// lets the scene below it be drawn first, so a menu appears over a frozen game.
type Transparent interface{ Transparent() bool }

type resultKind uint8

const (
	stay resultKind = iota
	push
	pop
	replace
	passThrough
	popWith
	reset
)

// Result is what a scene asks of the stack after an update. Its zero value
// leaves the stack as it is.
type Result struct {
	kind       resultKind
	factory    Factory
	transition engine.Transition
	value      any
}

// Push enters a new scene above the current one. The current scene stops
// updating until the new one pops.
func Push(factory Factory) Result { return Result{kind: push, factory: factory} }

// Pop exits the top scene and returns to the one below.
func Pop() Result { return Result{kind: pop} }

// PopWith exits the top scene as Pop does and then gives value to the scene below, if that scene
// implements Receiver. The value is for that call only; the stack keeps nothing.
func PopWith(value any) Result { return Result{kind: popWith, value: value} }

// Reset exits every scene, from the top down, and makes the stack a single new scene, so a deep
// stack returns to a root in one step, such as a pause menu's "Save and quit" that goes to the
// title. The new scene is entered first, and only if that succeeds are the others exited, so a
// failed Enter leaves the stack as it was, as for Replace. The new scene is then the root: the
// stack's snapshot is its snapshot. The factory the stack was made with is not used again,
// except by engine.Restart.
func Reset(factory Factory) Result { return Result{kind: reset, factory: factory} }

// Replace swaps the top scene for a new one.
func Replace(factory Factory) Result { return Result{kind: replace, factory: factory} }

// Engine passes a runtime transition through the stack, such as engine.Restart.
func Engine(t engine.Transition) Result { return Result{kind: passThrough, transition: t} }

// New returns the factory of a stack whose first scene is made by root.
func New(root Factory) engine.SceneFactory {
	return func() engine.Scene { return &stack{root: root} }
}

// Top returns the screen on top of the stack that scene is, or nil when scene is not a stack made
// by New. It is for tests, which can tell by it which screen a game is on after an update.
func Top(scene engine.Scene) Scene {
	s, ok := scene.(*stack)
	if !ok || len(s.scenes) == 0 {
		return nil
	}
	return s.scenes[len(s.scenes)-1]
}

// stack is the engine.Scene that holds the screens.
type stack struct {
	root   Factory
	scenes []Scene
}

func (s *stack) Enter() error {
	top, err := s.enter(s.root)
	if err != nil {
		return err
	}
	s.scenes = append(s.scenes[:0], top)
	return nil
}

// enter makes a scene and enters it; a failed Enter leaves nothing behind.
func (s *stack) enter(factory Factory) (Scene, error) {
	if factory == nil {
		return nil, errors.New("flow: nil scene factory")
	}
	scene := factory()
	if scene == nil {
		return nil, errors.New("flow: scene factory returned nil")
	}
	if err := scene.Enter(); err != nil {
		return nil, err
	}
	return scene, nil
}

func (s *stack) Update(tick engine.Tick) (engine.Transition, error) {
	result, err := s.scenes[len(s.scenes)-1].Update(tick)
	if err != nil {
		return engine.Transition{}, err
	}
	switch result.kind {
	case stay:
	case push:
		if len(s.scenes) == MaxDepth {
			return engine.Transition{}, ErrDepth
		}
		next, err := s.enter(result.factory)
		if err != nil {
			return engine.Transition{}, err
		}
		s.scenes = append(s.scenes, next)
	case pop, popWith:
		if len(s.scenes) == 1 {
			return engine.Transition{}, ErrEmpty
		}
		last := len(s.scenes) - 1
		s.scenes[last].Exit()
		s.scenes[last] = nil
		s.scenes = s.scenes[:last]
		if r, ok := s.scenes[last-1].(Receiver); ok && result.kind == popWith {
			r.Returned(result.value)
		}
	case reset:
		next, err := s.enter(result.factory)
		if err != nil {
			return engine.Transition{}, err
		}
		s.Exit()
		s.scenes = append(s.scenes, next)
	case replace:
		next, err := s.enter(result.factory)
		if err != nil {
			return engine.Transition{}, err
		}
		last := len(s.scenes) - 1
		s.scenes[last].Exit()
		s.scenes[last] = next
	case passThrough:
		return result.transition, nil
	}
	return engine.Transition{}, nil
}

// Draw draws from the lowest scene that every scene above it lets show through.
func (s *stack) Draw(canvas engine.Canvas) {
	first := len(s.scenes) - 1
	for first > 0 {
		t, ok := s.scenes[first].(Transparent)
		if !ok || !t.Transparent() {
			break
		}
		first--
	}
	for _, scene := range s.scenes[first:] {
		scene.Draw(canvas)
	}
}

// DevLines is the top screen's, when it has them, so that the development overlay shows the
// numbers of the screen that the player sees.
func (s *stack) DevLines() []string {
	if top, ok := s.scenes[len(s.scenes)-1].(interface{ DevLines() []string }); ok {
		return top.DevLines()
	}
	return nil
}

func (s *stack) Exit() {
	for i := len(s.scenes) - 1; i >= 0; i-- {
		s.scenes[i].Exit()
		s.scenes[i] = nil
	}
	s.scenes = s.scenes[:0]
}

// StateHash mixes the depth with the hash of every scene that has one. It is
// meaningful when the root scene implements engine.Hasher; a stack of scenes
// with none hashes only its depth.
func (s *stack) StateHash() uint64 {
	h := uint64(14695981039346656037)
	h = (h ^ uint64(len(s.scenes))) * 1099511628211 // #nosec G115 -- at most MaxDepth.
	for _, scene := range s.scenes {
		if hasher, ok := scene.(engine.Hasher); ok {
			h = (h ^ hasher.StateHash()) * 1099511628211
		}
	}
	return h
}

// Snapshot is the root scene's, so a saved game holds the game and none of the
// screens above it.
func (s *stack) Snapshot() ([]byte, error) {
	snap, ok := s.scenes[0].(engine.Snapshotter)
	if !ok {
		return nil, errors.New("flow: the root scene cannot snapshot")
	}
	return snap.Snapshot()
}

// Restore restores the root scene and pops every scene above it. A failed
// Restore leaves the stack as it was.
func (s *stack) Restore(data []byte) error {
	snap, ok := s.scenes[0].(engine.Snapshotter)
	if !ok {
		return errors.New("flow: the root scene cannot restore")
	}
	if err := snap.Restore(data); err != nil {
		return fmt.Errorf("flow: restore the root scene: %w", err)
	}
	for i := len(s.scenes) - 1; i > 0; i-- {
		s.scenes[i].Exit()
		s.scenes[i] = nil
	}
	s.scenes = s.scenes[:1]
	return nil
}
