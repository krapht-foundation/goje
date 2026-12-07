# ADR 0010: Put path following and rigid bodies in the framework

**Status:** Accepted after the roller coaster and slingshot games. See the [registry](../gaps.md) entry G52.

## Context

Two more outside games were built with only the guides, to see whether Goje makes two common mechanics easy: an object that follows a path or a curve, and bodies that tumble.

- **The roller coaster** moves a train of four cars along a closed track with a chain lift, a drop, hills, a dip, and a vertical loop, with a follow camera, a rider-seat camera, a track editor, and a lap check. Goje had no way to follow a path: the only curve code was the floating-point `gmath.CubicBezier`, which gives a point for a parameter and nothing else. The author wrote a spline with an arc-length table, a tangent, and a curvature in 214 lines.
- **The slingshot game** is an Angry Birds-like game with boxes, circles, three materials, and impact damage. `engine/dynamics` documents that a body is a particle with no rotation and no circles in the plane, so the author wrote a 2D rigid-body solver of about 1,100 lines.

The user's intent, stated for the simulations in [ADR 0009](0009-simulation-numerics-in-the-framework.md), is that Goje itself should make such mechanics easy to implement. Both authors wrote their code as a package with no game imports, so that it could move into the framework.

## Decision

- **`engine/curve` is a new Preview package.** It is a centripetal Catmull-Rom spline through control points, open or closed, with an arc-length table, a lookup of position, unit tangent, and curvature by distance, a cursor for cheap monotone seeking, an in-place rebuild for editors, and a projection of a point onto the curve. The centripetal flavor replaced the author's uniform one, because two nearby points between long gaps made the uniform curve loop, with a peak curvature about 140 times higher. `FineVec2` in `engine/fixed` gains `Dot`, `Cross`, `LengthSq`, `Length`, `Normalize`, and `Rotate`.
- **`engine/rigid` is a new Preview package.** It is a deterministic fixed-point 2D rigid-body solver for boxes and circles with rotation, friction, restitution, stacking, sleeping, and impact events. A maintainer review of the author's solver fixed the event impulse, which under-reported impacts by 5 to 62 percent, the loss of woken contacts, history-dependent hashes, overflow, panics on bad input, and unvalidated definitions. `engine/dynamics` stays the tool for characters, crowds, and ground, and its documentation points to the new package for tumbling bodies.
- **Both packages are Preview and not Stable.** Each has been used by one game, written by the author of the code. A Stable package is a promise for good, and the [release runbook](../runbook/release.md) asks for a review of the tiers against games that people built. They move to Stable in a minor release after a game that was not part of this trial uses them.
- **Two guides, [paths](../docs/paths.md) and [rigid bodies](../docs/rigid.md),** with the code compiled and run before it was written down.

## Not added

- **Wheel and pinch input.** `engine.Input` has no mouse wheel. Adding it changes a Stable type and the host input path, and the recording format needs to decide whether it stores a wheel. It needs its own decision and a replay specification.
- **Level metadata.** The level document cannot carry a title, a rotation, a material, or a health value, so the slingshot game encodes them in the placement kind. This is a format change.
- **A fixed-point camera.** About 100 lines in one game. [ADR 0007](0007-top-down-support-by-recipe.md) said to revisit a camera helper when two outside games write the same one, and the roller coaster and the slingshot game each wrote a smoothed fixed-point follow camera. The decision is to add `engine.Camera` follow support in a later change, with the two implementations as the evidence, and not in this one.
- **Pitch or playback-rate control in audio.** The coaster's speed-following whoosh is a ladder of five clips.
- **A sound synthesis helper** for tone, noise burst, envelope, and sweep.
- **Joints, polygons beyond boxes, continuous collision between fast bodies, and a broad-phase tree** in `engine/rigid`, and **offset curves, Bezier and B-spline types, and a three-dimensional path** in `engine/curve`. The guides say so.
- **A text key set with Delete, Backspace, and Z,** which both games needed for undo, and **a bounded-curvature loop generator.**

## Consequences

- `make api-check BASE=v0.1.2` lists only additions: the six `FineVec2` methods in a Stable package. The two new packages are Preview and are not compared.
- Both games moved to the framework, and their golden hashes changed, because the framework's code rounds differently and is more accurate. Each says so where it pins the value.
- A change to the rounding of `FineVec2.Normalize` or `Length` moves the golden hashes of `engine/rigid`, which depends on them.
- The two packages share the numerics of ADR 0009, and the checks of the `fixed` package list apply to them.
