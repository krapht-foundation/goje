# {{.Name}}

A game made with [Goje](https://github.com/krapht-foundation/goje). It needs Go 1.27.4 or newer. A desktop window also needs cgo, a C compiler, and a graphics driver with OpenGL 3.3, as the [playground guide](https://github.com/krapht-foundation/goje/blob/main/docs/playground.md#prerequisites) lists.

## Commands

Run them from this directory. The `go run` commands use the Goje release that `go.mod` requires, so you need to install nothing else.

| Command | What it does |
| --- | --- |
| `go run .` | Plays the game in a window. |
| `go test ./...` | Runs the game's tests, once you have written some. |
| `go run github.com/krapht-foundation/goje/cmd/projectcheck assets` | Checks the level, tile, sprite, and sound files. |
| `go run github.com/krapht-foundation/goje/cmd/goje build -name {{.Name}}` | Builds the web site into `dist/web` and the desktop application into `dist/desktop`. |
| `python3 -m http.server -d dist/web 8080` | Serves the web build at http://localhost:8080. Open it from a server, not as a file. |
| `go run github.com/krapht-foundation/goje/cmd/goje package -name {{.Name}} -version 0.1.0` | Writes the release archives and `SHA256SUMS` into `dist/release`. |

[Start your first game](https://github.com/krapht-foundation/goje/blob/main/docs/first-game.md) explains the code, and the [tutorial](https://github.com/krapht-foundation/goje/blob/main/docs/tutorial/README.md) grows it into a game with a score, sounds, a title screen, and a saved best score. [Build and package a game](https://github.com/krapht-foundation/goje/blob/main/docs/building.md) covers installers and signing.
