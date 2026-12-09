# {{.Name}}

A game made with [Goje](https://github.com/krapht-foundation/goje). It needs Go 1.27.4 or newer. A desktop window also needs cgo, a C compiler, and a graphics driver with OpenGL 3.3, as the [playground guide](https://github.com/krapht-foundation/goje/blob/main/docs/playground.md#prerequisites) lists.

This starting point has one empty scene and no assets. When you add art, sounds, or levels, list them in an `assets/goje.json` or an `assets/assets.json` and check them with `goje assets assets`, as [Declare and reload assets](https://github.com/krapht-foundation/goje/blob/main/docs/assets.md) describes.

## While you develop

Press F3, or touch the screen with four fingers, to show the development overlay: frames per second, the update and draw time of a tick in microseconds, the tick count, the scene's state hash if it has one, and the view size and scale. `main.go` turns it on with `DevOverlay`; delete that line to leave it out.

Once you add an `assets` directory, `go run github.com/krapht-foundation/goje/cmd/goje dev` builds the game with the build tag `goje_dev` and runs it with its assets read from that directory, on the web at http://127.0.0.1:8090/ by default or with `-target desktop`; without the directory it stops with an error. It does not rebuild on a code change: stop it and run it again. A game that watches its assets with `assets.NewWatcher` sees an asset change without a restart, as [Declare and reload assets](https://github.com/krapht-foundation/goje/blob/main/docs/assets.md#reload-while-you-develop) shows.

## Commands

Run them from this directory with `make`; `make help` lists them, and the `Makefile` shows the `go` command behind each. The Goje commands use the version that `go.mod` requires, so you need to install nothing else.

| Command | What it does |
| --- | --- |
| `make run` | Plays the game in a window. |
| `make test` | Runs the game's tests, once you have written some. |
| `make test-wasm` | Runs the tests under WebAssembly. |
| `make vet` | Runs `go vet`. |
| `make check` | Vets and tests on desktop and web. |
| `make verify-native-wasm` | Runs the tests natively and under WebAssembly with `cmd/verify`; it needs Node and no docker. |
| `make verify` | Adds linux/amd64 in docker, so it needs a running docker daemon. |
| `make shot` | Writes `dist/shot/game.png`, the frame after `SHOT_TICKS` ticks (60) of the keys in `SHOT_KEYS`, without a window. |
| `make build` | Builds the web site into `dist/web` and the desktop application into `dist/desktop`. |
| `make smoke` | Builds `dist/web` and plays it in a headless Chrome, Chromium, or Edge with the steps in `smoke.txt`; pictures go to `dist/smoke`. |
| `make serve` | Builds, then serves the web build at http://localhost:8080. Open it from a server, not as a file. |
| `make package` | Writes the release archives and `SHA256SUMS` into `dist/release`. |
| `make clean` | Removes `dist` and the built binary. |

The [tutorial](https://github.com/krapht-foundation/goje/blob/main/docs/tutorial/README.md) grows a game from a scene like this one, and [Build and package a game](https://github.com/krapht-foundation/goje/blob/main/docs/building.md) covers installers and signing.
