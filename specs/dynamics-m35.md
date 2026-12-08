# M35 dynamics

This is the behavior of the [M35 dynamics RFC](../rfcs/0035-m35-dynamics.md). It describes the `engine/dynamics` package and the three small additions to `engine/collide` that it needs. It extends [M12 movement and collision](collision-m12.md) and [M34 queries and shapes](queries-m34.md) and changes none of their results. Where this specification chooses a value the RFC left open, it says so, and the RFC is updated to match.

## Scope and ownership

Goje owns the integration of velocity, the response to contacts, sleeping, and the state that replays and saves need. The game owns which bodies exist, where they start, what forces and impulses it applies, what a contact event means, and when it steps the space. Rotation, joints, slopes, and continuous detection between two moving bodies are outside this contract.

## Units and numbers

- A position in the ground plane is in tiles and a height is in projected pixels, as in `collide`. A velocity is in the same units per tick, and an acceleration is in those units per tick squared. `PixelsPerTile` converts between the two in the few places where one rule needs both, and nowhere else.
- Plane quantities and velocities are `fixed.Fine`, a signed count of 2⁻³² units. `Vec3` is three `Fine` values, X and Y in the ground plane and Z in height. `fixed.Num` appears only in the footprint `collide` sees.
- Every operation is integer arithmetic, rounds as `fixed` does, and saturates instead of wrapping. Nothing reads a floating-point value.
- Speeds are clamped each substep to 64 tiles per tick on each plane axis and 2,048 pixels per tick on Z, so one substep never exceeds a cast's limit of `collide.MaxCast`.

## Bodies

- A body has a nonzero ID, unique in its space, a `collide.Shape` with that ID, and the dynamic state below. The shape's `Kind`, `Layer`, `Mask`, footprint size, and vertical height are fixed for the life of the body.
- `Position` is the center of the footprint as a `FineVec2`. `Z` is the bottom of the body as a `Fine` in pixels, and `Height` is its extent in whole pixels. `Velocity` is a `Vec3`.
- The footprint that `collide` sees is rebuilt after every change of position: `Min` is the position minus half the size on each axis, rounded to the nearest unit. The vertical interval is `[⌊Z⌋, ⌊Z⌋ + Height)`.
- `Mass` is zero for infinite mass, and otherwise between 1/256 and 65,536. Inverse mass is `FineOne / Mass`. A body of infinite mass is moved only by the game and by its own velocity, never by forces, impulses, or contacts, and it never sleeps.
- `Damping` is in `[0, 1)`, `Friction` is in `[0, 16]`, and `Restitution` is in `[0, 1]`. A body that is not well formed is refused with `ErrInvalid`. A body whose footprint is outside the board returns `ErrOutside`, and one that overlaps a solid it interacts with returns `ErrEmbedded`. A space holds at most 4,096 bodies, the limit of `collide.Bodies`.

## Space and configuration

`NewSpace(world, cfg)` makes a space for a `collide.World`, which it never changes. A zero `Config` field means its default.

| Field | Meaning | Default |
| --- | --- | --- |
| `Gravity` | Acceleration along Z, in pixels per tick squared. Negative pulls down. | 0 |
| `Floor` | Height of the floor in pixels. A body never ends a step with its bottom below it. | 0 |
| `PixelsPerTile` | The ratio described above. | 32 |
| `Substeps` | Substeps per tick. Only 1, 2, 4, and 8, so the time of a substep, `FineOne / Substeps`, is exact. | 1 |
| `Iterations` | Contact solver passes per substep, 1 to 16. | 4 |
| `Slop` | Planar penetration, in units of 1/256 tile, that is left alone. | 1 |
| `RestSpeed` | A closing speed, in tiles per tick, at or below which a contact does not bounce. | 1/64 |
| `SleepSpeed` | A speed, in tiles per tick, below which a body counts as calm. | 1/256 |
| `SleepTicks` | Consecutive calm ticks before a body sleeps. | 30 |
| `EventImpulse` | The smallest total normal impulse that reports a contact. | 1/16 |

These defaults are first guesses. The tests that settle U10 and U12 may change them, and the RFC's results will record the change. Other values return `ErrInvalid`.

## The step

