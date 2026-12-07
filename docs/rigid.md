# Simulate tumbling bodies

The `engine/rigid` package simulates boxes and circles that rotate, collide, roll, stack, and sleep. It is built on `fixed.Fine`, like the rest of the simulation packages, so a game gets the same state on every desktop and browser target, and a recording can check it. This guide builds a small world, draws it, reacts to impacts, previews a shot, and says what to tune and what the solver cannot do. The contract is the [rigid body specification](../specs/rigid-v1.md), and the package is Preview in the [stability guide](stability.md).

## Choose rigid or dynamics

| Your game has | Use |
| --- | --- |
| A character, a crowd, or units that walk, push, and stomp, over ground, ramps, and walls | [`engine/dynamics`](dynamics.md). Its bodies are footprints on a ground plane and do not rotate. |
| A platformer's floor, slopes, and one-way platforms | [`engine/dynamics`](dynamics.md) and the [side-on guide](sideon.md). |
| Stacks that fall over, projectiles that knock things down, balls that roll, or a physics puzzle | `engine/rigid`. |

The two do not share bodies. A game may use both, with the characters in `dynamics` and the crates and projectiles in `rigid`, and move what they exchange through its own code.

## Know the units

- Length is whatever the game draws with, such as a pixel. Time is the tick. A velocity is length per tick, and gravity is length per tick squared: `fixed.FineFromRatio(-3, 10)` pulls down by 0.3 a tick squared, a good value for bodies of 8 to 128 units.
- **X grows to the right and Y grows up**, and a negative `Gravity` pulls down. An angle is in radians and grows **counterclockwise**. A canvas has Y growing down, so a body at `(x, y)` turned by `a` is drawn at `(x, groundY - y)` turned by `-a`, where `groundY` is the screen row of the world's `y = 0`. A pointer at `(px, py)` is at `y = groundY - py` in the world.
- Mass is density times area. Pick a density once, such as `1/1000` for wood, and the sizes decide the rest. **A `Density` of zero makes a body static**: it never moves. A dynamic body needs a density above zero, and one that is too small for its size is an error.

## Build a world

```go
world := rigid.New(rigid.Config{
	Gravity: fixed.FineFromRatio(-3, 10),
	// A zero field takes its default: 8 substeps, 4 iterations, room for 256 bodies.
})
ground, err := world.Add(rigid.Def{
	Shape: rigid.Box,
	Half:  rigid.Vec{X: fixed.FineFromInt(300), Y: fixed.FineFromInt(10)},
	Pos:   rigid.Vec{X: 0, Y: fixed.FineFromInt(-10)}, // Its top face is y = 0.
	Friction: fixed.FineFromRatio(6, 10),
})
```

