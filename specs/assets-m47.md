# Goje asset pipeline, version 1

**Status:** Proposed for M47. See [RFC 0047](../rfcs/0047-m47-asset-pipeline.md).

A game declares its assets in `assets.json`. The `assets` package loads them, a build step validates them and writes a lock, and a development build reloads a changed set in a running game. This specification covers the manifest, the lock, the `Bundle`, the `Watcher`, `Tick.SetImage`, and the commands.

## The manifest

`assets.json` is one UTF-8 JSON object of at most 64 KiB in the root of the game's assets directory:

```json
{
  "version": 1,
  "assets": [
    { "name": "floor", "kind": "tile", "path": "floor.png" },
    { "name": "hero", "kind": "sheet", "path": "hero" },
    { "name": "arena", "kind": "level", "path": "arena.json" },
    { "name": "swing", "kind": "sound", "path": "sounds/swing.wav" }
  ]
}
```

- `version` is the JSON integer `1`. `assets` holds 0 to 128 objects, each with exactly `name`, `kind`, and `path`. Missing, duplicate, unknown, and null fields are invalid, and trailing data is invalid, as in the [project manifest](project-v1.md).
- `name` is 1–32 bytes of ASCII matching `[a-z][a-z0-9_]*` and is unique in the manifest.
- `kind` is one of the following, and each is validated by the decoder named:

| Kind | `path` | Files | Validated by |
| --- | --- | --- | --- |
| `image` | A PNG path | The PNG | `image/png`, at most 4,096 × 4,096 pixels |
| `tile` | A PNG path | The PNG | [`tile`](../tile/png.go): exactly 32 × 16 pixels |
| `sheet` | A stem with no extension | `STEM.png` and `STEM.json` | [`sprite.Decode`](sprite-sheet-v2.md) |
| `level` | A JSON path | The JSON | [`level.Decode`](level-v4.md) |
| `strings` | A JSON path | The JSON | [`locale.Decode`](strings-v1.md), and each locale must have every word of the default |
| `sound` | A WAV path | The WAV | [`audio.DecodeWAV`](../audio/wav.go) |
| `ground` | A PNG path | The PNG | `tile.DecodeSized` at the `groundSize` of the root's [project](project-v1.md#ground-size), 32 × 16 pixels without one. The root must hold a `goje.json` that `project.Load` accepts |
| `score` | A JSON path | The JSON | [`audio.DecodeScore`](../audio/score.go), at most `audio.MaxScoreBytes` |
| `autotile` | A PNG path | The PNG | [`tile.DecodeSquareSet`](tile-set-v1.md#square-layout) at the `groundSize` of the root's [project](project-v1.md#ground-size): exactly 8 × 6 tiles of that size, at most 2,048 × 1,536 pixels and 64 KiB of PNG. The root must hold a `goje.json` that `project.Load` accepts |

The `ground`, `score`, and `autotile` kinds were added after the first release of the format. The manifest `version` stays `1`: a reader that does not know a kind already rejects it as an unknown kind, so it refuses a manifest that uses one and reads every manifest without one as before. A `ground` asset joins the packed images like a `tile`, and `Bundle.At` and `Bundle.Rect` accept it. `Bundle.Score(name)` returns a `score` asset. An `autotile` asset joins the packed images too, and `Bundle.At` and `Bundle.Rect` accept it. `Bundle.Autotile(name)` returns its `tile.SquareSet`, whose `Variant` rectangles are in the sheet's own coordinates, so a game moves them with `Bundle.At(name)`. Its file is locked by digest like every other, so `goje assets -check` reports a changed sheet as `file PATH of asset "NAME" changed`, and an invalid sheet is refused by `Load` with the asset's name. The derived entry of a project's `autotile` path stays kind `image`, so that a lock written for a project without a manifest does not change; `project.Load` has already validated that sheet.

### A project without a manifest

If the root has no `assets.json` and has a `goje.json`, `Load` validates the project with `project.Load` and derives the manifest from the project's own paths: one `level` asset (kind `level`) named `level` for each entry of `Project.Levels` when the project has one level, as every project did before version 3 of the project manifest; for a project with several `levels`, one asset for each, named after the stem of its path, lowercase, with `-` replaced by `_`, an `l` in front of a stem that does not start with a letter, at most 29 bytes, and `_2`, `_3`, and so on added to keep names unique, also against `ground` and `autotile`; then `ground` (kind `ground`) and, when the project has an `autotile` path, `autotile` (kind `image`, for either layout). The ground and autotile paths are read from `goje.json` after `project.Load` accepted it. The manifest's bytes, path, and digest in the bundle and in the lock are those of `goje.json`, so the lock names `goje.json` and `Version` hashes it. A root that has an `assets.json` is read only through it, whatever else it holds, and a root that has neither fails with an error that names both files.

The derivation names nothing but those files. Sheets, sounds, scores, strings, and other images are not found by a convention, because a convention would turn every stray file of the directory into an asset, would fail a build on a file that the author never meant as one, and would change the bundle, the lock, and `Bundle.Version` of every project that has no manifest today. A game that has them writes an `assets.json`, and then names the project's ground and autotile sheet there with the `ground` and `autotile` kinds. `goje assets` says so: when the root has no `assets.json`, it ends its report with a note that counts the regular files under the directory that no derived asset covers, lists the first 20 of them in the order of a directory walk and counts the rest, and tells the author to write an `assets.json`. It does not list `goje.json`, the lock, or a file or directory whose name starts with `.`. The note is not an error and does not change the exit status or the lock.

- A path follows the [project manifest's path rules](project-v1.md): relative, at most 128 bytes, `/` between components, each starting with a lowercase letter or digit, with the extension of the kind (`.png`, `.json`, or `.wav`; a `sheet` stem has none). Two assets may not name the same file.
- The files of all assets total at most 64 MiB. The loader reads each file once and does not follow a path outside the root.

## The bundle

`assets.Load(root fs.FS) (*Bundle, error)` reads and validates every asset in manifest order and returns no partial bundle on failure. The first error names the asset and its file.

- The images are the `image` and `tile` PNGs, and each `sheet`'s PNG, in manifest order. `platform.Pack` stacks them into the atlas, and the bundle records where each starts.
- `Bundle.Image()` is the atlas. `Bundle.At(name)` is the offset of an image asset in the atlas, and `Bundle.Rect(name)` is its rectangle in the atlas. A sheet's clips are in the sheet's own coordinates, and the game moves them with `Clip.InAtlas(bundle.At(name))`.
- `Bundle.Sheet(name)`, `Bundle.Level(name)`, `Bundle.Strings(name)`, and `Bundle.Sound(name)` return the decoded asset, and `Bundle.File(name, ext)` the bytes of a file. An unknown name or a wrong kind is a false second result, not a panic.
- `Bundle.Entries()`, `Bundle.Lock()`, and `Bundle.VerifyLock()` list the assets, build the lock, and check it. `Bundle.Version()` is the 64-bit FNV-1a hash of the file digests and the manifest bytes, which changes when anything in the set changes and is equal for equal sets.
- A bundle is read-only and safe for concurrent reads.

## The lock

`assets.lock.json` is written by `goje assets` next to the manifest. It is deterministic, one UTF-8 JSON object with `version` `1`, the `atlas` width and height, and one entry for each asset, in manifest order, with `name`, `kind`, `at` (the `x` and `y` in the atlas, for images), and `files`, a list of `path` and `sha256` (lowercase hexadecimal) of each file. The manifest's own path and digest are in a top-level `manifest` object with `path` and `sha256`.

- `Load` compares every file digest, the manifest digest, and the layout with the lock when one exists, and fails with the first difference by name. With no lock, it does not check.
- The lock is not read by the watcher.

## The watcher

`assets.NewWatcher(root fs.FS, every time.Duration) (*Watcher, error)` loads the set once, without the lock check, and starts a goroutine that polls.

- A poll takes the signature of each file, its size and modification time from `fs.Stat`, and the manifest's. If every signature is equal to the last load's, it reads nothing. Otherwise it calls `Load` without the lock check on the whole set, and, if that succeeds and `Version` differs, it keeps the new bundle as pending, replacing an unread pending one. If it fails, the last good bundle stays and `Err` returns the failure. A later success clears it.
- `Watcher.Poll()` returns the pending bundle and `true`, once, and `nil, false` otherwise. It does not block. `Watcher.Err()` returns the last failure, or nil. `Watcher.Bundle()` returns the newest good bundle. `Close` stops the goroutine and waits for it. The interval is at least 100 ms.
- A file system that cannot `Stat` has every poll read all the files and compared by digest. The watcher never calls a game: the game polls on its own loop.

## Development roots

A build with the tag `goje_dev` can read its assets from outside the binary: `assets.DevRoot() (fs.FS, bool)` returns, on desktop, `os.DirFS` of the directory in the environment variable `GOJE_ASSETS`, and, in the browser, a read-only file system over HTTP for the same-origin path in the page's `assets` query parameter. A path must match `/[A-Za-z0-9._/-]*`, with no `..` segment and no leading `//`, which would name another origin. The HTTP file system opens a file with a GET and answers `Stat` with a HEAD, using `Content-Length` and `Last-Modified`. Without the tag, `DevRoot` returns `nil, false` whatever the environment or the page says.

## Replacing the image

`engine.ImageOutput` is an optional interface of the host's `SoundOutput`-style output with `SetImage(img *image.NRGBA) error`, and `Tick.SetImage(img *image.NRGBA) error` calls it, returning `engine.ErrNoImageOutput` when the output does not implement it. `Tick.Image()` returns the output so that a scene can pass it to a nested runtime, as `Tick.Sound()` does for sound. The image must have a contiguous `Pix`, and the host refuses any other. A host rejects an empty image and one wider or taller than its texture limit and keeps the old image. On success, the logical image size changes at once, so `Canvas` source rectangles of the same tick's `Draw` are checked against the new size, and the new pixels are uploaded before the frame is drawn. A host does nothing else with the call, and the game's rectangles are the game's to move.

## Commands

```text
goje assets [-check] [DIR]
goje dev    [-target web|desktop] [-assets DIR] [-addr ADDRESS] [PACKAGE]
```

- `goje assets` loads `DIR/assets.json`, or the project in `DIR/goje.json` when there is no `assets.json` (`DIR` defaults to `.`), with `assets.Load` ignoring the lock, and writes `assets.lock.json`. With `-check` it writes nothing and fails if the lock is missing or differs. It prints one line for each asset and the atlas size, and, for a project without an `assets.json`, the note about the files that the derived bundle does not cover. An invalid asset exits with status 1, an argument error with status 2.
- `goje build` and `goje package` run the check when the package directory has `assets.json`, and fail on an invalid asset, a stale lock, or a missing lock. A package without `assets.json` builds as before, even when it has a `goje.json`.
- `goje dev` builds the package with the tag `goje_dev`. `-assets` is the directory to read, default the package directory's `assets`, or `.` if it has `assets.json`. With `-target desktop` it runs the game with `GOJE_ASSETS` set to the absolute directory and forwards its exit status. With `-target web`, the default, it serves the generic page of [`goje build`](build-m15.md), `game.wasm`, and the assets directory at `/assets/` on `-addr`, default `127.0.0.1:8090`, and the page adds `assets=/assets/` to its own query. The address must be a loopback IP literal, so `localhost` is refused, or the command exits with status 2. A request for `/` without an `assets` query is redirected to `/?assets=/assets/`, so the generic page needs no change, and the server does not serve `sw.js`, because a service worker would cache an old `game.wasm`. The server answers `HEAD` and `GET` only and sends `Cache-Control: no-store`. It ends on interrupt.

## Hero

Hero's assets directory has an `assets.json` naming its ground tile, two sheets, level, strings, and eight sounds, and a lock, and `loadWorld` builds from a `Bundle`. In a development build, Hero polls the watcher in its root game screen's update, so a reload waits while the title or the pause menu is open. When a bundle arrives, it replaces its world's art, clips, text, and level in place, calls `Tick.SetImage` with the new atlas, and keeps the running arena. Hero rebuilds its animation machine, so the hero's animation restarts at a reload. A new level applies on the next restart. A bundle that fails any step leaves the old world and the old image. Hero's rules read nothing from the atlas, so its state and golden hash do not depend on a reload. A release build has no watcher.

## Limits and errors

The limits are those named above. `Load` errors wrap the decoder's error and name the asset. The watcher takes its first signature right after the first load, so a write between the two is noticed at the next change. The watcher's goroutine and the HTTP file system allocate outside the game loop, and `Poll` allocates nothing.

## Verification

- Unit tests of every rejection of the manifest, one for each kind (including the ground size and score limits), a project without a manifest, a fuzz test of `Load` over hostile manifests, scores, and PNG sheets, the `autotile` kind (its size, its lock, a sheet that changes, and a root without a project), the note of `goje assets`, the packing and offsets, the lock bytes and each mismatch, `Bundle.Version`, and the development root's path rules. The watcher tests of the RFC run with a fake file system and a manual clock where possible.
- `goje assets` and `goje build` tests: reproducible lock, `-check`, an invalid asset, and a package with no manifest.
- Host tests of `SetImage` on the driver, and the Chromium and native smokes of the RFC for Hero.

## References

[RFC 0047](../rfcs/0047-m47-asset-pipeline.md), the [project manifest](project-v1.md), the [build commands](build-m15.md), and [`platform.Pack`](../platform/pack.go).
