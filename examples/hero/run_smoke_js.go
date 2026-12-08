//go:build goje_hero_smoke && js

package main

import (
	"context"
	"syscall/js"

	"github.com/krapht-foundation/goje/engine"
	"github.com/krapht-foundation/goje/examples/hero/arena"
	"github.com/krapht-foundation/goje/platform"
)

// run plays a whole game in the browser with the autopilot, and then leaves the banner on
// the screen. A page opened with ?audio plays the audio script instead; see runAudio. The page's
// smoke checks that the banner is the victory one.
func run(config platform.Config, w *world) error {
	if js.Global().Get("location").Get("search").String() == "?audio" {
		return runAudio(config)
	}
	if err := w.forSmoke(); err != nil {
		return err
	}
	auto := &autopilotScene{}
	auto.factory = w.newFlow(func(g *gameScreen) { auto.current = g.scene })
	return platform.Run(context.Background(), config, func() engine.Scene { return auto })
}

// autopilotScene hosts the real scene in a nested runtime, so it can steer the game many
// ticks for each frame while the page still draws and plays the real scene.
type autopilotScene struct {
	factory   engine.SceneFactory
	runtime   *engine.Runtime
	current   *scene
	stickDown bool
}

func (s *autopilotScene) Enter() error {
	var err error
	s.runtime, err = engine.Start(s.factory)
	return err
}

func (s *autopilotScene) Exit() { _ = s.runtime.Stop() }

func (s *autopilotScene) Draw(canvas engine.Canvas) { _ = s.runtime.Draw(canvas) }

func (s *autopilotScene) Update(tick engine.Tick) (engine.Transition, error) {
	s.runtime.SetSoundOutput(tick.Sound())
	// A whole game takes a few seconds instead of a minute.
	for range 20 {
		in := engine.Input{}
		fighting := s.current.game.Phase() == arena.Fighting
		if fighting {
			in = autopilotInput(s.current.game, s.stickDown)
			s.stickDown = true
		}
		if err := s.runtime.Step(in); err != nil {
			return engine.Transition{}, err
		}
		if !fighting {
			break // The banner stays up; the page only needs the final frames.
		}
	}
	return engine.Transition{}, nil
}