`Space.Step` runs `Substeps` substeps and then the end-of-tick work. Within every substep, bodies and pairs are processed in ascending ID order, so the result does not depend on the order in which bodies were added.

1. **Velocity.** For every awake body of finite mass: the acceleration is the force divided by the mass, `F · invMass`, plus `Gravity` on Z. Velocity grows by the acceleration times the substep time. The planar velocity is then multiplied by `1 − Damping · dt`, with the product truncated toward zero, so a damped velocity reaches exactly zero where a product rounded to nearest would stall at one unit. Z has no damping. Pending forces apply to every substep of the tick and are cleared at the end of the tick.
2. **Planar motion against solids.** The target position is the position plus the planar velocity times `dt`. The footprint moves from its current rounded position to the rounded target, so the step is a whole number of units. `World.Sweep` runs that step with the body's shape, height, and layers against the solids only. With no hit, the body moves. With a hit at fraction `f` and normal `n`:
   - the body moves by `f` of the step, truncated toward its start, and is checked with `World.Query` against the solids. If it overlaps one, it backs off by one unit along `n`, and then by one unit more. A body that still overlaps returns `ErrEmbedded` from `Step`, which means a defect and not a game error;
   - the closing speed is `-v·n`. If it is positive, it is removed, and when it exceeds `RestSpeed` the body gains `Restitution · closing speed` along `n`. The friction along the surface removes the smaller of the tangential speed and `Friction` times the normal speed that was removed, which treats the solid as having infinite mass;
   - the rest of the step, the fraction `1 − f`, continues from the new velocity, up to three hits in a substep. A step that is still blocked after three hits stops there.
3. **Vertical motion.** The target bottom is `Z` plus `Vz · dt`. If the body moves down, the support is the highest top among the solids it interacts with whose footprint overlaps the body's, that are not above the body's current bottom and not below the target, or `Floor`. The body stops on the support, its bottom is exactly the support's top, and its downward speed becomes zero, or bounces with `Restitution` if it exceeds `RestSpeed` in tiles per tick. Moving up works the same way with a solid's lowest bottom above the body's top, as a ceiling. A resting body has an integer `Z`, so its interval touches its support and does not overlap it.
4. **Publish.** Each moved body's new shape is stored in the space's `collide.Bodies`, so queries and casts see it.
5. **Pairs.** For each awake body in ascending ID order, `Bodies.Overlaps` with the body's footprint and its vertical interval widened by a pixel on each side finds the candidate bodies, without scanning the solids. A pair of two awake bodies is considered once, from the lower ID, and a pair with a sleeping body once from the awake one. Bodies whose layers and masks do not interact, and pairs of two bodies of infinite mass, are ignored. A pair is a contact if `collide.Separation` finds the footprints overlapping and the vertical overlap `v`, measured in `Fine` pixels from the exact bottoms and not from the rounded intervals, is not negative. Bodies that exactly touch are contacts, because they carry the support through a stack. The contact is chosen as follows:
   - if the planar depth `d`, in tiles, is less than `v` divided by `PixelsPerTile`, the contact is planar, with the normal and depth from `Separation`;
   - otherwise it is vertical, with the normal up or down by comparing the two bodies' vertical centers, up on a tie, and the depth `v`.

   Contacts sort by the lower of the two bottoms, then by pair. A sleeping body in a contact is treated as having infinite mass for the solve. It wakes first if its partner is awake, not calm at the start of the substep, and was not calm in a tick before either, which is a counter above zero: the speed of a body that rests on a sleeper holds this substep's gravity before the solve, and without that exception it would wake the sleeper every few ticks.
