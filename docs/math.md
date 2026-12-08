# Why Goje has its own math

Goje's simulation does not use Go's `float64` and the `math` package for gameplay. It uses the `engine/fixed` package instead, which holds exact integer arithmetic. This page explains why, what you gain, what it costs, and when you can use the standard library anyway.

## The reason: every machine must get the same answer

A replay, a saved game, and an online match all work by running the same rules from the same inputs and trusting that every machine reaches the same state. One differing bit in one calculation becomes a different position a few ticks later, and then a match that has silently split in two. See [replays](replays.md) and [online play](online.md) for the features that depend on it.

Floating-point addition, subtraction, multiplication, division, and square root give the same result everywhere, because IEEE 754 fixes them. Two other things do not hold on every machine:

- **A compiler may fuse a multiply and an add** into one operation with a single rounding. The Go specification allows it. The arm64 compiler fuses, and the amd64 and WebAssembly compilers do not, so the same Go source can round differently. This is the likely cause of the difference measured below, and it is not proven.
- **The standard library's `Sin`, `Cos`, `Atan2`, `Pow`, `Exp`, and `Log`** are long chains of those operations. Each result is accurate to about one unit in the last place, and no result is wrong, but the bits depend on the target.

This is not a guess. On Go 1.27.4, a test hashed the raw bits of two million `math.Sin`, `math.Cos`, and `math.Atan2` results on three targets. Native arm64 produced one hash, and WebAssembly and native amd64 produced another. `math.Pow` differed on amd64 against the other two. A simulation that depended on those values would diverge between an arm64 Mac, a browser, and an amd64 machine. Windows and Linux hardware were not tried.

Integer arithmetic does not have this problem. It has no fusing and no rounding mode, so the same code gives the same bits on every desktop and browser target.

## What Goje provides

All of these are in `engine/fixed` and use only integer operations. Every result rounds to the nearest unit with ties away from zero, and anything that overflows saturates, so the result is the same on every target and never wraps to a different sign.

| Type | What it holds | Use it for |
| --- | --- | --- |
| `Num` | A signed count of 1/256 units. | Positions, sizes, and anything authored in tiles. |
| `Fine` | A signed count of 2⁻³² units. | Velocities, accelerations, damping, and anything that a `Num` would round away. |
| `Angle` | A fraction of a turn, as an unsigned 32-bit count, so it wraps around the circle by itself. | Directions and turns. |
| `Vec2`, `Vec3`, `Rect`, `FineVec2` | Pairs and triples of the above, and a half-open rectangle. | Ground positions, heights, and footprints. |

On top of them are the scalar operations that games need: `Sqrt`, `Clamp`, `Min`, `Max`, `Mod`, `Wrap`, `Lerp`, `InverseLerp`, `Remap`, and `MulRatio`. Vectors have `Dot`, `Cross`, `Length`, `Distance`, `Normalize`, `Rotate`, and `Lerp`. Angles have `Sin`, `Cos`, `Tan`, `Atan2`, and the `Vec2` of a given direction and length. The [RFC for the fixed-point operations](../rfcs/0025-m24-fixed-point-math.md) and the [RFC for angles](../rfcs/0026-m25-angles-and-trigonometry.md) give the exact rounding rules.

