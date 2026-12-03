# RFC 0035: M35 — Dynamics

**Status:** Implemented in [`engine/dynamics`](../engine/dynamics/space.go) and [the specification](../specs/dynamics-m35.md). The playground fixture of the plan was not built; see the results.

## Problem and goal

Goje's movement is kinematic. A game decides each tick how far a body walks, and [`collide`](../engine/collide/collide.go) says how far it gets. Hero's knockback, dash, and the skirmish's crowds are written per game, and none of them has velocity that persists, mass, a bounce, a slide that slows by friction, or gravity. [M34](0034-m34-queries-and-shapes.md) gave the geometry: exact shapes, layers, and casts that return a fraction and a normal. M35 gives the motion that sits on it, in a new package, `engine/dynamics`.

The goal is a fixed-point, replayable dynamics step for a game on desktop and web: velocity and acceleration, forces and impulses, mass, friction, restitution, gravity along the vertical axis, resting bodies that sleep, and a step that scales to the crowds the benchmarks already measure. It is also the test of two open questions: whether 8 fractional bits are enough once motion integrates ([U10](../gaps.md)), and whether a fixed-point physics engine built in-house reaches a useful scale and quality at an acceptable cost ([U12](../gaps.md)). The RFC ends with numbers that settle both, or say what they cannot settle.

## What dynamics means here

The scope is the one the roadmap names, and some things a physics engine often does are left out on purpose.

- **Bodies are particles with a shape.** A body has a position, a velocity, a mass, and a [`collide.Shape`](../engine/collide/shape.go). It has no orientation and no angular velocity. A box stays an axis-aligned box and a capsule stays upright, as M34 defines them, so nothing tips, rolls, or spins. This keeps the shapes exact, keeps the solver small, and suits top-down and isometric games, which do not show a body rotating from a push. A game that wants a spinning crate draws one.
- **The ground plane is X and Y, and height is Z.** Positions in the plane are tiles, and height is projected pixels, the unit of `collide.Interval` and `engine.WorldItem.Elevation`. Gravity acts on Z only. A stack is bodies at rising heights over overlapping footprints, as a deck is in the yard. A bounce on a floor is motion along Z, and a bounce off a wall is motion in the plane.
- **Everything is deterministic.** No floating point, no map iteration, one order for bodies and pairs. Two runs with the same inputs give the same state on every target.

## Decisions

