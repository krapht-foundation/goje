# ADR 0012: Close the gaps that work can close before the next game

**Status:** Accepted after `v0.2.0`. See the [registry](../gaps.md) for each entry named here.

## Context

The registry had grown to more than fifty open entries. Some of them need a person, a device, or a signing identity, and no amount of work in the repository settles those. Many others were open only because nobody had written the check, the accessor, the error text, or the guide that their closing condition names. The outside trials of `v0.1.0` to `v0.2.0` had also left a list of small framework gaps whose fixes were additive.

Six workers each took the entries of one area, with the rule that an entry closes only when its stated condition is met by evidence that was run, and that every new check must be shown to fail when the thing it checks is broken. A single verification pass over the whole tree followed, and the Check workflow ran on the commits.

## Decision

### Physics

- **`dynamics.Space.Support`** says what a body stands on: a solid, a surface, the floor, or another body, with the body's ID. A game can ask whether a body may jump from a crate or a lift.
- **Three behavior fixes** in the Preview package `engine/dynamics`: friction acts along Z in planar contacts, a calm body resting on a sleeper no longer wakes it, and a move refused by a tall surface creeps to the foot instead of stopping up to a substep short. No pinned hash moved.
- **Measured and bounded:** the cost of round shapes (a cast against a disc costs about twice a box, natively), the error of cast normals on curves (0.0027 rad against a bound of 0.006), the error of slopes and sliding speed (about 1 `Fine` unit and 2e-10), and the elastic collisions of unequal masses. A stack-and-bounce scene is pinned by hash on native, WebAssembly, and linux/amd64.
- **Left open on purpose:** a body pushed into a wall by a pusher of 16 times its mass or more sinks a whole tile, and a rider does not inherit the momentum of a moving platform. Both fixes change the pinned benchmark hashes, and the registry keeps the measured sizes.

### Input

- **`engine.MoreKeys`** is a second key set of 44 keys: the remaining letters, `0`, the punctuation keys, Backspace, Delete, Insert, Home, End, PageUp, PageDown, F7 to F10, and the numpad plus and minus. `Keys` is unchanged, so no Stable type changed. A physical key lives in exactly one of the two sets. `engine/action` binds both.
- **`Input.Wheel`** carries the mouse wheel in 1/120-notch units. **`engine.Repeater`** turns `Held` and `Pressed` into a repeat edge after 30 ticks and then every 4, computed in the engine so that it is deterministic and the operating system's repeat is never used. **`engine.Pinch`** turns two touch lists into a scale and a shift.
- **The replay format** carries the new fields in an extension block, flagged by bit 31 of a run's tick count. A recording that uses none of them keeps its bytes, and an older reader refuses a recording that uses them. The recorder now reserves 257 bytes for its largest run, so a recording that reaches its size limit stops up to 25 bytes earlier.
- **Text entry** is a documented recipe that reads a name or a room code from the keys. An `Input.Text` field would make typed text part of the input stream and of the recording, which is a decision to take together with a game that needs it.

### Audio and widgets

- **`ui/slots`** is a Preview grid of item slots: a gap between a hotbar and a bag, a selection, an icon callback, stack counts, hit testing, drag-and-drop reported as `Move(from, to)`, and keyboard and pad stepping. It holds only presentation state and allocates nothing per frame.
- **An ambience voice** plays beside the music, is not ducked, and crossfades to its next track (`audio.Mixer.PlayAmbience`, `StopAmbience`, `SetAmbienceGain`, `engine.Tick.PlayAmbience`, and `engine.AmbienceOutput`). The existing music output is unchanged sample for sample, and the browser host agrees with the Go mixer within 2e-3 percent RMS.
- **A score channel may use `noise`.** Each note restarts the effects' noise sequence from `audio.NoiseSeed`. Existing scores render as before, and an older release rejects a score that uses noise.
- **Pitch of a cue** is not added. A speed-following whoosh needs a handle on a playing voice, and the browser's resampler differs from the Go mixer's. The audio guide has a compiled recipe that resamples a few copies at startup instead.

### Formats and tools

- **A version 2 manifest** may declare `"autotileLayout": "square47"` next to `autotile`. The sheet is eight columns by six rows of ground-size tiles, decoded with the same limits as the 16-tile set. Every existing manifest keeps its meaning. The Tile Maker cannot author this sheet yet.
- **Level errors** name the rule and the cell, and [the levels guide](../docs/levels.md) lists what a level cannot say. A tile layer in the level format needs a new format version and is not part of this decision.
- **`save.Progress`** names a progress-only save. **`desync.CaptureDescriber`** and **`desync.CheckState`** take the narrow interface. **`fixed.NumFromRatio`** builds a constant fraction. **`flow.Wrap`** ports an engine scene to `flow`.
- **`goje new -replace`** writes a relative replace path when the checkout is inside or beside the game, and a `go.work` that makes the game build with no network. `goje build` prints the output of `codesign` only when it fails, and `projectcheck` says that a game has no `goje.json` instead of failing.
- **The autotile claim** that the numbering matches "the common 47-tile sheet" was written from memory and is gone. The numbering is the ascending order of the reduced masks. It uses the bit weights of cr31's blob tileset and the order of the Godot 4 Blobsmith wirer, and it differs from cr31's own packed sheet. [The specification](../specs/autotile-v1.md) has the conversion.

### Checks

- **`smoke-pixels`** compares rotation, scale, mirror, a parallax backdrop with `RepeatImage`, seeded particles, a shake, a flash, and the blend and overlay of a clip with a software reference renderer, on desktop and in Chromium, Firefox, and WebKit, at one and two canvas pixels per logical pixel.
- **`smoke-hero-audio`** compares Hero's cues with the Go mixer, in Chromium within 2^-16 of full scale and on desktop exactly through the real device callback on the null backend.
- **`smoke-goje-new-desktop`** builds a `goje new` game for the desktop, runs its real `load` and `platform.Run` for 60 updates, requires drawn frames, and starts the built binary for five seconds.

## Not done

- **Everything that needs a person or a device:** G1 to G4, G42 to G45, U1 to U6, and U13.
- **A game-level `Input.Text`, buses, a second duck, and per-cue pitch,** each of which needs a game that wants it and a design that the browser and the Go mixer can both implement.
- **A manifest that lists several levels, a tile layer in the level format, and a stroked-shape canvas.** Each is a format or a Stable type.
- **`engine.Transition` stays opaque** (G10), because `flow.Top` covered the trials.
- **The shared little-endian helpers** (G31) stay as three copies. Consolidating them changes no behavior and has no consumer.

## Consequences

- `make api-check BASE=v0.2.0` lists only additions. No pinned hash, no existing recording, and no existing mixer output changed.
- Entries that this decision closes say so in the registry with the evidence that was run. The entries that it only narrows stay open, with what remains.
- The next minor release carries the additions. The notes must say that an older reader refuses a recording that uses the extension block, that a score with a noise channel is refused by `v0.2.0`, and that the Preview package `engine/dynamics` changed behavior in three places.