6. **Support and impulses.** A body that this substep stopped on a support, or on a body that rests on a support, a sleeper, or a body of infinite mass, is *supported*, and a supported body does not give way to a body above it in a vertical contact. One pass over the sorted contacts marks the supported bodies from the ground up, so a stack of any height is carried in a single substep. This is shock propagation, and it is why the iteration count does not limit the height of a stack. Then, for `Iterations` passes, forward over the contacts and then backward on alternate passes, each contact applies a normal impulse and then a friction impulse:
   - the relative velocity along the normal `n`, from the first body to the second, is `v_rel · n`. The impulse brings it to the bounce speed, `-(1 + e) · v_rel · n / (invMassA + invMassB)` in effect, where `e` is the larger of the two restitutions if the closing speed exceeds `RestSpeed` in tiles per tick and zero otherwise, and the bounce speed is fixed from the velocities before the first pass. The accumulated normal impulse of a contact never goes below zero within a step;
   - friction acts on the planar relative velocity that is perpendicular to the normal, which for a vertical contact is the whole planar relative velocity. Its impulse is clamped to the smaller of the two bodies' `Friction` times the accumulated normal impulse, in tiles per tick, which for a vertical contact is the impulse in pixels divided by `PixelsPerTile`. A planar contact also has friction along Z, which is clamped on its own to the same limit, with the relative velocity along Z in pixels per tick divided by `PixelsPerTile` and the impulse scaled back by it, so a body pressed against another body holds, or slides more slowly, by the Coulomb rule. A solid wall is met by a sweep and is not a contact, so a body slides down it without friction.
7. **Correction.** For each contact in order, the penetration beyond the slop, which is `Slop` for a planar contact and zero for a vertical one, is removed by moving the two bodies apart along the normal in proportion to their inverse masses. A vertical correction uses the overlap as it is when the contact is reached, since the bodies below have moved, so that a stack is lifted back whole. A contact that was found deeper than the limit moves a body by at most 32 units in the plane and 4 pixels in height in a substep. A correction that would overlap a solid, leave the board, or put a body's bottom below the floor is dropped for that body.
8. **Re-publish.** The bodies that the pairs moved are stored again.

At the end of the tick, the sleep counters update and the events are produced.

## Sleeping

- A body is calm for a tick if `speed² = planar² + (Vz / PixelsPerTile)²` is below `SleepSpeed²` and every body that it touched during the tick was calm as well. A calm tick adds one to the body's counter, and any other tick resets it to zero.
- A body whose counter reaches `SleepTicks` falls asleep. Its velocity becomes zero. A sleeping body is not stepped and its position does not change.
- A body wakes, with its counter at zero, on `ApplyForce`, `ApplyImpulse`, `SetVelocity`, or `SetPosition`, when an awake body that is not calm touches it, and when `Remove` removes a body that it rested on. `Remove` wakes every sleeping body whose footprint overlaps the removed body's and whose bottom is at or above the removed body's top, minus one pixel.
- A body with infinite mass never sleeps.

## Events

`Space.Events` returns the contacts of the last `Step`, ordered by the first ID and then the second. A `Contact` has `A` and `B`, the ID of a body or a solid, `Static`, which is true when `B` is a solid, `Normal` as a `Vec3` that points from `A` to `B`, and `Impulse`, the total normal impulse of the contact over the tick. A contact whose impulse is below `EventImpulse` is not reported. At most 4,096 events are kept for a step, and `Dropped` counts the rest. The events are output only: nothing in the step reads them.

## State and hash

- `AppendState` appends a snapshot, and `Restore` replaces the space's bodies from one and rebuilds the `collide.Bodies`. `Hash` is the FNV-1a hash of the snapshot bytes.
- The snapshot is little-endian. The header has the magic `GDYN`, a `u16` version of 1, the `i64` gravity, the `i32` floor, pixels per tile, substeps, and iterations, the `u16` sleep ticks and a `u16` of zero, the `i32` slop, the `i64` rest speed, sleep speed, and event impulse, the `u32` body count, the `u64` tick count, and a `u32` of zero. Each body follows in ascending ID order: the `u64` ID, the `u8` kind, the `u32` layer and mask, the `i32` footprint width and height as raw `Num` values, the `i32` vertical height, the `i64` position X, position Y, and Z, the `i64` velocity X, Y, and Z, the `i64` pending force X, Y, and Z, the `i64` inverse mass, damping, friction, and restitution, the `u16` calm counter, and the `u8` sleeping flag.
- `Restore` refuses, and leaves the space unchanged, a snapshot with another version, a configuration that differs from the space's, truncated or trailing data, IDs that are zero or not ascending, an unknown kind, parameters outside their ranges, a body outside the board or inside a solid, or a count above the limit. Bodies that overlap each other are allowed, since the slop permits it.
- The step needs no contact cache, so the snapshot holds everything. A restored space steps to the same hash as the original.

