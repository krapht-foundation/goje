# RFC 0047: M47 — Asset pipeline

**Status:** Implemented. See [Results](#results). The formats and behavior are in [the asset pipeline specification](../specs/assets-m47.md).

## Problem and goal

A Goje game lists its files in code. Hero opens two sprite sheets, a ground tile, a level, the strings, and eight sounds by name, stacks the images with `platform.Pack`, and keeps the offsets in its own fields. Nothing checks the files before the game runs, so a damaged PNG is found when a player starts the game. A change to a file needs a rebuild and a restart, so an artist who edits a sprite in the Pixel Art Maker sees it in the game minutes later. The host uploads its image once, before the first scene.

The goal is that a game declares its assets in one file, that a build step validates every one of them and packs the images, and that a game run for development shows a changed file within a second, on desktop and in the browser, without a restart.

## What the milestone adds

- **An asset manifest.** `assets.json` lists named assets of six kinds: `image`, `tile`, `sheet`, `level`, `strings`, and `sound`. Each is validated by the decoder that the game would use.
- **A package that loads them.** `assets.Load` reads the manifest, validates every file, packs the images with `platform.Pack`, and returns a `Bundle` with the packed image, the offset of each image, and each decoded asset.
- **A build step.** `goje assets` validates a project's assets and writes `assets.lock.json`, a versioned record of the layout and the SHA-256 of every file. `goje build` fails on an invalid or stale asset set.
- **Reload.** `assets.Watcher` polls the files, loads a changed set off the game loop, and hands the game a new `Bundle` only if the whole set is valid. A host call, `Tick.SetImage`, replaces the launch image while the game runs.
- **A development command.** `goje dev` runs a game with its assets read from a directory on desktop, or served to the browser, so that a file change reaches the running game.
- **Hero on the pipeline.** Hero loads from a manifest, and a changed sheet, tile, or level reaches a running Hero.

## Decisions

| Decision | Direction | Consequence |
| --- | --- | --- |
| One manifest, six kinds | `assets.json` version 1 names each asset and its kind. `sheet` is a PNG and a JSON file with one stem, `image` and `tile` are PNGs, and `level`, `strings`, and `sound` are one file each. | The kinds are the files that Goje's decoders already read. A font or a music track is not a kind yet. |
| Packing is the order of the manifest | Images are packed top to bottom in manifest order with `platform.Pack`. | The atlas is a function of the manifest and the pixels, and a reviewer can read the layout in the lock. |
| The loader packs, not the build | `assets.Load` packs in memory every time. The build step writes only the lock. | Reload and release take one path, so what a developer sees is what ships. The lock is the record that a shipped set was validated. |
| A strict lock for release, none for development | `Load` checks the lock when one exists and the files differ from it, and the watcher does not check it. | A release build cannot ship a file that was not validated, and a developer is not asked to run a command before each save. |
| A bad save never reaches the game | The watcher loads the whole set, and keeps the last good bundle if any file is invalid. It reports the first error. | A half-written PNG or a typo in a level shows an error, and the game keeps running on the last good assets. |
| Polling, not a file system watcher | The watcher polls every 500 ms by size and modification time, and reads a file only when its signature changes. | The same code works on desktop and over HTTP in the browser, with no new dependency. The cost is up to half a second of delay. |
| The game applies the change | The game calls `Watcher.Poll` in its update, and rebuilds the state that depends on assets. Goje gives it the new bundle and `Tick.SetImage`. | Goje cannot know which of a game's fields came from an asset. A game that swaps an art change in place, and applies a level on the next restart, follows Hero. |
| Images only reach the host | `Tick.SetImage` replaces the launch image. Sounds are not reloaded: a changed sound plays after a restart. | The host's image is one texture, and a replacement is a re-upload. The sound bank is read by the audio thread and the browser's buffers, and is a separate change. |
| Development builds only | Reading assets from a directory or a URL needs the build tag `goje_dev`, which `goje dev` sets. A release build ignores the environment variable and the query. | A web page cannot redirect a shipped game's assets. |
| Loopback only | `goje dev` serves on `127.0.0.1` and refuses another address. | A development server does not expose the project to a network. |

## Plan

1. [`specs/assets-m47.md`](../specs/assets-m47.md): the manifest, the lock, the bundle, the watcher, the host call, and the commands.
2. Package `assets`: manifest decoding, `Load`, the lock, and `Watcher`, with tests.
3. `cmd/goje`: `goje assets` and the check in `goje build`, then `goje dev`.
4. `engine`, `internal/platform`: `Tick.SetImage` on both hosts.
5. Hero on the pipeline, with a smoke for each target.
6. `docs/assets.md`, `docs/building.md`, the ROADMAP, and the registry.

## Evidence required

- **Manifest and bundle.** Every rejection is tested: a bad version, a duplicate or malformed name, a path that breaks the project rules, a kind that is unknown, a missing file, a file that its decoder rejects, a total over the limit, and more than 128 assets. A bundle's atlas equals `platform.Pack` of the images in order, and every offset is tested. The lock round trips byte for byte, and a changed pixel, a changed manifest, and a stale lock are each reported by name.
- **Watcher.** Tests change a file, write a half file, fix it, delete one, and change two files at once. The watcher reports a new bundle only for a valid set, keeps the last good one through each failure, reads no file whose signature is unchanged, and stops on `Close` without leaking its goroutine. The same tests pass as WebAssembly.
- **Host.** `Tick.SetImage` changes what the next draw samples on both hosts, rejects an empty image and one above the texture limit, and leaves the image in place on a failure. Draw calls that use the new size on the same frame are accepted.
- **Build.** `goje assets` is byte-reproducible, `goje assets -check` fails on a stale lock, and `goje build` fails on an invalid asset.
- **Hero.** A native smoke and a Chromium smoke start a development build, change `hero.png` and then `arena.json` in a scratch copy, and observe the new sprite on the next frames without a restart. The process and the tick count continue, and the page does not reload. A damaged PNG shows an error and leaves the picture unchanged, and a repaired one recovers. The level change applies on the next restart.
- **Release.** A release build of Hero does not read the environment or the query, and its tests, golden hash, and every pinned hash of M1 to M46 are unchanged.

## Results

- Package `assets` has the manifest, `Load`, the lock, the `Watcher`, and the development roots, and `goje assets`, `goje dev`, and the check in `goje build` use it. The packing code lives in `internal/atlas`, and `platform.Pack` calls it, so `cmd/goje` does not link the desktop host. A test compares a bundle's atlas with `platform.Pack`.
- `Tick.SetImage` replaces the host's image on both hosts. A native smoke reads red and then blue across a swap. The browser path has no test of its own and is covered by Hero's smoke.
- Hero loads from `assets.json` and its lock, with an unchanged golden hash and unchanged draw hashes. Under `goje_dev` it reloads art, clips, text, the font, and the ground in place, and applies a new level and swing at the next restart.
- `make smoke-hot-reload` recolors the tomato in a scratch copy of Hero's assets on desktop and in Chromium and sees the change without a restart. A truncated PNG leaves the picture unchanged and is reported once. A repaired file recovers. A changed level applies after the restart key. A first run of the web smoke found a bug in the browser's file system, where a `cache` option made `fetch` throw, and it was fixed.
- A missing lock fails `goje build`, which is stricter than the specification's first wording. The specification now says so.

## Not checked

- No unit test runs the browser's HTTP file system. The Hero smoke in Chromium is its only check.
- The web smoke detects a level change by wall pixels, so it could miss a small one. The native smoke checks the level through the world.
- The 64 MiB total limit is tested only through the single-file limit that it shares.
- Sound reload is not implemented, as decided.

## Risks and open questions

- **A host re-upload is a new path.** The texture was written once. The replacement must keep a frame that is already recorded valid, and the browser must not lose the context. The smoke covers one swap and a series.
- **Half-written files.** An editor that truncates and rewrites can be read in the middle. The watcher retries on the next poll and the bundle needs a whole valid set, which makes a partial write an error that goes away, and not a crash.
- **Polling a web server.** Each poll costs one request per file when the server does not answer a conditional request. The development server answers `HEAD` with the size and the modification time.
- **A game can mix old and new assets.** A game that reloads some assets and not others can draw a new sheet with an old clip. Hero reloads the whole bundle in one step.
- **No sound reload.** A change to a sound needs a restart, which the guide says.
- **Atlas size.** A large set can pass the texture limit, and the new image is then refused. A game with a second page needs a later change.

## Out of scope

- Reloading sounds, music, and code, and migrating a running scene's state to a new level.
- Fonts and music tracks as kinds, compressed or streamed assets, and more than one atlas page.
- A file system watcher with events, and remote development servers.
- Embedding the assets for the game: a game still embeds its directory with `go:embed`.
- Hot reload in the editors: they export files, and a game picks them up.
