# Simulate a mechanical system

A pendulum, a spring, a cart with a rod on it, and a robot arm are mechanical systems: a few numbers that change according to equations. Goje makes them easy to write and keeps them repeatable. [`engine/fixed`](math.md) holds the numbers, with square root, radian trigonometry, and angle wrapping in `Fine`, and [`engine/ode`](../specs/ode-v1.md) holds the integrator and a linear solver. This guide builds a pendulum that a game can replay, check against a reference, and draw. Boxes and circles that tumble and collide need no equations of yours: [`engine/rigid`](rigid.md) solves them, as the [rigid body guide](rigid.md) shows. An object that rides a track or a rail, such as a roller coaster car, gets its position and slope from a [path](paths.md#speed-from-the-slope-a-roller-coaster), and the same integrator moves it along the path's distance.

## Why fixed point and a fixed step

A replay, a saved game, and an online match need every machine to reach the same state from the same inputs, as the [math guide](math.md#the-reason-every-machine-must-get-the-same-answer) explains. A simulation of a mechanical system is a long chain of small steps, so one differing bit grows. `fixed.Fine` counts units of 2⁻³² and uses only integer arithmetic, which gives the same bits on every desktop and browser target. Its resolution is fine enough that rounding is far below the error of the method: in the pendulum below, the angle after one minute of motion is within 10⁻⁶ of a `float64` run, and measured at 1.4×10⁻⁷.

The step is fixed too. The runtime calls `Update` sixty times a second, and a system that needs a smaller step divides each tick into a whole number of substeps, so the step is `FineFromRatio(1, 60*substeps)` and never a measured frame time. A step that follows a clock gives each machine another history.

## Write the derivative function

A system is a state, a slice of `Fine`, and a function that fills the rate of change of each element. For a pendulum of length L, with θ the angle from hanging straight down in radians, the state is `[θ, ω]` and the rates are `θ' = ω` and `ω' = −(g÷L) sin θ`. A [`Derivative`](../engine/ode/ode.go) writes `dy` from `y` and nothing else, so a system that depends on time carries the time as one more element with the rate `fixed.FineOne`. Constants such as the gravity come from `fixed.FineFromRatio(981, 100)`, which names 9.81 without a float.

## Integrate with ode.RK4

`ode.NewRK4(n)` makes an integrator for a state of n elements, once, in the scene's setup. `Step(f, y, h)` advances `y` in place by `h` with the classic fourth-order Runge-Kutta method and allocates nothing. A state of the wrong length panics, because that is a mistake in the code and not in the input. The error of the method falls by about 16 each time `h` is halved, until it reaches the rounding of the `Fine`.

### Choose the number of substeps by measuring

More substeps cost time and, past a point, add nothing. Measure the drift of a quantity that the exact system keeps, such as the energy of an undamped pendulum, over the longest time that matters. For the pendulum below, released from 1.5 rad, the largest relative drift of the energy in one minute is:

| Substeps in a tick | Drift of the energy |
| ---: | ---: |
| 1 | 5×10⁻⁶ |
| 2 | 2×10⁻⁷ |
| 4 | 1.5×10⁻⁸ |
| 8 | 9×10⁻⁹ |

Four substeps cost about 0.3 µs a tick for this system on a laptop and reach the rounding floor, so eight buy nothing. A system with a stiff spring or a fast rotation needs more, and the same table finds how many. Put the largest drift you accept in a test.

## Solve for accelerations with ode.Solve

When the bodies of a system push on each other, as the two rods of a double pendulum do, the accelerations are the solution of a linear system `M(q) q'' = r`. The derivative function assembles `M` and `r` from the state and calls `ode.Solve(a, b, n)`, which does Gaussian elimination with partial pivoting on the row-major matrix `a` and leaves the solution in `b`. It returns false when a pivot is exactly zero, saturates instead of panicking for a huge right side, and allocates nothing. Keep `a` and `b` as arrays in the scene, so that the call makes no garbage. The [package documentation](../engine/ode/solve.go) gives the sizes tested and the error on an ill-conditioned matrix.

## Radians, angles, and wrapping

Equations are in radians, and `Angle` counts 2⁻³² of a turn, so `fixed` converts between them: `AngleFromRadians` rounds to the nearest `Angle`, and `Angle.FineRadians` returns the signed angle in radians. For the sine and cosine of an angle in radians, call `FineSinCos`. It stays within 0.501 units of 2⁻³² of the exact value for any argument, and its sine is exactly odd, so a mirrored start gives a mirrored path bit for bit. Taking `AngleFromRadians(r).Sin()` instead can be 3.6 units off, because one `Angle` unit is six units of a `Fine`.

Keep an angle that can turn many times in a range with `θ.Wrap(-fixed.FinePi, fixed.FinePi)`, which returns [−π, π). `FineTwoPi` is the nearest value to 2π and is one unit less than `2*FinePi`, so reduce with `Wrap` and not with a subtraction of `FineTwoPi` followed by a comparison with `FinePi`. A wrap adds an error of 0.96 units, which is below the error of one step. For an angle between two points, `FineAtan2(y, x)` keeps the direction of vectors down to one raw unit, and `FineHypot(x, y)` and `Fine.Sqrt` give lengths without losing a small coordinate. `Fine` has no logarithm, exponential, or power, and `ode` has no other integrator such as RK2 or Verlet, and no generic fixed-size RK4.

## Check against float64 in a test

A test is the place for `float64` and the `math` package. Integrate the same equations with the same scheme and step in `float64`, and bound the difference. The difference is the rounding of the fixed-point version, and it shows a wrong sign or constant at once:

```go
// reference integrates the same equations in float64 with the same RK4 and step.
func reference(ticks int) (theta, omega float64) {
	h := step.Float64()
	g := gl.Float64()
	f := func(t, w float64) (float64, float64) { return w, -g * math.Sin(t) }
	theta, omega = 1.5, 0
	for range ticks * substeps {
		k1t, k1w := f(theta, omega)
		k2t, k2w := f(theta+h/2*k1t, omega+h/2*k1w)
		k3t, k3w := f(theta+h/2*k2t, omega+h/2*k2w)
		k4t, k4w := f(theta+h*k3t, omega+h*k3w)
		theta += h / 6 * (k1t + 2*k2t + 2*k3t + k4t)
		omega += h / 6 * (k1w + 2*k2w + 2*k3w + k4w)
	}
	return theta, omega
}


```

The test steps the fixed-point system for a minute, measures the drift of the energy, and compares the final angle with the reference:

```go
func TestPendulumKeepsItsEnergyAndMatchesFloat64(t *testing.T) {
	y := []fixed.Fine{fixed.FineFromRatio(3, 2), 0}
	rk := ode.NewRK4(2)
	e0, drift := energy(y), 0.0
	for range 60 * 60 * substeps { // One minute.
		rk.Step(pendulum, y, step)
		drift = max(drift, math.Abs(energy(y)-e0)/e0)
	}
	if drift > 1e-7 {
		t.Errorf("relative energy drift %.3g, want at most 1e-7", drift)
	}
	theta, omega := reference(60 * 60)
	if d := math.Abs(y[0].Float64() - theta); d > 1e-6 {
		t.Errorf("angle differs from float64 by %.3g", d)
	}
	t.Logf("drift %.3g, angle gap %.3g, speed gap %.3g", drift, math.Abs(y[0].Float64()-theta), math.Abs(y[1].Float64()-omega))
}

```

## Keep a trail or a history

A trail behind a bob, a strip chart, and the last second of a signal all keep the newest N values and forget the rest. [`engine/ring`](../engine/ring/ring.go) is that buffer: `ring.New` with an element type and a capacity, such as `ring.New[Point]` called with 900, allocates once, and `Push` after that never allocates, overwriting the oldest value when the ring is full. `Len` and `Cap` count the values and the room, `At(0)` is the oldest value and `Back(0)` the newest, and `Oldest` and `Newest` return a second result that is false when the ring is empty. `All` and `Backward` are range-over-func iterators that yield an index with each value, from the oldest or from the newest. The newest-first order suits a trail that fades with age.

```go
trail.Push(bob) // Once per tick, on a *ring.Ring[Point] of capacity 900.
for age, p := range trail.Backward() {
	alpha := 255 - age*255/trail.Cap() // Draw p with this alpha.
}
```

`At`, `Back`, and `Ref` panic for an index outside `[0, Len())`, and `ring.New` panics for a negative capacity. A zero `Ring` and `New(0)` have capacity 0 and drop every push. `Reset` empties the ring and keeps its storage. A `Ring` value must not be copied, because a copy shares the storage: keep the `*Ring` that `New` returns. The package is Preview in [the stability tiers](stability.md).

A ring that is part of the simulation belongs in the hash and the save. Its storage offset is not state, so describe the values from the oldest to the newest with [`statefields`](state.md), as in this `Fields` method. A reader sees a length that differs from the ring's, empties the ring, and pushes that many zero values for `Ref` to fill in:

```go
func (s *Sim) Fields(v *statefields.Visitor) {
	n := statefields.Len(v, "trail", s.Trail.Len(), s.Trail.Cap())
	if s.Trail.Len() != n { // Only a reader changes the length.
		s.Trail.Reset()
		for range n {
			s.Trail.Push(0)
		}
	}
	for i := range n {
		statefields.Int(v, "trail", s.Trail.Ref(i))
	}
}
```

Two rings with the same values hash the same whichever slots hold them, which the `Example_statefields` test of the package checks. A trail that only the drawing reads is not state and stays out of `Fields`.

## Hash the state

A scene that implements `StateHash` lets a recording check every sixty ticks that a replay goes the same way, as the [replay guide](replays.md#make-a-scene-replayable) shows. Hash the raw integers of the state, not floats, and leave out what only drawing needs. A change to the integrator or a constant then fails the replay test at the tick where the state parts.

## Draw the state

`Draw` records the frame from the state and changes nothing. Drawing may use `float64`: `Fine.Float64` converts, and `math.Sincos` places the bob. `canvas.Line` strokes the rod and `engine.FillCircle(canvas, x, y, r, tint)` fills a disc with one-pixel strips, because the canvas has no circle. A pixel is covered when its center is inside the disc, the rows have no gap, and the edge is within half a pixel of the circle. Each row is a call, so a disc of radius r costs 2r calls.

## A worked example

The scene below is a complete pendulum: the system, the integration, the wrap, the hash, and the drawing, and the test above runs against it. It ran natively and in WebAssembly and gave the hash `0x66d8e54c5fbefd80` after 600 ticks in both.

```go
package pendulum

import (
	"fmt"
	"image/color"
	"math"

	"github.com/krapht-foundation/goje/engine"
	"github.com/krapht-foundation/goje/engine/fixed"
	"github.com/krapht-foundation/goje/engine/ode"
	"github.com/krapht-foundation/goje/engine/replay"
)

const substeps = 4 // Four RK4 steps in each tick of 1/60 s.

var (
	step = fixed.FineFromRatio(1, 60*substeps) // The time step in seconds.
	gl   = fixed.FineFromRatio(981, 100).Div(fixed.FineFromRatio(1, 2))
)

// pendulum is the derivative of the state [θ, ω] of a pendulum 0.5 m long: θ' = ω and
// ω' = −(g÷L) sin θ.
func pendulum(dy, y []fixed.Fine) {
	sin, _ := fixed.FineSinCos(y[0])
	dy[0] = y[1]
	dy[1] = gl.Mul(sin).Neg()
}

// energy is the energy per unit mass and length², ½ω² + (g÷L)(1 − cos θ), for the tests.
func energy(y []fixed.Fine) float64 {
	return 0.5*y[1].Float64()*y[1].Float64() + gl.Float64()*(1-math.Cos(y[0].Float64()))
}

type scene struct {
	y  [2]fixed.Fine
	rk *ode.RK4
}

func newScene() engine.Scene {
	return &scene{y: [2]fixed.Fine{fixed.FineFromRatio(3, 2), 0}, rk: ode.NewRK4(2)}
}

func (s *scene) Enter() error { return nil }
func (s *scene) Exit()        {}

func (s *scene) Update(engine.Tick) (engine.Transition, error) {
	for range substeps {
		s.rk.Step(pendulum, s.y[:], step)
	}
	s.y[0] = s.y[0].Wrap(-fixed.FinePi, fixed.FinePi)
	return engine.Transition{}, nil
}

// StateHash digests the state, so that a recording can check a replay.
func (s *scene) StateHash() uint64 {
	return replay.ContentHash(fmt.Appendf(nil, "%d %d", s.y[0], s.y[1]))
}

func (s *scene) Draw(c engine.Canvas) {
	const pivotX, pivotY, pixelsPerMetre = 160, 40, 200
	sin, cos := math.Sincos(s.y[0].Float64()) // Drawing may use floats.
	bobX := float32(pivotX + 0.5*pixelsPerMetre*sin)
	bobY := float32(pivotY + 0.5*pixelsPerMetre*cos)
	c.Clear(color.NRGBA{R: 24, G: 24, B: 32, A: 255})
	c.Line(pivotX, pivotY, bobX, bobY, 2, color.NRGBA{R: 200, G: 200, B: 200, A: 255})
	engine.FillCircle(c, bobX, bobY, 10, color.NRGBA{R: 230, G: 90, B: 60, A: 255})
}
```

To use it, return `newScene` from the factory that you pass to `engine.Start`, as [Start your first game](first-game.md) does, and record a session with `replay.Record` to pin its hash.
