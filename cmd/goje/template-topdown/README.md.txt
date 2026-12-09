# {{.Name}}

A top-down game made with [Goje](https://github.com/krapht-foundation/goje), written by `goje new -template topdown`. It needs Go 1.27.4 or newer. A desktop window also needs cgo, a C compiler, and a graphics driver with OpenGL 3.3, as the [playground guide](https://github.com/krapht-foundation/goje/blob/main/docs/playground.md#prerequisites) lists.

Arrow keys, WASD, or a gamepad move the player and collect the coins. Escape or the gamepad's Start button pauses, the title and the pause menu list three save slots, each with a summary or "empty", and save, load, and delete a game, and the settings screen rebinds the movement keys. Both the slots and the keys are kept between runs.

## The code

This is source to copy and change, not a library: nothing in it is promised to stay as it is in a later Goje release. Every file is short and says what it teaches.

| File | What it teaches |
| --- | --- |
| `main.go` | Opening the window, the store, and the built-in font. |
| `game.go` | A room from a text layout, collision with walls and coin triggers, and the state hash. |
| `screens.go` | A stack of screens: a title, a pause menu, and settings, with `ui.Menu`. |
| `slots.go` | Save slots: a scene snapshot in a `save` envelope in the store, a summary of what a slot holds, and a slot screen with a confirm step for delete. |
| `settings.go` | Actions with default keys, rebinding, and saving the bindings. |
| `game_test.go` | Testing a scene without a window, and a golden hash of a whole run. |

The game uses only Stable packages. A level larger than the window needs a camera, which `engine/view` provides; that package is Preview, so it may change in any minor release. [Make a top-down game](https://github.com/krapht-foundation/goje/blob/main/docs/topdown.md) shows how, and [Screens, actions, and saved settings](https://github.com/krapht-foundation/goje/blob/main/docs/game-flow.md) explains the screens.

## Test on both targets

`game_test.go` pins the `StateHash` of a run. A game for the web runs the same code in WebAssembly, so test it there too; the hash must be the same:

```sh
GOOS=js GOARCH=wasm go test -exec="$(go env GOROOT)/lib/wasm/go_js_wasm_exec" ./...
```

When you change a rule on purpose, run `go test`, read the new hash in the failure message, and paste it into `want`.

## Commands

Run them from this directory with `make`; `make help` lists them. The Goje commands use the version that `go.mod` requires, so you need to install nothing else.

| Command | What it does |
| --- | --- |
| `make run` | Plays the game in a window. |
| `make test` | Runs the tests. |
| `make test-wasm` | Runs the tests under WebAssembly. |
| `make vet` | Runs `go vet`. |
| `make check` | Vets and tests on desktop and web. |
| `make verify-native-wasm` | Runs the tests natively and under WebAssembly with `cmd/verify`; it needs Node and no docker. |
| `make verify` | Adds linux/amd64 in docker, so it needs a running docker daemon. |
| `make shot` | Writes `dist/shot/game.png`, the frame after `SHOT_TICKS` ticks (60) of the keys in `SHOT_KEYS`, without a window. |
| `make build` | Builds the web site into `dist/web` and the desktop application into `dist/desktop`. |
| `make smoke` | Builds `dist/web` and plays it in a headless Chrome, Chromium, or Edge with the steps in `smoke.txt`; pictures go to `dist/smoke`. |
| `make serve` | Builds, then serves the web build at http://localhost:8080. |
| `make package` | Writes the release archives and `SHA256SUMS` into `dist/release`. |
| `make clean` | Removes `dist` and the built binary. |

Press F3, or touch the screen with four fingers, to show the development overlay: frames per second, the update and draw time, the tick count, and the state hash. `main.go` turns it on with `DevOverlay`; delete that line to leave it out. [Build and package a game](https://github.com/krapht-foundation/goje/blob/main/docs/building.md) covers installers and signing.
