# Fine mathematics, version 1

This document is the contract of the additions to `fixed.Fine` and `fixed.Angle` that a simulation of a mechanical system needs: square root, ratios, lengths, wrapping, radians, and arctangent. They are in `engine/fixed`, which is Stable, and every one of them is new. None changes a value that an earlier release returns, and the encodings of `Angle` and `Fine` do not change. [The math guide](../docs/math.md#fine-in-radians-and-lengths) describes them for a game author, and [the ODE specification](ode-v1.md) uses them.

## Rounding and saturation

Every function uses integer arithmetic only, rounds once to the nearest unit with ties away from zero, and saturates at the limits of a `Fine`. The results are the same on every desktop and browser target. A test hashes a seeded sweep of every function and pins the value on all of them.

## Functions

| Function | Contract |
| --- | --- |
| `Fine.Sqrt` | The integer square root of the value×2³², rounded to the nearest. 0 for a value at or below 0. |
| `FineFromRatio(num, den)` | `Fine(num).Div(Fine(den))`: the nearest value of num÷den. A zero `den` saturates toward the sign of `num`, and 0÷0 is 0. |
| `FineHypot(x, y)` | √(x²+y²) rounded to the nearest unit, with the squares kept in 128 bits, saturating at the largest `Fine`. |
| `Fine.Wrap(low, high)` | The value brought into [low, high) by whole spans, in unsigned arithmetic, so a span as wide as the `Fine` range works. `low` when `high` is not greater than `low`. |
| `FinePi`, `FineTwoPi`, `FineHalfPi` | π, 2π, and π÷2, each rounded to the nearest unit. `FineTwoPi` is `2*FinePi - 1`. |
| `AngleFromRadians(r)` | The nearest `Angle` to r radians for every `Fine`, wrapped into one turn, with ties away from zero, so the angle of −r is the negation of the angle of r. It divides by 2π with 126 bits of 1÷2π. |
| `Angle.FineRadians()` | The signed angle in radians in [−π, π), rounded to the nearest unit. The half turn is `-FinePi`. |
| `FineSinCos(r)` | The sine and cosine of r radians, each within 0.501 units of the exact value for every `Fine`. It is the nearest `Angle`'s sine and cosine with the first-order correction for the leftover, rounded once. The sine is exactly odd and the cosine exactly even. |
| `FineAtan2(y, x)` | The direction of the point as an `Angle`, within one unit, and in tests within 0.52 units, for every magnitude down to one raw unit. The coordinates are scaled by a power of two to at most 51 bits, which is exact for small values. The origin gives 0. |

## What is not added

`Fine` has no `Log2`, `Exp`, or `Pow`. `Angle.Sin` and `Angle.Cos` keep their values, which are not exactly odd and even for about 2 angles in 10,000: the stability promise forbids changing a result that exists.

## Verification

The tests check each function against exact big-number arithmetic or against `float64` over zero, one raw unit, the extremes, negative values, and seeded random values of every magnitude. They check the saturation, the exact oddness, that nothing allocates, and the hash of the sweep.
