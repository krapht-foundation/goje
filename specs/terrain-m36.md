# M36 slopes, platforms, and moving ground

This is the behavior of the [M36 RFC](../rfcs/0036-m36-slopes-platforms-and-moving-ground.md). It adds `collide.Ground` to `engine/collide` and ground rules to `engine/dynamics`. It extends [M35 dynamics](dynamics-m35.md), [M34 queries and shapes](queries-m34.md), and [M12 movement and collision](collision-m12.md), and changes the results of none of them for a space that has no ground and a step height of zero, except for the snapshot version. Where this specification chooses a value the RFC left open, it says so, and the RFC is updated to match.

## Scope and ownership

Goje owns the height of surfaces, the support and step rules, the pull of a slope, and the carrying of riders. The game owns which surfaces and platforms exist, how platforms move, when a body drops through a ledge, and what a rider does when it leaves. Rotation, ground from the level file, diagonal and curved ramps, and continuous collision with surfaces are outside this contract.

## Surfaces and ground

- A `Surface` has a nonzero `ID`, unique in its ground, a ground `Footprint` as a `fixed.Rect` in the same units as a `collide.Shape`, a `Kind`, a `Low` and a `High` height in whole pixels, and a `OneWay` flag.
- `Kind` is `Flat`, `RampPosX`, `RampNegX`, `RampPosY`, or `RampNegY`. A flat surface has height `Low`, and `High` must equal `Low`. A ramp rises from `Low` at the low edge of its footprint to `High` at the high edge, along the named axis: `RampPosX` is lowest at the footprint's `Min.X` and highest at its `Max.X`, and `RampNegX` the reverse. `High` must be greater than `Low` for a ramp. Heights are between 0 and 32,767.
- A surface must be non-empty and inside the board, whose side is at most 128 tiles, which keeps the arithmetic of a ramp's height inside 64 bits. `NewGround(width, height, surfaces)` returns `ErrInvalid` for a surface that is not well formed and for a duplicate ID, and copies the surfaces.
- The height of a surface at the position `p` along its axis, in units from the low edge, over a length `L` in units, is `Low + (High − Low) · p / L` as a `Fine` number of pixels, with the division rounded to nearest, ties away from zero, and `p` clamped to `[0, L]`.
- `Surface.HeightUnder(rect)` is the height of a surface under a footprint that overlaps it: for a ramp, the height at the footprint's high edge along the ramp's axis, clamped to the surface, which is the highest height of the surface anywhere under the footprint, and for a flat surface `Low`. `Surface.Slope(pixelsPerTile)` is the rise over the run of a ramp in pixels, and zero for a flat surface. `Surface.Downhill()` is the direction a body on a ramp is pulled, as whole steps in X and Y: a ramp that rises along +X runs downhill along −X.
- `Ground.Support(rect, atMost, skipOneWay)` returns the surface with the greatest height under the footprint that is at most `atMost`, the lowest ID on a tie, and its height. With `skipOneWay`, one-way surfaces are not considered. `Ground.Surface(id)` and `Ground.Size()` look a surface up and return the board size. A nil `*Ground` has no surfaces.
- A ground is immutable and safe for concurrent reads. It uses the tile index of `collide.World`, so a lookup is proportional to the tiles the footprint covers.

## Configuration, bodies, and state

`NewSpace(world, ground, cfg)` takes the ground, which may be nil, and never changes it. `Config` gains:

| Field | Meaning | Default |
| --- | --- | --- |
| `StepHeight` | The largest rise, in whole pixels, that a body climbs by walking, and the largest drop that it follows. 0 to 1,024. | 0 |

A body gains two state fields, saved and hashed: `Supported`, which is set when the body ends a substep standing on a surface, the top of a solid, or the floor, and not on another body, so that a rider is not snapped down into what carries it, and `DropTicks`, the number of ticks that remain in which it ignores one-way surfaces. `Space.DropThrough(id, ticks)` sets `DropTicks` for ticks from 1 to 65,535 and wakes the body. `DropTicks` falls by one at the end of each tick.

`Space.Support(id)` returns what a body stands on and is not state: it reads the positions at the time of the call. It returns a `SupportKind` and a reference. A body stands on a thing when its bottom is the thing's top to within 1/256 pixel, the footprints overlap, the layers and masks let them interact, and the body's Z velocity is not above zero. A solid is named before a surface, a surface before the floor, and the floor before a body, each with the lowest ID on a tie; the reference is the ID of the solid, surface, or body, and zero for the floor and for no support. Unlike `Supported`, it names bodies, so a game can ask whether a body may jump from a crate or a lift. It allocates nothing once warm, and a call changes no state or hash.

## Changes to the step

A substep keeps M35's order. These are the differences.

