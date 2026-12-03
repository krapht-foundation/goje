# Add motion and physics to your game

The `engine/dynamics` package gives bodies velocity, mass, gravity, friction, bounce, and sleep. It sits on the shapes and casts of [`engine/collide`](collision.md) and uses the same exact integer arithmetic, so a game gets the same result on desktop and in the browser. It is opt-in: the kinematic calls `Move` and `MoveAmong` do not change, and a game that does not create a `Space` is not affected. See the [behavior specification](../specs/dynamics-m35.md) for the full rules and [RFC 0035](../rfcs/0035-m35-dynamics.md) for the design and its measurements.

A body is a particle with a shape. It has no rotation, so a box stays an axis-aligned box and nothing tips or spins. The ground plane is X and Y in tiles, and height is Z in projected pixels, the unit of `collide.Interval`. Gravity acts on Z.

## Make a space

Build a `collide.World` for the walls, floors, and decks, and make a `dynamics.Space` over it. A zero `Config` field means its default, which the [specification](../specs/dynamics-m35.md#space-and-configuration) lists.

```go
space, err := dynamics.NewSpace(world, dynamics.Config{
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

## What to expect

- **Substeps.** `Substeps` of 2, 4, or 8 runs the step that many times per tick with a smaller time. Raise it for fast bodies or tall bounces. A body cannot tunnel through a wall at any speed, but it can pass through another body thinner than its step.
- **Stacks.** A column of bodies stays standing at any height the tests tried, 12 bodies at 2, 4, 8, and 16 iterations, because support is carried up the stack in one pass. Bodies of very different mass in one stack are not given special treatment.
- **Sleep.** A body that stays slower than `SleepSpeed` for `SleepTicks` ticks, and so does everything it touches, sleeps and costs almost nothing. It wakes on a force, an impulse, a new velocity, a position change, a moving body that touches it, or the removal of what it rested on.
- **Friction.** A walking or sliding body slows by `Damping` in the plane and by `Friction` against the surface it lands on. A body sliding down a wall has no friction along the wall.
- **Reproducibility.** `Hash` summarizes the whole state, and `AppendState` and `Restore` save and load it. Adding the same bodies in another order, or restoring a snapshot and stepping on, reaches the same hash. A replay, a save, or a desync check works with no extra code in the game.

## Cost

`make benchmark-dynamics` steps 2,048 bodies of 3/8 tile on a 64 × 64 board with solid pillars on about one tile in six, first all awake and then all asleep, natively, as WebAssembly under Node, and in Chromium. See the [measurements](dynamics-performance.md).
