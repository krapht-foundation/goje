//go:build js || (goje_smoke && cgo && (darwin || linux))

package main

import (
	"image/color"

	"github.com/krapht-foundation/goje/engine"
	"github.com/krapht-foundation/goje/engine/effects"
	"github.com/krapht-foundation/goje/engine/gmath"
	"github.com/krapht-foundation/goje/platform"
)

// scene shows the frame that frame reports and keeps the benchmark state.
type scene struct {
	frame func() int
	bench bench
}

func (*scene) Enter() error { return nil }
func (*scene) Exit()        {}

func (s *scene) Update(engine.Tick) (engine.Transition, error) {
	s.bench.update(s.frame())
	return engine.Transition{}, nil
}

func (s *scene) Draw(c engine.Canvas) { draw(c, s.frame(), &s.bench) }

func config() platform.Config {
	return platform.Config{Title: "pixel smoke", Width: width, Height: height, Image: atlasOnce()}
}

func (b *bench) update(id int) {
	b.ticks++
	if id != benchPool {
		return
	}
	if b.pool == nil {
		b.pool = effects.NewParticles(poolSize, 7)
	}
	b.pool.Emit(effects.Burst{
		Count:  poolSize,
		Life:   [2]float64{4, 5},
		Speed:  [2]float64{20, 90},
		Spread: 6.28,
		Size: [2]float64{
			4,
			2,
		},
		From: color.NRGBA{R: 255, G: 200, B: 60, A: 255},
		To:   color.NRGBA{R: 255, G: 60, B: 20, A: 128},
	}, gmath.Vec2{X: 160, Y: 100})
	b.pool.Step(dt)
}