1. **Velocity.** A body that was supported at the end of the last substep and whose bottom is exactly the height of a ramp under its footprint, of slope `s`, is pulled downhill: its planar velocity grows along the ramp's downhill direction by `|Gravity| · s / (1 + s²) · dt`, converted from pixels to tiles by dividing by `PixelsPerTile`. This is the plane part of gravity along the slope. The pull is applied after damping, and only when `s / (1 + s²)` is greater than the body's `Friction`. A body that the friction on landing holds is not pulled at all, so it does not creep, and it can sleep. The friction on landing, which M35 applies on every substep that ends on a support, is what slows a pulled body, so the net acceleration of a steep ramp is `|Gravity| · (s / (1 + s²) − μ) / PixelsPerTile`. A body that is being pulled is not calm. The body's mass does not change the pull.
2. **Planar motion.** The sweep runs with the body's vertical interval raised by `StepHeight`, so a solid whose top is at most `StepHeight` above the body's bottom does not stop it. After the step, and after M35's checks, the body's position is tested against the ground. Before each move, or part of a move, the body's new position is tested against the surfaces. The highest surface under the new footprint whose height is below the body's top, from `Support` with an `atMost` just under the top and `skipOneWay` set, is compared with the body's bottom plus `StepHeight`. A surface at or above the body's top is overhead and does not matter, and a one-way surface never blocks. If the surface is higher than the bottom plus `StepHeight`, it is too tall, and the move is refused: the planar move is retried with its X part alone, then its Y part alone, and each refused part zeroes that component of the velocity. If no part is allowed, the body stays. Before a refused part is dropped, the body creeps along it: the largest fraction of the part, in 1/65,536, that is not refused is found by 16 halvings, and the body moves by that fraction, unless a solid is on the way, so that it ends within one unit of the surface's foot and not up to a part short of it. Solids are not tested this way, since the sweep stops at them exactly.
3. **Snap up.** After the planar move, the highest support under the footprint that is at most `StepHeight` above the body's bottom, over the tops of solids, the surfaces, and the floor, is found. If it is above the body's bottom, the bottom becomes that height, and the body is supported. A solid is looked up with a query whose vertical interval reaches one pixel below the lowest height considered, so that a solid whose top is exactly at that height is found.
4. **Vertical motion.** The support candidates of a fall are the tops of solids, as in M35, and the surfaces from `Ground.Support`, with their heights in `Fine`, and `Floor`. A one-way surface is a candidate only if the body's bottom at the start of the move is at or above its height, and `DropTicks` is zero. The body lands on the highest candidate that is at or below its bottom at the start of the move and above its target bottom. A rise ignores one-way surfaces and is stopped by solids as in M35.
5. **Snap down.** The same lookup, for a body that was supported at the end of the last substep and whose vertical velocity is not positive, also finds supports down to `StepHeight` below its bottom, and the body moves down to the highest. It stays supported. It is not given a downward speed. A body whose support is lower by more falls.
6. **Support and landing speed.** A body that lands on a surface is handled as on a solid in M35: the bounce, the friction on the planar speed, and the event, with `B` the surface's ID. A surface's ID and a solid's ID may be equal, so a `Contact` whose `Static` flag is set and whose `B` is a surface's ID has a new flag, `Ground`, set. A body supported by a ramp is not bounced on the ramp's slope: only the vertical speed is reflected.
7. **Carrying.** At the start of a substep, for each body of infinite mass that has a nonzero velocity, in ascending ID order, the riders are the bodies, awake or asleep, whose bottom equals the platform's top exactly, in `Fine`, and whose footprint overlaps the platform's, together with the riders of those, found in rounds. Each body is carried at most once per substep. When the platform has moved, each rider is shifted by the platform's displacement, planar and vertical, as M35 shifts a corrected body: if the shifted body would overlap a solid, leave the board, or have its bottom below the floor, it is not shifted. A carried sleeping rider wakes. A rider's velocity is not changed, and, for the contacts of that substep between the platform and its riders, the platform's velocity counts as zero, so that a platform that has carried its rider by displacement does not also drag it by the contact's normal impulse and friction.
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
- A body that runs at a surface that is too tall, at speeds from 0.05 to 3 tiles per tick along each axis and with a slide along the foot, ends within one unit of it.
- `Support` names the floor, a solid, a surface, a crate, a stack, and a lift's rider on every tick of a ride, agrees with `Supported` for 256 bodies in random scenes, changes no hash, and allocates nothing.
- A ramp's slope and height are within one `Fine` unit of the exact value in all four directions, and the speed a body gains sliding on one is within 1e-7 tile per tick of the reference for slopes up to 2.
- Scenes from fixed seeds check that no body ends a step inside a solid or beyond a refused cliff, that a refused move leaves a gap of at most one substep of the body's motion, and that a platform carries a stack of three bodies for 600 ticks along a closed path without a change of their offsets.
- A scene's hash is the same when its bodies are added in another order, after `AppendState` and `Restore` during a ride, natively, as WebAssembly under Node, and in Chromium.
- The desktop and web smokes of the `terrace` fixture drive the scout up the ramp and the stair, onto the one-way ledge, and onto the lift, and read the scout's height and position from the game's state.
- Hero's golden trace and every pinned hash of M12 to M35 are unchanged, and the hashes of `dynamicsbench` change once, for the snapshot version, and are recorded.
- `cmd/dynamicsbench` gains a terrain phase of 2,048 bodies on ramps and stairs with 16 moving platforms, natively and in Chromium, against the budget of M35.

## References

[RFC 0036](../rfcs/0036-m36-slopes-platforms-and-moving-ground.md), [M35 dynamics](dynamics-m35.md), [M34 queries and shapes](queries-m34.md), [M12 movement and collision](collision-m12.md), and [`engine/dynamics`](../engine/dynamics/space.go).
