# Goje rigid bodies, version 1

This document is the contract of the `engine/rigid` package: a deterministic fixed-point solver for boxes and circles that rotate, collide, roll, stack, and sleep. The [rigid body guide](../docs/rigid.md) shows how to use it. The numbers it relies on are in [Fine mathematics, version 1](fine-math-v1.md). The package is Preview in [the stability tiers](../docs/stability.md).

## Scope and ownership

Goje owns the arithmetic, the shapes, the contact solver, sleeping, and the report of impacts: one history of calls gives the same bits on every desktop and browser target. The game owns what a body is, its materials, when a body is added or removed, and what an impact means, such as damage. The package has two shapes, a circle and a box, and one solver. It has no joints, no other polygon, no continuous collision between two fast bodies, no broad-phase tree, no kinematic body that carries others, no sensor or trigger shape, and no force fields. A character, a crowd, and the ground and slopes of a platformer belong to [`engine/dynamics`](dynamics-m35.md), whose bodies do not rotate.

## Units and conventions

- Length is the game's own unit, time is the tick, and mass is density times area. A velocity is length per tick and an acceleration is length per tick squared. An impulse is mass times length per tick.
- X grows to the right and Y grows up. A negative `Config.Gravity` pulls down.
- An angle is in radians and grows counterclockwise, and a positive spin turns a body counterclockwise. The angle of a body is kept in [−π, π).
- Every number is a `fixed.Fine`, and a vector is a `fixed.FineVec2`. The package imports only `engine/fixed` and a few standard packages, uses no float, and reads no clock or random number. A test enforces it.
- A density of zero makes a body static: it never moves, and no impulse reaches it.

## Bodies

