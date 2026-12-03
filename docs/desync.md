# Find a desync

When two players of a [lockstep match](online.md) compute different state hashes, the match ends with a `*lockstep.DesyncError` that names a checkpoint tick and two hashes. That tells you that the games parted, not on which tick or in which field. The `engine/desync` package and the `cmd/desync` tool narrow it down to the tick and the first fields that differ, from two files that the players can save and send to you.

## Name your state with a Describer

A scene that implements `engine.Describer` lists every piece of state that its `StateHash` covers, as named 64-bit values:

```go
func (s *Scene) StateFields(visit func(path string, value uint64)) {
	visit("tick", uint64(s.tick))
	for i := range s.units {
		u := &s.units[i]
		visit(fmt.Sprintf("unit[%d].health", i), uint64(u.health))
	}
}
```

A path is 1–64 bytes of `a-z`, `0-9`, `_`, `.`, `[`, and `]`, and is unique in one call. Visit the state in a fixed order and never change the scene. Pass a signed value as its 64-bit two's complement and a float as its bits. The same state must give the same paths, values, and order on every target. A walker may skip state that the hash skips, and your game should document which. Put causes before effects, because the tools list differing fields in your order.

`desync.Capture(scene)` returns a `Dump` of the paths and values, and reports false for a scene that is not a `Describer`. It returns an error when a walker visits more than `desync.MaxFields` (8,192) fields, repeats a path, or passes a path that is not valid. `desync.Diff(a, b, limit)` lists the fields that differ between two dumps, including a field that only one has, and says whether it stopped at the limit.

## Check the walker against the hash

A walker that forgets a field that the hash covers hides the desync it is meant to find. Call `desync.CheckDescriber` from a test over a scripted run:

```go
desync.CheckDescriber(t, 600, func(tick int) engine.Scene {
	step(game, tick) // advance your scripted run to this tick
	return game
})
```

At every tick it compares the dump and the hash with those of every earlier tick, and fails the test when two states have equal hashes and different dumps, or different hashes and equal dumps. It finds only what your script changes, so make the script exercise every kind of state.

## Trace a recording or a window

`desync.Trace(factory, rec, meta, from, to)` plays a [recording](replays.md) with `replay.Play` and returns, for each tick from `from` to `to`, the tick, the scene's hash after it, and its dump. It stops at the first playback error and returns what it has with the error. Trace follows the scene that the factory made first, so a recording that replaces its scene is traced only until then. With one hash for every tick, `desync.FirstDifference(a, b)` gives the index of the first hash that differs between two runs, which is the tick on which they parted.

A game that rebuilds its state from a snapshot and recorded payloads uses `desync.Window(from, to, step)` instead. It calls your `step(tick)` for each tick and collects the hash and dump that it returns.

## The report

A game that ends a match in a desync can write a report: one JSON file of at most 4 MiB. Build the window with `desync.NewWindow(states)`, which turns consecutive `TickState` values into the names and window entries of the report, fill in a `desync.Report`, and write it with `desync.EncodeReport`. `desync.DecodeReport` reads one and rejects anything that breaks the format.

A report holds the game name and content value, the player's slot, the platform as `GOOS/GOARCH`, the desync error, up to 32 recent checkpoints, whether the re-simulation was reproduced, and a window of at most 120 ticks. The window lists every field of its first tick, and for each later tick only the fields that changed or are new, with the value `"-"` for a field that stopped existing. Every 64-bit value is a lowercase hexadecimal string. The encoder writes the same bytes for the same report, one window entry to a line.

A report holds game state and inputs for a window of ticks. It holds no player name, address, or other identifier, and Goje never sends one. Your game should offer to save it and leave the decision of who receives it to the player.

### The re-simulation limit

The window is built after the desync, by restoring the snapshot of the last agreed checkpoint and applying the recorded inputs of each later tick, so the match costs nothing until it ends in a desync. This reproduces a divergence only when it is a function of the snapshot and the inputs. When the re-simulated hash at the desync tick differs from the live one, for example because the cause is state outside the snapshot, set `Reproduced` to false and leave the names and the window empty. The report still holds the checkpoints and the reason, and the comparison says that it cannot locate a tick.

## Compare two reports

```sh
go run ./cmd/desync [-limit N] A.json B.json
```

The command prints where the two games first differ: the tick, the platforms of both players, the first differing checkpoint, and the first `N` fields (8 by default) that differ at that tick, with each value in hexadecimal. The report of the lower slot is A. It exits with status 0 when it located a tick, 1 when it could not, such as when a report was not reproduced or every hash in the common window agrees, and 2 for a usage error, an unreadable report, or reports of another version, game, or content. Programs can call `desync.Compare(a, b, limit)` for the same `Finding`.
