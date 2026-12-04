# Lesson 2: A level

At the end of this lesson the tomato walks in a larger room that comes from an authored file, and the engine's collision decides where walls stop it. The tomato halts flush against a wall, to the last fraction of a pixel, and slides along it when you hold a second direction. The program is in `examples/tutorial/step2`, and it plans about 15 minutes.

On the screen, the window is 14 by 9 cells, 448 by 288 logical pixels, with a ring of walls and three blocks of wall inside, and the tomato near the top left. It stops flush against each wall and slides along it. There is no sound.

The lesson changes three things from [lesson 1](01-move.md): the level file, the position type, and the movement. The sound is left out until [lesson 5](05-sound.md).

## The level is a file

A level is a grid of text. A `#` is a wall, a `.` is floor, and a placement names a thing at a cell. The room of this lesson is 14 cells wide and 9 high, with a wall all round and some blocks inside:

```json
  "rows": [
    "##############",
    "#............#",
    "#.###....###.#",
    "#............#",
    "#....####....#",
    "#............#",
    "#.###....###.#",
    "#............#",
    "##############"
  ],
```

`project.Load` reads this file through `goje.json`, as before. The game then asks the level for its walls once, when it starts. Nothing in the code names the size of the room, so a different file gives a different room. The [level guide](../levels.md) shows how to draw one in the Level Builder, and the [level specification](../../specs/level-v1.md) states the format.

## Fixed-point positions

Positions are no longer integers of pixels. They are `fixed.Num` values, whole numbers that stand for fractions of a cell. A cell is `fixed.One`, which is 256 units, and a pixel is a thirty-second of it, 8 units. Test failures print raw units, so a right edge of 3328 in a failure message is 13 cells:

```go
// from examples/tutorial/step2/main.go lines 35-39
	// pixel is one logical pixel in the fixed-point unit of the ground plane, where a
	// whole cell is fixed.One.
	pixel fixed.Num = fixed.One / cell
	// speed is how far the tomato walks in one tick along each axis.
	speed = 2 * pixel
```

Why not `float64`? Floating-point results can differ in the last bit between an arm64 Mac, an amd64 PC, and a browser, because compilers may fuse operations in different ways. A tomato that is a hair left of where it should be on one machine is a replay that no longer matches and an online match that has split in two. Integer arithmetic gives the same bits everywhere. The [math guide](../math.md) has the measurements and the rest of the package.

The speed is two pixels a tick, so the tomato is now faster than in lesson 1. Moving the same distance takes the same number of ticks on every machine.

Drawing is the one place where the numbers become floats, because the canvas takes pixels. `px` does that, and nothing reads the result back into the game:

```go
// from examples/tutorial/step2/main.go lines 202-204
// px converts a distance on the ground plane to logical pixels for drawing. This is
// the one place where the tutorial leaves fixed-point numbers.
func px(n fixed.Num) float32 { return float32(n.Float64() * cell) }
```

## Walls by exact collision

The footprint of the tomato is a rectangle on the ground, and the vertical extents say what can touch what. A body is blocked only by a solid whose extent overlaps its own, so a flying thing could pass over a wall that a walking thing cannot:

```go
// from examples/tutorial/step2/main.go lines 47-52
	// half is how far the tomato's footprint reaches from its middle, the part of it that hits walls.
	half = fixed.Vec2{X: 6 * pixel, Y: 4 * pixel}
	// wallHeight and bodyHeight are vertical extents. A body is blocked only by a
	// solid whose extent overlaps its own.
	wallHeight = collide.Interval{Bottom: 0, Top: 32}
	bodyHeight = collide.Interval{Bottom: 0, Top: 16}
```

The world holds one solid for each `#` cell. It is built once in `load` and never changes:

```go
// from examples/tutorial/step2/main.go lines 85-89
	// The world holds one solid for each wall cell of the level. It never changes.
	world, err := collide.FromLevel(loaded.Level, wallHeight)
	if err != nil {
		return platform.Config{}, nil, fmt.Errorf("build the world: %w", err)
	}
```

