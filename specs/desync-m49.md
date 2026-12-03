# Desync tools, M49

**Status:** Proposed for M49. See [RFC 0049](../rfcs/0049-m49-desync-tools.md).

This extends the desync detection of the [lockstep contract](lockstep-m16.md#desync-detection) and the checkpoints of the [replay format](replay-v1.md). The error types and the checkpoint rules are unchanged. This document adds a way to name fields, a way to compare them, and a report that two players can compare.

## Scope and ownership

Goje owns the field interface, the dump and difference rules, the trace, the report format, and the comparison. The game owns which fields its state has, their names and order, how to rebuild its state from a snapshot and the recorded payloads, and when to offer a report.

## Fields

- `engine.Describer` is an optional `Scene` interface: `StateFields(visit func(path string, value uint64))`. It calls `visit` once for every piece of state that the game's `StateHash` covers, in a fixed order, and never changes the scene.
- A `path` is 1–64 bytes of ASCII from `a-z`, `0-9`, `_`, `.`, `[`, and `]`, such as `unit[7].health`. Paths are unique in one call. A signed value is passed as its 64-bit two's complement and a float as its bits.
- The same state gives the same paths, values, and order on every target. A walker may skip state that the hash skips, and a game documents which.
- A game's tests call `desync.CheckDescriber` over a scripted run: at every tick it compares the dump and the hash with those of every earlier checked tick, and fails when two states have equal hashes and different dumps, or different hashes and equal dumps. A different state with a colliding hash would be reported, and is not expected.

## Dumps and differences

- `desync.Capture(scene) (Dump, bool)` returns the fields of a scene, or false when it is not a `Describer`. A `Dump` holds `Paths []string` and `Values []uint64`, in visit order, and `Dump.Len()` is their count. At most 8,192 fields: a walker that visits more is an error.
- `desync.Diff(a, b Dump, limit int) ([]FieldDiff, bool)` returns the fields that differ, at most `limit`, and whether it stopped at the limit. It walks `a` in order and compares each path with the value that `b` has for it, then lists the paths that only `b` has, in `b`'s order. A `FieldDiff` has the `Path`, the two values, and which side lacks the field, if either.
- An equal dump gives an empty list.

## Traces

`desync.Trace(factory, rec, meta, from, to)` plays the recording with `replay.Play`, and returns for each tick in `[from, to]` the tick number, the scene's hash after that tick, and, when the scene is a `Describer`, its dump. It stops at the first playback error and returns what it has with the error. A game that rebuilds from a snapshot and payloads, such as the outpost, gives the same result through `desync.Window`, which takes a function `step(tick int) (hash uint64, dump Dump, err error)` for each tick of the window.

`desync.FirstDifference(a, b []uint64) int` returns the index of the first hash that differs, or −1. With hashes for every tick, it is the tick on which two runs parted.

## The report

A report is one UTF-8 JSON object of at most 4 MiB. Fields are required unless a rule says otherwise, in any order. Missing, unknown, duplicate, and null fields are invalid, as in the [project manifest](project-v1.md). Numbers are JSON integers, and every 64-bit value is a string of 1–16 lowercase hexadecimal digits.

```json
{
  "version": 1,
  "game": "outpost-online",
  "content": "00f3a2c4d5e6f708",
  "slot": 0,
  "platform": "darwin/arm64",
  "reason": { "tick": 1260, "local": "…", "remote": "…", "player": 1 },
  "checkpoints": [[1140, "…"], [1200, "…"], [1260, "…"]],
  "reproduced": true,
  "names": ["unit[0].x", "unit[0].y"],
  "window": [
    { "tick": 1201, "hash": "…", "fields": [[0, "…"], [1, "…"]] },
    { "tick": 1202, "hash": "…", "fields": [[0, "…"]] }
  ]
}
```

- `version` is the integer `1`. `game` is a [replay](replay-v1.md) game name, `content` the match content value, `slot` the player index 0 to 3, and `platform` the text `GOOS/GOARCH` of the build.
- `reason` is the desync error: the checkpoint `tick`, the `local` and `remote` hashes, and the `player` whose hash differs.
- `checkpoints` lists at most 32 pairs of a tick and its hash, in increasing tick order, that this player had when the desync was found. They include the desync checkpoint.
- `reproduced` says whether the re-simulation of the window reached the live hash at the desync tick. When it is false, `names` and `window` are empty.
- `names` lists at most 65,536 distinct paths in order of first appearance. A `window` holds at most 120 entries, for consecutive ticks in increasing order, the last being at most the desync tick. Each has the tick, the hash after the tick, and `fields`, pairs of a name index and a value. The first entry lists every field of its tick. Each later entry lists only the fields whose value changed or that did not exist on the tick before, and a field that stopped existing is listed with the value `"-"`.
- A reader rebuilds the dump of each tick from the first entry and the changes. It rejects an index that is not in `names`, a repeated index in one entry, a first entry that is empty, and a `"-"` for a field that does not exist.
- A report holds game state and inputs for a window of ticks. It holds no player name, address, or other identifier, and nothing in it is sent by Goje.

`desync.EncodeReport` and `desync.DecodeReport` write and read it. The encoder writes the fields in the order above, one window entry to a line, so that the same report gives the same bytes.

## Comparison

`desync.Compare(a, b Report, limit int) (Finding, error)`:

- It refuses reports of another version, game, or content, with a reason that names the difference. A and B are the two reports, and the report with the lower `slot` is A.
- If either has `reproduced` false, or an empty window, it returns a `Finding` with no tick and says why, and lists the first checkpoint on which the checkpoint hashes differ.
- Otherwise it finds the first tick in both windows on which the hashes differ and returns it with the first `limit` fields that differ at that tick, by `Diff` over the rebuilt dumps. If every hash in the common window agrees, the finding says so, and that the divergence is not in the window.
- A `Finding` also names the two platforms, so a divergence between `darwin/arm64` and `js/wasm` shows.

`cmd/desync [-limit N] A.json B.json` prints the finding as text, and exits with status 0 when it located a tick, 1 when it could not, and 2 for a usage error or an unreadable report.

## The outpost

- When an online match ends with a `*lockstep.DesyncError`, the session builds a report. It takes the saved snapshot of the last checkpoint before the desync tick, which it already keeps for rejoin, restores it into a scratch simulation, applies the recorded payloads of each later tick up to the desync tick, and hashes and dumps after each tick. It sets `reproduced` to whether the hash at the desync tick equals the live one.
- The outpost's walker covers the simulation's units, bolts, and counters, and the session's own state that its hash covers. It lists the simulation first.
- The end screen offers **Save report**. In the browser it downloads `outpost-desync-SLOT.json`. On desktop it writes the file to the game's settings directory and shows its path. A game that does not build one still shows the earlier text.
- A smoke build has a fault that changes one unit's health on one player's side at a given tick, as the simulation's own state, and so it is reproduced by re-simulation. The existing fault that changes only the compared hash stays as it is.

## Limits and errors

The limits are named above. A report that is too large is not written, and the end screen says so. Building a report costs one re-simulation of at most 60 ticks and runs once, when the match ends. A match without a desync pays nothing.

## Verification

- Unit tests of the rules above, as in the RFC. The consistency helper runs over a scripted skirmish and outpost match. A fuzz test reads arbitrary report bytes and rewrites what it reads.
- An in-memory test of two outpost players with the state fault: both end in a desync, both reports are located to the fault's tick and field by `Compare`.
- `make smoke-online` with the state fault: both players write reports, and `cmd/desync` names the tick and the field. The test runs natively and in Chromium.

## References

[RFC 0049](../rfcs/0049-m49-desync-tools.md), [lockstep](lockstep-m16.md), [replays](replay-v1.md), [match logs](match-log-v1.md), and [ADR 0005](../decisions/0005-keep-plain-structs-for-game-state.md).
