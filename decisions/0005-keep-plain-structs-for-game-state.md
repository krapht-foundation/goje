# ADR 0005: Keep game state in plain structs

**Status:** Accepted for M39. See the [roadmap](../ROADMAP.md) for the milestone.

## Context

M39 asks whether Goje should own an entity and component store: stable IDs, storage that hashes and snapshots without per-game code, and queries. The roadmap sets the bar at a measured comparison on the skirmish and Hero, and a rewrite of one of them only if the answer is yes.

Three games hold simulation state today, and each keeps it in plain structs:

- The skirmish keeps `[]Unit` and `[]Bolt` with a `map[uint64]int` from ID to index, and writes its own snapshot in `examples/skirmish/snapshot.go`, 522 lines with its restore checks.
- Hero's arena keeps one `Hero` and an `[]Enemy` with IDs, and folds its state into a trace hash by hand. Hero has no snapshot.
- The outpost session writes its own snapshot and state hash around the skirmish's.

A slice with a stable ID and an index map is already what a minimal entity store provides. The skirmish and Hero also need different fields for each kind of thing: a unit has a route and an order, a bolt has a flight, an enemy has a stun and a push. A store of components would still need a hand-written encoder for every component, so it would move the per-field code, not remove it.

## Measurements

Native, darwin/arm64, a 128 against 128 battle on a 64 × 64 board, after 200 warm-up ticks, with `go test -bench` on a temporary benchmark that was not kept:

| Measure | Result |
| --- | --- |
| `Sim.Step` | 1.00 ms, no allocations |
| `Sim.Snapshot` | 9.2 µs, 76,736 bytes, 7 allocations, under 1% of a step |
| `Sim.Restore` | 91 µs, run once per load, not per tick |
| Walk over 256 units reading position, health, and alive, with `[]Unit` | 139 ns |
| The same walk over separate arrays per field | 181 ns |

A profile of the step shows its time in spatial queries (`Bodies.each`, and `nearest`, which is 23% of the samples) and routing. Looking units up by ID is 2% (`mapaccess2_fast64`). Storage layout is not what the step pays for, and the separate-array layout the component model would use was slower here, since the walk touches several fields of one unit together.

## Decision

Do not build an entity and component store. Games keep plain structs, a slice per kind of thing, and an ID index where they need one. No game is rewritten.

## Consequences

- M41 to M43 share the state model the games already have: plain structs with stable IDs, hashed and snapshotted by the game, with `engine.Hasher` and `engine.Snapshotter`.
- Each game still writes its own snapshot and hash code. That code is where the duplication is, and the part worth sharing is small: little-endian append helpers and a bounds-checked reader, which `examples/skirmish`, `engine/dynamics`, and `engine/replay` each define for themselves, and a multiplicative hash step that Hero and the skirmish each define. That is [gap G31](../gaps.md), not an entity model.
- A game that wants one anyway, for example for a data-driven editor of unit definitions, opens a new milestone with its own RFC and a game that needs it.
