# Add motion and physics to your game

The `engine/dynamics` package gives bodies velocity, mass, gravity, friction, bounce, and sleep. It sits on the shapes and casts of [`engine/collide`](collision.md) and uses the same exact integer arithmetic, so a game gets the same result on desktop and in the browser. It is opt-in: the kinematic calls `Move` and `MoveAmong` do not change, and a game that does not create a `Space` is not affected. See the [behavior specification](../specs/dynamics-m35.md) for the full rules and [RFC 0035](../rfcs/0035-m35-dynamics.md) for the design and its measurements.

A body is a particle with a shape. It has no rotation, so a box stays an axis-aligned box and nothing tips or spins. For boxes and circles that tumble, roll, and stack, use [`engine/rigid`](rigid.md), which the [rigid body guide](rigid.md) describes. For a system with joints, such as a pendulum, write its equations and integrate them as the [simulation guide](simulation.md) shows. The ground plane is X and Y in tiles, and height is Z in projected pixels, the unit of `collide.Interval`. Gravity acts on Z.

A game seen from the side, such as a platformer, uses X for the horizontal and Z for the vertical. [Make a side-on platformer](sideon.md) shows how to lay out its level and space, and the sections [on contacts](#read-contacts) and [on walking and pushing](#walk-and-push) below give the ground check, the stomp, and the push that such a game needs.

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

## Know the units

The plane and the height use different units, and both are `fixed.Fine`, so a value in the wrong unit compiles and runs. This is where each is read, and the quantities that do not follow the pattern:

| Quantity | X and Y (the plane) | Z (the height) |
| --- | --- | --- |
| Position: `Body.Position`, `SetPosition`, and a shape's footprint | Tiles | Pixels: `Body.Z`, and `collide.Interval` |
| `Velocity`, `BodyDef.Velocity`, and `SetVelocity` | Tiles per tick | Pixels per tick |
| `ApplyForce` and `ApplyImpulse` | Tiles, like velocity | Pixels, like velocity |
| `Config.Gravity` | Not used | Pixels per tick squared |
| `Config.Floor` and `Config.StepHeight` | Not used | Pixels |
| `Config.Slop` | 1/256 tile | Not used |
| `Config.RestSpeed` and `Config.SleepSpeed` | Tiles per tick | Pixels per tick, divided by `Config.PixelsPerTile` before the comparison |

`Config.PixelsPerTile` is 32 by default and converts between the two. A pixel along the plane is therefore `fixed.FineOne / 32`, and a game that walks in pixels per tick defines it once:

```go
const px = fixed.FineOne / 32 // One pixel along X or Y, in tiles.

runSpeed := px * 5 / 2              // 2.5 pixels per tick along X.
jumpSpeed := fixed.FineOne * 98 / 10 // 9.8 pixels per tick along Z.
```

A velocity along X written as `fixed.FineOne * 5 / 2`, which is the unit of a height, moves a body 32 times too fast, 80 pixels a tick. A jump written as `px * 98 / 10` rises 32 times too slowly. Neither is an error. The godoc of `Body` says that `Position` and `Z` are "in pixels"; the position of the footprint is in tiles and only `Z` is in pixels.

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
- **Thick platforms.** A surface never blocks, so a platform that is only a surface can be stood on from above and walked through from below or from the side. A slab that stops a body at its side and from below is a solid, which in a level is a zone with the role `solid` and a `bottom` and a `top`. A body stands on the top of a solid, so a solid zone gives a platform its thickness. In a test, a solid zone from 0 to 64 stopped a walking body at its side.
- **Moving platforms.** A body of infinite mass that you move with `SetVelocity` each tick carries the bodies standing on it, and the bodies standing on those. A rider keeps its own velocity, so it does not inherit the platform's momentum when it steps off, and a platform that is stopped by a wall stops its riders with it. A rider that would be carried into a wall stays behind.

Probe the ground with `ground.Support(rect, atMost, skipOneWay)`. It returns the surface with the greatest height under a footprint that is at most `atMost`, and false when there is none, which makes it the tool for an enemy that turns at a ledge. A `Ground` knows only surfaces, and the implicit floor of `Config.Floor` is not a surface: a body stands on the floor, and `Support` still returns false there. A level whose floor must be probed therefore has a flat surface at height 0 under it. `collide.LevelGround` returns nil for a level with no surface, and `Support` on a nil ground returns false. This turns a walker around when the ground a few pixels past its leading edge is missing, or lower than a step:

```go
// ledgeAhead reports whether the ground past the leading edge of a body 20 pixels wide
// is missing, or lies more than a step below its feet. dir is 1 or -1.
func ledgeAhead(ground *collide.Ground, b dynamics.Body, dir int) bool {
	const halfWidth, step = 10, 8 // Pixels.
	edge := b.Position.X + fixed.Fine(dir)*(halfWidth+4)*px
	s, ok := ground.Support(box(edge, 2, 2), b.Z+step*fixed.FineOne, false)
	return !ok || s.Height < b.Z-step*fixed.FineOne
}
```

Here `box` builds a footprint of the given width and depth in pixels around a position in tiles, as in [the side-on guide](sideon.md#build-the-space).

## Read contacts

`space.Events()` lists the contacts of the last `Step`, ordered by `A` and then by `B`. A contact is between two bodies, or, with `Static`, between a body and a solid, a surface (`Ground` is also set), or, with `B` of zero, the board's edge or the floor. `Normal` is the unit vector from `A` toward `B`, and `A` is always the body with the lower ID when both are bodies. A body that falls onto another one therefore has a downward normal (`Z` of -1) when it has the lower ID, and an upward one when it has the higher. A game that gives its player the lowest ID reads every contact of the player from the player's side, and one that does not turns the contact around, as this helper does:

```go
const half = fixed.FineOne / 2

// from returns the other body of a contact, and the normal as seen from the body id,
// pointing from id toward the other.
func from(c dynamics.Contact, id uint64) (other uint64, n dynamics.Vec3, ok bool) {
	switch id {
	case c.A:
		return c.B, c.Normal, !c.Static
	case c.B:
		return c.A, dynamics.Vec3{X: -c.Normal.X, Y: -c.Normal.Y, Z: -c.Normal.Z}, true
	}
	return 0, dynamics.Vec3{}, false
}
```

A stomp is a contact between the player and an enemy whose normal, seen from the player, points down, and a side hit is one whose normal points along X:

```go
for _, c := range space.Events() {
	other, n, ok := from(c, playerID)
	if !ok || !isWalker(other) {
		continue
	}
	switch {
	case n.Z < -half: // The player lands on the walker: remove it and bounce.
		space.Remove(other)
		space.SetVelocity(playerID, dynamics.Vec3{Z: fixed.FineOne * 6})
	case n.X > half || n.X < -half: // Hit from the side: knock the player away from it.
		// The knockback runs against n.X.
	}
}
```

A contact is reported only when its total impulse reaches `Config.EventImpulse`, 1/16 by default. With a gravity of 0.4 pixels per tick squared, a body of mass 1 or 1/4 resting on a floor reported a contact on every tick in a test, and a body of mass 1/10 reported none. A body that pushes another at a steady speed reported the contact on the tick of the first touch and not again, so use a probe, as [below](#walk-and-push), to know that a push goes on.

### Know when a body stands

`Body.Supported` is true when the last substep ended with the body standing on a surface, on the top of a solid, or on the floor. It is false when the body stands on another body: a crate, another character, or a moving lift, which is a body. The engine keeps it so that a body does not follow the ground down into what carries it. A sleeping body keeps the value it had and reports no contacts. A jump or coyote-time check therefore asks for `Supported` or for a contact that holds the body up, which has a downward normal when the body is `A`, and an upward one when it is `B` of a contact between bodies:

```go
// standing reports whether a contact of the last step holds body id up.
func standing(events []dynamics.Contact, id uint64) bool {
	for _, c := range events {
		if (c.A == id && c.Normal.Z < -half) || (c.B == id && !c.Static && c.Normal.Z > half) {
			return true
		}
	}
	return false
}

b, _ := space.Body(playerID)
if b.Supported || standing(space.Events(), playerID) {
	coyote = coyoteTicks // The ticks that a jump still works after walking off an edge.
} else if coyote > 0 {
	coyote--
}
```

Jump when a press is buffered and `coyote > 0`, and set `coyote` to zero. A body that the game gives a velocity every tick stays awake, so its resting contacts are reported every tick; in a test, a body that stood on a crate for 200 ticks reported its contact on every tick while `Supported` stayed false. The check was run for a crate with a lower and a higher ID than the player. A lift is a body like a crate, so it follows by the same rule, but it was not run.

### Walk and push

`SetVelocity` replaces the velocity that the solver left, so a body whose velocity the game sets every tick restarts at full speed each tick, and what it pushes slows it for one tick only. How much a push costs then depends on the ratio of the masses and on nothing else. In a test, a player of mass 4 that walked at 2.5 pixels per tick into a crate of mass 1 with a friction of 0.8 kept 2.4 pixels per tick, and the crate kept up with it. A player of mass 1 against a crate of mass 8 fell to about 0.27. A crate that should feel heavy at any mass needs a rule in the game: look ahead of the body for another body, and walk slower while there is one.

```go
// A probe 2 pixels wide ahead of the leading edge of a body that faces right.
fp := b.Shape.Footprint
probe := fixed.Rect{
	Min: fixed.Vec2{X: fp.Max.X, Y: fp.Min.Y},
	Max: fixed.Vec2{X: fp.Max.X + fixed.FromInt(2).Div(fixed.FromInt(32)), Y: fp.Max.Y},
}
ids = space.Bodies().Overlaps(ids[:0], probe, b.Shape.Vertical)
speed := runSpeed
if len(ids) > 0 { // Check the IDs when only some bodies should slow the walk.
	speed = pushSpeed
}
space.SetVelocity(playerID, dynamics.Vec3{X: speed, Z: b.Velocity.Z})
```

Keep the vertical velocity in the call, as here, or the body stops falling: `SetVelocity` replaces all three components. With a `pushSpeed` of 1.5 pixels per tick, the player walked at that speed as long as the crate was ahead of it, whatever the masses.

## What to expect

- **Substeps.** `Substeps` of 2, 4, or 8 runs the step that many times per tick with a smaller time. Raise it for fast bodies or tall bounces. A body cannot tunnel through a wall at any speed, but it can pass through another body thinner than its step.
- **Stacks.** A column of bodies stays standing at any height the tests tried, 12 bodies at 2, 4, 8, and 16 iterations, because support is carried up the stack in one pass. Bodies of very different mass in one stack are not given special treatment.
- **Sleep.** A body that stays slower than `SleepSpeed` for `SleepTicks` ticks, and so does everything it touches, sleeps and costs almost nothing. It wakes on a force, an impulse, a new velocity, a position change, a moving body that touches it, or the removal of what it rested on.
- **Friction.** A walking or sliding body slows by `Damping` in the plane and by `Friction` against the surface it lands on. A body sliding down a wall has no friction along the wall.
- **Reproducibility.** `Hash` summarizes the whole state, and `AppendState` and `Restore` save and load it. Adding the same bodies in another order, or restoring a snapshot and stepping on, reaches the same hash. A replay, a save, or a desync check works with no extra code in the game.

## Cost

`make benchmark-dynamics` steps 2,048 bodies of 3/8 tile on a 64 × 64 board with solid pillars on about one tile in six: first all awake, then all asleep, and then awake again on ground with ramps, stairs, and sixteen moving platforms. It runs natively, as WebAssembly under Node, and in Chromium. See the [measurements](dynamics-performance.md).
