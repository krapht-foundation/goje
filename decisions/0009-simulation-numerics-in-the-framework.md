# ADR 0009: Put the numerics of mechanical simulations in the framework

**Status:** Accepted after three outside simulations. See the [registry](../gaps.md) entry G51.

## Context

The user asked for worked examples of three classic mechanical systems, built outside this repository with only the guides: an elastic pendulum, a double pendulum, and a double inverted pendulum on a cart balanced by a linear-quadratic regulator. All three ran natively and in the browser from the same code, replayed to the same state hash on both targets, and kept their energy within 1e-6 over a minute.

Each author wrote the same helpers in a package of their own, because `engine/fixed` offered them for `Num`, which has 8 fractional bits, and not for `Fine`, which has 32, and an integrator needs 32. The helpers were a square root, a hypotenuse, a fraction constructor, trigonometry on radians, an arctangent, an angle wrap, a fourth-order Runge-Kutta step, and a dense linear solver. Each author also drew discs from strips of rectangles, and the reports named a missing circle three times.

The user's intent is that Goje should make such mechanics easy to write.

## Decision

- **`engine/fixed` gains the `Fine` operations that a simulation needs:** `Fine.Sqrt`, `FineFromRatio`, `FineHypot`, `Fine.Wrap`, `FinePi`, `FineTwoPi`, `FineHalfPi`, `AngleFromRadians`, `Angle.FineRadians`, `FineSinCos`, and `FineAtan2`. All are integer-only, so their results are the same on every target, and the [specification](../specs/fine-math-v1.md) states the accuracy of each. No existing value changes.
- **A new package, `engine/ode`, holds `RK4` and `Solve`.** The step takes a derivative function over a slice of `Fine`, allocates nothing after construction, and handles autonomous systems, with time as one more state variable. The package is in the Preview tier, because its shape has been used by three games that one author wrote in one week, and a Stable package is a promise for good. The [specification](../specs/ode-v1.md) records the contract.
- **`engine.FillCircle` is a function, not a `Canvas` method.** A new method would break every implementer of a Stable interface.
- **A guide, [`docs/simulation.md`](../docs/simulation.md), shows how to write a mechanical system:** choosing the substeps by measuring the energy drift, writing the derivative, integrating, solving for accelerations, using radians, checking against a float64 reference in a test, hashing the state, and drawing.

## Not added

- **`Log2`, `Exp`, and `Pow` for `Fine`.** One game needed a logarithm for a plot axis. Each would need the cross-target accuracy test that the trigonometry has.
- **A ring buffer.** Three games wrote one for trails and charts, and the code is under forty lines. It is a presentation pattern. This is the case that [ADR 0007](0007-top-down-support-by-recipe.md) said to revisit when two games write the same helper, and the decision is to wait for a shape that more than trails and charts want.
- **Other integrators.** A symplectic or lower-order step is a few lines of a game's own derivative loop, and the reports gave no case that needed one.
- **A polyline or a stroked circle.** A game draws these with `Line` calls.
- **A change to `Angle.Sin` and `Angle.Cos`.** They are not exactly odd and even for about 2 angles in 10,000, because the table lookups for an angle and its negation round a near tie differently. Fixing that changes existing results, which the [stability guide](../docs/stability.md) counts as incompatible. `FineSinCos` is exactly odd and even by construction, and the `Sin` documentation says so.

## Consequences

- The three examples shrank by 200 lines each after they moved to the framework. Two kept their golden hashes only where their algorithm was already the same as the framework's. The double pendulum and the controller example changed their hashes, because the framework's trigonometry and half steps round differently and more accurately. Each says so where it pins the value.
- `engine/dynamics` still has private square-root and length helpers. They can use the new functions in a later change, and a change would have to leave every pinned dynamics hash as it is.
- `ode.Derivative` takes the derivative first and the state second, so swapped arguments compile. The documentation says so. A distinct type for the derivative would catch it, at the cost of an awkward signature.
- The examples are outside this repository. If a maintainer wants one in `examples/`, the elastic pendulum is the smallest.
