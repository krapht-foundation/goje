# RFC 0027: M26 — Deterministic random numbers

**Status:** Implemented. See [Results](#results).

## Problem and goal

A game that spawns enemies in random places, rolls damage, or scatters loot needs random numbers, and a game that replays, saves, or plays online needs the same numbers on every machine and in every run. Goje has no generator for the simulation. The games avoid randomness and script their waves instead, which is why Hero's waves are fixed. The standard library does not fill the gap. The global functions of `math/rand` and `math/rand/v2` are seeded randomly. Their seeded sources give repeatable streams today, but I found no promise in their documentation that the stream of their derived methods stays the same from one Go release to the next, and a replay saved by one release of a game must replay under the next.

M26 gives the simulation a small generator whose whole state is one number. Its outcome is `engine/rng`, with the draws a game needs, a state that goes into saves and state hashes, and a test that keeps the standard library's generators out of the simulation packages.

## Decisions

| Decision | Direction | Consequence |
| --- | --- | --- |
| Algorithm | PCG-XSH-RR with 64 bits of state and a fixed stream, seeded the standard way: step, add the seed, step. | Integer arithmetic only, so every target draws the same numbers. It is about twice as fast as the standard library's PCG in a measurement below, and its quality is well studied. It is not meant for secrets. |
| State | One `uint64`, readable with `State` and restorable with `FromState`. | A save holds one number, and a game folds it into the hash of its state, so a replay that has lost a draw is caught on the tick where it happens. |
| Value type | `Rand` is a small value with pointer-receiver methods. | Copying forks a stream, and a pointer or a struct field shares one. |
| Unbiased ranges | Multiply a draw by the range and keep the high word, and redraw the few draws that would favor some results (Lemire's method). | `IntN`, `Range`, and `Num` have no modulo bias. A test builds a range where the bias would double the odds of a third of the results. |
| Independent streams | `Split` seeds a new generator from the next two draws. | A system with its own stream, such as loot, does not shift when another system draws more or fewer numbers. |
| Bad arguments | `IntN`, `Range`, `Chance`, and `Pick` give a defined result for an empty range or a nonpositive size, without drawing: 0, `low`, false, and the zero value. | The project's lint forbids panics, and `fixed` already defines every result, as `Div` by zero and `Clamp` with swapped ends do. The cost is that a mistake in the caller gets a quiet result and not a crash. |
| Package | A new `engine/rng`, which imports `engine/fixed` for `Num` and `Angle`. | The generator is not arithmetic, but it returns the same types. |

## What is implemented

- `New`, `FromState`, `State`, `Uint32`, and `Uint64`.
- `IntN`, `Range` (a half-open range, correct even when its span does not fit in an `int`), `Num` (every 1/256 unit is one outcome), and `Angle`.
- `Bool`, `Chance(num, den)`, `Shuffle` (Fisher-Yates, in the style of the standard library), the generic `Pick`, and `Split`.
- A test that fails when a simulation package, including `engine/rng`, imports `math/rand`, `math/rand/v2`, or `crypto/rand`. It extends the test that already keeps the standard library's trigonometry out of those packages.

## Results

- The distribution tests pass: faces of a die, the thirds of a range of 3×2³⁰, the orders of a three-item shuffle, the quadrants of an angle, and `Chance` and `Bool`. The seeds are fixed, so the checks are repeatable.
- A toy simulation that spends random numbers on every tick replays to the same hash from its seed and inputs, and a different seed or a shorter run changes the hash.
- Restoring `State` in the middle of a stream continues it exactly.
- A hash over 20,000 rounds of mixed draws is pinned in a test, and the first four draws of seed 42 are pinned as well. They are the same natively and as WebAssembly.
- Speed, measured with `go test -bench` on an Apple M-series laptop: `Uint32` takes about 1.8 ns, `IntN` about 1.8 ns, and the standard library's PCG `Uint32` about 3.5 ns.
- No game uses `rng` yet, and Hero's waves stay scripted. A game that adds randomness has to put `State` into the hash of its state and into its saves, and the documentation says so.
- Unchecked: Windows and Linux hardware. The generator uses only integer operations, so a difference would be a compiler fault.

## Out of scope

Noise for procedural levels, distributions other than uniform (such as a bell curve), cryptographic randomness, and adding randomness to a game.
