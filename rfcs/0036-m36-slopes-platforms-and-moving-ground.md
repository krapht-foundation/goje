# RFC 0036: M36 — Slopes, platforms, and moving ground

**Status:** Implemented in [`collide.Ground`](../engine/collide/ground.go), [`engine/dynamics`](../engine/dynamics/space.go), and [the specification](../specs/terrain-m36.md). See [Results](#results).

## Problem and goal

[M35](0035-m35-dynamics.md) moves bodies over a flat floor and the flat tops of solids. A body lands on the highest top below it, and a solid that is taller than the body's bottom blocks it. That is enough for a stack and a bounce, and not enough for ground a person walks on in a 2.5D game: a ramp that carries a body up as it walks, a stair of low steps, a ledge that a body can jump up through and stand on, and a platform that moves and takes its passengers with it. Today a game writes each of these by hand, as Hero's deck is written, or goes without. M35 also left a hook for the last of them: a body of infinite mass moved by `SetVelocity` pushes bodies but does not carry them.

The goal is deterministic ground for the dynamics package, on desktop and web, with the same exact arithmetic: ramps, stairs, one-way platforms, and moving platforms. The roadmap's evidence is a scene with each, checked headless and in both smokes, and this RFC keeps that bar.

## What the ground means here

- **Ground is heights, not new solids.** A *surface* is a region of the board with a walkable height: flat, or a ramp that rises along one axis. Surfaces never block a body on their own. They support it, and a step that is too tall to climb blocks it. Walls, ceilings, and everything a body cannot stand on stay `collide` solids, so M12, M34, and M35 keep their meaning.
- **A body is still a particle with a shape.** A body on a ramp keeps an upright box, circle, or capsule. It does not tilt, and the ramp is a function of where the footprint is, not a contact normal that rotates the body.
- **Authoring is M45's.** M36 builds ground from code and tests. The Level Builder gets elevation and height data in [M45](../ROADMAP.md), with its own format version. M36 does not change the level format.

## Decisions

| Decision | Direction | Consequence |
| --- | --- | --- |
| Where ground lives | A new immutable `collide.Ground`, built once from a list of `Surface` values and kept beside a `World`, like the world's own indexes. `dynamics.NewSpace` takes it as a second argument, and nil means no surfaces, which is M35's behavior. | `collide.World` and its `New` do not change, so no caller of M12 to M34 moves. A space's snapshot does not hold the ground, as it does not hold the solids. Callers of `NewSpace` change by one argument, and the repository's few callers move in the same change. |
| Surface | `Surface` has an ID, a ground footprint, a `Kind` of flat or ramp rising along +X, −X, +Y, or −Y, and heights in whole pixels at the low and high edge. A flat surface has one height. A ramp's height is linear from its low edge to its high edge across the footprint. A surface may be one-way. | A ramp's height at a point is exact in `Fine`: the low height plus the rise times the distance along the axis over the length, with one division rounded to nearest. Two surfaces may overlap, and a body is supported by the highest one at or below its bottom, so a deck over a floor works. |
| Height under a body | The support height under a footprint is the highest surface height anywhere under it. For a ramp that is the height at the footprint's high edge, clamped to the ramp. | A body never sinks into an upward slope, and it stands slightly high on a downward one, by at most the rise across its own size. The RFC states this as a cost: a center sample would sink the uphill edge into the ramp, which is worse for a player reading a picture. |
| Step height | `Config.StepHeight`, in whole pixels, default 0. A body moves on the ground with its bottom raised by the step height for the sweep, so a solid or a surface whose top is at most that much above its bottom does not stop it. After a planar move the body snaps up to the highest support that is at most the step height above its bottom. | Stairs are a series of ordinary solids or flat surfaces, with no new shape. A step is climbed in one substep. The default of 0 keeps every M35 result and every M35 hash, except for the snapshot version below. |
| A step that is too tall | A surface that is higher than the step height above the body's bottom blocks the planar move. The move is tried whole, then on X alone, then on Y alone, and the blocked axis of the velocity is zeroed. | It is simple and deterministic, and a body slides along the foot of a cliff the way it slides along a wall. A fast body stops short of the cliff by up to one substep of its own motion, where a wall stops it exactly, because there is no sweep against surfaces. The RFC accepts this and sends a game that notices to raise `Substeps`. |
| Snapping down | A body that was supported at the end of the last substep, with its velocity not rising, and whose support is now lower by no more than the step height, follows the ground down and stays supported. | A body walks down a ramp or a stair without a hop of free fall on every tick, and a body that runs off a ledge higher than the step height falls. The supported flag is state. |
| Slopes pull | A body supported by a ramp of slope `s`, the rise in pixels over the run in pixels, is pulled downhill in the plane by `|gravity| · s / (1 + s²)` pixels per tick squared, converted to tiles, when `s / (1 + s²)` is greater than its friction `μ`, and is not pulled at all otherwise. It follows the surface in Z. | It is the plane part of gravity along the incline with the rotation left out. The friction that M35 applies on landing takes `μ · |gravity|` back each substep, so a steep ramp's net acceleration is `|gravity| · (s / (1 + s²) − μ)`, and a body that friction holds neither creeps nor stays awake. Every term is a multiplication or one division. |
| One-way platforms | A one-way surface supports a body only from above: when the body's bottom is at or above its height at the start of the move, and the body is not falling through it. It never blocks a planar move and never stops a rise. `Space.DropThrough(id, ticks)` makes a body ignore one-way surfaces for that many ticks. | A body jumps up through a ledge and lands on it, and a game lets a body drop. The counter is state. |
| Moving platforms | A body of infinite mass that the game moves by `SetVelocity` carries the bodies on it. Before the platform moves in a substep, the bodies standing on its top, and the bodies standing on those, are found with `Bodies.Overlaps`. After it moves, each is shifted by the platform's displacement, planar and vertical, with the same checks as a correction: not into a solid, not off the board, not below the floor. A sleeping rider is carried and wakes. | A lift, a conveyor of rafts, and a patrol platform need no new body kind. A rider keeps its own velocity, so a platform that stops does not throw it. In the contacts of that substep between a platform and its riders, the platform's velocity counts as zero, so that the carry is not repeated by the contact's impulse and friction. A game that wants inherited momentum sets a velocity when the rider leaves. |
| State and snapshot | A body gains a supported flag, and a count of ticks left to ignore one-way surfaces. The snapshot version becomes 2, and the config adds the step height. `Restore` refuses version 1. | Hashes of dynamics scenes change once, and none is pinned outside the package's own benchmark. Hero, the skirmish, and every M12 to M34 hash do not move, since no game uses `Space`. |
| Cost | Surfaces use the same tile index as the world. A body asks for its support once per substep, and a flat region adds one lookup. | The benchmark gets a terrain phase so the cost of a ramp scene is measured and not guessed. |

## Per-tick order

M35's order, with the ground added:

1. The game applies forces and impulses and moves any body it controls, including platforms.
2. For every awake body in ascending ID order: integrate velocity, with the downhill pull of a ramp added to the acceleration. If the body is a moving platform of infinite mass, find its riders first. Then move: sweep the planar step with the bottom raised by the step height, respond to solids, check the move against surfaces too tall to climb, snap up to the ground, move in Z toward its support, and snap down if it was supported. Then carry the riders.
3. Pairs, impulses, and correction as in M35, with a body that stands on a surface supported in the same way as one that stands on a solid.
4. Sleep, events, and publish, as in M35. A body sleeps on a ramp only if it is not pulled.

## Plan

1. [`specs/terrain-m36.md`](../specs/terrain-m36.md): the surface, the height rule, the step and snap rules, the pull, one-way supports, carrying, the snapshot version 2, the limits, and the errors.
2. `collide`: `Ground`, `Surface`, `NewGround`, `Ground.Support`, and the height function, with tests against floating-point heights on random ramps and the boundary cases.
3. `engine/dynamics`: the ground argument, `StepHeight`, the step and snap rules, the pull, one-way supports, `DropThrough`, and carrying, with the snapshot changes.
4. Tests, as listed below, and a terrain phase in `dynamicsbench`, natively and in Chromium.
5. A playground fixture, `terrace`, with a ramp, a stair, a one-way ledge, and a lift, driven by the arrow keys on the same scout as the yard, and the desktop and web smokes that go with it. The guide in `docs/dynamics.md` gains a section on ground.
6. Hero's deck and its knockback stay as they are, as in M35, until M37 decides.

## Evidence required

- **Ramps.** The height under a footprint on a ramp matches a floating-point reference within one `Fine` unit on a randomized layout of ramps in all four directions. A body walking up a ramp rises by the slope times its distance, tick for tick, and one walking down it does not leave the surface.
- **Pull.** A ball released on a ramp steeper than its friction accelerates downhill by the formula and one on a shallower ramp does not move, and the ramp scene's body sleeps on the shallow ramp and not on the steep one.
- **Stairs.** A body climbs a stair whose steps are at most the step height and is stopped by a step that is one pixel higher, in each of the four directions, and walks back down without a hop.
- **Cliffs.** A body walking into a surface that is too tall slides along its foot and ends no step inside it, and the gap it leaves is at most one substep of its own motion.
- **One-way.** A body rising through a one-way ledge passes it and lands on it from above, a body with `DropThrough` falls through it, and the ledge never blocks a planar move.
- **Platforms.** A platform moving in a pattern carries a stack of three bodies without any shifting or tunneling over 600 ticks, and the stack keeps its offsets. A rider is not carried into a wall, and a sleeping rider wakes.
- **Determinism.** The terrace scene's hash is the same natively, as WebAssembly under Node, and in Chromium. Adding the bodies in another order gives the same hash. A snapshot taken during a platform's ride and restored continues to the same hash.
- **Allocation.** A warm step with surfaces allocates nothing.
- **Cost.** A benchmark of 2,048 bodies on a board with ramps, stairs, and 16 moving platforms reports the step natively and in Chromium, and the budget is the one M35 set, 4.2 ms for 2,048 awake bodies in Chromium.
- **Smokes.** The desktop and web smokes drive the scout up the ramp and the stair, onto the ledge, and onto the lift, and compare what they read from the game's state. The checks fail on a build that ignores the ground.
- The M12 to M35 tests and every pinned hash outside the snapshot of `dynamics` are unchanged.

## Results

Measured on the implementation, with the package's tests and `make benchmark-dynamics`.

- **Ramps.** `Surface.HeightUnder` matches a floating-point reference within a millionth of a pixel on 5,000 random ramps in all four directions, and `Ground.Support` matches a brute-force search over 10,000 random footprints on 200 random layouts of 40 overlapping surfaces, one-way ones included. A body walked up a ramp of 8 pixels a tile with its bottom exactly the ramp's height under its footprint on every tick, and back down without leaving it.
- **Pull.** On a ramp of slope 1 with a friction of 0.25, ten ticks changed a body's velocity by exactly ten times 1/256 tile per tick, the net acceleration the formula gives. A body on a ramp of slope 1/4 with a friction of 0.5 did not move and fell asleep, and the steep one slid and stayed awake.
- **Stairs.** A stair of three steps of 8 pixels was climbed with a step height of 8, and a stair whose second step was one pixel higher stopped the body at its foot, in each of the four directions. A body walked down a stair, landing on a step top every tick and never between two.
- **Cliffs.** A body walking diagonally into a surface taller than a step and shorter than itself stopped on that axis, slid along it on the other, and never entered it, with a gap of at most a tenth of a tile, the distance it moves in one tick.
- **One-way.** A body thrown up through a one-way ledge passed it, landed on it from above, and fell through it for the ticks `DropThrough` gave. A body walking at the floor under the ledge was not blocked.
- **Platforms.** A platform carried a stack of three bodies around a closed path for 640 ticks with every offset and height unchanged, exactly. A lift raised and lowered a rider with its bottom exactly on the platform's top on every tick. A platform stopped by a wall left its rider outside the wall. A sleeping rider woke and moved.
- **Determinism.** The terrace scene's hash is the same with the bodies added in reverse, and a snapshot taken during a ride and restored steps on to the same hash. The benchmark hashes agree natively, as WebAssembly under Node, and in Chromium for all three phases. A version 1 snapshot is refused.
- **Allocation.** A warm `Step` with ground allocates nothing.
- **Smokes.** The `terrace` fixture has a ramp, a stair of three steps, a one-way ledge, and a lift. Its headless tests, the desktop smoke, and the Chromium smoke each drive the scout up the ramp and the stair, up through the ledge onto it and back down through `DropThrough`, and onto the lift, and compare the scout's height and place with the game's state, or in the browser with the gap between its body and its shadow. The desktop smoke timed out and the web smoke failed on a build that ignored the ground.
- **Cost.** The terrain scene of 2,048 bodies and 16 platforms steps in 904 µs natively, 3.0 ms as WebAssembly under Node, and 2.7 ms in Chromium, against the 4.2 ms budget. See [the measurements](../docs/dynamics-performance.md).

What the work changed in the design:

- **Carrying needed the contact to look away.** A rider carried by displacement also gained the platform's velocity from the contact's impulse and its friction, and so moved twice. In the contacts between a platform and the riders it carried that substep, the platform's velocity now counts as zero.
- **Pull and friction were counted twice.** The RFC's formula subtracted friction, and the friction on landing subtracted it again, so a ramp held bodies that it should have moved. The pull is now the plane part of gravity along the slope with a threshold at the friction, and the landing friction does the rest.
- **A solid at the bottom of the snap range was missed.** A query for solids from one step below the bottom touches a solid whose top is exactly there only if it starts one pixel lower, which a walk down a stair needs.
- **Surfaces overhead are ignored.** A surface at or above the body's top does not block, so a body walks under a deck, which the first draft of the rule would have refused.
- **Riding a platform is not being supported.** Following the ground down pushed a rider on a thin lift into the lift, because the lift is a body and not ground. `Supported` now means standing on a surface, a solid's top, or the floor, and a body on another body is not supported in that sense. A game that wants to jump from a platform tests for a rider itself. The terrace's scout cannot jump while riding the lift, and boards it by jumping.
- **Walking needs a step height or a held velocity.** With a step height of zero ramps do nothing, and an unheld body on a frictionless ramp is pulled, so a controller sets velocity every tick.

## Risks and open questions

- **No sweep against surfaces.** A fast body can stop short of a cliff and, with a high step height, can climb a surface it would have been stopped by if it moved in smaller steps. The tests measure the gap and the substeps lever.
- **The height under a footprint.** The highest height under the footprint lets a body hover over the downhill side of a ramp by its own size times the slope. A wide body on a steep ramp hovers visibly. The alternative, a sample at the center, sinks the uphill edge. A game that cares draws the body at the support of its center.
- **Steep ramps.** The pull formula is exact for the ramp's slope but treats the whole body as a point on the incline. A body that straddles the foot of a ramp and a floor is supported by the higher of the two and is pulled by the ramp.
- **Riders and mass.** A rider is carried by displacement and not by force, so it cannot slow a platform, and a heavy load does not strain a lift. A platform that is pushed back by a wall is not stopped. A rider that cannot be shifted stays behind, and a platform that crushes it against a ceiling does not hurt it. A game that wants crushing reads the events.
- **No momentum from a platform.** A rider leaves a moving platform with its own velocity. That is cheap and replay-safe, and it feels wrong in a game that wants conveyors. Inherited velocity is a small addition once a game asks.
- **Authoring.** Until M45, ground exists only in code. A level cannot carry a ramp, and the Level Builder cannot draw one.

## Out of scope

- Rotation, a body that tilts with the ground, and a rolling body.
- Ground from the level file, and elevation painted in the Level Builder, which is M45.
- Ramps that rise along a diagonal, curved ground, and height maps finer than a ramp's linear rise.
- A character controller with coyote time and buffered jumps, which is M37, and joints, which are M38.
- Continuous collision with surfaces.
