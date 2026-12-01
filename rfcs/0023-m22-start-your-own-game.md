# RFC 0023: M22 — Start your own game

**Status:** Implemented. `goje new` is in [`cmd/goje/new.go`](../cmd/goje/new.go), the template is in [`cmd/goje/template`](../cmd/goje/template), and the guide is [Start your first game](../docs/first-game.md). See [Results](#results) for what is not checked.

## Problem and goal

Goje now has four reference games and a tool that builds and packages one, but nobody can start a fifth without copying files by hand. The only instructions, in the [playground guide](../docs/playground.md#use-the-playground-in-your-game), are a shell script that copies Beacon's source and assets into a new directory, runs `go mod init`, and edits `go.mod` to point at a local checkout. They name Beacon's internals, they leave a game that still talks about beacons, and no check keeps them working when Beacon changes. A person who wants to try the framework has to read an example game and delete most of it before they can write their own.

M22 adds `goje new`, which creates a small module with a playable game that is obviously a starting point, and a guide that walks from it to a packaged build. Its outcome is that someone with Go installed can go from nothing to a tomato walking around a room in a browser and a desktop window with three commands, and a check that fails when the template stops building.

## Decisions for review

| Decision | Recommendation | Alternative and tradeoff |
| --- | --- | --- |
| Where the command lives | A `new` subcommand of `goje`, next to `build`, because a person who has the tool for packaging already has it for starting. | A separate `gojenew` command or a `go run` of a template repository. Both add something to find and install. |
| What it creates | A directory with `go.mod`, `main.go`, and `assets/` holding a Level Builder room, a ground tile, the tomato sheet and clips, and one sound. The game is one file of about two hundred lines, with the tomato walking by keyboard or by tapping. | A copy of Beacon or Hero. They are real games with rules to delete, and a copy would drift from the originals. |
| Where the template's files live | Embedded in `cmd/goje` and written out as they are, with only the module path and game name filled in. A test builds the result, so it cannot drift unnoticed. | Generate the template from `examples/`. That ties a beginner's first file to a game's current layout. |
| Goje's version in `go.mod` | The version the tool was built from. A tool built from a checkout has no release version, so it requires `v0.0.0` and takes a `-replace DIR` flag that writes the local `replace` line. | Always require the latest release. There is no published release yet, so a generated module could not build. |
| Dependencies | The command writes `go.mod` and does not run `go mod tidy`, because it should work without a network and own no side effects beyond the new directory. It prints the next commands. | Run `go mod tidy` for the user. That is one less step but fails offline and hides a network call inside a scaffold command. |
| Existing directories | Refuse to write into a directory that has any entry in it, and never overwrite a file. | Merge into an existing project. That risks destroying someone's work. |

## Proposed design

`goje new [-module PATH] [-replace DIR] NAME` creates `./NAME`. NAME follows the same rule as a build name: lowercase letters, digits, and hyphens, at most 32 bytes. The module path defaults to `example.com/NAME` and must be a path of lowercase elements separated by slashes. `-replace` takes a Goje checkout and writes the `replace` directive for it; without it, a tool that has no release version refuses to write a module that could not build, and says to pass `-replace`.

The template game has one scene. A room from `assets/arena.json` is drawn as ground tiles and walls, the tomato idles and hops with the clips from `tomato.json`, arrow keys or WASD move it a pixel per tick and stop at walls, a tap or click walks it toward the point, and Space plays a short sound. The code uses only public packages, reads its assets through `project.Load` like Beacon, and keeps the rules apart from the drawing so a reader sees where their own game starts.

The generated module builds with `go run .` on desktop, and with `goje build` for desktop and web without further steps.

The guide, `docs/first-game.md`, takes a reader from the three commands through changing the room in the Level Builder, drawing a tile in the Tile Maker, replacing the sound, and packaging. It replaces the shell script in the playground guide.

## Delivery and acceptance

| Slice | Exit check |
| --- | --- |
| Command | Tests cover a valid scaffold, each invalid name and module path, an existing non-empty directory left untouched, and the `-replace` directive. |
| Template | A test scaffolds a module next to the checkout, resolves it against the checkout, and builds it for the host and for WebAssembly. The template's assets pass `projectcheck`. |
| Behavior | A Chromium smoke loads the web build of a fresh scaffold, sees the tomato, moves it with the keyboard and with a tap, and sees a wall stop it. |
| Guide | `docs/first-game.md` exists and its commands are the ones the smoke runs. |
| Regression | `make check`, the race tests, `make test-wasm`, and the existing smokes still pass. |

## Results

- `goje new [-module PATH] [-replace DIR] NAME` writes `go.mod`, `main.go`, and six asset files. Tests cover the files, each bad name and module path, a directory that already has files, and the `replace` line. Another test builds a fresh scaffold against this checkout with `go vet` and for WebAssembly, and the template's assets pass `projectcheck`.
- A tool with no release version refuses to run without `-replace`, instead of writing a module that cannot build. This is stricter than the draft, which only printed a warning, and it goes away once Goje publishes a release.
- `make smoke-goje-new` creates a game, builds it for the web with `goje build`, and plays it in Chromium: the tomato is drawn, a key moves it, a wall stops it, and a tap walks it to the point. It passed three runs in a row.
- The first guide section replaces the shell script in the playground guide, and the building guide links to it.
- Not checked: running the desktop build of a scaffold, the sound, and Windows and Linux. The native build is vetted but never opened, and the smoke does not press Space.
- `go mod tidy` needs the network unless Goje's dependencies are in the module cache. The command does not run it.

## Out of scope

A published Goje release, a module proxy entry, project templates beyond this one, interactive prompts, `goje new` for existing directories, editor integration, Android and iOS, and changes to `goje build`. Anything the beginner path exposes that needs an engine change goes into a list and is fixed only when it blocks the exit checks.

## Next milestone

M23 closes Hero's browser gaps and puts the new smokes in CI. See [RFC 0024](0024-m23-hero-browser-checks.md). The remaining gaps and the unverified claims are in the [registry](../gaps.md).
