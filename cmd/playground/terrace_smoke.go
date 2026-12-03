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

// terraceScript feeds real held keys through the scene's normal Update and moves to the next
// stage only after the probe has seen the stage's pixels. Input stops as soon as a stage's
// goal holds, so catch-up ticks cannot overshoot it.
type terraceScript struct {
	scene        *terraceScene // The live scene; a restart replaces it.
	stage        int
	leg          int // The route point that the scout is walking toward.
	step         int // The point in the stage's jump, steer, and wait sequence.
	resetPressed bool
	done         bool // The current stage's goal holds in the simulation.
}

type terraceSmokeScene struct {
	engine.Scene
	script *terraceScript
}

const (
	terraceStageSpawn = iota
	terraceStageRamp
	terraceStageReset
	terraceStageStair
	terraceStageReset2
	terraceStageLedge
	terraceStageDrop
	terraceStageReset3
	terraceStageLift
	terraceStageDone
)

func (s *terraceSmokeScene) Update(tick engine.Tick) (engine.Transition, error) {
	tick.Input = s.script.input()
	return s.Scene.Update(tick)
}

// walk returns the keys that follow the route from the scout's position, and whether the
// scout has reached the end of it.
func (t *terraceScript) walk(route [][2]float64) (engine.Input, bool) {
	x, y, _ := t.scene.sim.scout()
	for t.leg < len(route) {
		if keys, arrived := terraceToward(x, y, route[t.leg][0], route[t.leg][1]); !arrived {
			return engine.Input{Held: keys}, false
		}
		t.leg++
	}
	return engine.Input{}, true
}

// input returns this tick's keys and records whether the stage goal now holds.
func (t *terraceScript) input() engine.Input {
	sim := t.scene.sim
	x, y, z := sim.scout()
	_, _, liftZ := sim.lift()
	scout, _ := sim.space.Body(terraceScoutID)
	// jump presses Space once, when the scout has finished walking.
	jump := func(route [][2]float64) (engine.Input, bool) {
		in, arrived := t.walk(route)
		if arrived && t.step == 0 {
			t.step = 1
			in.Pressed = engine.KeySpace
		}
		return in, arrived && t.step > 0
	}
	switch t.stage {
	case terraceStageRamp:
		t.done = z == 24 && scout.Supported && x > 5.2
		if !t.done {
			in, _ := t.walk(terraceRampRoute[:])
			return in
		}
	case terraceStageStair:
		t.done = z == 24 && scout.Supported && x > 4.3
		if !t.done {
			in, _ := t.walk(terraceStairRoute[:])
			return in
		}
	case terraceStageLedge:
		t.done = z == 40 && scout.Supported
		if !t.done {
			in, _ := jump(terraceLedgeRoute[:])
			return in
		}
	case terraceStageDrop:
		t.done = t.step > 0 && z == 0 && scout.Supported
		if t.step == 0 {
			t.step = 1
			return engine.Input{Pressed: engine.KeySpace, Held: engine.KeyArrowDown}
		}
	case terraceStageReset, terraceStageReset2, terraceStageReset3:
		if !t.resetPressed {
			t.resetPressed = true
			return engine.Input{Pressed: engine.KeyR}
		}
	case terraceStageLift:
		t.done = liftZ == 24 && z == 24+terraceLiftHeight
		if t.done {
			break
		}
		in, jumped := jump(terraceLiftRoute[:])
		// Once in the air and above the lift's top, steer north over it and let go.
		if jumped && z > terraceLiftHeight && y > 1.6 {
			in.Held = terraceKeys(0, -1)
		}
		return in
	}
	return engine.Input{}
}

// terracePixel reports whether the logical pixel at an offset from a ground point and height has
// the color. A tile is sampled just above and left of its center, which no nearer tile covers.
func terracePixel(viewport image.Rectangle, x, y, z float64, dx, dy int, want color.NRGBA) bool {
	sx, sy := terraceScreen(x, y, z)
	return pixelIs(viewport, int(math.Floor(sx))+dx, int(math.Floor(sy))+dy, want)
}

// check validates the frame just drawn for the current stage and reports whether the stage
// is complete.
func (t *terraceScript) check(viewport image.Rectangle) (bool, error) {
	sim := t.scene.sim
	x, y, z := sim.scout()
	lx, ly, lz := sim.lift()
	// The scout's body stands at its own height and its shadow stays on the floor, so a frame
	// that ignores the ground draws them at the wrong place.
	scoutDrawn := terracePixel(viewport, x, y, z, 0, -7, markerColor) &&
		terracePixel(viewport, x, y, 0, -6, 0, terraceShadowColor)
	liftDrawn := terracePixel(
		viewport,
		lx+0.5,
		ly-0.5,
		lz+terraceLiftHeight,
		-2,
		-2,
		terraceLiftColor,
	)
	switch t.stage {
	case terraceStageSpawn, terraceStageReset, terraceStageReset2, terraceStageReset3:
		if t.stage != terraceStageSpawn && !t.resetPressed {
			return false, nil // Wait for the restart tick to reach the screen.
		}
		features := terracePixel(viewport, 2.5, 0.5, 4, -2, -2, terraceRampColor) &&
			terracePixel(viewport, 4.5, 4.5, 24, -2, -2, terraceStairColor) &&
			terracePixel(viewport, 6.5, 3.5, 40, -2, -2, terraceLedgeColor)
		if !scoutDrawn || !features || !liftDrawn || x != 1 || y != 2.5 || z != 0 {
			return false, fmt.Errorf("frame did not show the scout at spawn beside the ramp, stair, "+
				"ledge, and lift: scout (%.2f, %.2f, %.2f)", x, y, z)
		}
		return true, nil
	case terraceStageRamp, terraceStageStair, terraceStageLedge, terraceStageDrop, terraceStageLift:
		if !t.done {
			return false, nil
		}
		if !scoutDrawn || (t.stage == terraceStageLift && !liftDrawn) {
			return false, fmt.Errorf("frame did not show the scout at its height %.2f on the lift %.2f "+
				"at (%.2f, %.2f)", z, lz, x, y)
		}
		return true, nil
	}
	return false, nil
}

func runTerraceSmoke() error {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	script := &terraceScript{}
	desktop.FrameProbe = func(viewport image.Rectangle) error {
		if script.stage >= terraceStageDone || script.scene == nil || script.scene.sim == nil {
			return nil
		}
		complete, err := script.check(viewport)
		if err != nil {
			return fmt.Errorf("stage %d: %w", script.stage, err)
		}
		if complete {
			script.stage, script.leg, script.step = script.stage+1, 0, 0
			script.done, script.resetPressed = false, false
			if script.stage == terraceStageDone {
				cancel()
			}
		}
		return nil
	}
	defer func() { desktop.FrameProbe = nil }()
	if err := platform.Run(ctx, playgroundConfig(nil), func() engine.Scene {
		script.scene = &terraceScene{}
		return &terraceSmokeScene{Scene: script.scene, script: script}
	}); err != nil {
		return fmt.Errorf("native terrace smoke: %w", err)
	}
	if script.stage != terraceStageDone {
		return fmt.Errorf("native terrace smoke ended during stage %d", script.stage)
	}
	return nil
}
