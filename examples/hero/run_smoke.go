//go:build goje_hero_smoke && goje_smoke && cgo && (darwin || linux)

package main

import (
	"context"
	"errors"
	"fmt"
	"image"
	"log/slog"
	"time"

	"github.com/krapht-foundation/goje/engine"
	"github.com/krapht-foundation/goje/examples/hero/arena"
	"github.com/krapht-foundation/goje/internal/platform/desktop"
	"github.com/krapht-foundation/goje/platform"
)

type smokeStage uint8

const (
	smokeOpen smokeStage = iota
	smokeWin
	smokeWinRestart
	smokeLose
	smokeLoseRestart
	smokeTouch
	smokeDone
)

// smokeNames label the checkpoints in failure messages.
var smokeNames = [...]string{
	"open",
	"win",
	"restart after a win",
	"lose",
	"restart after a loss",
	"touch attack and dash",
	"done",
}

// turbo is how many game ticks a checkpoint runs per host tick while it only waits for the
// rules, so a whole game takes seconds. Checkpoints that read pixels run one.
const turbo = 20

// firstHeart is a pixel inside the first heart of the HUD.
var firstHeart = image.Pt(15, 15)

// run plays a whole game in the native window: the autopilot wins it, an idle hero loses
// it, each ending restarts from its confirm button, and touches swing and dash. Pixels
// come from the framebuffer, and every sound request the scene makes is recorded on its
// way to the null audio device.
func run(config platform.Config, factory engine.SceneFactory) error {
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	desktop.AudioNull = true
	smoke := &smokeScene{factory: factory, cancel: cancel}
	desktop.FrameProbe = func(viewport image.Rectangle) error {
		got := desktop.ProbePixel(viewport, image.Pt(width, height), firstHeart)
		smoke.heart, smoke.emptyHeart = got == heart, got == heartEmpty
		return nil
	}
	defer func() { desktop.FrameProbe, desktop.AudioNull = nil, false }()
	if err := platform.Run(ctx, config, func() engine.Scene { return smoke }); err != nil {
		return fmt.Errorf("run native Hero smoke: %w", err)
	}
	if smoke.failure != nil {
		return smoke.failure
	}
	if smoke.stage != smokeDone {
		return fmt.Errorf("native Hero smoke ended at the %s checkpoint", smokeNames[smoke.stage])
	}
	slog.Info("Native Hero smoke passed: first frame, autopilot win, restart, idle loss, restart, " +
		"and touch swing and dash, with every sound cue requested")
	return nil
}

// smokeScene hosts the real scene in a nested runtime, so the smoke can drive the inputs
// and hear the sound requests while the native host still draws every frame.
type smokeScene struct {
	factory engine.SceneFactory
	cancel  context.CancelFunc
	runtime *engine.Runtime
	current *scene
	heard   heard
	scenes  int
	stage   smokeStage
	failure error

	// Set from the last frame's pixels.
	heart, emptyHeart bool
	touched           bool
	stickDown         bool // The autopilot's finger is on the screen.
}

func (s *smokeScene) Enter() error {
	var err error
	s.runtime, err = engine.Start(func() engine.Scene {
		s.scenes++
		s.current = s.factory().(*scene)
		return s.current
	})
	return err
}

func (s *smokeScene) Exit() { _ = s.runtime.Stop() }

func (s *smokeScene) Draw(canvas engine.Canvas) { s.current.Draw(canvas) }

func (s *smokeScene) Update(tick engine.Tick) (engine.Transition, error) {
	s.heard.next = tick.Sound()
	s.runtime.SetSoundOutput(&s.heard)
	steps := 1
	if s.stage == smokeWin || s.stage == smokeLose {
		steps = turbo
	}
	for range steps {
		before := s.stage
		if err := s.runtime.Step(s.input()); err != nil || s.fail(s.check()) {
			return engine.Transition{}, errors.Join(err, s.failure)
		}
		if s.stage != before {
			break
		}
	}
	if s.stage == smokeDone {
		s.cancel()
	}
	return engine.Transition{}, nil
}

func (s *smokeScene) fail(err error) bool {
	if err != nil {
		s.failure = fmt.Errorf("native Hero smoke at the %s checkpoint: %w", smokeNames[s.stage], err)
	}
	return err != nil
}

// input is what the checkpoint presses this tick.
func (s *smokeScene) input() engine.Input {
	g := s.current.game
	switch s.stage {
	case smokeWin:
		in := autopilotInput(g, s.stickDown)
		s.stickDown = true
		return in
	case smokeWinRestart:
		if s.current.over >= restartDelay {
			return engine.Input{Pressed: engine.KeySpace}
		}
	case smokeLoseRestart:
		if s.current.over >= restartDelay {
			return engine.Input{Pressed: engine.KeyEnter}
		}
	case smokeTouch:
		// A finger lands on the attack button; once the swing ends, another lands on the dash.
		button := layout.Attack
		if s.touched {
			button = layout.Dash
		}
		if !s.touched || !g.Hero().Swinging() {
			var in engine.Input
			in.Touches[0] = engine.Touch{
				ID: 1, X: float64(button.X + button.W/2), Y: float64(button.Y + button.H/2), Active: true,
			}
			return in
		}
	}
	return engine.Input{}
}

// check moves to the next checkpoint when the last step proved the current one.
func (s *smokeScene) check() error {
	g := s.current.game
	switch s.stage {
	case smokeOpen:
		if s.heart {
			s.stage = smokeWin
		}
	case smokeWin:
		if g.Phase() == arena.Lost {
			return errors.New("the autopilot lost")
		}
		if g.Phase() == arena.Won {
			if missing := s.heard.missing(cueSwing, cueHit, cueDefeated, cueWave, cueWin); missing != "" {
				return fmt.Errorf("no sound requested for %s", missing)
			}
			s.stage = smokeWinRestart
		}
	case smokeWinRestart:
		if s.scenes == 2 {
			if g.Phase() != arena.Fighting || g.Wave() != 0 || g.Ticks() > 1 {
				return errors.New("the restart did not start a fresh game")
			}
			s.stage = smokeLose
		}
	case smokeLose:
		if g.Phase() == arena.Won {
			return errors.New("an idle hero won")
		}
		if g.Phase() == arena.Lost && s.emptyHeart {
			if missing := s.heard.missing(cueHurt, cueLose); missing != "" {
				return fmt.Errorf("no sound requested for %s", missing)
			}
			s.stage = smokeLoseRestart
		}
	case smokeLoseRestart:
		if s.scenes == 3 {
			s.stage = smokeTouch
		}
	case smokeTouch:
		if g.Hero().Swinging() {
			s.touched = true
		}
		if s.touched && g.Hero().Dashing() {
			if missing := s.heard.missing(cueDash); missing != "" {
				return fmt.Errorf("no sound requested for %s", missing)
			}
			s.stage = smokeDone
		}
	case smokeDone:
	}
	return nil
}
