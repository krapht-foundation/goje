# Lesson 1: Move and draw

At the end of this lesson you have a window with a room in it and a tomato that you walk around with the arrow keys or **WASD**, or by tapping or clicking a point. **Space** plays a sound, and the walls of the room stop the tomato. The program is in `examples/tutorial/step1`, and it plans about 15 minutes.

On the screen, the finished program is a dark-blue window of 10 by 7 cells, 320 by 224 logical pixels, with a tiled floor inside a ring of grey walls and the tomato sprite near the top left. It stands still until you press a key, and then walks with its move animation. Pressing **Space** plays a short pop.

The program is the game that [`goje new`](../first-game.md) writes, with the name `tutorial`. If you prefer to start from your own copy, build the tool once from the repository root with `go build -o goje ./cmd/goje`. Then change to the directory above the checkout, which is outside the module, and run `goje/goje new -replace goje my-game`, as the first-game guide describes. Running `go run` on the tool from outside a module fails, so use the built binary. Compare the new `main.go` with the one in the directory above: the two differ only in the name.

The tutorial directories live inside the Goje checkout, which is the Go module `github.com/krapht-foundation/goje`. Their imports resolve to the checkout around them, so you build them with `go run` from the repository root and do not need `go mod tidy` or a `replace` line. The [tutorial index](README.md) lists what you need installed.

## The scene and the tick

A Goje game is a scene. A scene has four methods: `Enter` and `Exit` run when it starts and stops, `Update` changes the game, and `Draw` records a picture of it. Everything the game remembers is a field of the scene:

```go
// from examples/tutorial/step1/main.go lines 108-118
// scene is the whole game: where the tomato is, and where it is walking to.
type scene struct {
	board      level.Board
	tile       image.Rectangle
	idle, move sprite.Clip
	player     sprite.Player
	x, y       int // The tomato's feet, in logical pixels.
	goalX      int // A tapped point, if walking is true.
	goalY      int
	walking    bool
}
```

`Update` runs once per tick, sixty times a second, with the input of that tick and nothing else: it reads no clock and no random number. The same inputs in the same order therefore give the same game on every machine and on both targets. That property, called determinism, is what later lets a recording replay and a test play the game without a window.

```go
// from examples/tutorial/step1/main.go lines 127-152
// Update runs once per tick, 60 times a second, with the input of that tick.
func (s *scene) Update(tick engine.Tick) (engine.Transition, error) {
	in := tick.Input
	if in.Pressed.Has(engine.KeySpace) {
		tick.PlaySound(popCue)
	}
	dx := axis(in.Held, engine.KeyArrowLeft|engine.KeyA, engine.KeyArrowRight|engine.KeyD)
	dy := axis(in.Held, engine.KeyArrowUp|engine.KeyW, engine.KeyArrowDown|engine.KeyS)
	if press := in.PrimaryPress; press.Valid {
		s.goalX, s.goalY, s.walking = int(press.X), int(press.Y), true
	}
	if dx != 0 || dy != 0 {
		s.walking = false // The keyboard wins over an old tap.
	} else if s.walking {
		dx, dy = step(s.goalX-s.x), step(s.goalY-s.y)
		s.walking = dx != 0 || dy != 0
	}
	moved := s.walk(dx, 0)
	moved = s.walk(0, dy) || moved
	if moved {
		s.player.Step(s.move)
	} else {
		s.player.Step(s.idle)
	}
	return engine.Transition{}, nil
}
```

Read it from the top. Space asks the host for sound number 0. The two `axis` calls turn the held keys into a direction of -1, 0, or 1 on each axis. A tap or click arrives as `PrimaryPress` in logical pixels, the units of the window, and becomes a goal. A key beats an old tap, and without a key the tomato steps toward the goal until it is within a pixel.

Movement is one pixel per axis per tick, and one axis at a time, so a tomato that pushes diagonally into a wall keeps sliding along it:

```go
// from examples/tutorial/step1/main.go lines 154-163
// walk moves the tomato one pixel along one axis unless a wall is in the way, and
// reports whether it moved. Moving one axis at a time lets it slide along a wall.
func (s *scene) walk(dx, dy int) bool {
	x, y := s.x+dx, s.y+dy
	if (dx == 0 && dy == 0) || !s.standable(x-halfFoot, y) || !s.standable(x+halfFoot, y) {
		return false
	}
	s.x, s.y = x, y
	return true
}
```

