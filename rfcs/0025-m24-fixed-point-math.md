# RFC 0025: M24 — Fixed-point scalars and vectors

**Status:** Implemented. Option C was chosen for the precision decision; see [Results](#results).

## Problem and goal

[Phase 4 of the roadmap](../ROADMAP.md#phase-4-math-foundation-proposed) starts with the numbers the simulation already uses. `fixed.Num` has only addition, subtraction, multiplication, and division. `fixed.Vec2` has addition, subtraction, and `WithLength`, and the games fill the rest with local helpers: Hero's controls carry their own integer square root, Hero's arena and the skirmish each carry a clamp, and Hero's autopilot converts to `float64` to measure a distance.

M24 gives the simulation one reviewed vocabulary for scalar and vector math, and settles whether 8 fractional bits are enough. Its outcome is a complete set of exact operations on `Num`, `Vec2`, `Vec3`, and `Rect`, a recorded answer to the precision question, and the games' local helpers replaced by the shared ones.

## Evidence on precision

`Num` counts 1/256 units. That is fine for positions, because a tile is 256 units. It is coarse for velocities and accelerations, which are small numbers that get multiplied every tick. A throwaway experiment, run once with 8, 12, 16, and 24 fractional bits, integrated Hero-scale motion with round-to-nearest multiplication:

| Fractional bits | A speed of 24/256 tile per tick damped by 0.95 each tick stops at | A jump with gravity 0.02 tile/tick², peak height (exact: 2.400) | Worst heading error of a velocity at Hero's speed |
| --- | --- | --- | --- |
| 8 (today) | 0.035 tile per tick, after 15 ticks | 2.469 | 1.52° |
| 12 | 0.0022 | 2.399 | 0.09° |
| 16 | 0.00014 | 2.400 | 0.01° |
| 24 | 0 | 2.400 | 0.00° |

At 8 bits a damped body never comes to rest: it keeps sliding at about two tiles a second, because the product rounds back to the same value. The same rounding adds 3% to a jump and bends a slow velocity by up to one and a half degrees. These errors would show up as soon as the roadmap's physics has friction, gravity, or steering. The experiment is not kept in the tree. It measured a model of the rounding, not Goje's code, and its numbers are meant only to justify the decision.

## Decisions

| Decision | Direction | Consequence |
| --- | --- | --- |
| Precision | **Option C, chosen:** keep `Num` for positions, sizes, and authored data, and add a wider `Fine` type for velocities, forces, damping, and the results of trigonometry. Convert to `Num` at the point where motion changes a position. | Saves, replays, match logs, and every golden hash stay valid. The games opt in where they need it. Two types need explicit conversions. |
| | Option B: change `Frac` to 16 for everything. | One type and no conversions, but every raw literal in the games and every stored position changes. All golden hashes, replays, and saves break, and the formats need new versions. About twenty raw literals sit outside tests, and more inside them. |
| | Option A: keep one type with 8 bits. | No change, and physics inherits the stall shown above. |
| `Fine` format | A signed 64-bit count of 2⁻³² units, saturating, with multiplication and division through 128-bit intermediates. | A range of about two billion units, far more than a level needs, and a resolution well below the 24-bit row above. Conversions round to the nearest unit. |
| Dot and cross products | Return `Num`, rounded once from the exact 128-bit sum. | Matches `Mul`. A caller that needs more bits waits for `Fine`. |
| Names | Methods on the types, in the `fixed` package, and `Vec3` beside `Vec2`. | Follows the package as it is. |

## What is implemented

All of it uses integer arithmetic only, rounds to the nearest unit with ties away from zero, and saturates instead of wrapping, as `Mul` and `Div` do.

- `Num`: `Sign`, `Min`, `Max`, `Clamp`, `Mod` (wraps into the range of the divisor's sign), `Wrap` (wraps into any half-open range), `Lerp` (rounded once, without saturating the difference first), `InverseLerp` (the fraction at which a value lies between two ends), `Remap` (a value from one range to another; it equals `Lerp` of `InverseLerp` but rounds once, so a wide range keeps its precision), `MulRatio` (multiply by an integer ratio without overflow), and `Sqrt` (exact for every value).
- `Fine` and `FineVec2`: a signed 64-bit count of 2⁻³² units, with conversion to and from `Num`, `Add`, `Sub`, `Neg`, `Abs`, `Mul`, `Div`, `Lerp`, `Min`, `Max`, `Clamp`, and `Sign`. Multiplication and division use 128-bit intermediates, and everything saturates.
- `Vec2`: `Neg`, `Scale`, `Dot`, `Cross`, `Perp`, `LengthSq`, `Length` (exact and saturating), `Distance`, `Normalize`, and `Lerp`.
- `Vec3`: `XY`, `Add`, `Sub`, `Neg`, `Scale`, `Dot`, `Cross`, `Length`, and `Lerp`.
- `Rect`: `Size`, `Center`, `Contains`, `Union`, `Intersect`, and `Expand`.

The tests compare dot and cross products, quotients, and square roots against an arbitrary-precision reference over the ends of the range and several hundred pseudo-random values.

## Out of scope

Angles, trigonometry, and random numbers (M25 and M26), floating-point vectors and matrices (M27), and any change to existing operations, which keep their results.

## Results

- Every operation is checked against an arbitrary-precision reference over the ends of the range and several hundred pseudo-random values. The checks found two defects in my first versions, `Lerp` saturating its difference too early and `Length` truncating a result beyond the range, and both are fixed.
- A test damps a speed by 0.95 for 600 ticks. As a `Num` it stalls above zero, and as a `Fine` it reaches zero, which is the failure the experiment showed.
- The games now use the shared operations in place of their local helpers: Hero's integer square root, its `grow`, `scale` and `clampMove`, the skirmish's `clamp`, and the autopilot's floating-point distance. Hero's golden hashes held without change, so the arena trace and the hero hash are the same as before.
- The skirmish's and Hero's exact squared-distance range tests stay as they are. They compare the exact squared length, which `LengthSq` would round, so the shared operation is not a drop-in replacement and changing them would change replays for no gain.
- Nothing uses `Fine` yet. It is here for the physics of [Phase 6](../ROADMAP.md#phase-6-physics-proposed), which will be its first consumer. Its tests are the only users today.
- The `fixed` tests run natively and as WebAssembly, and `make test-wasm` passes with the games' golden hashes.
