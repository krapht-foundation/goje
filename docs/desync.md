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

A game that also hashes and saves its state can write the walker, the hash, and the snapshot as one `Fields` method with [`engine/statefields`](state.md), which makes a forgotten field in one of them impossible. A path is 1–64 bytes of `a-z`, `0-9`, `_`, `.`, `[`, and `]`, and is unique in one call. Visit the state in a fixed order and never change the scene. Pass a signed value as its 64-bit two's complement and a float as its bits. The same state must give the same paths, values, and order on every target. A walker may skip state that the hash skips, and your game should document which. Put causes before effects, because the tools list differing fields in your order.

`desync.Capture(scene)` returns a `Dump` of the paths and values, and reports false for a scene that is not a `Describer`. It returns an error when a walker visits more than `desync.MaxFields` (8,192) fields, repeats a path, or passes a path that is not valid. `desync.Diff(a, b, limit)` lists the fields that differ between two dumps, including a field that only one has, and says whether it stopped at the limit.

`desync.Capture` and `desync.CheckDescriber` take an `engine.Scene`, because Goje finds the optional `Hasher` and `Describer` interfaces by asserting them on the scene that the runtime runs, and they are that assertion. A lockstep simulation usually is not a scene, because the scene around it owns the window, the menu, and the session, so it has narrower entry points that take only what they use:

```go
dump, err := desync.CaptureDescriber(&game.sim) // Any value with StateFields.

desync.CheckState(t, 600, func(tick int) desync.Described { // StateFields and StateHash.
	sim.Step(inputs[tick])
	return sim
})
```

`CaptureDescriber` returns the same errors as `Capture` and has no "not a describer" result, because the compiler checks it. Without them, the compiler stops a call to `Capture` with `*Sim does not implement engine.Scene`. A value that is an `engine.Scene` but has no `StateFields` is not an error: `Capture` reports false for it.

## Large state

