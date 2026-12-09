# Start your first game

`goje new` creates a small game that you can run, change, and ship. It is a tomato that walks around a room: arrow keys or **WASD** move it, a tap or a click walks it toward the point, **Space** makes a sound, and walls stop it. The room, the ground tile, the sprite, and the sound are files you can replace without touching the code.

## Create and run it

You need Go 1.27.4 or newer, the version in Goje's `go.mod`. With the default `GOTOOLCHAIN` setting, an older Go (1.21 or newer) downloads 1.27.4 by itself, for `go install` as well as for the build of your game. If that download fails, for example with a 404 for a newer toolchain that the module's `toolchain` line names, set `GOTOOLCHAIN=go1.27.4` for the command, as in `GOTOOLCHAIN=go1.27.4 go install ...`, or install Go 1.27.4 or newer from go.dev. With `GOTOOLCHAIN=local` the build stops with `requires go >= 1.27.4`. `goje new` writes that version into the new game's `go.mod`, and not the version of your toolchain; a release may raise it in a minor release and says so in its notes, as the [stability guide](stability.md#go-version) describes.

Install the tool from the release, which puts `goje` in `$(go env GOBIN)`, or in `$(go env GOPATH)/bin` when `GOBIN` is unset, so make sure that directory is on your `PATH`. Then create the game. A `goje` built from a release writes a `go.mod` that requires that release, with no `replace` line:

```sh
go install github.com/krapht-foundation/goje/cmd/goje@v0.5.0
goje new my-game
cd my-game
go mod tidy
go run .
```

To work on Goje itself, build the tool from a checkout and pass the checkout's path, so that the new game builds against your changes: `go build -o goje ./cmd/goje` in the checkout, then `goje new -replace PATH_TO_CHECKOUT my-game` from the directory above it. That game's `go.mod` requires the placeholder version `v0.0.0`, which only the `replace` line makes real, so it builds against your checkout and nothing else, and the command says so when it finishes. The `replace` path is relative to the game when the checkout is inside the game's directory or beside it, and absolute otherwise. The command also writes a `go.work` that uses the game and the checkout, which takes Goje's dependencies and their checksums from the checkout, so `go run .` and `go vet ./...` work at once with no `go mod tidy` and no network; the next steps it prints leave `go mod tidy` out. Delete `go.work` to build against the `replace` line alone, and run `go mod tidy` first. To depend on a release, install the tool with `go install github.com/krapht-foundation/goje/cmd/goje@VERSION` and run `goje new` without `-replace`.

`goje new` refuses to write into a directory that already has anything in it, and it never overwrites a file. The name must use lowercase letters, digits, and hyphens. Use `-module example.org/studio/my-game` to choose the Go module path, which is `example.com/my-game` by default. Flags may come before or after the name. Add `-empty` to get a scene that draws a blank window, with no sample assets and no tomato code (it has the same `Makefile`), when you already know the game you will write; the rest of this guide reads the default game.

The command writes `go.mod`, `main.go`, an `assets` directory, a `Makefile` with the targets `run`, `test`, `test-wasm`, `vet`, `check`, `verify-native-wasm`, `verify`, `shot`, `build`, `smoke`, `serve`, `package`, and `clean` (`make help` lists them), a `smoke.txt` step file that `make smoke` plays in a headless browser, a `README.md` that lists them, and a `.gitignore` for `dist` and the game's binary. `go mod tidy` records Goje's dependencies in `go.sum`, and it needs a network unless they are already in your module cache. A game on a release needs it before it builds, and `go build` says `missing go.sum entry` and suggests `go get` until then: run `go mod tidy` instead, because `go get` of a Goje package does not write what the game needs.

