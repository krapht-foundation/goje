# M34 queries and shapes

This is the accepted behavior for the [M34 RFC](../rfcs/0034-m34-queries-and-shapes.md). It extends the [M12 movement and collision contract](collision-m12.md) in the `engine/collide` package. Everything that specification says still holds for a world of boxes on the default layer: every result of every function is the one it gave before M34.

## Scope and ownership

Goje owns the geometry of shapes, which shapes overlap, which shape a straight move meets first, and which layers interact. The game owns what a hit means. Dynamics, contact response, smooth sliding along a curve, and rotated shapes are outside this contract.

## Shapes

- A `Shape` has a `Footprint`, a `Vertical` interval, a `Kind`, a `Layer`, and a `Mask`, in addition to its ID. `Footprint` is always the shape's bounding rectangle. The index, the board check, and the broadphase use it, so a shape of any kind must lie inside the board by its footprint.
- `Box` is the zero `Kind` and fills its footprint. `Circle` is the disc inscribed in its footprint, which must be square. `Capsule` is a rectangle with a half disc on each end of its longer side. Its footprint must not be square, and its shorter side is its diameter. A capsule is aligned with an axis. A capsule with equal sides is a circle and is refused; give it the kind `Circle`.
- `collide.New`, `Bodies.Set`, and the shapes passed to `Move`, `MoveAmong`, `Query`, and `Sweep` must be well formed: a non-empty footprint and vertical extent, a known kind, and the footprint rule of the kind. A shape that is not well formed is refused with `ErrInvalid`.
- Every shape is a rounded rectangle: the points within a radius of a core rectangle. A box has radius 0, a circle has a core that is one point, and a capsule has a core that is a segment. Geometry uses twice the raw fixed-point values, so the center of a circle whose diameter is an odd number of units is a whole number. The radius of a circle is half its side.
- Two shapes overlap when their vertical extents overlap and the distance between their cores is less than the sum of their radii. Boxes overlap when their footprints overlap, as before. Shapes that only touch do not overlap. The test uses squared integer distances, so it is exact.

## Layers and masks

- `Layer` and `Mask` are 32-bit sets. Two shapes interact when each one's `Layer` shares a bit with the other's `Mask`. A zero `Layer` means layer 1, the lowest bit, and a zero `Mask` means every layer. A shape that sets neither interacts with every other shape that does the same.
- Layers apply to solids, triggers, and bodies in `Move`, `MoveAmong`, `Tracker.Update`, `Query`, `Point`, `Raycast`, and `Sweep`, including the check for a body that starts embedded. A shape that does not interact with another neither blocks it nor overlaps it. `World.Overlaps` and `Bodies.Overlaps` take a rectangle and not a shape, and they ignore layers.

## Hits

- `Hit` has the shape's `ID`, its `Source`, a `Fraction`, and a `Normal`. `Source` is `Solid`, `Body`, or `Trigger`, and `Solid` is the zero value. `World.Overlaps` returns `Solid` and `Trigger` hits as before.
- Hits are ordered by distance, so by fraction first, then by source with solids before bodies before triggers, then by the lowest ID. A list of hits that has no distance, such as the result of `Query`, is grouped by source in that order and ascending by ID inside each group.

## Queries

- `World.Query(dst, bodies, q)` appends the solids, then the bodies, then the triggers that overlap the shape `q`. A body in `bodies` with the same ID as `q` is skipped, so a body can ask what it touches. The shape may extend past the board. A nil `bodies` is an empty set. Fraction and normal are zero.
- `World.Point(dst, bodies, p, v, mask)` is `Query` for the one-unit square whose lower corner is `p`, at heights `v`, with the mask `mask`. It finds what contains the unit cell at `p`.
- `World.Raycast(bodies, ray)` moves a point from `ray.Origin` by `ray.Delta` at the heights `ray.Vertical` and returns the first solid or body it enters. `ray.Mask` selects the layers; the ray itself is on every layer. A trigger never stops a ray.
- `World.Sweep(bodies, body, delta)` moves a shape the same way and returns the first solid or body it meets. A body in `bodies` with the shape's own ID is ignored. A trigger never stops a sweep. Unlike `Move`, a sweep follows the straight line and does not slide, so a diagonal sweep cannot pass through the corner of a wall that a move along X and then along Y would pass.
- Both casts report only the first hit. A game that needs every shape on the path uses `Query` for the region the path covers.
- A cast needs no more than `MaxCast`, twice the largest board side in raw units, on each axis of its delta. A longer delta returns `ErrInvalid`. A ray whose origin is outside the board, or a sweep whose shape is not inside it, returns `ErrOutside`. A zero delta has no hit and no error. A ray with no height returns `ErrInvalid`.

