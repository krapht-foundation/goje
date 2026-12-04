//go:build goje_smoke && cgo && (darwin || linux)

package main

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"math"

	"github.com/krapht-foundation/goje/engine"
	"github.com/krapht-foundation/goje/internal/platform/desktop"
	"github.com/krapht-foundation/goje/platform"
)

const (
	crowdStageSpawn = iota
	crowdStageCross
	crowdStageClose
	crowdStageReset
	crowdStageDone
)

// crowdSmokeSteps is how many simulation ticks run in each update while the crowd crosses, so
// that the crossing fits in the smoke's time budget. The crowd needs about 900 ticks.
//
// The host runs 60 updates a second however many frames it draws, and a frame can come as
// often as 240 times a second, as under software GL without vertical sync. The limit therefore
// counts simulation ticks, never frames: a frame limit would end the crossing after a number of
// ticks that depends on the frame rate.
const (
	crowdSmokeSteps = 4
	crowdSmokeLimit = 3000 // Simulation ticks before the crossing counts as failed.
)

// crowdScript presses the door key and the reset key through the scene's normal Update, and
// moves to the next stage once the probe has seen the stage's pixels.
type crowdScript struct {
	scene   *crowdScene // The live scene; a restart replaces it.
	stage   int
	pressed bool // The stage's key was sent.
}

type crowdSmokeScene struct {
	engine.Scene
	script *crowdScript
}

func (s *crowdSmokeScene) Update(tick engine.Tick) (engine.Transition, error) {
	t := s.script
	if !t.pressed {
		switch t.stage {
		case crowdStageClose:
			tick.Input.Pressed, t.pressed = engine.KeySpace, true
		case crowdStageReset:
			tick.Input.Pressed, t.pressed = engine.KeyR, true
		}
	}
	tr, err := s.Scene.Update(tick)
	if err != nil || t.stage != crowdStageCross {
		return tr, err
	}
	for range crowdSmokeSteps - 1 {
		if _, err := s.Scene.Update(engine.Tick{}); err != nil {
			return tr, err
		}
	}
	return tr, nil
}

// crowdPixel reports whether the logical pixel at the center of a board position in tiles has
// the color.
func crowdPixel(viewport image.Rectangle, x, y float64, want color.NRGBA) bool {
	return pixelIs(viewport,
		crowdOriginX+int(math.Floor(x*crowdTile)), crowdOriginY+int(math.Floor(y*crowdTile)), want)
}

// agentPixel reports whether agent i's center is drawn in the color.
func (t *crowdScript) agentPixel(viewport image.Rectangle, i int, want color.NRGBA) bool {
	r := t.scene.sim.door.Agents()[i].Footprint
	return crowdPixel(viewport, (r.Min.X.Float64()+r.Max.X.Float64())/2,
		(r.Min.Y.Float64()+r.Max.Y.Float64())/2, want)
}

// check validates the frame just drawn for the current stage and reports whether the stage
// is complete.
func (t *crowdScript) check(viewport image.Rectangle) (bool, error) {
	d := t.scene.sim.door
	top, _ := d.DoorRows()
	wallX := float64(d.WallColumn()) + 0.5
	switch t.stage {
	case crowdStageSpawn, crowdStageReset:
		if t.stage == crowdStageReset && (!t.pressed || d.Tick() > 2) {
			return false, nil // Wait for the restart to reach the screen.
		}
		if d.Tick() > 2 || !d.DoorOpen() || !t.agentPixel(viewport, 0, crowdEastColor) ||
			!t.agentPixel(viewport, crowdEach-1, crowdEastColor) ||
			!t.agentPixel(viewport, crowdEach, crowdWestColor) ||
			!t.agentPixel(viewport, 2*crowdEach-1, crowdWestColor) ||
			!crowdPixel(viewport, wallX, 0.5, crowdWallColor) ||
			!crowdPixel(viewport, wallX, float64(top)+0.5, crowdDoorColor) {
			return false, fmt.Errorf(
				"frame did not show both crowds at spawn beside the wall and its door",
			)
		}
		return true, nil
	case crowdStageCross:
		if d.Arrived() < 2*crowdEach {
			if d.Tick() > crowdSmokeLimit {
				return false, fmt.Errorf(
					"%d of %d agents crossed in %d ticks", d.Arrived(), 2*crowdEach, d.Tick(),
				)
			}
			return false, nil
		}
		for i := range d.Agents() {
			if !t.agentPixel(viewport, i, crowdAgentColor(i < crowdEach, true)) {
				return false, fmt.Errorf("crossed agent %d was not drawn in its crossed color", i)
			}
		}
		return true, nil
	case crowdStageClose:
		if d.DoorOpen() {
			return false, nil
		}
		if !crowdPixel(viewport, wallX, float64(top)+0.5, crowdWallColor) {
			return false, fmt.Errorf("closed door was not drawn as wall")
		}
		return true, nil
	}
	return false, nil
}

func runCrowdSmoke() error {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	script := &crowdScript{}
	desktop.FrameProbe = func(viewport image.Rectangle) error {
		if script.stage >= crowdStageDone || script.scene == nil || script.scene.sim == nil {
			return nil
		}
		complete, err := script.check(viewport)
		if err != nil {
			return fmt.Errorf("stage %d: %w", script.stage, err)
		}
		if complete {
			script.stage, script.pressed = script.stage+1, false
			if script.stage == crowdStageDone {
				cancel()
			}
		}
		return nil
	}
	defer func() { desktop.FrameProbe = nil }()
	if err := platform.Run(ctx, playgroundConfig(nil), func() engine.Scene {
		script.scene = &crowdScene{}
		return &crowdSmokeScene{Scene: script.scene, script: script}
	}); err != nil {
		return fmt.Errorf("native crowd smoke: %w", err)
	}
	if script.stage != crowdStageDone {
		return fmt.Errorf("native crowd smoke ended during stage %d", script.stage)
	}
	return nil
}
