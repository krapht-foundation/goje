package main

import (
	"image/color"
	"math"

	"github.com/krapht-foundation/goje/engine/effects"
	"github.com/krapht-foundation/goje/engine/gmath"
	"github.com/krapht-foundation/goje/examples/hero/arena"
	"github.com/krapht-foundation/goje/sprite"
)

// The effects are presentation only. They read the events the rules report and never write
// back, so a replay with them and one without give the same game.
type fx struct {
	particles *effects.Particles
	shake     effects.Shake
	flash     effects.Flash
}

const (
	tickSeconds = 1.0 / 60
	// effectCap is the most particles alive at once. A burst that does not fit is dropped.
	effectCap = 2048
	// shakePixels is how far the camera moves at full trauma, in projected pixels.
	shakePixels = 6
)

var (
	sparks = effects.Burst{
		Count: 8, Life: [2]float64{0.15, 0.35}, Speed: [2]float64{50, 130}, Spread: 2 * math.Pi,
		Drag: 3, Size: [2]float64{3, 1},
		From: color.NRGBA{R: 255, G: 214, B: 102, A: 255}, To: color.NRGBA{R: 255, G: 120, B: 60},
	}
	puff = effects.Burst{
		Count: 18, Life: [2]float64{0.3, 0.7}, Speed: [2]float64{20, 90}, Spread: 2 * math.Pi,
		Gravity: gmath.Vec2{Y: -30}, Drag: 2, Size: [2]float64{5, 2},
		From: color.NRGBA{R: 215, G: 84, B: 73, A: 255}, To: color.NRGBA{R: 215, G: 84, B: 73},
	}
	dust = effects.Burst{
		Count: 6, Life: [2]float64{0.2, 0.4}, Speed: [2]float64{10, 40}, Spread: math.Pi,
		Direction: math.Pi, Drag: 2, Size: [2]float64{3, 1},
		From: color.NRGBA{R: 190, G: 170, B: 150, A: 200}, To: color.NRGBA{R: 190, G: 170, B: 150},
	}
	footfall = effects.Burst{
		Count: 2, Life: [2]float64{0.15, 0.3}, Speed: [2]float64{8, 25}, Spread: math.Pi,
		Direction: math.Pi, Drag: 2, Size: [2]float64{2, 1},
		From: color.NRGBA{R: 190, G: 170, B: 150, A: 160}, To: color.NRGBA{R: 190, G: 170, B: 150},
	}
	hurtFlash = color.NRGBA{R: 224, G: 72, B: 72, A: 90}
)

// effect turns one event the rules reported into particles, shake, or a flash.
func (s *scene) effect(ev arena.Event) {
	switch ev.Kind {
	case arena.Struck, arena.Defeated:
		e := s.game.Enemy(ev.ID)
		if e == nil {
			return
		}
		x, y := ground(e.Body)
		at := gmath.Vec2{}
		at.X, at.Y = projection.Project(x, y, 10)
		if ev.Kind == arena.Struck {
			s.fx.particles.Emit(sparks, at)
			s.fx.shake.Add(0.15)
		} else {
			s.fx.particles.Emit(puff, at)
			s.fx.shake.Add(0.25)
		}
	case arena.Dashed:
		x, y := ground(s.game.Hero().Body)
		at := gmath.Vec2{}
		at.X, at.Y = projection.Project(x, y, 2)
		s.fx.particles.Emit(dust, at)
	case arena.Hurt:
		s.fx.shake.Add(0.5)
		s.fx.flash.Trigger(hurtFlash, 0.25)
	case arena.Swung, arena.WaveStarted, arena.GameWon, arena.GameLost:
	}
}

// stepEffects moves the effects on by one tick.
func (s *scene) stepEffects() {
	s.fx.particles.Step(tickSeconds)
	s.fx.shake.Step(tickSeconds)
	s.fx.flash.Step(tickSeconds)
}

// newAnimation makes the hero's clip machine. The rules run in order each tick, so a dash wins over
// a
// swing and a swing over walking, as the rules of the game say.
func (s *scene) newAnimation() *sprite.Machine {
	m := sprite.NewMachine()
	idle, move := m.Add(s.w.idle), m.Add(s.w.move)
	swing, dash := m.Add(s.w.swingClip), m.Add(s.w.dash)
	m.Rule(
		sprite.Rule{From: sprite.Any, To: dash, When: func() bool { return s.game.Hero().Dashing() }},
	)
	m.Rule(
		sprite.Rule{From: sprite.Any, To: swing, When: func() bool { return s.game.Hero().Swinging() }},
	)
	m.Rule(sprite.Rule{From: sprite.Any, To: move, When: func() bool { return s.moving }})
	m.Rule(sprite.Rule{From: sprite.Any, To: idle})
	return m
}

// footfalls raises a little dust where the hero's clip says a foot lands.
func (s *scene) footfalls() {
	for _, name := range s.anim.Events() {
		if name != "step" {
			continue
		}
		x, y := ground(s.game.Hero().Body)
		at := gmath.Vec2{}
		at.X, at.Y = projection.Project(x, y, 1)
		s.fx.particles.Emit(footfall, at)
	}
}