Press F3 while the game runs to see its frame times and state hash: the scaffold turns on the [development overlay](runtime.md#development-overlay). `goje dev` runs the game with its assets read from the `assets` directory, as [Declare and reload assets](assets.md#reload-while-you-develop) describes.

## Start from a template for a genre

A game needs more than a scene: a title, a pause menu, a settings screen where the player rebinds the keys, and a test that pins what a run does. Writing those again for every game is most of the first day, so `goje new` can write them for you:

```sh
goje new -template topdown my-game
```

The `topdown` template is a small game on a square grid seen from above. A player walks through a room that a text layout describes, is stopped by walls, and collects coins that are triggers of the collision world. The game opens on a title and is paused with Escape or the gamepad's Start button, and its settings screen, from the title or from the pause menu, rebinds the movement keys and saves them, so a rebind survives a restart. The title (Load game) and the pause menu (Save / load) open a list of three save slots. Each shows what it holds, such as `3/5 coins, 0:10`, or `empty`; a slot offers save from the pause menu, load, and delete, which asks first. A slot is a scene snapshot in a [`save`](replays.md#save-and-load) envelope in the platform store, so it survives a reload and is refused when damaged or saved for another room. A recording that loads a slot cannot be replayed, because the store is not part of the recorded input. Its `game_test.go` plays a fixed route through `Runtime.Step` and pins `Runtime.StateHash`, which is how you learn that a change altered what a run does, and it checks the pause, the walls, the pickup, the rebind and its persistence, and a save, a load, and a delete in the slots. Its README ends with the WebAssembly test line, and it has the same `Makefile` as every game that `goje new` writes.

The template is source for you to copy and change, not an API: the files carry comments that say what each one teaches, and a later Goje release may write a different game. It uses only Stable packages and no assets, so it has no `assets` directory until you add one. `-template` cannot be combined with `-empty`. The name, `-module`, and `-replace` work as above, and the flags may come after the name. [Make a top-down game](topdown.md) explains the collision ranges, the camera for a larger room, and the draw order that the template leaves out, and [Screens, actions, and saved settings](game-flow.md) explains its screens.

## Read the code

`main.go` is one file of about two hundred lines, and the part that is your game is the `scene` type:

- `Update` runs sixty times a second with that tick's input. It moves the tomato one pixel at a time, along one axis at a time so it slides along a wall, and asks for a sound when you press Space.
- `Draw` only records what to paint. It never changes the game, so the same state always draws the same frame.
- `load` reads the assets with [`project.Load`](../project/project.go), packs the ground tile and the sprite into one image with `platform.Pack`, and returns the window settings and a factory that makes a fresh scene. Returning a new scene is how a restart works.

The same code runs in a desktop window and in a browser. Nothing in it names a platform.

When you change `Update`, test the rule without a window, as [Test your scene](runtime.md#test-your-scene) shows.

The tomato, its sprite and sound, the room, and the window title that `load` sets, which names the tomato's controls, are placeholders: replace them with your own when you make your game, and change the `Title` in `load` and the comment at the top of `main.go` with them.

## Change the room

Open `assets/arena.json` in the [Level Builder](levels.md). A `#` cell is a wall and a `.` cell is floor. The `tomato` placement says where the tomato starts. The window grows or shrinks to fit the room, and each cell is 32 pixels square.

Draw a ground tile in the [Tile Maker](playground.md#draw-a-ground-tile-in-the-browser), a 32 by 16 pixel PNG, and save it as `assets/floor.png`. The tile is 32 by 16 pixels even though a cell is 32 by 32; the [top-down guide](topdown.md#draw-ground-in-tiles-that-fit-your-cells) explains how to declare a ground size that fits a square cell. Make a sound in the [Sound Maker](playground.md#make-a-sound-effect-in-the-browser) and save it as `assets/pop.wav`. To change the tomato, draw a sheet in the [Pixel Art Maker](playground.md#draw-pixel-art-in-the-browser), describe its `idle` and `move` clips in the [Sprite Clip Editor](playground.md#author-sprite-clips-in-the-browser), and save both as `assets/tomato.png` and `assets/tomato.json`.

Check the files before you run the game. From your game's directory:

```sh
go run github.com/krapht-foundation/goje/cmd/projectcheck assets
```

## Build and package it

From your game's directory, build for the web and for the system you are on:

```sh
goje build -name my-game -version 0.1.0
```

The command writes `dist/web`, a static site you can upload anywhere, and `dist/desktop`, the native application. See [Build and package a game](building.md) for installable web apps, release archives, and signed updates.

## Check that it still works

In a Goje checkout, `make smoke-goje-new` does everything above in a scratch directory: it creates a game, builds it for the web, opens it in Chromium, and checks that the tomato is drawn, moves by key and by tap, and stops at a wall. A test in `cmd/goje` also builds a fresh game for the desktop and for WebAssembly, so the template cannot fall behind the packages it uses, and does the same for a game made with `-template topdown`, whose own tests it runs on the desktop. The same smoke then writes a top-down game, runs its tests natively and under WebAssembly, builds it for the web, and plays it in Chromium: it leaves the title, walks, stops at a wall, pauses, moves by a key that it rebound in the settings screen, saves to a slot, walks away and loads it, and loads it again after a reload. `make smoke-goje-new-desktop` builds a fresh game with `goje build`, runs the built program for five seconds to see that it opens and stays open, and runs the game's own scene on the native host for 60 updates with Space pressed once, which must present frames. It then does the same for the top-down template, with Enter pressed to leave the title and the right arrow held. It needs a display, so run it under `xvfb-run -a` on Linux. It does not play the sound: a game cannot select the Null audio device, so the host opens the real device, or logs `audio unavailable` on a machine with none, and the script prints that log. Whether the pop is audible, and the web build's Space key, are not checked.

## If your game has a title screen

The scaffold's scene returns `engine.Restart()` and `engine.Replace`, which suit a game with one screen. A game with a title, a game, and a game-over screen is simpler on the [`engine/flow`](../engine/flow) package, whose screens have their own `Update` result type, so decide before you grow the scaffold. [Lesson 6](tutorial/06-ship.md) shows the title and the play screen.

## Next step

The [tutorial](tutorial/README.md) builds a game like this one in six lessons, starting from the code of `goje new`, and ends with a title screen, a saved best score, and a packaged release.

If your game is seen from above, with a camera that scrolls over a level larger than the screen, read [Make a top-down game](topdown.md) next. It covers the vertical ranges that collision wants, the camera, picking a cell from a click, and drawing in y order.

If your game is seen from the side, with a hero that runs over slopes and jumps onto ledges, read [Make a side-on platformer](sideon.md) next. It covers the lane convention, the units of speed, how a level describes ground, and the space of a platformer.
