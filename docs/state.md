# Describe your state once

A game that checks replays, plays online, and saves needs its state in four forms: a hash for the checkpoints, a field list for [desync reports](desync.md), a snapshot for the [save](replays.md#save-and-load), and the code that reads the snapshot back. Written by hand, they drift. A field that is saved but not hashed hides a desync, and a field that is hashed but not saved makes a loaded game diverge from the one that was saved. [`engine/statefields`](../specs/statefields-v1.md) removes the drift: the game writes one method, `Fields`, and the package runs it as the hash, the field list, the writer, and the reader. The package is Preview in [the stability tiers](stability.md).

## Write `Fields`

```go
type Plot struct {
	Crop uint8
	Days int16
	Wet  bool
}

type Sim struct {
	Rand    rng.Rand
	Gold    int32
	Plots   []Plot
	Weather uint8 // Added in version 2.
}

const MaxPlots = 64

func (s *Sim) Fields(v *statefields.Visitor) {
	seed := s.Rand.State()
	statefields.Int(v, "rng", &seed)
	s.Rand = rng.FromState(seed)
	statefields.Int(v, "gold", &s.Gold)
	n := statefields.Len(v, "plots", len(s.Plots), MaxPlots)
	if len(s.Plots) != n { // Only a reader changes the length.
		s.Plots = make([]Plot, n)
	}
	for i := range s.Plots {
		p := &s.Plots[i]
		v.Enter("plot", i)
		statefields.Int(v, "crop", &p.Crop)
		statefields.Int(v, "days", &p.Days)
		statefields.Bool(v, "wet", &p.Wet)
		v.Leave()
	}
	if v.Since(2) {
		statefields.Int(v, "weather", &s.Weather)
	}
}
```

`Int` takes a pointer to any integer type, `Bool` a pointer to a bool, and `Enter` and `Leave` open and close a group, such as one element of a slice, which names its fields `plot[3].days`. The random generator's state is a `uint64`, so it is a field like any other, and a game that draws random numbers must have it here, as the [replay guide](replays.md#make-a-scene-replayable) says. Visit the fields in the same order on every call, and put causes before effects, because a desync report lists differing fields in your order.

## Connect it to the scene

Four one-line methods give the scene the optional interfaces `engine.Hasher`, `engine.Describer`, and `engine.Snapshotter`:

```go
const SnapshotVersion = 2

func (s *Sim) StateHash() uint64                                 { return statefields.Hash(s) }
func (s *Sim) StateFields(visit func(path string, value uint64)) { statefields.Describe(s, visit) }
func (s *Sim) Snapshot() ([]byte, error)                         { return statefields.Snapshot(s, SnapshotVersion) }

func (s *Sim) Restore(data []byte) error {
	next := &Sim{}
	if err := statefields.Restore(next, data, SnapshotVersion); err != nil {
		return err
	}
	if next.Weather > 3 { // A rule of the game that the format cannot know.
		return fmt.Errorf("sim: weather %d", next.Weather)
	}
	*s = *next
	return nil
}
```

`Restore` runs `Fields` on the value it fills, so a damaged snapshot leaves that value half written. Restore into a fresh value, check the rules that only your game knows, and copy it over the scene only when both pass, as above. `engine.Snapshotter` asks for exactly this: a snapshot that cannot be read leaves the scene unchanged. Wrap the bytes in [`save.Encode`](../specs/save-v1.md), which adds the game name, a content check, and a checksum, and limits a snapshot to 1 MiB.

## Change the format without breaking old saves

Add a field at the end, guard it with `Since` for the new version, and raise the version. A version 1 snapshot has no `weather`, so reading one leaves `Weather` at the value the fresh scene already has, which is how an old save gets a sensible default. A writer at version 1 leaves the field out, so a test can produce an old snapshot of the current code:

```go
old, _ := statefields.Snapshot(sim, 1)
var loaded Sim
err := loaded.Restore(old) // nil, and loaded.Weather is 0.
```

The hash and the field list always include every field, whatever the version. The format has no field names, only the order, so never reorder, remove, or change the type of a field that a released version wrote; that needs a new `Since` branch that reads the old shape. Reading refuses a snapshot from a version the game does not know, so a save from a newer game fails with `ErrVersion` and does not load as garbage.

## What the hash is

The hash is FNV-1a over the 8 little-endian bytes of each value as a 64-bit two's complement integer, in the order of `Fields`. A hand-written `StateHash` that mixes the same values the same way returns the same number, and the package's tests check that against the standard library's `hash/fnv`. The numbers are the same on every desktop and browser target, and a golden hash of a seeded run is pinned natively, on linux/amd64, and under WebAssembly. The rules for what to put in are those of [the replay guide](replays.md#what-to-put-in-a-hash): plain data only. There is no `float`, string, or map field. A float that you must store goes in as its bits, `math.Float64bits(x)`, as a `uint64`, but a simulation does not use floats, and keep animation and other presentation state out of `Fields`, as [Add animals and ambient creatures](creatures.md#keep-decoration-out-of-the-state) shows.

## Variable-sized state

A slice that grows and shrinks needs its length in the snapshot. `Len(v, name, n, limit)` visits the length and returns how many elements to visit. A reader refuses a length below 0 or above `limit` with `ErrLength` and returns 0, so a damaged save can never make the game allocate more than `limit` elements. Choose `limit` as the most the game can reach, and size the slice from the result, as the example does.

## Grids and tables: packed runs

A grid of cells or a table of small numbers has thousands of values, and a field for each one would exceed the 8,192 fields that [`desync.Capture`](desync.md#large-state) accepts. `Bytes`, `Uint16s`, and `Int32s` visit a whole slice as one length and packed words:

```go
type Floor struct {
	Cells []byte   // 56 × 36 = 2,016 cells.
	Light []uint16
}

func (f *Floor) Fields(v *statefields.Visitor) {
	statefields.Bytes(v, "cells", &f.Cells, 56*36)
	statefields.Uint16s(v, "light", &f.Light, 56*36)
}
```

The slice is replaced by a new one when a snapshot is read, and a length above the limit is refused with `ErrLength` before anything is allocated. The hash and the field list see the length, named `cells.len`, and then the elements in words of 8 bytes, the first element being the least significant: 8 bytes, 4 `uint16` values, or 2 `int32` values to a word, named `cells.w1[0]`, `light.w2[0]`, or `deltas.w4[0]`, and the last word is padded with zeros. The hash is the same FNV-1a over those values as for the scalar fields, so a hand-written hash that packs the same words agrees. A snapshot holds the length as `Len` does and then the raw bytes of the elements, least significant first, so a grid is the size of its cells and not up to 10 bytes for every 8.

The arithmetic: a field list of 8,192 entries holds 64 KiB of bytes, so a floor of 2,016 cells is 252 fields and eight floors are 2,016 fields in all, where one field for each cell would be 16,128 and would be refused. `PackedBytes` is the 8 of a word. When a difference is found in a packed run, [`FieldDiff.Location`](desync.md#large-state) turns the word into a chunk number and the byte offset of the first byte that differs.

## What a damaged snapshot does

Every failure is an error that wraps a sentinel and names the field, such as `statefields: truncated snapshot at plot[1].wet`, and the reader stops at the first one. None panics, whatever the bytes are.

| Sentinel | The snapshot |
| --- | --- |
| `ErrVersion` | Has no header, version 0, or a version above the one the game reads. |
| `ErrTruncated` | Ends inside a value. |
| `ErrMalformed` | Has an integer that is not in its shortest form, or too long. |
| `ErrRange` | Has a value that does not fit its field, or a bool that is not 0 or 1. |
| `ErrLength` | Has a length below 0 or above the limit. |
| `ErrTrailing` | Has bytes after the last field. |
| `ErrDepth` | Nests groups deeper than `MaxDepth`, 16. This is a bug of the game and shows in any mode. |

The shortest-form rule means a snapshot that loads saves again to the same bytes, which a fuzz test of the package checks. The tests also cut a snapshot at every byte and change every byte to five values, and none of them panics.

## Test it

```go
func TestFieldsAgreeWithHash(t *testing.T) {
	desync.CheckDescriber(t, 120, func(tick int) engine.Scene {
		s := &Sim{Rand: rng.New(1), Plots: make([]Plot, 3)}
		s.Gold = int32(tick)
		s.Plots[tick%3].Days = int16(tick)
		s.Weather = uint8(tick % 4)
		return sceneOf{s}
	})
}
```

[`desync.CheckDescriber`](desync.md#check-the-walker-against-the-hash) fails when two states have equal hashes and different field lists, or the other way round. With one `Fields` method that cannot happen by accident, but the check catches a hash or a field list that someone later replaced with a hand-written one. Add a round-trip test that saves, restores, and compares `StateHash` before and after, a test that loads a snapshot made at every older version, and a pinned hash of a scripted session.

The [Example of `statefields`](../engine/statefields/example_test.go) writes one `Fields` method and prints the field list, round-trips a snapshot to the same hash, and reads a version 1 snapshot into a version 2 state.

## Cost

Measured on an Apple M-series laptop and under WebAssembly in Node, for a state of the same shape as the example with 64 plots, which has about 200 values:

| Call | Native | WebAssembly |
| --- | --- | --- |
| `Hash` | 3.1 µs, no allocation | 2.8 µs |
| `Snapshot` | 0.8 µs, 7 allocations | 3.2 µs |
| `Restore`, into a value of the right size | 0.9 µs, 1 allocation | 4.0 µs |

`Describe` allocates one short string for each field, which suits a report written once at a desync and not a hot path. The hash path allocates nothing for any number of fields, so a hash of every 60th tick costs a few microseconds.

## What it does not do

There are no field names in the snapshot, no strings, maps, or floats, no compression, and no references between values. A name table would make reordering safe at the price of larger saves and a parser that is harder to bound. Nothing here knows what a value means, so a rule such as "weather is at most 3" is the game's check after `Restore`.