## Cast results

- `Fraction` is how far along the cast the hit is, in units of 1/65536 of the whole `delta`, so `FractionOne` is the whole move. It is rounded toward the start of the cast, so the point it names on the line is never inside the shape that was hit. For flat faces it is the exact entry time rounded down. For a curved surface the entry time uses an integer square root rounded up, so the fraction never exceeds the true one, and it can be one unit lower. `Fraction.Of(v)` returns the part of `v` that the fraction covers, truncated toward zero on each axis.
- A cast hits a shape only if the interior of the shape meets the interior of the path of the mover within the cast. A ray that grazes a face or a tangent, that leaves a face it touches, or that ends flush against a shape does not hit it. A cast that starts against a face and moves into it hits at fraction 0 with the face's normal.
- A cast that starts inside a shape hits it at fraction 0 with a zero `Normal`, so a game can tell a start inside from a touch.
- `Normal` is a unit vector, in units of 1/256, that points away from the surface that was entered. Flat faces give exactly one unit on an axis. A curved surface gives the direction from the center of the arc to the point where the path meets it, rounded as `Vec2.WithLength` rounds. For a sweep the surface is the surface of the combined shape, which is the obstacle grown by the mover.
- The result is found by moving a point through the obstacle's core grown by the mover's core and by the sum of the radii. That shape is two rectangles and, when the radius is not zero, four discs, and the entry is the earliest of their entries. The arithmetic is 64-bit, except the square root of a discriminant, which uses 128 bits from `math/bits`. No operation uses a floating-point number.

## Moving

- `Move` and `MoveAmong` take shapes of any kind as mover and as obstacle and work as in M12: along X and then along Y, stopping at the nearest solid, body, or board edge on each axis, with the same ties. An axis stops where the cores are exactly far enough apart along the move that the shapes touch, rounded down to a whole unit, so the mover never overlaps what stops it and stops less than one unit short of a curved surface. For two boxes the stop is exactly flush.
- A body slides along a curved obstacle one axis at a time, so it can stick where a surface is at 45 degrees. A smooth slide along a normal is not part of this contract.
- `ErrEmbedded` is returned for a mover that overlaps an obstacle that it interacts with, judged by the exact outlines.

## Triggers

`Tracker.Update` uses the same rules: a body is inside a trigger when their layers interact and their exact outlines overlap at some height.

## Limits

- A cast has a delta of at most 65,536 units on each axis. A board has at most 128 tiles on a side, and a shape lies inside it, so every product of coordinates fits in 64 bits, and the discriminant of a disc entry fits in 128 bits.
- A query, a cast, and a move allocate nothing once the caller's buffers have grown.

## Verification

- The tests of M12 to M14 pass without change, apart from the field that replaced `Hit.Trigger`, and the collision benchmark hash `2488111921216595907` is the same as before, so a world of boxes behaves as it did.
- `Query` is checked by hand for a corner at exactly the radius of a circle, a 3-4-5 touch, and the ends and the middle of a capsule. Malformed shapes are refused in `New`, `Set`, and `Query`.
- Layers are checked for a body that passes its own team, one that stops at the other team, a wall that ignores a layer, a wall whose mask excludes a layer, and a masked query.
- `Raycast` is checked against a box and a circle for a head-on hit, an end flush on a face, a graze along an edge, a start inside, a start on a face moving in and out, and a zero ray, with exact fractions and normals.
- A randomized test compares `Sweep` with sampling the move at 2,048 points with floating-point geometry, over solids of all three kinds, and requires the fraction never to exceed the first sampled overlap and to come within a sample of it. Another compares `Move` with a reference that advances one unit at a time and asks `Query` whether the shape overlaps.
- `isqrtCeil` is compared with `math/big` on random values and on perfect squares and their neighbors.
- `Query`, `Point`, `Raycast`, `Sweep`, and `MoveAmong` with curved shapes allocate nothing, as `testing.AllocsPerRun` shows.
- The collision benchmark adds a cast phase: a ray and a sweep for each of 2,048 bodies, looking ahead 16 ticks, with its own hash. `make benchmark-collide` prints it natively and in Chromium.

## References

[RFC 0034](../rfcs/0034-m34-queries-and-shapes.md), [`engine/collide`](../engine/collide/collide.go), and the [collision measurements](../docs/collision-performance.md).
