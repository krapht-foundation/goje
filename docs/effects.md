# Add particles, shake, and flash

`engine/effects` draws what a game feels like without touching what it does: particles, a camera shake, and a screen flash. An effect has its own random numbers and its own clock and cannot read or change a simulation. The simulation packages must not import it, and a test fails if one does. A game that draws effects and one that does not run the same simulation and hash the same state.

Drive an effect from what the simulation reports, such as its events, in `Update`. Draw it in `Draw`. Never feed anything an effect computes, such as a particle's position, back into a rule.

```go
// Once, when the scene starts. The seed makes the effect look the same every run.
s.particles = effects.NewParticles(2048, 1)

// In Update, for a hit the rules reported. Positions are unzoomed projected pixels.
s.particles.Emit(effects.Burst{
	Count: 8, Life: [2]float64{0.15, 0.35}, Speed: [2]float64{50, 130}, Spread: 2 * math.Pi,
	Drag: 3, Size: [2]float64{3, 1},
	From: color.NRGBA{R: 255, G: 214, B: 102, A: 255}, To: color.NRGBA{R: 255, G: 120, B: 60},
}, at)
s.shake.Add(0.15)
s.particles.Step(1.0 / 60)
s.shake.Step(1.0 / 60)

// In Draw.
camera = camera.Shift(s.shake.Offset(6).X, s.shake.Offset(6).Y)
s.particles.Draw(canvas, camera)
s.flash.Draw(canvas, camera) // Last, so that it covers everything.
```

A pool holds a fixed number of particles. A burst that does not fit is dropped, so an effect can never cost more than the pool allows. Particles move between their last two positions by `canvas.Alpha()`, so they stay smooth on a display faster than 60 Hz. A burst with a count or life that is not positive, or with a value that is not a number, starts nothing.

## Budget

Stepping and drawing 5,000 particles must take under 0.5 ms on a desktop and under 3 ms as WebAssembly under Node. That is about 3 percent of a 60 Hz frame on a desktop, and the game's own work has the rest.

## Measure

```sh
go test ./internal/platform/driver -run '^$' -bench '^BenchmarkParticles$' -benchmem -benchtime=200x
GOOS=js GOARCH=wasm go test -exec="$(go env GOROOT)/lib/wasm/go_js_wasm_exec" \
  ./internal/platform/driver -run '^$' -bench '^BenchmarkParticles$' -benchmem -benchtime=200x
```

The benchmark steps a full pool and records its squares into a `Frame`, without the host's graphics submission. Measured once on an Apple M4 Pro with Go 1.27.4 and Node 24, 200 iterations per case:

| Particles | Native per frame (µs) | Native per particle (ns) | Wasm per frame (µs) |
| ---: | ---: | ---: | ---: |
| 1,000 | 42.9 | 42.9 | 186 |
| 5,000 | 224.6 | 44.9 | 1,672 |
| 20,000 | 896.6 | 44.8 | 3,668 |

No case allocates after the pool exists. These are single samples that show the trend. The WebAssembly numbers come from Node, not a browser, and are noisy.