## Additions to `collide`

- `World.Size()` returns the board's width and height in tiles, so a space can make its `Bodies` set.
- `World.Solid(id)` returns the solid with the given ID, found by binary search in the sorted index.
- `collide.Separation(a, b Shape)` returns, for two shapes whose footprints overlap by the rules of M34, the unit normal from `a` to `b` in the ground plane and the depth, in whole units, by which `b` must move along the normal for the two to touch. Vertical extents and layers are ignored. For two boxes the normal is the direction of the smallest translation of `b` along an axis that ends the overlap, trying positive X, negative X, positive Y, and then negative Y on a tie, and the depth is that translation. For other pairs with distinct cores, the normal is the direction between the nearest points of the cores, and the depth is the sum of the radii minus the distance between those points, rounded up. When the cores overlap or touch, the rule for two boxes applies to the footprints.

## Limits and errors

- Construction and `Add` errors wrap `ErrInvalid`. `ErrOutside`, `ErrEmbedded`, and `ErrNotFound`, for an unknown ID, are the others.
- A warm `Step`, `Events`, `Hash`, and `AppendState` into a buffer that has grown allocate nothing, and the same holds for `ApplyForce`, `ApplyImpulse`, and `SetVelocity`.
- A space is not safe for concurrent use. The `collide.Bodies` that `Space.Bodies` returns may be queried between steps but not changed.

## Verification

- Unit tests compare each rule with a hand calculation: a single step of gravity, a damped body reaching exactly zero velocity and a `Num` reference that stalls above it, a bounce at the rest speed and just above it, friction that stops a slide in the number of ticks the formula gives, and a body that sleeps and wakes on the ticks the rules give.
- A floating-point reference, which only the tests use, integrates a ball dropped onto a floor with a restitution of 0.8 and requires each of its first five bounce heights to agree within 2%.
- Randomized scenes from fixed seeds check that no body ends a step overlapping a solid by more than the slop, that no body passes through a wall, that two elastic bodies conserve momentum within one unit of velocity, and that total energy never grows by more than a bound the test computes.
- Stacks in which one body is up to 10,000 times heavier or lighter than the one below it, and stacks of the least and the greatest mass, dropped from 6 and from 40 pixels at 4 and at 16 iterations, rest at their heights and sleep, and sink into the body below by at most 13 pixels while they land.
- Elastic head-on collisions of masses from 1/256 to 65,536, at 1 and at 8 substeps, give the speeds of the textbook formulas to 1e-6 tile per tick.
- A body that another body of a quarter to four times its mass pushes against a wall never enters the wall, keeps a velocity into it of at most the pusher's speed and under 1/64 tile per tick after 40 ticks, and the pusher sinks by at most 0.65 tile and is out again to within four units after 400 ticks. A pusher 16 or more times heavier sinks a whole tile and stays, which is open: the fix gives the pusher the whole correction when the other body is blocked, and it changes the benchmark hashes.
- A stack-and-bounce scene of five stacked bodies of different masses, three on a pedestal, a ball that bounces with a restitution of 0.8, and a body that bounces off a wall without loss pins its hash at ticks 150 and 600 on every target.
- Stacks of 1 to 12 bodies at the default iteration count, and at 2, 8, and 16, report how many stand, and the creep of their top over 600 ticks.
- A scene's hash is the same when its bodies are added in another order, after `AppendState` and `Restore` at several ticks, natively, as WebAssembly under Node, and in Chromium.
- Hero's golden trace and every pinned hash of M12 to M34 are unchanged, since the package is opt-in.
- `cmd/dynamicsbench` measures 2,048 awake bodies and the same bodies asleep, natively and in Chromium, and reports the step per body and the allocations. The budget is 4.2 ms for 2,048 awake bodies in Chromium.

## References

[RFC 0035](../rfcs/0035-m35-dynamics.md), [RFC 0025](../rfcs/0025-m24-fixed-point-math.md) for `Fine`, [M34 queries and shapes](queries-m34.md), and [`engine/collide`](../engine/collide/collide.go).
