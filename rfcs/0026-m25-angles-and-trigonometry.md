# RFC 0026: M25 — Angles and trigonometry

**Status:** Implemented. See [Results](#results).

## Problem and goal

[M24](0025-m24-fixed-point-math.md) gave the simulation exact vectors and a precise `Fine` type, but no way to turn. A game that aims, steers, or rotates a vector has to go through `float64` and the standard library's `math.Sin`, `math.Cos`, and `math.Atan2`. The Go specification lets a compiler fuse a multiply and an add, so those results may differ between architectures, and a replay or an online match that depends on them can diverge between a desktop and a browser. Today no simulation package calls them, so the games avoid turning altogether and use eight-way or axis-aligned directions.

M25 gives the simulation angles and trigonometry in integer arithmetic. Its outcome is an `Angle` type that wraps around the circle, sine, cosine, tangent, and arctangent that give the same bits on every target, vector rotation, and a test that keeps the standard library's trigonometry out of the simulation packages.

## Decisions

| Decision | Direction | Consequence |
| --- | --- | --- |
| Angle representation | `fixed.Angle`, an unsigned 32-bit fraction of a turn, so a full turn is 2³². | Addition and subtraction wrap by themselves, with no range to normalize and no saturation. A unit is 1.5×10⁻⁹ radians, which is finer than a `Num` can place at any distance a level allows. |
| Zero and direction | Angle 0 points along +X, and a quarter turn points along +Y. | Matches the ground axes of `Vec2`. On a screen with y pointing down, angles increase clockwise, and the documentation says so. |
| Algorithm | CORDIC with 36 iterations, using a table of arctangents and a gain constant. Rotation mode gives sine and cosine, and vectoring mode gives arctangent. | One table and two small loops serve all four functions, with no multiplication and no polynomial to tune. The constants come from a 80-digit calculation, and a test checks every one against `math.Atan`. |
| Reduction | Reduce to the first quarter turn by symmetry, so multiples of a quarter turn are exact. | `sin` of 0°, 90°, 180°, and 270° are exactly 0, 1, 0, and −1, and `Rotate` by a quarter turn is exactly `(−y, x)`. |
| Result type | Sine, cosine, and tangent return `Fine`. | A `Num` result would round a unit vector to 1/256. The caller converts with `Fine.Num` where a position changes. |
| Arctangent input | `Atan2(y, x Num)` and `Vec2.Angle`. | Direction from a `Num` vector is the common need. A `Fine` input is not needed yet. |
| Standard-library trigonometry | Banned from the simulation packages by a test that parses their sources. | A later change that adds `math.Sin` to the simulation fails a test, not a replay in production. Presentation packages are not listed and may use it. |

## What is implemented

- `Angle`, `QuarterTurn`, `HalfTurn`, `Add`, `Sub`, `Neg`, and `Signed` (the shortest turn between two directions, negative when it is toward smaller angles).
- `AngleFromDegrees`, `Degrees`, and `Radians`, for authored data, display, and drawing.
- `SinCos`, `Sin`, `Cos`, and `Tan` (which saturates at a quarter turn and three quarters).
- `Atan2` and `Vec2.Angle`.
- `Vec2.Rotate`, which keeps the length to within rounding, and `Angle.Vec2`, the vector of a given length in a direction.

## Results

- Sine and cosine are within 1.5×10⁻¹⁰ of the exact value over 1,000,000 angles, which is under one unit of a `Fine` (2.3×10⁻¹⁰). Arctangent is within one `Angle` unit of `math.Atan2` over every sample, including vectors of a single raw unit and vectors at the ends of the range.
- A hash over 65,000 sine and cosine results and the arctangents of several hundred vectors is pinned in a test. It passes natively and as WebAssembly with the same value, which shows that the two targets agree.
- Speed, measured with `go test -bench` on an Apple M-series laptop: `SinCos` takes about 92 ns and `Atan2` about 76 ns, against about 4 ns for `math.Sincos` and `math.Atan2`. Ours is roughly twenty times slower. A thousand turns a tick cost about 0.09 ms, a little over half a percent of a 60 Hz frame, so it is not a problem for the current games. A prototype that reads a 1024-entry quarter-wave table and corrects it with a short series took about 18 ns, five times faster, but its error was 6.7×10⁻¹⁰, three `Fine` units, so it needs tightening before it could replace the iteration. It was not kept. A game that turns tens of thousands of units a tick should profile first.
- No game uses angles yet. Hero's slash is drawn with `math.Sin` in `draw.go`, which is presentation, so it stays until [M27](../ROADMAP.md#phase-4-math-foundation-proposed) brings the float types.
- Unchecked: Windows and Linux. The code uses only integer operations that are exact on every Go target, but only macOS arm64 and WebAssembly ran.

## Out of scope

Random numbers (M26), floating-point vectors, matrices, and transforms (M27), the angle-based steering of M40, and any use of `Angle` by the games.
