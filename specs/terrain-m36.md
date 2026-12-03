# M36 slopes, platforms, and moving ground

This is the proposed behavior for the [M36 RFC](../rfcs/0036-m36-slopes-platforms-and-moving-ground.md). It adds `collide.Ground` to `engine/collide` and ground rules to `engine/dynamics`. It extends [M35 dynamics](dynamics-m35.md), [M34 queries and shapes](queries-m34.md), and [M12 movement and collision](collision-m12.md), and changes the results of none of them for a space that has no ground and a step height of zero, except for the snapshot version. Where this specification chooses a value the RFC left open, it says so, and the RFC is updated to match.

## Scope and ownership

Goje owns the height of surfaces, the support and step rules, the pull of a slope, and the carrying of riders. The game owns which surfaces and platforms exist, how platforms move, when a body drops through a ledge, and what a rider does when it leaves. Rotation, ground from the level file, diagonal and curved ramps, and continuous collision with surfaces are outside this contract.

## Surfaces and ground

- A `Surface` has a nonzero `ID`, unique in its ground, a ground `Footprint` as a `fixed.Rect` in the same units as a `collide.Shape`, a `Kind`, a `Low` and a `High` height in whole pixels, and a `OneWay` flag.
- `Kind` is `Flat`, `RampPosX`, `RampNegX`, `RampPosY`, or `RampNegY`. A flat surface has height `Low`, and `High` must equal `Low`. A ramp rises from `Low` at the low edge of its footprint to `High` at the high edge, along the named axis: `RampPosX` is lowest at the footprint's `Min.X` and highest at its `Max.X`, and `RampNegX` the reverse. `High` must be greater than `Low` for a ramp. Heights are between 0 and 32,767.
- A surface must be non-empty, inside the board, and no wider along a ramp's axis than 256 tiles. `NewGround(width, height, surfaces)` returns `ErrInvalid` for a surface that is not well formed and for a duplicate ID, and copies the surfaces.
- The height of a surface at the position `p` along its axis, in units from the low edge, over a length `L` in units, is `Low + (High − Low) · p / L` as a `Fine` number of pixels, with the division rounded to nearest, ties away from zero, and `p` clamped to `[0, L]`.
- `Ground.Under(rect)` returns, for a footprint, the surfaces whose footprints overlap it in ascending ID order. The height of a surface under a footprint is its height at the footprint's high edge along its axis, clamped to the surface, for a ramp, and `Low` for a flat surface. This is the highest height of the surface anywhere under the footprint.
- `Ground.Support(rect, atMost fixed.Fine, skipOneWay bool)` returns the surface with the greatest height under the footprint that is at most `atMost`, the lowest ID on a tie, and its height. With `skipOneWay`, one-way surfaces are not considered.
- A ground is immutable and safe for concurrent reads. It uses the tile index of `collide.World`, so a lookup is proportional to the tiles the footprint covers.

## Configuration, bodies, and state

`NewSpace(world, ground, cfg)` takes the ground, which may be nil, and never changes it. `Config` gains:

| Field | Meaning | Default |
| --- | --- | --- |
| `StepHeight` | The largest rise, in whole pixels, that a body climbs by walking, and the largest drop that it follows. 0 to 1,024. | 0 |

A body gains two state fields, saved and hashed: `Supported`, which is set when the body ends a substep standing on a surface, a solid top, a body, or the floor, and `DropTicks`, the number of ticks that remain in which it ignores one-way surfaces. `Space.DropThrough(id, ticks)` sets `DropTicks` for ticks from 1 to 65,535 and wakes the body. `DropTicks` falls by one at the end of each tick.

## Changes to the step

A substep keeps M35's order. These are the differences.

