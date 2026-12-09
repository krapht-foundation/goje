# ADR 0016: Do batch two of the developer-experience plan

**Status:** Accepted after batch one (see [ADR 0015](0015-batch-one-of-the-developer-experience-plan.md)). See the [registry](../gaps.md) entry G57.

## Context

The review of the twelve games in `goje-games` put four items in its second batch: a pixel and sheet toolkit, tools to verify and look at a game without a person, a first genre template, and the leftovers of the UI. The fourth was finished earlier, in [ADR 0014](0014-fix-the-findings-of-the-ports.md): press-and-release activation, touch scrolling, the slot scrollbar, and the repeat that survives a whole-struct assignment. The same review also found that no game had a `Makefile` except one, so the scaffold gets one as well.

## Decision

- **`art` is a Preview package at the top level, next to `sprite`, `tile`, and `font`.** It holds a pixel picture with rectangles, discs, lines, outlines, blits, shades, mixes, a deterministic hash, a palette drawn from rows of characters, a sprite sheet writer that emits the PNG and the sprite JSON, and `Autotile47`, which calls a function per canonical neighbor mask and lays the sheet out with `engine/autotile`, so there is no second layout. A generator draws all of the other packages' assets, so none of them imports it. `Mix` takes an integer weight from 0 to 256, because arm64 may fuse a float multiply and add and change the bytes. `FromRows` panics on a character that its palette lacks, so that a typo shows when the generator runs. `Pack` checks what the loader checks. The pinned PNG bytes depend on the Go release's `compress/flate`, so a toolchain upgrade may need a re-pin; the pixels never do. A copy of the tower-defense generator that used `art` produced the same road, water, and grass PNGs and the same four sprite sheets as the committed ones.
- **`enginetest.Trace` records one text line per tick** with the state hash, the draw hash from `Counter`, the input, and the fields that a game adds, with nothing that varies between runs. `cmd/desync -trace` compares two such files and names the first differing tick and field. It is a flag of the existing comparison tool because the guides already call that tool the way to diff two runs.
- **`cmd/verify` runs a game's tests on native, under WebAssembly, and in docker on linux/amd64** and prints one table. Docker runs the official image at the version of the game's `go.mod`, with `GOWORK` off, so it verifies what a user of the game builds. A requested target that cannot run is reported as skipped and makes the run fail, because a silent skip looks like a pass.
- **`cmd/shot` takes a screenshot without a window.** A command outside a game cannot reach its scene and atlas, so `platform.Run` carries a hook under the build tag `goje_shot` that draws a frame on a `Raster` and writes a PNG, and `shot` builds the game with that tag. Without the tag nothing changes. The tag name and the four `GOJE_SHOT_*` variables are now part of the contract of `platform`. Games whose `main` does not call `platform.Run`, or that want several pictures, use `enginetest.Play` in a small program, which `docs/testing.md` shows.
- **`goje new -template topdown`** writes a top-down game with a title screen, a pause screen, rebindable keys, a tile room with `collide`, a scene test that pins a state hash, and a `Makefile`. It uses Stable packages only. The flag and its value are covered by the stability promise, because `cmd/goje` is Stable; the template's source is not. Menus follow the rebinding, so a player who moves a binding off the arrow keys no longer navigates the menus with them.
- **`goje new` and `goje new -empty` now write a `Makefile`**, the same one the template and the outside games use: `run`, `test`, `test-wasm`, `vet`, `check`, `build`, `serve`, `package`, and `clean`.
- **The twelve games in `goje-games` have the same `Makefile`**, with their own asset and tool targets.

## Not done

- **`goje smoke`, `engine/botrun`, placement `props`, and the settings screens as template source** stay in the third batch of the plan, which waits for a second request from another game.
- **More genre templates.** Side-on, grid, simulation, and online wait until a game asks.
- **A scene test for the other two scaffolds.** They still ship without a test file.

## Consequences

- `make api-check BASE=v0.4.0` lists only additions. No pinned hash, recording, or existing file changed. The default scaffold gains one file.
- The next release notes must name the `Makefile` in the scaffold, the `-template` flag, the build tag `goje_shot`, and the four new Preview additions: `art`, `enginetest.Trace` and `Play`, `cmd/verify`, and `cmd/shot`. The cookbook and `docs/testing.md` say to install the two commands with `@main` until then, and must name a release tag after it.
