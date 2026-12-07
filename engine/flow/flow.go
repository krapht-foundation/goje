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
)

// Result is what a scene asks of the stack after an update. Its zero value
// leaves the stack as it is.
type Result struct {
	kind       resultKind
	factory    Factory
	transition engine.Transition
}

// Push enters a new scene above the current one. The current scene stops
// updating until the new one pops.
func Push(factory Factory) Result { return Result{kind: push, factory: factory} }

// Pop exits the top scene and returns to the one below.
func Pop() Result { return Result{kind: pop} }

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
	case pop:
		if len(s.scenes) == 1 {
			return engine.Transition{}, ErrEmpty
		}
		last := len(s.scenes) - 1
		s.scenes[last].Exit()
		s.scenes[last] = nil
		s.scenes = s.scenes[:last]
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