This lesson keeps positions in whole pixels. [Lesson 2](02-level.md) replaces this hand-written wall test with the engine's collision and moves the game to fixed-point numbers.

## Update and Draw

`Draw` receives a canvas and records what to paint, in order, back to front. It never changes the game, so the same state always draws the same frame. Keeping the two apart is what makes the game replayable: all of the state that a recording checks is made by `Update`.

```go
// from examples/tutorial/step1/main.go lines 170-189
// Draw records the frame. It never changes the game.
func (s *scene) Draw(canvas engine.Canvas) {
	canvas.Clear(background)
	columns, rows := s.board.Size()
	for row := range rows {
		for column := range columns {
			x, y := float32(column*cell), float32(row*cell)
			if s.board.Walkable(column, row) {
				canvas.Rect(x, y, cell-1, cell-1, floor)
				canvas.Image(s.tile, x, y, cell, cell)
			} else {
				canvas.Rect(x, y, cell-1, cell-1, wall)
			}
		}
	}
	if frame, ok := s.player.Frame(); ok {
		x, y, w, h := frame.Destination(float32(s.x), float32(s.y), 1)
		canvas.Image(frame.Source, x, y, w, h)
	}
}
```

The ground is a rectangle and an image for each floor cell, and a plain rectangle for each wall. The tomato's frame comes from a sprite player, which `Update` advances with `player.Step` and `Draw` only reads.

## Load the project and start

The room, the ground tile, the sprite sheet, and the sound are files in the `assets` directory, embedded into the program so that one executable is the whole game. `goje.json` names the level and the ground tile, and `project.Load` checks them. The factory that `load` returns makes a new scene each time it is called, and a restart is nothing more than calling it again:

```go
// from examples/tutorial/step1/main.go lines 98-105
	factory := func() engine.Scene {
		return &scene{
			board: loaded.Level, tile: tile, idle: idle, move: move,
			// The tomato stands at the bottom of its cell.
			x: start.X*cell + cell/2, y: (start.Y+1)*cell - 2,
		}
	}
	return config, factory, nil
```

`platform.Run` opens the window with that configuration and runs the factory's scene on desktop and in the browser:

```go
// from examples/tutorial/step1/main.go lines 45-57
func main() {
	root, err := fs.Sub(files, "assets")
	if err != nil {
		log.Fatal(err)
	}
	config, factory, err := load(root)
	if err != nil {
		log.Fatal(err)
	}
	if err := platform.Run(context.Background(), config, factory); err != nil {
		log.Fatal(err)
	}
}
```

The tomato's position is where the level's `tomato` placement says. The window's size is the room's size in cells times 32 pixels, so editing `assets/arena.json` in the [Level Builder](../levels.md) changes the window.

## Run it

On the desktop, from the repository root:

```sh
go run ./examples/tutorial/step1
```

For the web, build the page with the real tool and serve it from any local HTTP server. Opening the file directly does not work, because browsers do not load WebAssembly from `file:` URLs:

```sh
go run ./cmd/goje build -target web -name tutorial -o .build/tutorial ./examples/tutorial/step1
python3 -m http.server -d .build/tutorial/web 8080
```

Then open `http://localhost:8080`. The [building guide](../building.md) explains the output.

## Try it

- Hold two arrow keys at once and walk into a corner. The tomato slides along the wall instead of stopping, because `walk` moves one axis at a time.
- Change `halfFoot` to 12 and run again. The feet are wider, so the tomato stops farther from each wall. The test stays green.
- Open `assets/arena.json` in the Level Builder, draw a wall, and run again. No code changes.
- Run `go test ./examples/tutorial/step1`. The test steps the scene with scripted keys and checks that five ticks to the right move the tomato five pixels and that a wall stops it.
- Delete the `Space` check from `Update`. The game still runs, and the sound is gone. The test stays green.

## What this lesson leaves out

The sound is played but not explained. [Lesson 5](05-sound.md) covers it.

## Next

[Lesson 2](02-level.md) loads the level into the engine's collision world. Guides used here: [Start your first game](../first-game.md), [Author a level](../levels.md), and [Build and package a game](../building.md).