- `Add` validates a `Def` and returns `ErrShape` for an unknown shape or a radius or half size below 1/256 or above 2²⁰, `ErrDensity` for a negative density or for a dynamic body whose mass or moment of inertia (the mass times the moment per unit mass, which is the area's second moment divided by the area) is below 2⁻²⁰ or too large to represent, `ErrRange` for a position beyond 2²⁴ on an axis, a speed beyond 2¹⁶ an axis a tick, a spin beyond 2¹² radians a tick, a friction outside 0 to 2¹⁰, or a restitution outside 0 to 1, and `ErrFull` when no slot is free. A failed `Add` changes nothing. A static body ignores its velocity and spin.
- A mass below 2⁻²⁰ would be known to less than four digits, and a moment above 2³¹ would saturate. Both are rejected, so that no effective mass of the solver is a rounding error or a saturation.
- The ID of a body is its slot. `Add` takes the lowest free slot, and `Remove` frees it at once, so a later `Add` may reuse the ID, and the game drops its references when it removes a body. The `Tag` of a `Def` is the game's own number, returned by `State`, and a game can compare it to detect a reused slot.
- An ID that names no body is ignored by `Remove`, `Wake`, `SetVelocity`, `SetPosition`, and `ApplyImpulse`, and `State` returns the zero `State`, with `Alive` false. No call panics.
- `SetVelocity`, `SetPosition`, and `ApplyImpulse` saturate their result at the limits above. A body that reaches the edge of the world, 2²⁴ units from the origin, stops there. Every step also limits each velocity component to 2¹⁶ and the spin to 2¹².
- `ApplyImpulse(id, J, p)` adds J÷m to the velocity and (p − c)×J÷I to the spin, where c is the center, and I is the body's moment of inertia. A force that is held for one tick is an impulse of the same size.
- `Add` of an awake dynamic body wakes the sleeping bodies whose sweep box meets it. A static body, and a body added with `Def.Asleep`, wake nothing, so a structure that is added at rest starts at rest and costs nothing until something awake reaches it. `Remove` and `SetPosition` wake the sleeping bodies near the body's old and new place. `SetVelocity`, `ApplyImpulse`, and `Wake` wake the body and, through the contacts it kept, the island that sleeps against it.

## One tick

`Step` runs `Config.Substeps` substeps, and then the sleep check. A substep runs these stages in this order, and a change to the order or to a rounding is a change to this version:

1. Each awake dynamic body takes its damping and the gravity of the substep, and its sweep box is updated.
2. The bodies are ordered by the left edge of their sweep box, and by ID when the edges are equal, and the pairs of overlapping boxes are listed, sorted by the pair of IDs. A pair that holds two bodies at rest, two static bodies, or two bodies of one nonzero group is skipped. A sleeping body that meets an awake one wakes first, and the search starts again.
3. A manifold is built for each pair, in the order of the sorted pairs, from the bodies' state, with the closing speed added to the margin so that a fast body is caught before it arrives. A point keeps the impulses of the point with the same feature id in the manifold of the previous substep.
4. The effective masses and the targets are set, and the kept impulses are applied.
5. `Config.Iterations` passes of sequential impulses run over the manifolds in order: for each point the friction impulse is clamped by the friction coefficient times the normal impulse, and then the normal impulse is made to reach the point's target speed and clamped at zero.
6. Restitution is applied to the points that stopped a body.
7. The impacts of the substep are added to the events.
8. Each awake dynamic body moves by its velocity for the substep, and its angle turns.

Every product and sum saturates, and every rounding is the nearest unit with ties away from zero, so the same inputs give the same bits on every target.

## Contacts

- A circle against a circle has one point, midway between the surfaces. A circle against a box has one point, from the nearest point of the box, or from the nearest face when the center is inside. Two boxes are tested on the four axes of their faces with the axis of least penetration as the reference face, and the other box's nearest edge is clipped against the side planes of the reference face, which gives up to two points, as in Box2D-Lite. A face of the second box becomes the reference only when its separation exceeds 0.95 times the first's by more than a hundredth of its half size, so that the choice does not flicker between two nearly equal axes.
- Every manifold lists the points that are within the margin of touching, with a normal from the lower ID to the higher, a separation that is negative for an overlap, and a feature id that names the box edges that make the point. The id carries a point's impulses from one substep to the next.
- The target of a point is its separation divided by the substep, as an approach speed, when the bodies are apart, so that a body is stopped at the surface and not inside it. For an overlap beyond `Config.Slop` it is the excess times the substep's rate divided by five, at most `Config.PushLimit`. An overlap within the slop is left alone.
- The friction coefficient of a contact is the geometric mean of its two bodies' and the restitution is the larger. Restitution applies only above the closing speed `Config.RestSpeed`, measured before the substep's solve, so that a speculative contact does not make a body bounce before it touches.
- A manifold that does not fit in the table of `Config.MaxBodies×6` contacts, and a pair that does not fit in the table of `Config.MaxBodies×8` pairs, is left out and counted by `Dropped`.

## Sleeping

A dynamic body is calm in a tick when the sum of the absolute values of its velocity is below `Config.SleepSpeed`, and its spin times its larger half size is below `Config.SleepSpin`. The bodies joined by contacts form an island, and a static body does not join two islands. An island sleeps when every body in it has been calm for `Config.SleepTicks` ticks. A sleeping body keeps its position, has zero velocity, and is not stepped; its contacts are kept, with their impulses, so that a wake continues where the island stopped. A wake puts the island's contacts back with the awake ones, and so a body woken between two ticks has its warm start.

## Events

`Events` lists the impacts of the last `Step`, one per pair, with the pair's IDs in order, the impulse, and the point. The impulse is the sum over the substeps of the normal impulse that the contact gained beyond what it carried in at the start of the tick, in mass times length per tick, counting only the substeps that gain at least `Config.EventFloor` divided by the number of substeps, and it is listed only when the sum reaches `Config.EventFloor`. A body at rest on another reports nothing. A block that lands at a speed v reports about its mass times v, within 10%, whatever the phase of the substeps. The events are in the order of the first substep that met an impact, and then of the pair's IDs. The list holds `Config.MaxBodies×6` pairs, and an impact beyond that is dropped and counted by `Dropped`. The list is valid until the next `Step` or `CopyFrom`. A `Remove` does not change it, but a later `Add` can give an ID in it to another body, so a game reads the events before it removes or adds.

## Queries

`PointQuery(p)` returns the ID of a body that contains `p`, or `None`. A dynamic body is preferred to a static one, and the lowest ID wins among bodies of the same kind. The test is made in the arithmetic of the solver: a circle contains `p` when its distance is at most the radius, and a box when the point's coordinates in the box's frame are within the half sizes. A point within a few units of 2⁻³² of an outline can fall on either side. It allocates nothing.

## Hash and copy

`Hash` is FNV-1a over, in order of slot, each body's flags, tag, size, position, velocity, angle, spin, mass, friction, restitution, and calm count, and then the awake contacts and the sleeping contacts, each with its key and the feature id and the two impulses of each point. This is every bit of state that a later `Step` reads: the other fields of a body and a contact are computed from these before they are used, and the order of the bodies is a total order. The `Config` and the events are not hashed. Two worlds with the same hash step to the same state and report the same events.

`CopyFrom` makes a world the same as another made with the same `Config`, with no allocation, and returns `ErrConfig` otherwise. A copy and its source have the same hash, and stepped alike they stay equal.

## Limits

- The shapes are convex, and a box is the only polygon. There are no joints.
- A body is stopped at a surface by a speculative contact, which needs the pair to be listed. In the tests no circle passed a wall of 1/8 to 8 units at up to 2,000 units a tick, and a rotated box did not pass one unit of wall below 125 units a tick for a box of two units, and 570 for a box of twelve. Two fast bodies that cross within a substep can pass through each other.
- A stack with a mass ratio of 30 between neighbors holds within the slop, a ratio of 100 sinks about a quarter of a unit, and a ratio of 1,000 can crush the lighter body through its support.
- A stack of 12 boxes of half size 8 sleeps within 120 ticks, and ends within 2 units of its geometry at the top, with 8 substeps and 4 iterations, the default, and with 8×8, 16×2, 6×8, and 4×16. It sways with 4×4, and with 8×2 it topples, so a game that lowers `Substeps` or `Iterations` below 32 passes a tick tests its tallest stack. A `Config.Slop` of 0.1 keeps the stack awake.
- The sweep along X has no tree: the time of a substep grows with the number of overlapping sweep boxes, and the world is meant for hundreds of bodies. The capacity is at most 4,096.

## Verification

The package's tests pin, on every target, the rest height of a box, the friction of a slope on both sides of the friction angle, the stopping distance of a sliding box, the speed at which a disc starts to roll, the rebound of a ball, a stack of 10 for 10 seconds, a tower of 12 that sleeps, a plank on two supports, a ball that knocks a tower over, the energy of a closed room, the range of a projectile, the absence of tunneling, the manifold of each feature pair, the validation and the limits, an extreme sweep, the sizes of every table, the absence of allocation in `Step`, `CopyFrom`, and `PointQuery`, the completeness of the hash, and the hash of a pile of 40 mixed bodies at three ticks. The hashes are checked natively, on linux/amd64, and in WebAssembly.
