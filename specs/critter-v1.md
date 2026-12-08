# Goje critters, version 1

This document is the contract of the `engine/critter` package: a table-driven state machine for animals and other ambient characters, whose states last a random number of ticks and move to a successor chosen by weight. The [creatures guide](../docs/creatures.md) shows how to use it. The package is Preview in [the stability tiers](../docs/stability.md).

## Scope and ownership

Goje owns the draws and the choice of the next state. The game owns what each state means, the position, the senses, and every override of the table. The package has no position, no clock, no pathfinding, and no nested states. It imports `engine/rng` and the standard library, and uses no float.

## The table

- A `Table` has one `Rule` for each state, indexed by the state number, which is a `uint8`. It has from 1 to `MaxStates` (256) rules.
- A `Rule` has `Min` and `Max`, the fewest and most ticks the state lasts, with `1 <= Min <= Max < 2³¹−1`, and a list `Next` of `Choice` values, each a successor state `To` and a weight `Weight` from 0 to 65,535.
- `Validate` returns an error that wraps `ErrTable` and names the state when a table has no rules or more than `MaxStates`, a duration outside the range above, or a successor that is not a state. The weights of a rule have no further limit, and a rule with no positive weight, or no choice, stays in its state.
- `Enter` and `Step` panic on a table that is not valid, which is a programming error. A table that was read from data is validated first.

## The machine

A `Machine` is `State` and `Left`, the ticks left, as plain data for a game's hash and snapshot.

- `Enter(t, s, r)` sets the state to `s` and draws `Left` as `r.Range(Min, Max+1)`. It draws once.
- `Step(t, r)` computes `Left − 1`. When the result is above 0 it stores it, draws nothing, and returns false. Otherwise it adds the weights of `Next`, and when the sum is above 0 it draws `r.IntN(sum)` and walks `Next` in order, subtracting each weight, to the first choice for which the result is negative. It then calls `Enter` with that state, or with the current state when the sum is 0, and returns whether the state changed. A choice of weight 0 is never taken, and a choice that leads to the current state redraws the duration and returns false.
- A zero `Machine` has no ticks left, so its first `Step` picks a successor. A game starts a machine with `Enter`.
- `Check(t)` returns an error that wraps `ErrState` for a machine whose state is outside the table or whose `Left` is below 1 or above the state's `Max`. A machine that `Enter` and `Step` produced always passes, so a failure is a damaged save. Game code calls `Step` only on a machine that passed.

The order of the draws is part of this version: one `IntN` when the sum of weights is positive, then one `Range`. A change to it changes every replay.

## Determinism

Every number comes from the `engine/rng` generator that the caller passes. Two machines with the same table, the same state, and generators in the same state follow the same states for ever. The game keeps the generator's state in its own hash and snapshot. `Step` allocates nothing.

## Verification

The package's tests pin the validation of tables of 0, 1, 256, and 257 states and of every bad rule, the refusal of damaged machines, the range of every duration, the proportions of weights of 3 to 1 to 0, that a rule with only zero weights stays and still redraws every duration from `Min` through `Max`, the absence of allocation, and a hash of a seeded run of 5,000 ticks. The hash is checked natively, on linux/amd64, and in WebAssembly.
