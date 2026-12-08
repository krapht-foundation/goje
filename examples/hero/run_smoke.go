//go:build goje_hero_smoke && goje_smoke && cgo && (darwin || linux)

package main

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"log/slog"
	"os"
	"time"

	"github.com/krapht-foundation/goje/engine"
	"github.com/krapht-foundation/goje/examples/hero/arena"
	"github.com/krapht-foundation/goje/internal/platform/desktop"
	"github.com/krapht-foundation/goje/platform"
	"github.com/krapht-foundation/goje/ui"
)

type smokeStage uint8

const (
	smokeOpen smokeStage = iota
	smokeWin
	smokeWinRestart
	smokeLose
	smokeLoseRestart
	smokeFacing
	smokeMenu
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
	"mirror to face either way",
	"pause menu in two languages",
	"touch attack and dash",
	"done",
}

// turbo is how many game ticks a checkpoint runs per host tick while it only waits for the
// rules, so a whole game takes seconds. Checkpoints that read pixels run one.
const turbo = 20

// The tomato's eye white and pupil. Its art looks to the right, with each pupil right of its white.
var (
	eyeWhite = color.NRGBA{R: 244, G: 241, B: 235, A: 255}
	pupil    = color.NRGBA{R: 36, G: 38, B: 46, A: 255}
)

// firstHeart is a pixel inside the first heart of the HUD.
var firstHeart = image.Pt(15, 15)

// run plays a whole game in the native window: the autopilot wins it, an idle hero loses
// it, each ending restarts from its confirm button, and touches swing and dash. Pixels
// come from the framebuffer, and every sound request the scene makes is recorded on its
// way to the null audio device.
func run(config platform.Config, w *world) error {
	if len(os.Args) == 2 && os.Args[1] == "--audio" {
		return runAudio(config)
	}
	if err := w.forSmoke(); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	desktop.AudioNull = true
	smoke := &smokeScene{cancel: cancel}
	smoke.factory = w.newFlow(func(g *gameScreen) { smoke.screen, smoke.current = g, g.scene })
	desktop.FrameProbe = func(viewport image.Rectangle) error {
		got := desktop.ProbePixel(viewport, image.Pt(width, height), firstHeart)
		smoke.heart, smoke.emptyHeart = got == heart, got == heartEmpty
		if smoke.scan {
			smoke.scan = false
			smoke.looks = append(smoke.looks, countPupils(viewport, smoke.current))
		}
		if smoke.scanMenu {
			smoke.scanMenu = false
			smoke.menus = append(smoke.menus, lookAtMenu(viewport, &smoke.screen.pause.menu))
		}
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
		"a hero mirrored to face either way, a pause menu in two languages, and touch swing and dash, with every sound cue requested")
	return nil
}

// smokeScene hosts the real scene in a nested runtime, so the smoke can drive the inputs
// and hear the sound requests while the native host still draws every frame.
type smokeScene struct {
	factory engine.SceneFactory
	cancel  context.CancelFunc
	runtime *engine.Runtime
	screen  *gameScreen
	current *scene
	heard   heard
	scenes  int
	stage   smokeStage
	failure error

	// Set from the last frame's pixels.
	heart, emptyHeart bool
	touched           bool
	stickDown         bool // The autopilot's finger is on the screen.

	facing int      // Ticks spent turning the hero.
	scan   bool     // Whether the next frame's pixels around the hero are counted.
	looks  []pupils // What each scan counted.

	menuTicks int        // Ticks spent in the pause menu checkpoint.
	scanMenu  bool       // Whether the next frame's pixels around the menu are counted.
	menus     []menuLook // What each menu scan counted.
}

// pupils counts pupil pixels that touch an eye white on their left or on their right.
type pupils struct{ afterWhite, beforeWhite int }

// menuLook is what the framebuffer shows of the pause menu.
type menuLook struct {
	panel    bool // The menu's fill or highlight is at the middle of its left padding.
	text     int  // Text pixels inside the panel, sampled every second pixel.
	overflow int  // Text pixels in the strips just outside the panel's left and right edges.
}

