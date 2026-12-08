# {{.Name}}

A game made with [Goje](https://github.com/krapht-foundation/goje). It needs Go 1.27.4 or newer. A desktop window also needs cgo, a C compiler, and a graphics driver with OpenGL 3.3, as the [playground guide](https://github.com/krapht-foundation/goje/blob/main/docs/playground.md#prerequisites) lists.

This starting point has one empty scene and no assets. When you add art, sounds, or levels, list them in an `assets/goje.json` or an `assets/assets.json` and check them with `goje assets assets`, as [Declare and reload assets](https://github.com/krapht-foundation/goje/blob/main/docs/assets.md) describes.

## While you develop

Press F3, or touch the screen with four fingers, to show the development overlay: frames per second, the update and draw time of a tick in microseconds, the tick count, the scene's state hash if it has one, and the view size and scale. `main.go` turns it on with `DevOverlay`; delete that line to leave it out.

Once you add an `assets` directory, `go run github.com/krapht-foundation/goje/cmd/goje dev` builds the game with the build tag `goje_dev` and runs it with its assets read from that directory, on the web at http://127.0.0.1:8090/ by default or with `-target desktop`; without the directory it stops with an error. It does not rebuild on a code change: stop it and run it again. A game that watches its assets with `assets.NewWatcher` sees an asset change without a restart, as [Declare and reload assets](https://github.com/krapht-foundation/goje/blob/main/docs/assets.md#reload-while-you-develop) shows.

## Commands

Run them from this directory. The `go run` commands use the Goje that `go.mod` requires, so you need to install nothing else.

| Command | What it does |
| --- | --- |
| `go run .` | Plays the game in a window. |
| `go test ./...` | Runs the game's tests, once you have written some. |
| `go run github.com/krapht-foundation/goje/cmd/goje build -name {{.Name}}` | Builds the web site into `dist/web` and the desktop application into `dist/desktop`. |
| `python3 -m http.server -d dist/web 8080` | Serves the web build at http://localhost:8080. Open it from a server, not as a file. |
| `go run github.com/krapht-foundation/goje/cmd/goje package -name {{.Name}} -version 0.1.0` | Writes the release archives and `SHA256SUMS` into `dist/release`. |

The [tutorial](https://github.com/krapht-foundation/goje/blob/main/docs/tutorial/README.md) grows a game from a scene like this one, and [Build and package a game](https://github.com/krapht-foundation/goje/blob/main/docs/building.md) covers installers and signing.
