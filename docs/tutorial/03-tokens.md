# Lesson 3: Tokens

At the end of this lesson the room holds three tokens to collect and a chaser that patrols it. Walking over a token takes it away, and touching the chaser sends the tomato back to the start with the tokens in place again. The program is in `examples/tutorial/step3`, and it plans about 15 minutes.

On the screen, the room of lesson 2 now has three small cyan squares, the tokens, near the top-right, bottom-right, and left sides, and a larger magenta square, the chaser, that patrols a loop through the middle rows. Walking over a cyan square removes it. There is no score and no sound.

The lesson adds three ideas to the program of [lesson 2](02-level.md): the level says what is where while the game says what each thing means, a trigger tells the game that two things began to overlap, and a restart builds the scene again from nothing.

## Placements say where

The level file now has more than the tomato. A placement has an ID that is unique in the level, a kind, and a cell, and the kind is a word that only the game gives meaning to:

```json
  "placements": [
    {"id": 1, "kind": "tomato", "x": 1, "y": 1},
    {"id": 2, "kind": "token", "x": 12, "y": 1},
    {"id": 3, "kind": "token", "x": 12, "y": 7},
    {"id": 4, "kind": "token", "x": 1, "y": 5},
    {"id": 5, "kind": "waypoint", "x": 2, "y": 3},
    {"id": 6, "kind": "waypoint", "x": 11, "y": 3},
    {"id": 7, "kind": "waypoint", "x": 11, "y": 5},
    {"id": 8, "kind": "waypoint", "x": 2, "y": 5}
  ]
```

The loader reads the placements in order and sorts them into what the game needs: the start, the tokens with a trigger shape for each, and the waypoints of the chaser's route. The level does not know what a token is, so a new kind is a new `case` and no change to the file format:

```go
// from examples/tutorial/step3/main.go lines 84-103
	// The level says where things are, and the game decides what each kind of placement means.
	var (
		start    level.Placement
		tokens   []level.Placement
		route    []fixed.Vec2
		triggers []collide.Shape
	)
	for p := range loaded.Level.Placements() {
		switch p.Kind {
		case "tomato":
			start = p
		case "token":
			tokens = append(tokens, p)
			triggers = append(triggers, collide.Shape{
				ID: uint64(p.ID), Footprint: box(centre(p), tokenHalf), Vertical: bodyHeight,
			})
		case "waypoint":
			route = append(route, centre(p))
		}
	}
```

A token's collision shape keeps the placement's ID as its own ID. That is how a collision event, which names a shape, finds the token that it is about.

## A trigger zone

A solid stops a body, and a trigger does not. A trigger only reports. The world is built from the walls and the token triggers together, and it does not change after that, so collecting a token does not take its trigger out of the world:

```go
// from examples/tutorial/step3/main.go lines 110-117
	// The world holds one solid for each wall cell of the level and one trigger for each
	// token. It never changes, so collecting a token does not remove its trigger.
	solids, _, err := collide.LevelShapes(loaded.Level, wallHeight)
	if err != nil {
		return platform.Config{}, nil, fmt.Errorf("read the walls: %w", err)
	}
	columns, rows := loaded.Level.Size()
	world, err := collide.New(columns, rows, solids, triggers)
```

The game's own list is what changes. Each scene keeps its tokens in a list and a tracker that remembers which triggers the tomato overlaps. Every tick the tracker compares the body with the triggers and returns events, and the game acts on each event that is an enter. An enter is reported once, when the overlap begins, so standing on a token collects it once and walking back over the empty spot collects nothing:

```go
// from examples/tutorial/step3/main.go lines 221-227
	// The tracker reports each token that the tomato has just started to overlap, once.
	s.events = s.tracker.Update(s.events[:0], []collide.Shape{s.body()})
	for _, event := range s.events {
		if event.Enter {
			s.collect(event.Trigger)
		}
	}
```

```go
// from examples/tutorial/step3/main.go lines 237-240
// collect removes the token with the given ID from the game.
func (s *scene) collect(id uint64) {
	s.tokens = slices.DeleteFunc(s.tokens, func(p level.Placement) bool { return uint64(p.ID) == id })
}
```

## A chaser

The chaser is a plain structure with a position, a list of waypoints, and the index of the one it walks to. Each tick it moves a step toward that waypoint on each axis, and when it arrives it turns to the next one and starts again from the first after the last:

```go
// from examples/tutorial/step3/main.go lines 167-174
// chaser patrols a list of waypoints, one after the other and then from the first again.
// It walks straight lines and does not look at walls, so a level has to put its waypoints
// where the way between them is open.
type chaser struct {
	pos   fixed.Vec2
	route []fixed.Vec2
	next  int // The index of the waypoint that it walks to.
}
```

