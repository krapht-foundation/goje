# RFC 0049: M49 — Desync tools

**Status:** Implemented. See [Results](#results). The behavior and the report format are in [the desync specification](../specs/desync-m49.md).

## Problem and goal

[Lockstep](../specs/lockstep-m16.md) detects a desync: each player sends a state hash every 60 ticks, and a difference ends the match with a `*lockstep.DesyncError` that names a checkpoint tick and two hashes. That is all it says. The tick is a multiple of 60 and not the tick on which the copies parted, and a 64-bit hash cannot say which unit or which field differs. A developer who receives "desync at tick 1,260" has to guess, add logging, and ask the players to play again. [`replay.Play`](../specs/replay-v1.md) has the same limit: its `DivergenceError` names a checkpoint.

The goal is that an injected divergence is located to the tick on which it happened and to the first field that differs, from files that the two players can save and send, without a second match.

## What the milestone adds

- **A field walker.** A scene can implement `engine.Describer`, which visits every piece of its state as a named 64-bit value, in a fixed order. The skirmish and the outpost session implement it.
- **Dumps and differences.** `desync.Capture` records the fields of a scene, and `desync.Diff` lists the fields that differ between two dumps, in order, including a field that only one has.
- **Traces.** `desync.Trace` plays a recording or a match window and records the hash after every tick, and optionally a dump. A hash for every tick replaces the bisecting that the roadmap names: a hash costs less than a search, and it finds the first tick directly.
- **A report.** A diagnostic report is one JSON file that a player can save and send. It holds the game's identity, the platform, the desync error, the recent checkpoints, and a window of the last 60 ticks before the desync with a hash and the changed fields of every tick.
- **A comparison.** `desync.Compare` reads two reports, finds the first tick on which their hashes differ, and names the first fields that differ on that tick. `cmd/desync` runs it from a command line and needs no game code.
- **The outpost on it.** When an online match ends in a desync, the outpost writes its report from the snapshot that it keeps for the last agreed checkpoint and the payloads since, and offers it for download or saves it.

## Decisions

| Decision | Direction | Consequence |
| --- | --- | --- |
| Fields are named by the game | A scene lists its own state through `engine.Describer`, as it already writes its own hash and snapshot ([ADR 0005](../decisions/0005-keep-plain-structs-for-game-state.md)). | No reflection and no change to how games keep state. Each game writes a walker, which is shorter than its snapshot code. |
| A walker must agree with the hash | A test helper plays a scripted run and requires that two states have equal dumps if and only if they have equal hashes. | A field that the hash covers and the walker forgets is found by the test, and a walker that reports a field the hash ignores is too. |
| A hash for every tick, not a search | The tools hash every tick of a window and compare lists. | Linear and exact. A bisect would run the match many times and could not find a tick without a reference run. |
| The window is re-simulated | The report is built after the desync, by restoring the snapshot of the last agreed checkpoint and re-running at most 60 ticks of recorded payloads, with a hash and a dump for each. The game keeps nothing new while it plays. | A match pays nothing until it ends in a desync. The cost is that a divergence must be a function of the snapshot and the payloads. |
| What re-simulation cannot reproduce | The report says whether the re-simulated hash at the desync tick equals the live one. If it does not, the report has the checkpoints and the reason and no window, and `Compare` says that the tick could not be located. | A nondeterminism that depends on something outside the snapshot, such as map order, is reported as such and is not guessed at. |
| JSON with changed fields only | The report lists the full fields of the first tick of its window and, for each later tick, only the fields that changed. Values are hexadecimal strings. | A readable file that a player can open, and about tens of kilobytes. 64-bit values do not fit a JSON number. |
| Explicit consent | The game saves or offers a report on the end screen, and never sends one. | A report holds game state and a window of inputs, so the player decides who gets it. |
| One tool, no game code | `cmd/desync A B` works on two reports. A game-specific tool is not needed to name a field. | A developer needs only the two files. |

## Plan

1. [`specs/desync-m49.md`](../specs/desync-m49.md): the interface, the dump and difference rules, the report format, the comparison, and the limits.
2. `engine`: `Describer`. `engine/desync`: `Capture`, `Diff`, `Trace`, the report codec, `Compare`, and the consistency helper, with tests and a fuzz test of the report reader.
3. The skirmish's and the outpost session's walkers, with the consistency test over a scripted match.
4. The outpost's online end: build and offer the report.
5. `cmd/desync`, and a development fault that changes the simulation's state, not its hash.
6. `docs/online.md` and `docs/desync.md`, the ROADMAP, and the registry.

## Evidence required

- **Fields.** The walker's paths are unique and ordered the same for the same state. The consistency test passes over a scripted skirmish and outpost run. `Diff` is tested on equal dumps, one changed value, a field only one side has, a different length, and many differences, where it stops at its limit and says so.
- **Trace.** The trace of a recording has one hash per tick and equals the checkpoint hashes at the checkpoints. Two runs of one game with a deterministic fault from a tick `T` first differ at `T`.
- **Report.** The codec round trips byte for byte, and each rejection is tested: a bad version, a duplicate or unknown field, a window that is too long or has a gap, a name that is malformed or repeated, a value that is not a 64-bit hexadecimal string, a delta for an unknown name, and a file over the limit. A fuzz test reads arbitrary input without a panic and rewrites what it reads to a report that reads the same.
- **Comparison.** Two reports of runs that differ from tick `T` are located to `T` and to the first differing field. Two equal reports are reported as equal, reports of other games or contents are refused, and a report that was not reproduced is reported as not locatable.
- **Online.** Two outposts play a match with a fault that changes one unit's state on one side at a chosen tick. Both end in a desync, both write a report, and `cmd/desync` names that tick and that field. The in-memory test and the existing browser and native smokes of an injected divergence cover the match, and a new smoke covers the reports.
- Every M1 to M48 test and pinned hash is unchanged, including the outpost's and skirmish's, and a match with no desync pays no cost.

## Results

- `engine.Describer` and package `engine/desync` have the dump, `Diff`, `Trace`, `Window`, the report codec, `Compare`, and `CheckDescriber`, and `cmd/desync` compares two reports. The report reader has a fuzz test.
- The skirmish and the outpost session have walkers. `CheckDescriber` passed over a scripted outpost run and three scripted skirmish runs, one with vision and one versus with tactics, and found no field that the hash covers and the walker misses, or the reverse.
- The simulation's hash includes a digest of its whole history, so it is not a function of the current fields. The walkers list the digest last, so the first field that differs on the tick of a divergence is the state that changed.
- An in-memory test of two outposts with a state fault at tick 100 ends both in a desync. Both reports are reproduced, and `Compare` locates tick 100 and a unit's `hp`. A missing snapshot gives a report that is not located, and a match with no desync builds nothing.
- `make smoke-online` has a `--state-fault` run on the native host and in Chromium. Both players save a report, and `cmd/desync` names tick 100 and `unit[1].hp`.

## Not checked

- The browser download of the report is checked only by the Chromium smoke, and no unit test runs it.
- Only the outpost builds a report. A desync whose cause is outside the snapshot is reported as not reproduced, by design.
- The walkers were checked over scripted runs only, so a field that no script changes could still be missed.

## Risks and open questions

- **Re-simulation may not reproduce.** A desync whose cause is outside the snapshot is not located to a tick. The report says so, and what it does hold, the checkpoints, still helps.
- **Walkers can drift from the hash.** The consistency test catches a missed field on the scripted run only. A field that no script changes can still be missed. The risk is the same as for the snapshot code, and is gap [G31](../gaps.md) in spirit.
- **A window of 60 ticks.** A desync is detected within a few ticks of its checkpoint, so the cause is in the window of the last agreed checkpoint. A hash comparison that is delayed for longer is not covered.
- **The first field is not always the cause.** A change in one field can change many on the same tick. The report lists several, and the order is the game's walker order, which a game can choose to put causes before effects.
- **Reports hold game state.** A report is saved by the player. It includes no names, addresses, or identifiers, and the specification says so.

## Out of scope

- Rollback and resynchronization, which are [M50](../ROADMAP.md), and a repair of a diverged match.
- Sending a report to a server, a hosted collector, or an upload form.
- Walkers for games other than the skirmish and the outpost, and a walker generated from a struct.
- Comparing snapshots across game versions, and a graphical viewer.
- Detecting a desync earlier than the next checkpoint.
