# Goje state fields, version 1

This document is the contract of the `engine/statefields` package: one description of a game's state that produces its state hash, its desync field list, its snapshot, and the restore of that snapshot. The [state guide](../docs/state.md) shows how to use it. The package is Preview in [the stability tiers](../docs/stability.md). The envelope that wraps a snapshot in a file is [Goje saved games, version 1](save-v1.md), and the interfaces that the output serves are `engine.Hasher`, `engine.Describer`, and `engine.Snapshotter`.

## Scope and ownership

Goje owns the encoding of a snapshot, the hash function, the field paths, and the refusal of damaged input. The game owns which fields exist, their order, their version, and every rule about what a value may be. The package has integers, booleans, and lengths. It has no strings, floats, maps, or field names in the data, and no compression. The package imports only the standard library, reads no clock, and uses no random number.

## The description

A type implements `Fielder`: `Fields(v *Visitor)` calls `Int`, `Bool`, and `Len` for each piece of state, in a fixed order, and `Enter` and `Leave` around groups. The same call sequence runs in four modes, created by `Hasher`, `Describer`, `Writer`, and `Reader`. A `Visitor` is used for one pass.

- `Int(v, name, p)` visits one integer of any integer type, up to 64 bits. In every mode the value is treated as its 64-bit two's complement: a signed value is sign-extended and an unsigned value is zero-extended.
- `Bool` is `Int` of the uint8 0 or 1.
- `Len(v, name, n, limit)` visits `n` as an integer and returns the number of elements to visit. In the other modes it returns `n`.
- `Enter(name, index)` opens a group, and `Leave` closes the latest. An index of −1 means the group is not an element. At most `MaxDepth` (16) groups may be open. A deeper `Enter` sets the error `ErrDepth` and is otherwise ignored, and a `Leave` with no open group does nothing.
- `Since(n)` is true in the hash and describe modes, and in the write and read modes when the format version is at least `n`. The fields in a `Since` block are absent from a snapshot of an earlier version. A reader leaves the value that the target already holds.

## The hash

The hash is 64-bit FNV-1a. Its state starts at the offset basis 14695981039346656037. For each `Int`, `Bool`, and `Len`, in the order of `Fields`, it folds the 8 bytes of the value, least significant first, as `h = (h XOR byte) × 1099511628211`, modulo 2⁶⁴. Groups, names, and the version add nothing. A hand-written hasher that folds the same values the same way returns the same number, and a test compares the package with `hash/fnv`. The hash path allocates nothing, and the hash covers every field whatever the version.

## The field list

`Describe` calls `visit(path, value)` once for each `Int`, `Bool`, and `Len`, in order. The path is the open groups from the outermost, each as its name, followed by `[index]` when its index is not −1, and then a `.`, followed by the field's name. A field `days` in the third element of group `plot`, inside the group `farm` with index −1, is `farm.plot[2].days`. The value is the 64-bit two's complement. The game chooses names that meet the Describer's rule of 1 to 64 bytes of `a-z`, `0-9`, `_`, `.`, `[`, and `]`, unique in one call. The package does not check it, and `desync.Capture` does.

## The snapshot

A snapshot is the format version as an unsigned LEB128 integer, followed by one value for each `Int`, `Bool`, and `Len` that the version has, in order. A value is a signed integer in zigzag form, `(x << 1) XOR (x >> 63)`, as an unsigned LEB128 integer of 1 to 10 bytes. There is no padding, no length prefix, and no checksum, which belong to the save envelope. A `Bool` is 0 or 1. The snapshot of a state is the same bytes on every target, and a writer's version must be at least 1.

## Reading

`Reader(data, current)` accepts a header whose version is from 1 through `current`, and returns an error that wraps `ErrVersion` for no header, version 0, a version above `current`, or a header that is not minimal. A reader then stores each value into the field. It stops at the first error, which `Err` and `Done` return, and after it changes nothing. The sentinels are:

- `ErrTruncated`: the data ended inside a value.
- `ErrMalformed`: a value is longer than 10 bytes, overflows 64 bits, or is not the shortest encoding. The shortest-form rule makes a snapshot that loads save again to the same bytes.
- `ErrRange`: a value does not fit the type of its field, which is when converting it to the type and back changes it, or a `Bool` is not 0 or 1.
- `ErrLength`: a `Len` is below 0 or above its `limit`. The reader then returns 0, so a loop over the result ends and a damaged length cannot allocate more than `limit` elements.
- `ErrTrailing`: `Done` found bytes after the last field.

Each message names the field path. No input makes any call panic. A reader changes the value it fills as it goes, so a game restores into a fresh value and keeps it only when `Restore` returns nil and its own checks pass. An error does not name the fields that were read before it.

## Helpers

`Hash`, `Describe`, `Snapshot`, and `Restore` run a `Fielder` in one mode. `Snapshot` returns the error of a writer for a version below 1. A snapshot that is to be saved in the file of [save-v1](save-v1.md) must not exceed `save.MaxPayloadSize`.

## Versions

A game raises its version when it adds a field. It adds the field after every existing one and guards it with `Since`. It never reorders, removes, or retypes a field of a released version without a `Since` branch that reads the old shape, because the format has no field names. A package version 2 would be a new layout of the snapshot, and it would not be read as version 1.

## Verification

The package's tests pin, on every target, the round trip of a state and its bytes, the equality of the hash with a hand-written FNV-1a, the field paths and values, the loading of a version 1 snapshot by a version 2 reader, the refusal of every truncation of a snapshot, the safety of every single-byte change of it, the sentinel errors of hostile inputs, the bound on nesting, the absence of allocation in the hash, and a hash of a seeded sweep of 200 random states. A fuzz test checks that every snapshot that loads saves to the same bytes. The sweep is checked natively, on linux/amd64, and in WebAssembly.
