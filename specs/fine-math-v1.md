# Fine mathematics, version 1

This document is the contract of the additions to `fixed.Fine`, `fixed.FineVec2`, and `fixed.Angle` that a simulation of a mechanical system needs: square root, ratios, lengths, wrapping, radians, arctangent, and the vector products. They are in `engine/fixed`, which is Stable, and every one of them is new. None changes a value that an earlier release returns, and the encodings of `Angle` and `Fine` do not change. [The math guide](../docs/math.md#fine-in-radians-and-lengths) describes them for a game author, [the ODE specification](ode-v1.md) uses them, and [the curve specification](curve-v1.md) uses the lengths and the arctangent.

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

## FineVec2 methods

| Method | Contract |
| --- | --- |
| `v.Dot(w)` | x₁x₂ + y₁y₂, with each product kept in 128 bits and the sum rounded once to the nearest unit, ties away from zero, and saturated. |
| `v.Cross(w)` | x₁y₂ − y₁x₂, rounded as `Dot` is. Positive when `w` is counterclockwise of `v` with y up. |
| `v.LengthSq()` | `v.Dot(v)`. It saturates beyond a length of about 46,340 units. |
| `v.Length()` | `FineHypot(v.X, v.Y)`. |
| `v.Normalize()` | The vector of length `FineOne` along `v`: both components are first multiplied by a power of two, or halved toward zero when a magnitude is 2⁶² or more, so that the larger is below 2⁶², then divided by the hypotenuse with `Div`. Each component is within 0.51 units of the exact value x×2³²÷√(x²+y²), the result for the negated vector is the negation of the result, and a zero vector stays zero. A vector of one raw unit keeps its direction. |
| `v.Rotate(a)` | `v` turned by the `Angle` a, counterclockwise with y up, with x cos a − y sin a and x sin a + y cos a each computed from the `Angle.SinCos` values in 128 bits and rounded once. The result is within two units plus the size of `v` times 2⁻³¹ of the exact rotation. |

None of the methods changes `Vec2`, `Vec3`, or an existing `FineVec2` method. The tests check `Dot` and `Cross` against exact big-number arithmetic, `Normalize` against a 300-bit reference, and `Rotate` against `float64`, and they pin a hash of a seeded sweep of every method on every target.

## What is not added

`Fine` has no `Log2`, `Exp`, or `Pow`. `Angle.Sin` and `Angle.Cos` keep their values, which are not exactly odd and even for about 2 angles in 10,000: the stability promise forbids changing a result that exists.

## Verification

The tests check each function against exact big-number arithmetic or against `float64` over zero, one raw unit, the extremes, negative values, and seeded random values of every magnitude. They check the saturation, the exact oddness, that nothing allocates, and the hash of the sweep.