A dump holds at most `desync.MaxFields` (8,192) fields, which bounds what a hostile report may make a reader allocate. State of thousands of cells fits by describing a slice as a packed run with `statefields.Bytes`, `Uint16s`, or `Int32s`, as the [state guide](state.md#grids-and-tables-packed-runs) shows: one field for each 8 bytes, so the limit is 64 KiB of cells and a floor of 2,016 cells is 252 fields. The words are named `cells.w1[12]`, `light.w2[3]`, and `deltas.w4[5]`, with the length as `cells.len`.

A difference in a word says that something in its 8 bytes changed. `FieldDiff.Location` turns it into where:

```go
diffs, _ := desync.Diff(a, b, 10)
for _, d := range diffs {
	if loc, ok := d.Location(); ok {
		fmt.Println(loc) // floor[3].cells: element 101 (byte offset 101, chunk 12)
	}
}
```

`Location` reports the run, the chunk, the byte offset in the run of the first byte that differs, and the element that holds it. It returns false for a field that is not a word of a packed run.

The offset counts the bytes of the slice as the game described it, so a slice that holds a binary form counts that form's header. The binary form of a `vision.Explored` starts with `vision.ExploredHeader` (2) bytes for the size, so offset 0 and 1 are the size and offset 2 is the first byte of cells. `explored.CellsAt(loc.Offset)` returns the first cell and the number of cells that the byte holds, or none for the header:

```go
if first, n := explored.CellsAt(loc.Offset); n > 0 {
	fmt.Printf("cells %d to %d differ\n", first, first+n-1) // Cell i is at x = i % width, y = i / width.
}
```

## Check the walker against the hash

A walker that forgets a field that the hash covers hides the desync it is meant to find. Call `desync.CheckDescriber` from a test over a scripted run:

```go
desync.CheckDescriber(t, 600, func(tick int) engine.Scene {
	step(game, tick) // advance your scripted run to this tick
	return game
})
```

At every tick it compares the dump and the hash with those of every earlier tick, and fails the test when two states have equal hashes and different dumps, or different hashes and equal dumps. `desync.CheckState` is the same check for a simulation that is not a scene. It finds only what your script changes, so make the script exercise every kind of state.

The [Example of `CheckState`](../engine/desync/example_test.go) shows a walker that omits a field of the hash and the failure message, and the Example of `FirstDifference` in the same file traces a refactored scene and finds the tick of its bug.

## Trace a recording or a window

`desync.Trace(factory, rec, meta, from, to)` plays a [recording](replays.md) with `replay.Play` and returns, for each tick from `from` to `to`, the tick, the scene's hash after it, and its dump. It stops at the first playback error and returns what it has with the error. Trace follows the scene that the factory made first, so a recording that replaces its scene is traced only until then. With one hash for every tick, `desync.FirstDifference(a, b)` gives the index of the first hash that differs between two runs, which is the tick on which they parted.

A game that rebuilds its state from a snapshot and recorded payloads uses `desync.Window(from, to, step)` instead. It calls your `step(tick)` for each tick and collects the hash and dump that it returns.

## The report

A game that ends a match in a desync can write a report: one JSON file of at most 4 MiB. Build the window with `desync.NewWindow(states)`, which turns consecutive `TickState` values into the names and window entries of the report, fill in a `desync.Report`, and write it with `desync.EncodeReport`. `desync.DecodeReport` reads one and rejects anything that breaks the format.

A report holds the game name and content value, the player's slot, the platform as `GOOS/GOARCH`, the desync error, up to 32 recent checkpoints, whether the re-simulation was reproduced, and a window of at most 120 ticks. The window lists every field of its first tick, and for each later tick only the fields that changed or are new, with the value `"-"` for a field that stopped existing. Every 64-bit value is a lowercase hexadecimal string. The encoder writes the same bytes for the same report, one window entry to a line.

The window must end at the desync tick or before it. `EncodeReport` refuses a report whose last window tick is later than `Reason.Tick`, with `window ends at tick 26, after the desync tick 20: drop the states after Reason.Tick (a lockstep.DesyncError's Tick) before NewWindow`. The refusal is easy to meet in a real match and hard to meet in a test. The peer that is ahead keeps stepping while the other player's hash is on its way, so it learns of the desync up to `Delay` ticks after the checkpoint at which it happened, and its record of recent states reaches past that tick. Cut the record at the tick that the error names before building the window:

```go
var d *lockstep.DesyncError
if errors.As(err, &d) {
	for len(states) > 0 && states[len(states)-1].Tick > int(d.Tick) {
		states = states[:len(states)-1]
	}
	names, window, err := desync.NewWindow(states)
	if err != nil {
		return err
	}
	report.Reason = desync.Reason{Tick: int(d.Tick), Local: d.Local, Remote: d.Remote, Player: d.Player}
	report.Names, report.Window = names, window
}
```

A two-peer test over `lockstep.NewMemoryNet` with `Delay` 6, `HashInterval` 10, a latency of four polls, and one peer that stepped faster than the other reproduced the refusal at tick 26 for a desync at tick 20, and the same record cut at tick 20 encoded. A test whose peers advance in turn may never step past the desync tick, so give it a latency of several polls and a faster peer. Keep `Delay` more states than the window you want, because the ticks after the desync tick are cut, and record a state only for a tick that ended in `Done`.

A report holds game state and inputs for a window of ticks. It holds no player name, address, or other identifier, and Goje never sends one. Your game should offer to save it and leave the decision of who receives it to the player.

### The re-simulation limit

The window is built after the desync, by restoring the snapshot of the last agreed checkpoint and applying the recorded inputs of each later tick, so the match costs nothing until it ends in a desync. This reproduces a divergence only when it is a function of the snapshot and the inputs. When the re-simulated hash at the desync tick differs from the live one, for example because the cause is state outside the snapshot, set `Reproduced` to false and leave the names and the window empty. The report still holds the checkpoints and the reason, and the comparison says that it cannot locate a tick.

## Replay the log of the desynced player

A [match log](online.md#fill-in-the-match-log-header) holds the payloads of every tick and the hash that its recorder was given at each checkpoint, that is at every 60th tick and at the last tick. A player who diverged recorded the hash of the diverged state. An offline replay of that log through a clean simulation applies the same payloads and reaches the other player's state, so it fails at the first checkpoint after the divergence: the next multiple of 60 or the last tick of the log, whichever comes first. The log of the other player replays without error.

The error says that the state this player computed live differs from the state that its own recorded payloads produce. It places the divergence between that checkpoint and the one before it. It does not name a field. In a two-peer test where one peer changed its own state at tick 70 and the match ended in a desync at tick 90, the replay of that peer's log failed with the game's own message `replay diverged at tick 90: log e88b84280cf5d8ff, replay c990bd1f02068ede`, and the replay hash was the hash that the other peer reported. When the divergence came after the last regular checkpoint and lockstep did not notice it, the same failure appeared at the last tick.

A passing replay shows only that the live state was a function of the recorded payloads and the code that replays them. It does not show that the two players agreed: a player that applied different payloads, or a game build with other rules, replays its own log without error. For that, compare the two reports with `cmd/desync`.

## Compare two reports

```sh
go run ./cmd/desync [-limit N] A.json B.json
```

The command prints where the two games first differ: the tick, the platforms of both players, the first differing checkpoint, and the first `N` fields (8 by default) that differ at that tick, with each value in hexadecimal. The report of the lower slot is A. It exits with status 0 when it located a tick, 1 when it could not, such as when a report was not reproduced or every hash in the common window agrees, and 2 for a usage error, an unreadable report, or reports of another version, game, or content. Programs can call `desync.Compare(a, b, limit)` for the same `Finding`.

The same command compares two traces of one scripted run, which `enginetest.Trace` records on two targets or in two versions of a game: `go run ./cmd/desync -trace A.txt B.txt` prints the first tick and the first field that differ, and exits with 0 when they differ, 1 when they are equal, and 2 when a file is not a trace. Add `-check` to exit like `diff` (0 equal, 1 different, 2 error) in a `make` target, and `-skip calls,draw` to leave fields out of the comparison. A trace that keeps only the ticks on which something changed, which `Trace.Changes` records, compares with a full trace. The [testing guide](testing.md#compare-two-versions-tick-by-tick) shows how to record one.