// lookAtMenu reads the framebuffer around the pause menu. Its text is the only pure white on the
// screen, since the dimmed game is darker than that.
func lookAtMenu(viewport image.Rectangle, menu *ui.Menu) menuLook {
	b := menu.Bounds
	pixel := func(x, y int) color.NRGBA {
		return desktop.ProbePixel(viewport, image.Pt(width, height), image.Pt(x, y))
	}
	var look menuLook
	mid := pixel(b.Min.X+menuStyle.BorderWidth+menuStyle.Padding/2, b.Min.Y+b.Dy()/2)
	look.panel = mid == menuStyle.Fill || mid == menuStyle.Hot
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X - 12; x < b.Max.X+12; x++ {
			if x >= b.Min.X && x < b.Max.X && (x%2 != 0 || y%2 != 0) {
				continue // Inside the panel a sample is enough.
			}
			if pixel(x, y) != menuStyle.Text {
				continue
			}
			if x >= b.Min.X && x < b.Max.X {
				look.text++
			} else {
				look.overflow++
			}
		}
	}
	return look
}

// countPupils reads the framebuffer around the hero, whose pivot is at the bottom center of a
// sprite 24 by 20 texels wide.
func countPupils(viewport image.Rectangle, s *scene) pupils {
	ax, ay := s.screen(s.x, s.y, 0)
	var n pupils
	pixel := func(x, y int) color.NRGBA {
		return desktop.ProbePixel(viewport, image.Pt(width, height), image.Pt(x, y))
	}
	for y := int(ay) - 22*zoom; y < int(ay); y++ {
		for x := int(ax) - 13*zoom; x < int(ax)+13*zoom; x++ {
			if pixel(x, y) != pupil {
				continue
			}
			if pixel(x-1, y) == eyeWhite {
				n.afterWhite++
			}
			if pixel(x+1, y) == eyeWhite {
				n.beforeWhite++
			}
		}
	}
	return n
}

func (s *smokeScene) Enter() error {
	var err error
	s.runtime, err = engine.Start(func() engine.Scene {
		s.scenes++
		return s.factory()
	})
	return err
}

func (s *smokeScene) Exit() { _ = s.runtime.Stop() }

func (s *smokeScene) Draw(canvas engine.Canvas) { _ = s.runtime.Draw(canvas) }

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
	case smokeFacing:
		// Hold right, settle, look, then hold left, settle, look.
		switch {
		case s.facing < 8:
			return engine.Input{Held: engine.KeyD}
		case s.facing >= 30 && s.facing < 38:
			return engine.Input{Held: engine.KeyA}
		}
	case smokeMenu:
		// Open the menu, look, choose the language item, look, and close it.
		switch s.menuTicks {
		case 1, 21:
			return engine.Input{Pressed: engine.KeyEscape}
		case 10:
			return engine.Input{Pressed: engine.KeyArrowDown}
		case 11:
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

// checkMenu judges the two looks at the pause menu, in English and then in Indonesian.
func (s *smokeScene) checkMenu() error {
	if len(s.menus) != 2 {
		return fmt.Errorf("looked at the menu %d times, want 2", len(s.menus))
	}
	en, id := s.menus[0], s.menus[1]
	for name, look := range map[string]menuLook{"English": en, "Indonesian": id} {
		if !look.panel || look.text < 50 || look.overflow != 0 {
			return fmt.Errorf(
				"the %s menu shows %+v, want a panel with text and none outside it",
				name,
				look,
			)
		}
	}
	if en.text == id.text {
		return fmt.Errorf("the menu text did not change with the language: %+v and %+v", en, id)
	}
	if open := !s.screen.pause.closed; open || s.current.w.lang != "id" {
		return fmt.Errorf(
			"the menu is open %v in %q, want closed in id",
			open,
			s.current.w.lang,
		)
	}
	s.current.w.lang = s.current.w.text.Default()
	s.stage = smokeTouch
	return nil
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
			s.stage = smokeFacing
		}
	case smokeFacing:
		s.facing++
		s.scan = s.facing == 25 || s.facing == 55
		if s.facing == 58 {
			if len(s.looks) != 2 {
				return fmt.Errorf("counted pupils %d times, want 2", len(s.looks))
			}
			if r := s.looks[0]; r.afterWhite < 5 || r.beforeWhite != 0 {
				return fmt.Errorf("a hero facing right is not drawn as the art: %+v", r)
			}
			if l := s.looks[1]; l.beforeWhite < 5 || l.afterWhite != 0 {
				return fmt.Errorf("a hero facing left is not mirrored: %+v", l)
			}
			s.stage = smokeMenu
		}
	case smokeMenu:
		s.menuTicks++
		s.scanMenu = s.menuTicks == 6 || s.menuTicks == 16
		if s.menuTicks == 25 {
			return s.checkMenu()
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
