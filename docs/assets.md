# Declare and reload assets

A game lists its files in one manifest, `assets.json`. The [`assets`](../assets/bundle.go) package reads the manifest, checks every file with the decoder that the game uses, packs the images into one atlas, and returns them in a read-only `Bundle`. A command writes a lock that records the checked set, and a development build reloads a changed file in the running game. The [asset specification](../specs/assets-m47.md) states every rule exactly, and [RFC 0047](../rfcs/0047-m47-asset-pipeline.md) explains the choices.

## Write the manifest

Put `assets.json` in the root of your assets directory, next to the files that it names:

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

Each asset has a `name`, a `kind`, and a `path`, and nothing else. A name is one to 32 lowercase letters, digits, and underscores that start with a letter, and it is unique. A path follows the same rules as the [project manifest](../specs/project-v1.md): relative, with `/` between components, and made of lowercase letters, digits, `_`, and `-`. The manifest holds at most 128 assets and 64 KiB, and the files of all assets total at most 64 MiB.

| Kind | Path | What it must be |
| --- | --- | --- |
| `image` | A `.png` file | A PNG of at most 4,096 × 4,096 pixels |
| `tile` | A `.png` file | A 32 × 16 PNG, as the [Tile Maker](playground.md#draw-a-ground-tile-in-the-browser) writes |
| `sheet` | A stem without an extension | `STEM.png` and `STEM.json`, a [sprite sheet](../specs/sprite-sheet-v2.md) |
| `level` | A `.json` file | A [level](levels.md) |
| `strings` | A `.json` file | A [string table](../specs/strings-v1.md) in which every locale has every key of the default locale |
| `sound` | A `.wav` file | Mono, 48 kHz, signed 16-bit PCM of at most three seconds |
| `ground` | A `.png` file | A PNG of the `groundSize` that the `goje.json` in the same directory declares, 32 × 16 pixels without one, such as the 16 × 16 ground of a square game. The directory must hold a valid [project](../specs/project-v1.md) |
| `score` | A `.json` file | A music [score](../specs/music-m17.md), which `Bundle.Score` returns and `audio.RenderScore` plays |
| `autotile` | A `.png` file | A sheet of the 47 square [autotile](tilemaps.md) variants, 8 columns by 6 rows of tiles of the `groundSize` that the `goje.json` in the same directory declares. The directory must hold a valid project. `Bundle.Autotile` returns it as a `tile.SquareSet`, and `goje assets -check` notices when one pixel of it changes |

A game with a `goje.json` can leave the manifest out. In a directory that has a `goje.json` and no `assets.json`, `assets.Load` and `goje assets` check the project itself: its level, its ground tile at the declared size, and its autotile sheet, which they name `level`, `ground`, and `autotile`. A project that lists several `levels` gets one `level` asset for each, named after the file's stem in lowercase with `-` written as `_` and an `l` in front of a stem that starts with a digit, and made unique with a suffix such as `_2`. The lock then records `goje.json` as its manifest. Write an `assets.json` as well when the game also has sheets, sounds, scores, or other images, and name the project's ground there with the `ground` kind, which keeps one tool and one lock for the whole directory. A directory that has an `assets.json` is read as before.

A project without an `assets.json` gets only those files. `goje assets` does not look for sheets, sounds, scores, or strings by their names, because a stray file would then become an asset and the lock of every existing project would change. Instead it ends its report with a note such as `note: 26 files under assets are not part of this bundle`, lists the first 20 of them, and tells you to write an `assets.json`, which is where those files belong. The note does not change the exit status.

Two assets cannot name the same file. An unknown field, a repeated field, a `null`, or data after the closing brace makes the manifest invalid.

## Load the assets

`assets.Load` takes any `fs.FS`, so a game can embed its directory with `go:embed`:

```go
//go:embed assets
var files embed.FS

root, err := fs.Sub(files, "assets")
if err != nil {
	return err
}
bundle, err := assets.Load(root)
if err != nil {
	return err // The message names the asset and its file.
}
```

`Load` checks everything or returns nothing: a bundle is never partial. The images, which are the `image` and `tile` assets and each sheet's PNG, are packed top to bottom in manifest order with `platform.Pack`. Hand the atlas to the host and look up each asset by name:

```go
config.Image = bundle.Image()
at, _ := bundle.At("hero")            // Where the sheet starts in the atlas.
sheet, _ := bundle.Sheet("hero")
walk, _ := sheet.Clip("walk")
clip := walk.InAtlas(at)              // Clips are in the sheet's own coordinates.
floor, _ := bundle.Rect("floor")      // The tile's rectangle in the atlas.
arena, _ := bundle.Level("arena")
text, _ := bundle.Strings("text")
swing, _ := bundle.Sound("swing")
title, _ := bundle.Score("title")     // Render it with audio.RenderScore.
road, _ := bundle.Autotile("road")    // Variant rectangles are in the sheet's own coordinates.
roadAt, _ := bundle.At("road")        // Add this offset to move them into the atlas.
```

`Bundle.File(name, ext)` returns the bytes of a file, such as `File("hero", ".json")`. An unknown name or a name of the wrong kind gives a `false` second result and never a panic. `Bundle.Version()` is a 64-bit hash of the files and the manifest: it is equal for equal sets and changes when any file changes. A bundle is read-only and safe to read from several goroutines.

## Check and lock the assets

`goje assets` checks the assets in a directory, which is the current one unless you name another, and writes `assets.lock.json` beside the manifest:

```sh
goje assets ./assets
```

It prints one line for each asset and the size of the atlas, and it exits with status 1 if an asset is invalid. The lock lists the atlas size, the position of every image, and the SHA-256 of every file and of the manifest. It is the same text for the same assets, so commit it. `goje assets -check` writes nothing and fails if the lock is missing or differs from the files, which suits a continuous integration job.

`assets.Load` compares the files with the lock when the lock exists, and fails with the first difference by name, such as a changed `hero.png`. A directory without a lock is not checked. `goje build` and `goje package` run the same check, without writing, when the package directory has an `assets.json` (a directory with only a `goje.json` is checked by running `goje assets`, and builds as before), so a release cannot ship a file that was not checked. A package without `assets.json` builds as before.

## Reload while you develop

`goje dev` builds the game with the build tag `goje_dev` and reads its assets from a directory instead of the binary:

```sh
goje dev -target web ./cmd/my-game
goje dev -target desktop -assets ./cmd/my-game/assets ./cmd/my-game
```

The assets directory is `-assets`, or the package's `assets` directory, or the package directory itself if it holds `assets.json`. With `-target desktop` the command builds the game, runs it with the environment variable `GOJE_ASSETS` set to the absolute directory, and exits with the game's exit status. With `-target web`, the default, it serves the page of `goje build`, `game.wasm`, and the assets directory at `/assets/`, and prints the address. Open the page at that address. The server listens on `127.0.0.1:8090` unless you set `-addr`, and it refuses an address that is not a loopback IP address, so your project is never offered to a network. It answers only `GET` and `HEAD`, lets nothing be cached, ends on an interrupt, and does not serve the service worker, which would keep an old game across reloads. The page redirects once to add `assets=/assets/` to its query, which is where the game finds its files.

A game finds those files with `assets.DevRoot`. It returns a file system and `true` in a development build, and `nil` and `false` in every other build, whatever the environment or the page says, so a shipped game cannot be redirected to other files:

```go
root, ok := assets.DevRoot()
if !ok {
	root = embedded // The release files.
}
watcher, err := assets.NewWatcher(root, 500*time.Millisecond)
```

A `Watcher` polls the files at the interval, which is at least 100 ms. It compares the size and modification time of each file, and reads nothing while they are unchanged. When something changed, it loads the whole set on its own goroutine. If every file is valid and the `Version` is new, the bundle becomes pending. If any file is invalid, the last good bundle stays, `Err` returns the failure, and a later valid save clears it. This means that a half-written PNG shows an error and never reaches the game.

The watcher never calls your game. Take a new bundle from your update on your own loop:

```go
if next, ok := watcher.Poll(); ok { // Does not block or allocate.
	if err := tick.SetImage(next.Image()); err == nil {
		// Replace the art, clips, text, and level that came from the bundle.
	}
}
if err := watcher.Err(); err != nil {
	// Show the error where you can see it, such as a title or a log.
}
```

`Tick.SetImage` replaces the launch image and rejects an empty image or one over the host's texture limit, keeping the old image. Your game moves its own rectangles to the new atlas, because only the game knows which of its fields came from an asset. [Hero](hero.md) is the reference: it replaces its art, clips, text, and level in place, applies a new level on the next restart, and keeps the running arena. Call `Close` on the watcher when the game ends.

## Limits

- Only images reload in a running game. A changed sound plays after a restart.
- A manifest has one atlas. A set that needs a larger image than the host's texture limit is refused.
- A file system that cannot report the size and time of a file makes every poll read all the files and compare their digests.
- The browser polls with one request for each file, and the development server answers `HEAD` with the size and the modification time.