1. **Velocity.** For a body whose support at the end of the last substep was a ramp of slope `s`, which is the rise over the run in pixels, `(High − Low) / (L · PixelsPerTile)` as a `Fine`, the acceleration gains a planar part along the downhill direction of the ramp's axis, of magnitude `|Gravity| · (s − μ) / (1 + s²)` when `s > μ`, where `μ` is the body's `Friction`, and zero otherwise. This part is applied after damping, so a damped body still creeps downhill. The body's mass does not change it.
2. **Planar motion.** The sweep runs with the body's vertical interval raised by `StepHeight`, so a solid whose top is at most `StepHeight` above the body's bottom does not stop it. After the step, and after M35's checks, the body's position is tested against the ground. Let `T` be the support height under the new footprint, from `Support` with an `atMost` of the body's bottom plus `StepHeight`, or the highest surface under the footprint if that is higher. If a surface under the new footprint has a height greater than the body's bottom plus `StepHeight`, it is too tall, and the move is refused: the planar move is retried with its X part alone, then its Y part alone, and each refused part zeroes that component of the velocity. If no part is allowed, the body stays. Solids are not tested this way, since the sweep stops at them exactly.
3. **Snap up.** If the new position is allowed and the highest support under the footprint, over surfaces and the tops of solids, is above the body's bottom and at most `StepHeight` above it, the bottom becomes that height. The body is supported.
4. **Vertical motion.** The support candidates of a fall are the tops of solids, as in M35, and the surfaces from `Ground.Support`, with their heights in `Fine`, and `Floor`. A one-way surface is a candidate only if the body's bottom at the start of the move is at or above its height, and `DropTicks` is zero. The body lands on the highest candidate that is at or below its bottom at the start of the move and above its target bottom. A rise ignores one-way surfaces and is stopped by solids as in M35.
5. **Snap down.** A body that was supported at the end of the last substep, whose vertical velocity is not positive, and whose new support under its footprint is lower than its bottom by at most `StepHeight`, moves down to that support and stays supported. It is not given a downward speed. A body whose support is lower by more falls.
6. **Support and landing speed.** A body that lands on a surface is handled as on a solid in M35: the bounce, the friction on the planar speed, and the event, with `B` the surface's ID. A surface's ID and a solid's ID may be equal, so a `Contact` whose `Static` flag is set and whose `B` is a surface's ID has a new flag, `Ground`, set. A body supported by a ramp is not bounced on the ramp's slope: only the vertical speed is reflected.
7. **Carrying.** At the start of a substep, for each body of infinite mass that has a nonzero velocity, in ascending ID order, the riders are the bodies, awake or asleep, whose bottom equals the platform's top exactly, in `Fine`, and whose footprint overlaps the platform's, together with the riders of those, found in rounds. Each body is carried at most once per substep. When the platform has moved, each rider is shifted by the platform's displacement, planar and vertical, as M35 shifts a corrected body: if the shifted body would overlap a solid, leave the board, or have its bottom below the floor, it is not shifted. A carried sleeping rider wakes. A rider's velocity is not changed.
8. **Pairs and sleep.** As in M35. A body that is supported by a ramp that pulls it is not calm.

## Snapshot version 2

The snapshot is M35's with the version `u16` of 2, the `i32` step height after the iterations, and, for each body, a `u8` supported flag and a `u16` drop count after the sleeping flag. `Restore` refuses version 1 and a configuration whose step height differs from the space's. The ground is not part of the snapshot, so `Restore` onto a space with another ground restores the bodies, and a body that would be inside a solid is refused as in M35.

## Events

`Contact` gains `Ground bool`, true when `B` is the ID of a surface and not of a solid. A contact against a surface is reported by the same threshold as a contact against a solid.

## Limits and errors

- A ground holds at most 4,096 surfaces. `NewGround` and `NewSpace` errors wrap `ErrInvalid`, and `DropThrough` on an unknown ID returns `ErrNotFound`.
- A warm `Step` of a space with ground, `Hash`, and `AppendState` allocate nothing.
- A space and a ground are not safe for concurrent writes. Reads of a ground are safe.

## Verification

- Unit tests compare each rule with a hand calculation: the height at the ends and the middle of a ramp in each direction, a body that climbs a stair of the largest step and is stopped by a step one pixel higher in each direction, a body that follows a ramp down without leaving it, the pull of a ball on a steep ramp against the formula and a box that holds on a shallow one, a body that rises through a one-way surface and lands on it, and one that drops through it for the number of ticks given.
- A floating-point reference, which only the tests use, checks the height of a ramp at random points within one `Fine` unit, and the support of random layouts of overlapping surfaces.
- Scenes from fixed seeds check that no body ends a step inside a solid or beyond a refused cliff, that a refused move leaves a gap of at most one substep of the body's motion, and that a platform carries a stack of three bodies for 600 ticks along a closed path without a change of their offsets.
- A scene's hash is the same when its bodies are added in another order, after `AppendState` and `Restore` during a ride, natively, as WebAssembly under Node, and in Chromium.
- The desktop and web smokes of the `terrace` fixture drive the scout up the ramp and the stair, onto the one-way ledge, and onto the lift, and read the scout's height and position from the game's state.
- Hero's golden trace and every pinned hash of M12 to M35 are unchanged, and the hashes of `dynamicsbench` change once, for the snapshot version, and are recorded.
- `cmd/dynamicsbench` gains a terrain phase of 2,048 bodies on ramps and stairs with 16 moving platforms, natively and in Chromium, against the budget of M35.

## References

[RFC 0036](../rfcs/0036-m36-slopes-platforms-and-moving-ground.md), [M35 dynamics](dynamics-m35.md), [M34 queries and shapes](queries-m34.md), [M12 movement and collision](collision-m12.md), and [`engine/dynamics`](../engine/dynamics/space.go).
