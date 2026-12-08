# ADR 0015: Do batch one of the developer-experience plan

**Status:** Accepted after the review of the twelve outside games. See the [registry](../gaps.md) entry G57.

## Context

A review of the twelve games in `goje-games` ranked what Goje itself could add by the saving per effort. Its first batch held the items that are small, need no change to a Stable format, and pay off before the next game: the documentation that points at what exists, a ring buffer, sound synthesis, a development overlay, and the online and toolchain sentences. The user asked for that batch.

## Decision

- **Two pages and examples.** [The cookbook](../docs/cookbook.md) maps a task to the package, the guide, and the import for about a hundred needs, and says where Goje deliberately has nothing (tweens, tooltips, a minimap, floating text, a turn scheduler). [The testing guide](../docs/testing.md) covers a zero-`Tick` scene test, `Runtime.StateHash`, `enginetest.Counter` and `Raster`, a golden pin, `replay.Verify`, `desync`, the WebAssembly and linux/amd64 commands, per-tick trace comparison, and mutation checks of your own tests. `Example` tests now exist for `flow`, `replay`, `action`, `view`, `statefields`, `save`, `desync`, `inventory`, `autotile`, and `daycycle`, and the guides link them by name.
- **`engine/ring`** is a Preview generic ring buffer with `Push`, `At`, `Back`, `Ref`, `Oldest`, `Newest`, and two iterators. It allocates nothing after construction, and a documented recipe describes one to `statefields`.
- **`audio/synth`** is a Preview PCM builder: tones, sweeps, noise, mixing, envelopes, a low-pass filter, resampling for pitch variants, note names, and a small sequencer that produces PCM or a `Score`. Its output is bit-identical on native, WebAssembly, and linux/amd64, because phases are integers and every product that is added is wrapped in `float64()`, which stops arm64 from fusing it. `audio.RenderScore` keeps its own float policy and promises the same bytes only within one build.
- **`audio.Sawtooth`** is a new score waveform with PolyBLEP band-limiting. The score version stays 1, as it did for noise, and an older release refuses a score that uses it. Existing scores render as before.
- **The development overlay** is `platform.Config.DevOverlay`, toggled by F3 or by a fourth finger. It shows the frame rate, the update and draw time, the tick, the state hash of an `engine.Hasher`, and the view size, with an optional callback for more lines. When it is nil nothing changes, and the scaffold turns it on. The overlay reads clocks for display only and feeds nothing to the scene.
- **Documentation.** The online guide no longer says that Goje has no text entry, and the README and the first-game guide say what to do when the toolchain download fails (`GOTOOLCHAIN=go1.27.4`).

## Not done

- **A rate on `Play`.** It would touch the Stable `engine.SoundOutput`, the queue, the Go mixer, and the browser host, and Web Audio leaves interpolation to the browser, so parity with the Go mixer could not be proved. `synth.Buffer.Resample` is the supported route, and the audio guide says why.
- **Hot reload.** The review assumed that `goje dev` rebuilds and reloads code. It does not: it builds with the `goje_dev` tag and reads assets from a directory, and a game picks up a changed asset only if it uses `assets.DevRoot` and `assets.NewWatcher`. The scaffold and the guides now say this. Whether to add a code watcher is a separate decision.
- **The rest of the plan:** the pixel toolkit, `goje verify`, a trace helper, `goje shot`, genre templates, and the items that wait for a second request.

## Consequences

- `make api-check BASE=v0.4.0` lists only additions, and no pinned hash, recording, or existing file changed. `audio` and `audio/synth` now run in the linux/amd64 check.
- The next release notes must say that `v0.4.0` refuses a score with a sawtooth channel.