| Decision | Direction | Consequence |
| --- | --- | --- |
| Package | A new `engine/dynamics` imports `engine/collide` and `engine/fixed`. `collide` keeps its immutable `World` and its kinematic calls, and every existing game keeps its hashes. | A game opts in. Dynamics needs three small additions to `collide`, listed in the plan: a planar separation between two shapes, the board size of a world, and a lookup of a solid by ID. |
| Precision | Keep [RFC 0025's option C](0025-m24-fixed-point-math.md). A body's position is a `FineVec2` and a `Fine` height, its velocity and forces are `Fine`, and the `Num` footprint that `collide` sees is the position rounded to the nearest unit, rebuilt each tick. | A slow body keeps its fractional motion instead of losing it to rounding, and `collide` stays exact at 1/256 tile. The rounding means a body can sit up to half a unit inside what it touches in the footprint `collide` sees. A contact tolerance, the *slop*, of one unit absorbs it. |
| Time | One fixed step per tick. Velocity is units per tick, acceleration is units per tick squared. A space may run 1, 2, 4, or 8 substeps per tick, so that the time of a substep is exact, and every substep is a full step with a proportionally small `dt`. The default is 1. | A rule for pause, stalls, and catch-up stays with the runtime, as the engine skill asks. A game that sees tunneling or jitter raises the substeps, and a replay records the count. |
| Integrator | Semi-implicit Euler: velocity first, from forces, gravity, and damping, then position from the new velocity. | It is stable for springs and resting contact where explicit Euler gains energy, and it needs no more than one multiplication per axis. Higher-order integrators are not justified at this precision. |
| Gravity and floor | A space has one gravity, in pixels per tick squared along Z, and a floor height, by default 0. A body falls until its bottom meets the floor, the top of a solid, or the top of another body whose footprint overlaps its own. | A stack and a bounce are the same code. The deck of the yard and a wall's top are supports with no extra rule. |
| Mass | Inverse mass is stored as `Fine`. A mass of zero in the API means infinite: a body that others push against and that nothing moves. The game still moves it by setting its velocity. | A kinematic platform for M36 is already possible. A body cannot have a mass below 1/256, since inverse masses beyond that overflow impulses. |
| Forces and impulses | `ApplyForce` adds to the force that lasts one tick, and `ApplyImpulse` changes velocity at once. Both wake the body. Callers apply them in a fixed order, and the step reads them in ascending ID order. | Hero's knockback becomes one impulse, and a wind or a pull is a force. The game, not the engine, decides which tick applies them, so a replay of inputs reproduces them. |
| Damping, friction, restitution | A body has a linear `Damping` per tick, a `Friction` coefficient, and a `Restitution` between 0 and 1. A contact uses the smaller friction and the larger restitution of the two. Restitution applies only when the closing speed exceeds a threshold, which is a space setting. | A body slides to a halt in a bounded number of ticks, a rolling ball dies away, and a bounce that has become too small stops instead of buzzing. Min and max need no square root, so every pair gives one exact value. |
| Contact solver | Contacts are solved with sequential impulses, a fixed 4 iterations by default and at most 16, alternating direction over pairs sorted by height, with no warm starting. Shock propagation carries support up a stack in one pass. Penetration beyond the slop is removed by moving the two bodies apart in proportion to their inverse masses, capped per body per substep, at 32 units in the plane and 4 pixels in height. | The state needs no contact cache, so it is small, hashes simply, and restores exactly. A cache would save iterations for stacks and costs exactness. The iteration count is the knob for stack quality, and the tests show how tall a stack of the default holds. |
| Static contact | A body meets `collide`'s solids by `World.Sweep` along its step, so it cannot tunnel. The step stops at the hit, removes the closing velocity along the normal with restitution, applies friction along the surface, and slides the rest of the step along it, up to three times. The stopping point is verified with `Query` and backed off by at most one unit along the normal. | A fast ball stops at a thin wall. The back-off is the one place where M34's note that a sweep's fraction can leave a body within a unit of a curved surface matters, and a test shows that no step ends embedded. |
| Body contact | After every body has moved, pairs whose shapes overlap are found by one query per awake body, and the pair is solved with an impulse along the contact normal and friction along its tangent. For two boxes the normal is the axis of least penetration. For round shapes it is the direction between their cores. | Bodies push each other and share momentum. The pair list is a function of the positions and the IDs alone. |
| Sleeping | A body sleeps when its speed stays under a threshold for 30 ticks, and so did every body it touched. A sleeping body costs no step, is not integrated, and keeps its exact position. It wakes on an impulse, a force, a contact with an awake body that moves, or the removal of what supports it. | A scene of resting stacks and settled crowds costs almost nothing. Sleep counters are state, so they are saved and hashed, and a restored space sleeps and wakes on the same ticks. |
| State | A `Space` can append and restore a versioned binary snapshot and report a hash, in the form [`replay`](../engine/replay) and the skirmish already use. `Restore` rebuilds the `Bodies` set. | A save, a replay check, and a lockstep desync check work with no code in the game. Rollback in M50 needs this too. |
| Events | A step appends contact events in a fixed order: the two IDs, the normal, and the impulse magnitude. A game turns the large ones into sound and effects. | Audio and effects follow the simulation without feeding back into it, per the rule for presentation in M30. |
| Rotation, joints, continuous body-body | Not included. A fast body can pass through a body thinner than its step, and the RFC says so. Joints and springs are M38. | The cost and exactness stay bounded. A game with a bullet uses `Sweep` for it, as the skirmish does. |

## Per-tick order

1. The game applies forces and impulses and moves any body it controls.
2. For every awake body in ascending ID order: integrate velocity, then sweep it through the world and respond, as above.
3. Find the overlapping pairs among the awake bodies and the bodies they touch, and solve them for the iteration count.
4. Remove remaining penetration, then verify that no body ends inside a solid, backing off along the normal if one does.
5. Update the sleep counters, wake what has to wake, and publish the bodies to the `collide.Bodies` set.
6. Report events, and append to the hash if the caller asked for one.

## Plan

1. [`specs/dynamics-m35.md`](../specs/dynamics-m35.md): the units, the state, the step, the contact rules, the sleep rule, the snapshot format, the limits, and the errors.
2. `collide`: `Separation(a, b Shape)`, which returns the planar normal and the depth of two overlapping shapes with exact integer arithmetic, `World.Size`, and `World.Solid`. Pairs come from one `Bodies.Overlaps` per awake body, so no pair walk is needed and no solid is scanned. M34's tests are the template: a reference on small randomized layouts, and the boundary cases.
3. `engine/dynamics`: `Space`, `Body`, the step, sleeping, events, and the snapshot.
4. Tests, as listed below, then a reference scene and a benchmark: `cmd/dynamicsbench`, run natively and in Chromium by the same script as `collidebench`.
5. A guide in `docs/dynamics.md`. A playground fixture of a stacking and bouncing scene, so the web smoke checks something a person can see, was not built: the Chromium benchmark checks the same code and the same hash on the web target, and no game uses the package yet.
6. Hero's knockback moves onto an impulse only if its golden trace holds or changes on purpose. Otherwise it stays as it is and M37 decides.

## Evidence required

The roadmap asks for a stacking and bouncing scene that replays to the same hash on every target and a benchmark of the cost per body. The RFC asks for more, because U10 and U12 are open:

- **Rest.** A body damped by a fixed factor reaches a velocity of exactly zero in a bounded number of ticks, where the same test with `Num` velocities stalls above zero. A resting stack has unchanged positions and zero velocities over 600 ticks, before and after it sleeps.
- **Bounce.** A ball dropped from a height with a restitution of 0.8 rises to within 2% of the height a floating-point reference gives for each of its first five bounces, and then stops at rest with no ticks of jitter, which is a velocity above zero that is not decaying.
- **Energy.** In a scene with restitution of at most 1 and no force, total energy never grows by more than a rounding bound in any tick, measured by a reference in the test.
- **Conservation.** An elastic collision between two bodies of different masses conserves momentum within one unit of velocity.
- **No tunneling by statics, no embedding.** Over a randomized scene of 256 bodies for 3,000 ticks, no body ever ends a step overlapping a solid by more than the slop, and none passes through a wall.
- **Stacks.** A column of bodies at the default iteration count stays standing for as many bodies as the RFC's results report, and the result says how that number moves with the iteration count.
- **Determinism.** The reference scene's hash is the same natively, as WebAssembly under Node, and in Chromium. Inserting the bodies in another order gives the same hash. A snapshot taken at several ticks and restored continues to the same hash.
- **Allocation.** A warm step allocates nothing.
- **Cost.** A benchmark of 2,048 awake bodies in the dense scene of the collision benchmark, and of the same bodies asleep, reports the step in microseconds and per body, natively and in Chromium. The budget is a quarter of a frame, 4.2 ms, for 2,048 awake bodies in Chromium. A result above it is reported, with the reason, and is not hidden by a smaller scene.
- The M12 to M34 tests and every pinned hash are unchanged, since no game moves onto the package without its trace holding or changing on purpose.

## Results

Measured on the implementation, with `make benchmark-dynamics` and the package's tests.

- **Rest.** A body damped by 0.5 per tick reaches a velocity of exactly zero in 31 ticks. The same recurrence with `Fine.Mul`, which rounds to nearest, stalls at one unit, so damping truncates its product. A stack of 1 to 12 bodies stays within a pixel of its exact positions over 600 ticks, at 2, 4, 8, and 16 iterations, and sleeps on the thirtieth calm tick. A stack dropped from 10 pixels apart settles within a pixel.
- **Bounce.** A ball dropped from 200 pixels with a restitution of 0.8 has the same trajectory, tick for tick, as a floating-point reference with the same integrator, and its first five apexes agree within 2%.
- **Energy and conservation.** In a scene of 40 elastic bodies with no forces, energy stays within 5% of its start for 400 ticks. Two equal elastic bodies conserve momentum within 1/256 tile per tick. Unequal masses are not tested.
- **No embedding.** In three seeded scenes of 256 mixed boxes, circles, and capsules over 3,000 ticks, no step returned `ErrEmbedded` and no body left the board or went below the floor.
- **Determinism.** Insertion order does not change the hash, and a snapshot restored at ticks 30, 60, 90, and 120 steps on to the same final hash. The benchmark hashes agree natively, as WebAssembly under Node, and in Chromium.
- **Allocation.** A warm `Step`, `Hash`, `AppendState`, `Events`, and `ApplyForce` allocate nothing.
- **Cost.** For 2,048 awake bodies the median step is 569 µs natively, 1,651 µs as WebAssembly under Node, and 1,500 µs in Chromium, against the 4.2 ms budget. The same bodies asleep cost 6.8 µs natively. See [the measurements](../docs/dynamics-performance.md).

What the work changed in the design:

- **Stacks needed shock propagation.** The plan's sequential impulses without warm starting did not hold a stack: with 12 bodies the top sank hundreds of pixels at any iteration count, because bodies that fall in step touch without overlapping and a solver that only exchanges impulses between neighbors needs as many passes as the stack is tall. The solver now includes exactly touching pairs, marks bodies that rest on a support, a sleeper, or a body of infinite mass from the ground up in one pass, and treats them as immovable against bodies pressing them down. A vertical correction uses the overlap at the time it is applied. The iteration count no longer limits stack height.
- **Overlap in `Fine`.** A vertical contact is measured from the exact bottoms and not the rounded intervals. This was chosen to avoid jitter at rest and was not compared with the rounded alternative.
- **Boxes separate by the smallest translation.** `collide.Separation` for two boxes picks the axis and direction of the smallest move of the second box that ends the overlap, not the axis of the smaller overlap, which fails to separate a box that sits inside the other along one axis.

How this settles the open questions:

- **U10, precision.** `Fine` positions and velocities are enough. Footprints rounded to 1/256 tile did not produce visible creep once vertical contacts were measured in `Fine`. Slopes and angles remain untried, because M36 and M25 own them.
- **U12, scale and quality.** An in-house fixed-point engine holds stacks, bounces within 2% of a reference, sleeps, and replays exactly at 2,048 bodies within a third of the budget. It has no rotation, no friction along a wall, and no continuous detection between bodies, which are listed below and in [the gaps](../gaps.md).
- **U17, curved normals.** Circles and capsules took part in the randomized scenes, and none embedded. Normals were not compared with floating-point ones, and the question stays open at a lower priority.

## Risks and open questions

- **Precision may not be enough.** Contacts are judged on footprints rounded to 1/256 tile, so a resting body can differ from the ideal by up to half a unit and a stack can lose a unit of height per body. The slop absorbs it, but a tall stack may creep. The tests measure creep, and the results say whether it is under a bound or whether positions need to be `Fine` inside `collide` too, which is a larger change.
- **Solver quality.** Sequential impulses without warm starting converge slowly on tall stacks, and four iterations is a guess. The stack test sets the default from data.
- **Cost.** The step does one sweep per body and one query per awake body, and M34's cast measured about 41 ns natively and 122 ns in Chromium for each cast. Contact solving adds a multiple. The budget may be too tight, and then the sleeping rule and the substep default are the levers.
- **Friction mixing.** The smaller of two coefficients is not the geometric mean most engines use. It is cheaper and exact, and it may feel different from a game that was tuned elsewhere.
- **Vertical resolution.** `collide.Interval` is whole pixels. A body's height is `Fine`, rounded for collision, so a slow fall changes its interval a pixel at a time. This is the same coarseness M34 left, and it matters for a stack of small bodies.
- **Ordering fairness.** Bodies solved earlier win contested space, as in `MoveAmong`. A game that wants another bias orders its bodies.

## Out of scope

- Rotation, angular velocity, and torque. Rotated shapes in `collide` are not in M34, and a body that tips would need them.
- Slopes, ramps, one-way platforms, and platforms that carry bodies, which are M36, and a character controller, which is M37.
- Joints, springs, and constraints, which are M38.
- Continuous detection between two moving bodies, soft bodies, fluids, and cloth.
- Replacing the kinematic calls. `Move`, `MoveAmong`, and the games that use them stay.
