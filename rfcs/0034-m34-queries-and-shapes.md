# RFC 0034: M34 — Queries and shapes

**Status:** Implemented. See [Results](#results).

## Problem and goal

The collision package answered one question: can this axis-aligned box move there? Everything else a game asked of the world was rebuilt in game code. Hero tested its swing by building a square and calling `Bodies.Overlaps`. The skirmish flew a bolt with `MoveAmong`, which moves along X and then along Y, so a diagonal bolt travelled an L-shaped path and could clip a corner that a straight line would miss. A game could not ask what a ray hits first, could not sweep a shape and learn when it touches, could not make a round unit, and could not say that a bolt ignores some bodies without writing the filter itself.

M34 adds point, ray, and shape queries against the world and the bodies, circles and capsules next to boxes, and collision layers and masks. It keeps the package's rules: exact integer arithmetic, one result on every target, no allocation in a warm tick, and no gameplay meaning. It is checked by moving Hero's swing and the skirmish's bolts onto the new queries. The behavior is in [the M34 specification](../specs/queries-m34.md).

## Decisions

| Decision | Direction | Consequence |
| --- | --- | --- |
| Shape kinds | `Shape` gains `Kind` with `Box` as its zero value, `Circle`, and `Capsule`. `Footprint` stays the shape's bounding rectangle. A circle is inscribed in a square footprint. A capsule is a rectangle whose shorter side is its diameter, with a half-disc on each end of the longer side, so a capsule is axis-aligned. A capsule with equal sides is refused, since that is a circle. Vertically a shape is still an `Interval`, so a circle is a cylinder. | The index, the board-bounds check, the broadphase, and every existing `Shape` literal keep working unchanged. A rotated capsule is not included, since it needs an angle in the shape and a rotation in every test. |
| One geometry | Every shape is a rounded rectangle: a core rectangle and a radius. A box has radius 0, a circle's core is a point, and a capsule's core is a segment. Coordinates are doubled so that an odd-sized circle has a whole center. | One overlap test, one move rule, and one cast rule cover every pair of kinds. Two boxes keep the exact code path they had, so a world of boxes gives the same results. |
| Exact curved tests | Overlap compares squared distances in 64-bit integers. A move along an axis stops where the cores are `√(r²−gap²)` apart, rounded up, and the reach rounds down to a whole unit. A cast moves a point through the obstacle's core grown by the mover's core and by the sum of the radii, which is two rectangles and four discs, and the entry into a disc solves a quadratic with a 128-bit discriminant and an integer square root rounded up. No floating point and no new dependency. | A result is the same on every target. A mover stops less than one unit short of a curved surface and never overlaps it. |
| Query results | `Hit` gains `Source` (solid, body, or trigger, with solid as the zero value), `Fraction`, and `Normal`. A `Fraction` is an integer count of 1/65536 of the cast, rounded toward the start, so the point on the line is never inside the shape. `Fraction.Of` places a point by truncating toward zero. A flat face gives an exact unit normal and a curve gives the direction from the arc's center. A cast that starts inside a shape reports fraction 0 and a zero normal. | A game can place an impact, bounce off a normal, or tell a start inside from a touch. A body placed with `Of` can sit within a unit of a curved surface on a diagonal path, and `Move` is the call that never embeds. |
| Queries | On `World`, taking an optional `*Bodies` as `MoveAmong` does: `Query` for any shape, `Point` for one cell, `Raycast` with a `Ray`, and `Sweep`. Casts return the first hit. Hits order by fraction, then solids before bodies before triggers, then the lowest ID. Triggers never stop a cast. Multi-hit casts are not included. | One ordering rule covers every query. A game that needs every hit uses `Query` over the region the path covers. Callers pass a destination slice and nothing allocates once it has grown. The queries are methods of `World`, not of `Bodies`, since a cast needs both the solids and the bodies. |
| Limits | A cast delta is at most 65,536 units on each axis, twice the board's side, and a ray starts inside the board. | Every product fits in 64 bits, and the discriminant fits in 128. A longer cast returns `ErrInvalid`. |
| Layers and masks | `Shape` gains `Layer` and `Mask`, 32-bit sets. Two shapes interact when each one's `Layer` meets the other's `Mask`. A zero `Layer` means layer 1 and a zero `Mask` means every layer. Moves, triggers, and every query use them. | A bolt can pass some bodies, and a trigger can react to one layer, with no game-side filter. The default keeps old games exact. |
| `Move` with curves | `Move` and `MoveAmong` accept any kind as mover or obstacle and keep moving X then Y. | A unit slides along a wall as before and along a circle one axis at a time, so it can catch on the 45-degree part of a curve. A smooth slide belongs with dynamics in M35. |
| Compatibility | With every shape a `Box` on the default layer, every result of every existing function is bit-for-bit what it was. | The collision benchmark hash, Hero's golden trace, and the M12 to M14 tests are unchanged. |
| Consumers | Hero's swing is a `Query` of its clip's hitbox with a mask for the enemy layer, so it ignores the hero and the walls without a check in code. The skirmish's bolts are circles swept along their own line with `Sweep`. | Hero's hash holds. The skirmish's bolt path changes from an L to a straight line, so its traces change on purpose. |
| Friendly fire | The skirmish keeps friendly fire. The RFC's first draft had the bolts ignore their own team through a mask. | The [skirmish specification](../specs/skirmish-m13.md) and its tests state that a bolt hurts a friend, and changing that is a rule change for a game to decide, not a side effect of a physics milestone. The layers are ready for it. |
| Debug drawing | Not part of the package. A game draws a shape from its footprint and kind with the canvas it already has. | `collide` keeps no dependency on drawing. |

## What is implemented

- `engine/collide`: `Kind`, `Layer`, `Mask`, `Source`, `Fraction`, `Ray`, `MaxCast`, `World.Query`, `World.Point`, `World.Raycast`, and `World.Sweep`. `Move`, `MoveAmong`, `Tracker.Update`, `New`, and `Bodies.Set` use the exact outlines and layers. `Hit.Trigger` became `Hit.Source`.
- `specs/queries-m34.md`, [the collision guide](../docs/collision.md#round-shapes-layers-and-queries), and a cast phase in the collision benchmark.
- Hero's swing is a masked `Query`, and the enemy layer is set where enemies are made. The skirmish's bolts are circles that `Sweep` moves, with `Query` for a bolt that starts on something.

## Results

- The M12 to M14 collision tests pass without change except for the field rename, and the benchmark's movement hash, `2488111921216595907`, is the same as before M34 natively and in Chromium.
- Hero's golden trace holds, so the swing through `Query` finds the same enemies as the overlap it replaced.
- `Query` is checked for a corner at exactly a circle's radius, which touches and does not overlap, and for the ends and the middle of a capsule. Layers are checked for a bolt that passes its own team and stops at the other, a wall that ignores a layer, a wall whose mask leaves one out, and a masked query. `Raycast` is checked for a head-on hit, a flush end, a graze, a start inside, a start on a face moving in and out, a zero ray, and a circle through its center and along its tangent. Bad arguments are refused.
- A randomized check compares `Sweep` with a floating-point sampling of the move at 2,048 points, over 3,000 worlds of mixed shapes, and requires the fraction never to exceed the first sampled overlap and to come within a sample of it, with at least 60 hits and 60 misses. Another compares `Move` with a reference that steps one unit at a time through `Query`, over 600 worlds. Both pass. `isqrtCeil` equals `math/big` on random values and on perfect squares and their neighbors.
- A test shows a wall on a diagonal that the two-leg `Move` passes and `Sweep` hits.
- `Query`, `Point`, `Raycast`, `Sweep`, and `MoveAmong` with curved shapes allocate nothing, as `testing.AllocsPerRun` shows, and so does the benchmark's cast phase.
- The cast phase finds the same hits natively and in Chromium, `CastHash` `7257618160111814955`. It costs about 41 ns a cast natively and 122 ns in Chromium. The boxes-only movement phase costs about 10% more than before, 82 µs and 90 µs natively side by side. See the [measurements](../docs/collision-performance.md#casts-and-round-shapes).
- The skirmish's traces changed, as the RFC said they would: the crowd and order histories and the benchmark's three battles each have a new pinned value, while the squad and vision histories of the skirmish's own tests did not change. The benchmark's three modes give the same new traces natively, as WebAssembly under Node, and in Chromium: `17126491644117990975`, `1177176457535499000`, and `14089956116511267892`. The squad's tests of friendly fire, alarms, vision, and snapshots pass.
- `make smoke-hero`, which plays Hero's desktop and web builds, `make smoke-desktop`, and `make smoke-web` pass. The tests of the packages that changed pass natively, under the race detector, and as WebAssembly.

## Out of scope and unchecked

- Rotated capsules, boxes, and polygons. A convex polygon would need a separating-axis test with its own rounding rules or a decision to leave it to M35.
- Smooth sliding along a curve, contact resolution, and any force or response. These are M35.
- Multi-hit rays, triggers that stop a cast, and one-way surfaces, which wait for M36.
- Height data and slopes. A shape's vertical extent stays one interval.
- The accuracy of a normal on a curve was not compared with a floating-point reference. The fraction was, and it never exceeded the sampled entry ([U17](../gaps.md)).
- No benchmark runs a scene of many circles or capsules, so the cost of the 128-bit square root in a disc entry is not priced ([G26](../gaps.md)). The skirmish's bolts are circles, and its benchmark did not slow down, but a bolt sweep is a small part of a tick.
- Friendly fire in the skirmish is unchanged. Nothing uses a mask to protect a friend.
- The queries were not checked in a game that uses capsules, since none does.