```go
// from examples/tutorial/step3/main.go lines 176-186
// update walks one tick toward the next waypoint and turns to the one after it on arrival.
func (c *chaser) update() {
	goal := c.route[c.next]
	c.pos = c.pos.Add(fixed.Vec2{
		X: (goal.X - c.pos.X).Clamp(-chaserSpeed, chaserSpeed),
		Y: (goal.Y - c.pos.Y).Clamp(-chaserSpeed, chaserSpeed),
	})
	if c.pos == goal {
		c.next = (c.next + 1) % len(c.route)
	}
}
```

It does not look at walls, and it plans no route. It follows the straight lines between the waypoints, so the level has to put those where the way is open. Its speed is one pixel a tick, half the tomato's, so the tomato can outrun it and, from behind, catch it. A game with many units that must find their own way needs more than this, and the [navigation guide](../navigation.md) explains routes, flow fields for crowds, and steering.

## Restart builds a new scene

When the tomato touches the chaser, `Update` asks for a restart. The runtime calls the scene factory again, and the factory returns a scene whose fields are the starting values:

```go
// from examples/tutorial/step3/main.go lines 228-233
	s.chaser.update()
	// Touching the chaser sends the tomato back: a restart builds a fresh scene.
	chaserBody := collide.Shape{Footprint: box(s.chaser.pos, chaserHalf)}
	if _, _, touching := collide.Separation(s.body(), chaserBody); touching {
		return engine.Restart(), nil
	}
```

Nothing is reset by hand. A scene that is rebuilt cannot keep a stray value from the last try, and a restart cannot forget a field that a later lesson adds. The one care is a field that the scene changes while the factory shares it between scenes. The list of tokens is that, since collecting removes from it, and so each scene gets its own copy:

```go
// from examples/tutorial/step3/main.go lines 143-145
			// Collecting removes tokens, so each scene needs its own list.
			tokens: slices.Clone(tokens),
			chaser: chaser{pos: route[0], route: route, next: 1},
```

## Check it

The test walks the tomato along the top row over the first token, checks the count, and walks it back over the empty spot:

```go
// from examples/tutorial/step3/main_test.go lines 42-57
func TestWalkingOverATokenCollectsIt(t *testing.T) {
	hold, current := start(t)
	if got := len(current().tokens); got != 3 {
		t.Fatalf("the level starts with %d tokens, want 3", got)
	}
	// The token at the east end of the top row is 11 cells away, 176 ticks at two pixels each.
	hold(engine.KeyD, 200)
	if got := len(current().tokens); got != 2 {
		t.Fatalf("%d tokens are left after walking over one, want 2", got)
	}
	// Walking back over the spot does not collect anything again.
	hold(engine.KeyA, 40)
	if got := len(current().tokens); got != 2 {
		t.Fatalf("%d tokens are left after walking back, want 2", got)
	}
}
```

Another test lets the chaser catch the tomato and checks that the new scene has the tomato back at the start. Run both with `go test ./examples/tutorial/step3`.

## Run it

On the desktop, from the repository root:

```sh
go run ./examples/tutorial/step3
```

For the web:

```sh
go run ./cmd/goje build -target web -name tutorial -o .build/tutorial ./examples/tutorial/step3
python3 -m http.server -d .build/tutorial/web 8080
```

Then open `http://localhost:8080`.

## Try it

The tests are tied to the values that ship with the lesson, a speed, a route, and a number of tokens. A change that alters one of them turns a test red on purpose, and each item below says whether the tests stay green or which one fails and why.

- Collect a token, then walk back over its cell. Nothing happens a second time. No code changes, and the tests stay green.
- Let the chaser catch you. The room resets, and all three tokens are back. The tests stay green.
- Move a `waypoint` placement in `assets/arena.json` to make the chaser patrol a different route. Keep the way between two waypoints open. `TestChaserFollowsItsWaypoints` goes red, because it assumes the second waypoint is 9 cells from the first.
- Change `chaserSpeed` to `2 * pixel`. The chaser is now as fast as the tomato, and the level is much harder. `TestChaserFollowsItsWaypoints` and `TestTouchingTheChaserRestartsTheLevel` go red, because both count ticks at one pixel a tick.
- Add a fourth `token` placement in an open cell, with an ID that no other placement has. A duplicate ID makes `project.Load` fail with `duplicate placement ID`. The program needs no code change, but `TestWalkingOverATokenCollectsIt` goes red on purpose, because it expects three tokens.

## What this lesson leaves out

There is no score yet, and a collected token only disappears. [Lesson 4](04-score.md) counts them.

## Next

[Lesson 4](04-score.md) draws a score and a message with the built-in font. Guides used here: [Author a level](../levels.md#add-and-remove-placements), [Move and collide in your game](../collision.md#build-a-world-from-a-level), and [Move crowds across your board](../navigation.md).
