# Add motion and physics to your game

The `engine/dynamics` package gives bodies velocity, mass, gravity, friction, bounce, and sleep. It sits on the shapes and casts of [`engine/collide`](collision.md) and uses the same exact integer arithmetic, so a game gets the same result on desktop and in the browser. It is opt-in: the kinematic calls `Move` and `MoveAmong` do not change, and a game that does not create a `Space` is not affected. See the [behavior specification](../specs/dynamics-m35.md) for the full rules and [RFC 0035](../rfcs/0035-m35-dynamics.md) for the design and its measurements.

A body is a particle with a shape. It has no rotation, so a box stays an axis-aligned box and nothing tips or spins. The ground plane is X and Y in tiles, and height is Z in projected pixels, the unit of `collide.Interval`. Gravity acts on Z.

## Make a space

Build a `collide.World` for the walls and solid floors, and make a `dynamics.Space` over it. The second argument is a `collide.Ground` of ramps and walkable surfaces, described [below](#add-ground), and nil means none. A zero `Config` field means its default, which the [specification](../specs/dynamics-m35.md#space-and-configuration) lists.

```go
space, err := dynamics.NewSpace(world, nil, dynamics.Config{
	Gravity: -fixed.FineOne / 2, // Half a pixel per tick squared, pulling down.
})
if err != nil {
	return err
}
err = space.Add(dynamics.BodyDef{
	ID: 1,
	Shape: collide.Shape{
		Footprint: tile(10, 10),
		Vertical:  collide.Interval{Bottom: 64, Top: 96},
	},
	Mass:        fixed.FineOne,
	Friction:    fixed.FineOne / 2,
	Restitution: fixed.FineOne * 4 / 5,
})
```

`Velocity`, `Force`, `Mass`, `Damping`, `Friction`, and `Restitution` are `fixed.Fine` values, a count of 2⁻³² units, so a slow body keeps motion that a 1/256 tile `Num` would round away. A mass of zero is infinite: nothing moves that body except your own `SetVelocity`.

## Step it

Call `ApplyForce`, `ApplyImpulse`, `SetVelocity`, or `SetPosition` for what the game decides this tick, then `Step` once per tick. `Body(id)` returns a copy of a body's state, and `Space.Bodies()` returns the `collide.Bodies` set that holds every body's shape, so `World.Query`, `Raycast`, and `Sweep` find bodies as well as walls.

```go
if err := space.ApplyImpulse(1, dynamics.Vec3{X: fixed.FineOne}); err != nil {
	return err
}
if err := space.Step(); err != nil {
	return err
}
for _, c := range space.Events() {
	// c.A, c.B, c.Normal, and c.Impulse: play a sound or spawn a spark.
}
```

An error from `Step` wraps `ErrEmbedded` only when a defect leaves a body inside a wall. Events are output only, so they never change the simulation. A step that has more than 4,096 contacts reports the excess in `Dropped`.

## Add ground

A `collide.Ground` is a set of *surfaces*: walkable regions of the board with a height. A surface holds a body up and never blocks it by itself, so walls, ceilings, and anything a body must not enter stay solids in the `collide.World`. Build the ground once and pass it to `NewSpace`.

```go
ground, err := collide.NewGround(width, height, []collide.Surface{
	// A ramp over four tiles that rises 32 pixels along +X.
	{ID: 1, Footprint: tileRect(4, 2, 8, 5), Kind: collide.RampPosX, Low: 0, High: 32},
	// A ledge that a body can jump up through and stand on.
	{ID: 2, Footprint: tileRect(10, 2, 13, 5), Kind: collide.Flat, Low: 40, High: 40, OneWay: true},
})
space, err := dynamics.NewSpace(world, ground, dynamics.Config{
	Gravity:    -fixed.FineOne / 2,
	StepHeight: 8, // Pixels a body climbs by walking, and follows down.
})
```

- **Step height.** `StepHeight` is zero by default, which turns off ramps and stairs. With a step height, a body walks onto a surface or a solid whose top is within a step above its bottom, and follows the ground down by up to a step. A stair is a row of ordinary solids whose tops rise by no more than the step height.
- **Ramps.** A body on a ramp stands on the highest height anywhere under its footprint, so it never sinks into an upward slope and hovers a little over a downward one. A ramp steeper than a body's friction pulls the body downhill. A controller that holds a body in place, or walks it, sets its velocity every tick.
- **Cliffs.** A surface that is taller than a step, and shorter than the body, stops the move on the axis that reaches it, and the body slides along its foot. There is no sweep against surfaces, so a fast body stops short of one by up to a substep of its motion. Raise `Substeps` if that shows.
- **One-way ledges.** A one-way surface holds a body up only from above. A body rises through it from below and lands on it, and never walks into it. `space.DropThrough(id, ticks)` makes a body fall through for that many ticks.
- **Moving platforms.** A body of infinite mass that you move with `SetVelocity` each tick carries the bodies standing on it, and the bodies standing on those. A rider keeps its own velocity, so it does not inherit the platform's momentum when it steps off, and a platform that is stopped by a wall stops its riders with it. A rider that would be carried into a wall stays behind.

## What to expect

- **Substeps.** `Substeps` of 2, 4, or 8 runs the step that many times per tick with a smaller time. Raise it for fast bodies or tall bounces. A body cannot tunnel through a wall at any speed, but it can pass through another body thinner than its step.
- **Stacks.** A column of bodies stays standing at any height the tests tried, 12 bodies at 2, 4, 8, and 16 iterations, because support is carried up the stack in one pass. Bodies of very different mass in one stack are not given special treatment.
- **Sleep.** A body that stays slower than `SleepSpeed` for `SleepTicks` ticks, and so does everything it touches, sleeps and costs almost nothing. It wakes on a force, an impulse, a new velocity, a position change, a moving body that touches it, or the removal of what it rested on.
- **Friction.** A walking or sliding body slows by `Damping` in the plane and by `Friction` against the surface it lands on. A body sliding down a wall has no friction along the wall.
- **Reproducibility.** `Hash` summarizes the whole state, and `AppendState` and `Restore` save and load it. Adding the same bodies in another order, or restoring a snapshot and stepping on, reaches the same hash. A replay, a save, or a desync check works with no extra code in the game.

## Cost

`make benchmark-dynamics` steps 2,048 bodies of 3/8 tile on a 64 × 64 board with solid pillars on about one tile in six: first all awake, then all asleep, and then awake again on ground with ramps, stairs, and sixteen moving platforms. It runs natively, as WebAssembly under Node, and in Chromium. See the [measurements](dynamics-performance.md).
