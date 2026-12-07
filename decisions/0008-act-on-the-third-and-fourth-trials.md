# ADR 0008: Act on the platformer and online trials

**Status:** Accepted after the platformer and online trials of `main` after `v0.1.2`. See the [registry](../gaps.md) entries G47, G48, and G49.

## Context

Two outside authors built a side-on platformer on `engine/dynamics` and an online two-player game on lockstep and the relay, with only the guides. Neither found a blocker or a bug in the engine. They found documentation gaps, unclear error texts, and a few places where the framework seems to lack something. The earlier trials had left five open items: no function keys, a ground tile that fits only isometric cells, no output paths from `goje build` and `goje package`, a pseudo-version from `goje new -replace`, and stale prose after the font change.

## Decision

- **Function keys: add `KeyF1` to `KeyF6`, and no more.** `engine.Keys` is a `uint32` with 26 bits assigned, so six bits remain. Widening it to `uint64` would be an incompatible change to a Stable type and would need a new recording layout. F3 and its neighbors cover the overlays and debug switches that two games wanted. F7 to F12 stay out: the browser keeps F11 and F12 for itself, and a game that needs more keys has to wait for a widening that the maintainers choose to make. All 32 bits are now assigned, so the replay decoder has no unknown key bit left to reject. Recordings that use none of the new keys keep their bytes.
- **Ground tile size: add an optional `groundSize` to the project manifest.** It defaults to 32 × 16, so every existing manifest means what it meant. The Tile Maker, the autotile set, and the isometric projection keep the diamond size. A manifest that declares another size and an autotile set is an error.
- **Output paths and `-replace`: change the tool.** `goje build` and `goje package` print the artifacts they wrote. `goje new -replace` requires `v0.0.0`, which a replace line needs and which nobody can mistake for a release.
- **Side-on games: a guide, not an API.** `docs/sideon.md` describes the lane convention and the units. A `PixelsX` helper, a way to replace the screen under a pause screen, and a height on a placement each have one correct form only after a second outside game needs them.
- **Online play: sharper errors, no new surface for text entry.** A guest gets a room code through the page URL or an environment variable, and the guide shows the two small files. A text field and a launch-options API are not added, because a game with a keyboard needs a design for focus and for the on-screen keyboard that one trial cannot settle. `netlink` reports a wrong room code and a full relay by name, with `ErrRoomNotFound` and `ErrRelayFull`, and `matchlog` and `desync` say what rule a rejected value broke.
- **The relay's log uses the words of `/stats`.** The detail that the log used to carry moves to `cause=`. Refusals are logged at the default level, one line per reason every ten seconds with the count of the lines that were held back, so that one client cannot flood a log.
- **The last ticks of a lockstep match stay uncompared.** A hash is valid only at a checkpoint tick, and comparing another tick needs a new message. The guide says to end a match on a checkpoint.
- **Not added:** `desync.CaptureDescriber`. A scene shim of four methods is the price of a type assertion on a scene, and the guide shows it.

## Why

- A Stable package should not grow because one author wished for a helper, and each item that was left to a recipe has a cost of a few lines in the game that needs it.
- The key set is a compatibility surface twice over: a Go type and a recording format. The six keys fit in both without a break.
- A project's ground tile size is data, and data that a manifest declares can change without a change to the engine. The diamond tile is a different thing from the tile of a square-cell game and is not affected.
- The relay faces strangers, so a log line per refusal would be an attack surface. A rate limit per reason keeps what an operator needs.

## Consequences

- `make api-check BASE=v0.1.2` lists only additions: `KeyF1` to `KeyF6`, `flow.Top`, `Project.GroundSize`, `tile.DecodeSized`, `netlink.ErrRoomNotFound`, `netlink.ErrRelayFull`, and `ws.ResponseError`.
- The log words of the relay changed. An operator's alert that matches `reason=eof` or `reason=closed` has to change to the `cause=` field.
- A decoder that knew 26 key bits rejected a recording with bit 26 or above. Older readers reject recordings that use a function key, as [the replay format](../specs/replay-v1.md) records.
- The next widening of `engine.Keys` is incompatible. It should come with the first release that makes one on purpose.
- The decision about text entry, a replacing `flow` screen, and a final-tick hash is revisited when a second outside game needs the same thing.