`Update` asks the world to move the body by the wanted step. The answer says how far it really went. The world moves along the X axis first and then along Y, stops the body flush against the nearest solid on each axis, and lets the other axis go on, which is the sliding of lesson 1 without the hand-written test:

```go
// from examples/tutorial/step2/main.go lines 151-156
	// Move stops the body flush against a wall and reports how far it really went.
	result, err := s.world.Move(s.body(), dx*speed, dy*speed)
	if err != nil {
		return engine.Transition{}, fmt.Errorf("move the tomato: %w", err)
	}
	s.pos = s.pos.Add(result.Moved)
```

The body is built from the position each tick, and so there is only one number to keep in step:

```go
// from examples/tutorial/step2/main.go lines 165-168
// body is the tomato's footprint as a collision shape.
func (s *scene) body() collide.Shape {
	return collide.Shape{ID: 1, Footprint: box(s.pos, half), Vertical: bodyHeight}
}
```

The sweep covers the whole step, so a large speed cannot jump over a thin wall. The [collision guide](../collision.md) covers this, bodies that block each other, round shapes, and queries.

## Check it

The test of this lesson steps the scene with scripted keys and checks the stopping point exactly, not within a tolerance:

```go
// from examples/tutorial/step2/main_test.go lines 51-64
func TestWallStopsTomatoFlush(t *testing.T) {
	hold, current := start(t)
	// The room is 14 cells wide and 9 high, with a wall one cell thick all round.
	hold(engine.KeyD, 300)
	if got, want := current().body().Footprint.Max.X, fixed.FromInt(13); got != want {
		t.Fatalf("right edge is %d after walking into the east wall, want exactly %d", got, want)
	}
	// Holding down as well slides along the wall to the corner.
	hold(engine.KeyD|engine.KeyS, 300)
	if got, want := current().body().
		Footprint.Max, (fixed.Vec2{X: fixed.FromInt(13), Y: fixed.FromInt(8)}); got != want {
		t.Fatalf("corner is %v, want %v", got, want)
	}
}
```

The right edge of the footprint must be exactly at 13, the inner face of the east wall. That check is possible because positions are integers. Run it with `go test ./examples/tutorial/step2`.

## Run it

On the desktop, from the repository root:

```sh
go run ./examples/tutorial/step2
```

For the web:

```sh
go run ./cmd/goje build -target web -name tutorial -o .build/tutorial ./examples/tutorial/step2
python3 -m http.server -d .build/tutorial/web 8080
```

Then open `http://localhost:8080`.

## Try it

The tests are tied to the values that ship with the lesson, a speed, a room, and a body height. A change that alters one of them turns a test red on purpose, and each item below says whether the tests stay green or which one fails and why.

- Hold down until the tomato is level with the three-wide block at the left of the third row from the top, then hold right and down together. The tomato stops against the block's left face and slides down along it. No code changes, and the tests stay green.
- Change `speed` to `4 * pixel`. The tomato still stops flush at every wall, because the sweep covers the whole step, and `TestWallStopsTomatoFlush` stays green. `TestInnerWallStopsTomato` goes red on purpose: it holds down for 20 ticks assuming two pixels a tick, so the tomato is in another row when it turns right.
- Make `half` wider in X, such as `8 * pixel`, and watch the tomato stop earlier at each wall. The tests stay green.
- Edit `assets/arena.json` and add a row after the third one, and check that the window grows. Both wall tests go red, because they assume the shipped room: the corner is a row lower, and the rows of the blocks have moved. Check the directory with `go run ./cmd/projectcheck examples/tutorial/step2/assets`, as the [level guide](../levels.md#validate-a-project-from-the-command-line) describes.
- Set `bodyHeight` to `collide.Interval{Bottom: 40, Top: 56}`. The body is now above the walls, which are 32 high, so the tomato walks through them and still stops at the edge of the room. Both wall tests go red, since the tomato no longer stops at any wall, only at the room's edge.

## What this lesson leaves out

Routing around the block is not part of the tutorial. The [navigation guide](../navigation.md) covers it.

## Next

[Lesson 3](03-tokens.md) places tokens and a patrolling chaser from the same file. Guides used here: [Author a level](../levels.md), [Move and collide in your game](../collision.md), and [Why Goje has its own math](../math.md).
