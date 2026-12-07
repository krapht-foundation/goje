# Goje ODE integration and linear solves, version 1

This document is the contract of the `engine/ode` package: a fixed-step integrator for systems of ordinary differential equations and a dense linear solver, both on `fixed.Fine`. The [simulation guide](../docs/simulation.md) shows how to use them. The numbers they rely on are in [Fine mathematics, version 1](fine-math-v1.md). The package is Preview in [the stability tiers](../docs/stability.md).

## Scope and ownership

Goje owns the arithmetic: one scheme, one rounding rule, and the same bits on every desktop and browser target. The game owns the equations, the step, the number of substeps, the state, and what the state means. The package has one integrator, the classic fourth-order Runge-Kutta method, and one solver. It has no adaptive step, no other scheme such as RK2 or Verlet, no generic fixed-size version of RK4, no matrix type, and no ring buffer.

## Integration

- The state is a `[]fixed.Fine` of n elements, and `NewRK4(n)` makes an integrator that owns five scratch slices of n. `Step` allocates nothing.
- A `Derivative` fills `dy` from `y` and from nothing else, writes every element, does not change `y`, and does not keep either slice. The system is autonomous. A time dependence is one more state element with derivative `FineOne`.
- `Step(f, y, h)` computes `k1 = f(y)`, `k2 = f(y + h×k1÷2)`, `k3 = f(y + h×k2÷2)`, `k4 = f(y + h×k3)` and sets `y ← y + h×(k1 + 2×k2 + 2×k3 + k4)÷6`, in place.
- Every product is `Fine.Mul` and every division is `Fine.Div`, so each rounds to the nearest unit with ties away from zero and saturates. The half steps are `Mul` and then a halving that also rounds ties away from zero. The final update multiplies the weighted sum by `h` before it divides by six. A mirrored state, with every element negated, therefore gives the exactly mirrored result for a derivative that is odd.
- A negative `h` integrates backward. A state that leaves the `Fine` range sticks at the limit.
- The order of the evaluations, and so of the roundings, is the one above. A change to it changes results and is a change to this version.
- `Step` panics when `len(y)` is not n, which is a programming error.

## Linear solve

`Solve(a, b, n)` solves A×x = b for the n×n matrix `a`, row-major, and the right side `b`. Both are overwritten and the solution is left in `b`. The column's pivot is the entry of the largest magnitude at or below the diagonal, the first one when there is a tie. A pivot of exactly zero returns false, and `a` and `b` are then unspecified. Each factor is `Div`, each update is `Sub` of a `Mul`, and the back substitution is a `Sub` of products followed by `Div`, so a huge right side or a tiny pivot saturates and never panics. It panics, as `Step` does, when the sizes are wrong. It allocates nothing.

## Verification

The package's tests pin, on every target, the order of convergence of RK4 (a ratio of 14 to 18 per halving of `h`), the exact mirror symmetry, the energy of a pendulum, an elastic pendulum and a double pendulum against a bound and against `float64`, the solution of known and random systems, the singular case, saturation, the absence of allocation, and a hash of a seeded run. The hash is checked natively, on linux/amd64, and in WebAssembly.