`New` allocates every table that `Step` will use, so `Step` allocates nothing. `Add` returns an error and changes nothing for a size below 1/256 or above 2²⁰, a negative or too small density, a value beyond the [limits of the specification](../specs/rigid-v1.md#bodies), and a full world (`rigid.ErrFull`). It never panics, so a level can be loaded from data and its bodies added without a guard.

A body is a `Box` with a `Half` width and height, or a `Circle` with a `Radius`. `Friction` is a coefficient from 0 to 1,024, and a contact uses the geometric mean of its two bodies'. `Restitution` is from 0 to 1, and a contact uses the larger. Bodies in one nonzero `Group` do not collide with each other, which suits a catapult that holds its own pieces. `Tag` is your number for the body, and `Asleep` starts a structure at rest: add every body of the level with `Asleep` set, and none of them wakes until something awake reaches it. `rigid.V(x, y)` builds a `Vec`, which an unkeyed `rigid.Vec{x, y}` in another package cannot do without a `go vet` complaint. The ID that `Add` returns is the body's slot, and `Remove` frees it for the next `Add`, so drop your reference when you remove a body.

## Step it and draw it

Call `world.Step()` once in `Update`. It advances one tick, in 8 substeps by default. `State(id)` copies a body's position, velocity, angle, spin, and flags. Drawing may use `float64`; it never feeds back.

```go
func drawBodies(c engine.Canvas, w *rigid.World, ids []rigid.ID) {
	for _, id := range ids {
		b := w.State(id)
		x, y := b.Pos.X.Float64(), groundY-b.Pos.Y.Float64()
		c.Push(gmath.Rotate(-b.Angle.Float64()).Then(gmath.Translate(x, y)))
		if b.Shape == rigid.Circle {
			r := float32(b.Radius.Float64())
			engine.FillCircle(c, 0, 0, r, ink)
			c.Line(0, 0, r, 0, 1, black) // A spoke shows the spin.
		} else {
			hw, hh := float32(b.Half.X.Float64()), float32(b.Half.Y.Float64())
			c.Rect(-hw, -hh, 2*hw, 2*hh, ink)
		}
		c.Pop()
	}
}
```

The group moves the origin to the body's center and turns the drawing, so each shape is drawn about `(0, 0)`. `Rotate` turns from +x toward +y of the canvas, which is clockwise on a screen, so the world's counterclockwise angle goes in negated. A sprite is drawn the same way, with its pivot at the center.

## Push, pick, and place

- `ApplyImpulse(id, impulse, point)` gives a body an impulse at a world point, in mass times length per tick: the velocity changes by `impulse ÷ mass`, and a point off the center also spins the body. A force that acts for one tick is an impulse of the same size.
- `SetVelocity(id, v)` replaces the velocity, for a launch. `SetPosition(id, p)` places a body, such as a piece that the player drops; an overlap that it makes is pushed out gently, at a speed of at most `Config.PushLimit`. All three wake the body and what is asleep against it, and they saturate at the limits instead of failing.
- `PointQuery(p)` returns the body that contains a point, for picking with the pointer. A dynamic body wins over a static one, so a crate on the ground is picked and not the ground, and the lowest ID wins among equals. It returns `rigid.None` when nothing is there.
- `Remove(id)` deletes a body and wakes what rested on it. Calls with an ID that names no body do nothing.

## React to impacts

`Events()` lists what hit what in the last `Step`: the pair, the impulse, and the point. The impulse is the momentum that the two bodies exchanged in the impact, in mass times length per tick, so a block of mass 0.26 that lands at 4.4 a tick reports about 1.15. A body at rest on another reports nothing, so a stack does not wear itself out. The game decides what an impact means. This block breaks when it is hit harder than a fall from 40 units would hit it:

```go
w.Step()
var broken []rigid.ID
for _, e := range w.Events() {
	if (e.A == glass || e.B == glass) && e.Impulse > breakAt { // About 1.5 for this block.
		broken = append(broken, glass)
		burst(e.Point) // Your own call: sound, particles, score.
	}
}
for _, id := range broken { // Remove after the loop, never inside it.
	w.Remove(id)
}
```

Read the events before you `Remove` or `Add`: the list is valid until the next `Step`, and a new body may take a removed body's ID. Removing in the next tick, after you have read, also lets whatever rested on the block fall at once, because `Remove` wakes it. [`example_test.go`](../engine/rigid/example_test.go) runs this loop and breaks the block on tick 2 with an impulse of 2.51. Find a threshold by printing the impulses of the hits you want to survive and the ones you want to break.

## Preview a shot with CopyFrom

`CopyFrom` makes one world the same as another that was made with the same `Config`, without allocating. Make the second world once and copy into it for each preview:

```go
shadow := rigid.New(cfg) // Once, in the scene's setup.

func preview(world, shadow *rigid.World, bird rigid.ID, v rigid.Vec, dots []rigid.Vec) []rigid.Vec {
	_ = shadow.CopyFrom(world) // Same Config, so the error cannot happen.
	shadow.SetVelocity(bird, v)
	dots = dots[:0]
	for tick := range 90 {
		shadow.Step()
		if tick%6 == 0 {
			dots = append(dots, shadow.State(bird).Pos)
		}
	}
	return dots
}
```

A copy costs about 0.6 microseconds for the default capacity. The cost of a preview is its ticks: 90 ticks of a 15-body level is 90 steps. Preview fewer ticks, or only the ticks until the first impact, on a slow device. The copy and the world step identically, so the dots are where the bird will go.

## Tune it

The defaults are the ones that the tests hold: 8 substeps, 4 iterations, a slop of 0.4, and sleep after 40 calm ticks. The measurements are of a tower of 12 boxes of half size 8 on a ground, from a drop, on an Apple M4 Pro, natively:

| Substeps × iterations | Result | Cost of an awake tick |
| --- | --- | --- |
| 8 × 4 (default) | Sleeps at tick 51, the top 1.8 under its geometry | 115 µs |
| 8 × 8 | Sleeps at 57 | 181 µs |
| 16 × 2 | Sleeps at 49 | 143 µs |
| 4 × 16 | Sleeps at 49 | 158 µs |
| 4 × 4 | Sways by 1.6 and sleeps at 689 | 63 µs |
| 8 × 2 | Topples | 89 µs |

- **Substeps and iterations.** A tall stack needs about 32 solver passes a tick, which is substeps times iterations, and it stands with 8×4, 16×2, and 4×16. Fewer passes are cheaper and can sway or topple a stack, so test your tallest stack before you lower them. Raise the substeps before the iterations for fast bodies, because a substep also moves the bodies.
- **Slop** is the overlap that is left alone, so a body at rest sinks into its support by up to this much. Smaller is more exact and can keep a stack awake: 0.1 never slept in the test. The default suits bodies of 8 to 128 units, so scale it with your unit.
- **Margin** is how near two bodies must be to make a contact before their speed is added; larger catches more and costs more pairs.
- **Sleeping.** A touching group sleeps when every body has been under `SleepSpeed` and `SleepSpin` for `SleepTicks` ticks, and then it costs almost nothing: a sleeping 15-body level takes 0.8 µs a tick, against 66 µs awake. A body that drifts slower than `SleepSpeed` with no gravity also sleeps, so lower the threshold for a space game.
- **Damping.** `LinearDamping` and `AngularDamping` are fractions of speed lost in a tick. An angular damping is the rolling resistance of a ball, which otherwise rolls on.
- **Cost.** A level of 15 bodies takes about 66 µs a tick natively and 270 µs as WebAssembly under Node, and a pile of 150 bodies with 90 awake takes 0.95 ms natively and 3.2 ms as WebAssembly. A 60 Hz frame is 16.7 ms.

## Hash it for a replay

`Hash` digests every bit of state that a later `Step` reads, including the impulses that warm start the contacts and the sleep counters, so two worlds with the same hash step the same. Put it in your scene's `StateHash` with the rest of your game's state, and a [recording](replays.md#make-a-scene-replayable) checks the physics every sixty ticks:

```go
func (s *Scene) StateHash() uint64 { return s.world.Hash() ^ s.score*0x9e3779b97f4a7c15 }
```

Hash the game's own state next to it: which blocks are alive, the score, the shots left. The world hashes its bodies' tags, so a tag is a good way to carry a block's health into the hash. A pile of 40 mixed bodies hashes the same natively, on linux/amd64, and as WebAssembly, which the package's tests check.

## Know the limits

- Shapes are convex: circles and boxes only. There are no joints, no other polygons, and no sensors.
- A fast body is stopped at a surface by a speculative contact. No circle passed a wall of 1/8 to 8 units at up to 2,000 units a tick in the tests, and a rotated box passes a wall one unit thick at about 125 a tick for a box 2 units wide, and 570 for one 12 wide. Two fast bodies that cross inside one substep can pass through each other. Keep the thinnest wall thicker than the fastest body's speed divided by 60.
- Mass ratios: a stack with neighbors 30 times apart holds within the slop, a ratio of 100 sinks by a quarter of a unit, and a ratio of 1,000 can crush the light body through its support. Raise the iterations, or make the heavy body less heavy.
- The sweep along X has no tree, so a world is for hundreds of bodies, at most 4,096.
- Static bodies do not carry bodies as they move: a static body that you move with `SetPosition` teleports, and what rests on it falls or is pushed out.