`Fine` has `Add`, `Sub`, `Mul`, `Div`, `Lerp`, `Clamp`, `Min`, `Max`, `Abs`, `Neg`, `Sign`, `Sqrt`, and `Wrap`, and the functions `FineFromRatio`, `FineHypot`, `FineSinCos`, and `FineAtan2`. They are described [below](#fine-in-radians-and-lengths). A [simulation of a mechanical system](simulation.md) uses them with the integrator in `engine/ode`, and a [path that an object follows](paths.md) uses them in `engine/curve`.

A unit is whatever your game decides. The [collision guide](collision.md) measures in tiles, and the [tutorial](tutorial/README.md) measures positions in pixels, which both work because `Num` only counts 1/256 of the unit. `fixed.FromFloat` returns a value and a flag and cannot be used in a constant, so write a fraction as a ratio of `fixed.One`, as in `const gravity = fixed.One / 4` for a quarter of a unit. `fixed.FromInt` converts a whole number. `fixed.NumFromRatio(num, den)` returns a fraction such as `NumFromRatio(98, 10)` for 9.8, rounded to the nearest unit, without a float; like `FromFloat`, it returns false for a zero `den` and for a result outside the `Num` range, and the arguments are plain `int64`.

### Why two number types

A `Num` has 1/256 of a unit of resolution. That suits a position, where a tile is 256 units. It is too coarse for a number that is multiplied every tick. A speed damped by 0.95 each tick stops shrinking once the product rounds back to the same `Num`, so the body never comes to rest. In a test with a speed of 24/256 tile per tick, a `Num` stalls at about 0.035 tile per tick, which is two tiles a second, while a `Fine` reaches zero. Use a `Fine` for the velocity and convert to a `Num` when the motion changes a position.

The two types convert at the edges. `n.Fine()` and `v.Fine()` on a `Num` or a `Vec2` are exact. `f.Num()` and `v.Vec2()` on a `Fine` or a `FineVec2` round to the nearest unit, with ties away from zero, and saturate. A game with `Num` positions and a `Fine` camera or curve converts once per use with these, and does not write the conversion by hand.

### Fine in radians and lengths

Physics is written in radians and in lengths, and a `Fine` keeps both at 2⁻³² resolution, which is 2.3×10⁻¹⁰. Each function below rounds once, to the nearest unit with ties away from zero, and saturates beyond the range of a `Fine`, about ±2.1×10⁹ whole units.

| Function | What it returns | Accuracy |
| --- | --- | --- |
| `f.Sqrt()` | The square root, 0 for a value at or below 0. | Exact: the integer root of f×2³², rounded to the nearest unit. |
| `FineFromRatio(num, den)` | `num÷den` as a `Fine`, such as `FineFromRatio(981, 100)` for 9.81. The numbers are plain `int64`. A zero `den` saturates toward the sign of `num`. | Half a unit. |
| `FineHypot(x, y)` | √(x²+y²), with the squares kept in 128 bits, so a tiny coordinate beside a large one still counts. | Half a unit. |
| `f.Round()` | The nearest whole number of units as an `int`, ties away from zero, where a shift by `FineFrac` rounds toward negative infinity. | Exact. |
| `f.Floor()` | The largest whole number of units not above `f` as an `int`, which is the shift by `FineFrac` and rounds toward negative infinity. | Exact. |
| `f.Ceil()` | The smallest whole number of units not below `f` as an `int`. | Exact. |
| `f.Wrap(low, high)` | `f` brought into [low, high) by whole spans, for example `Wrap(-FinePi, FinePi)`. | Exact. |
| `FineSinCos(r)` | The sine and the cosine of r radians. The sine is exactly odd and the cosine exactly even. | Within 0.501 units for every `Fine` argument, up to ±2.1×10⁹ rad. |
| `FineAtan2(y, x)` | The direction of the point as an `Angle`, for coordinates down to one raw unit. | Within 0.52 units of an `Angle`, 1.46×10⁻⁹ rad, in a test. |

`FineVec2` has `Add`, `Sub`, `Neg`, `Scale`, and the following. Each product is kept in 128 bits and rounded once, and each result saturates.

| Method | What it returns | Accuracy |
| --- | --- | --- |
| `v.Dot(w)` | The dot product. | Half a unit. |
| `v.Cross(w)` | The z component of the cross product, positive when `w` is counterclockwise of `v` with y up. | Half a unit. |
| `v.LengthSq()` | x²+y². It saturates beyond a length of about 46,340 units, so use it for a comparison of short lengths. | Half a unit. |
| `v.Length()` | √(x²+y²), as `FineHypot` gives it. | Half a unit. |
| `v.Normalize()` | The vector of length `FineOne` in the direction of `v`; a zero vector stays zero, and a vector of a single raw unit keeps its direction. | Within 0.51 units per component, in a test. |
| `v.WithLength(n)` | The vector in the direction of `v` with length `n`, so moving at a speed is one call; a zero vector stays zero, and a negative `n` points the other way. | Each component is rounded once from a 128-bit quotient, within one unit for a length below 2⁶¹ units, which is more precise than `Normalize().Scale(n)`. It is not a drop-in for it: see below. |
| `v.Rotate(a)` | `v` turned by an `Angle`, counterclockwise with y up. | The one unit of the sine and cosine, times the size of `v`. |

`WithLength(n)` and `Normalize().Scale(n)` differ by a few units of the result because `Normalize` rounds the direction to 2⁻³² before `Scale` multiplies it by `n`, which scales that rounding error by `n`; `WithLength` rounds once. For a length `n` of at most 2²⁹ whole units, each component differs by at most 0.51·`n` + 2 units, where `n` is counted in whole units (a test checks the bound and that differences occur). In a port that pins a per-tick hash of positions, the two are therefore not interchangeable: switching changes some ticks, in one port 308 of 3,003. Keep `Normalize().Scale(n)` where an existing hash must hold, and use `WithLength` in new code, where its smaller error is the reason to prefer it. Neither function's results change between releases.

Native costs on an Apple M-series laptop are 1.8 ns for `Dot`, 1.5 ns for `Cross`, 12 ns for `Length`, 27 ns for `Normalize`, and 8 ns for `Rotate`, and in WebAssembly 8, 7, 35, 78, and 41 ns.
| `AngleFromRadians(r)` | The nearest `Angle` to r radians, wrapped into one turn for any `Fine`. | Within half an `Angle` unit. |
| `a.FineRadians()` | The signed angle in radians, in [−π, π). | Half a unit. |

`FinePi`, `FineTwoPi`, and `FineHalfPi` are each rounded to the nearest unit, so `FineTwoPi` is one unit less than `2*FinePi`, and `Wrap(-FinePi, FinePi)` has a period of `2*FinePi`. The difference from 2π is 0.96 units. Native costs on an Apple M-series laptop are about 1.6 ns for `AngleFromRadians`, 1.2 ns for `FineRadians`, 0.7 ns for `Wrap`, 2.5 ns for `FineFromRatio`, 6.5 ns for `FineSinCos`, 15 ns for `FineHypot`, 19 ns for `Sqrt`, and 74 ns for `FineAtan2`.

An `Angle` sine has a resolution that a radian argument does not: one `Angle` unit is six units of a `Fine`, so `AngleFromRadians(r).Sin()` can be 3.6 units off, and `FineSinCos` removes that. `Angle.Sin` is not exactly odd: about 2 angles in 10,000 give a result one unit from the negation of the sine of the opposite angle, and fixing it would change results that exist, so use `FineSinCos` when a mirrored start must stay mirrored.

`Fine` has no `Log2`, `Exp`, or `Pow`. A quantity that needs one is better computed in a table, or in the drawing code with `math`.

### Random numbers

`engine/rng` is a small generator whose whole state is one number. The standard library's global random functions are seeded differently each run, and I found no promise in the documentation of its seeded generators that their streams stay the same from one Go release to the next. A replay or a save from last month has to replay today, so the simulation draws from `rng` instead. Seed a `Rand` with `rng.New`, draw with `IntN`, `Range`, `Num`, `Angle`, `Chance`, `Shuffle`, `Perm`, and `Pick`, and keep `State` in your saves and in the hash of your state, so that a replay that loses a draw is caught on the tick where it happens. `Perm(n)` returns a random permutation of 0 through n−1 and `PermInto(p)` fills a slice you own; both are the Fisher-Yates algorithm of `Shuffle` applied to the identity, from the top down, so the result for a seed is the same on every target. Give each system its own stream with `Split`, so that adding a draw in one place does not change the numbers in another. It is about as fast as the standard library's PCG, and it is not suitable for secrets.

### Math for drawing

`engine/gmath` is the other side of the line. It uses `float64` and the standard library, and it holds what drawing needs: `Vec2` and `Vec3`, `Affine` for moving, turning, and scaling in the plane, easing and curves, and color blending. `Point[S]` tags a position with the space it is in, `Ground`, `Projected`, or `Logical`, so that the compiler rejects a ground position where a screen position is wanted. `Isometric` and `Camera` convert between the spaces with `ProjectPoint`, `ToLogicalPoint`, and their inverses, and both turn into an `Affine` that composes with a rotation for a turned view. None of it belongs in the simulation, and the simulation packages do not import it.

### Drawing with transforms

The canvas applies an `Affine` to a group of drawing. To turn a sprite about its pivot, push a translation to where the pivot goes and the turn, then draw the sprite with its pivot at the origin:

```go
canvas.Push(gmath.Rotate(angle).Then(gmath.Translate(x, y)))
canvas.Image(frame.Source, -pivotX, -pivotY, w, h)
canvas.Pop()
```

A negative scale flips, and a group inside a group composes with the inner transform first. `Layer(n)` paints higher layers over lower ones whatever the call order.

A display can refresh faster than the game's 60 ticks a second. `canvas.Alpha()` is how far the frame is from the previous tick to the latest, from 0 to 1, so a scene that keeps its previous positions can draw `gmath.Lerp(previous, latest, canvas.Alpha())` and move smoothly at any rate. The picture then lags the simulation by one tick. A scene that does not call `Alpha` draws as it always did.

## What it costs

- **A second vocabulary.** `Angle` and `Fine` are not `float64`, and you convert at the edges. Authored data comes in through `FromFloat`, `FineFromFloat`, and `AngleFromDegrees`, and drawing goes out through `Float64` and `Radians`.
- **Speed, measured on an Apple M-series laptop:** `Angle.SinCos` takes about 4.2 ns, the same as `math.Sincos`. `Atan2` takes about 74 ns against about 4 ns for `math.Atan2`, because it uses an iteration and not a table. A thousand calls a tick cost about 0.07 ms. A game that turns tens of thousands of units a tick should profile it.
- **Accuracy.** Sine and cosine are within half a unit of a `Fine`, which is as close as a rounded result can be. The arctangent is within one unit of an `Angle`. Both are as good as the standard library's for any use in a game.

## When to use the standard library

The standard library is the right choice for anything that does not decide what happens:

- Drawing: camera shake, particles, a sword slash, interface animation, and the isometric projection. `Angle.Radians` and `Num.Float64` exist for this.
- Sound synthesis and mixing.
- The tools and the build steps.
- A game that has no replays, no saved games, no online play, and no second machine to agree with. It is free to use `math` everywhere, including in its own rules.

Goje's own simulation packages do not call `math.Sin`, `math.Cos`, `math.Atan2`, or their relatives, and a test in `engine/fixed` fails if one does. Presentation code is not covered by that test.

## If you are unsure

Ask what would go wrong if two machines got different bits. If the answer is "one frame would look slightly different", use `math`. If the answer is "a replay would stop matching" or "two players would see different matches", use `engine/fixed`.
