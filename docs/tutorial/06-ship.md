# Lesson 6: Ship it

At the end of this lesson the game opens on a title screen, plays a level, goes back to the level when the chaser wins and back to the title when the level is cleared, remembers the best score between runs, and builds into archives for the desktop and the web. The program is in `examples/tutorial/step6`, and it plans about 15 minutes.

On the screen, the game opens on a dark title with `Tomato Run` in large lavender letters, and below it `Best score: 0` and `Press Enter or tap to start` in gold. The level then looks as in lesson 5, with the bar reading `Score 0   Best 0`. When the level is cleared, the message reads `Level cleared! Press Enter`. A pop sounds for each token.

The lesson adds screens and a saved value to the program of [lesson 5](05-sound.md), proves with a recording that the game is still deterministic, and then packages it.

## Screens

The title and the level are two scenes, and the `flow` package keeps them in a stack. `flow.New` takes the factory of the first screen and returns one scene for the runtime. A screen's `Update` returns what the stack does next, and `flow.Replace` swaps the top screen for a new one. The title replaces itself with a level when the player presses Enter or taps:

```go
// from examples/tutorial/step6/title.go lines 12-18
// title is the first screen: the best score and how to start.
type title struct {
	session *session
	face    font.Face
	size    image.Point
	play    flow.Factory
}
```

```go
// from examples/tutorial/step6/title.go lines 24-30
// Update starts the level when the player confirms.
func (t *title) Update(tick engine.Tick) (flow.Result, error) {
	if confirmed(tick.Input) {
		return flow.Replace(t.play), nil
	}
	return flow.Result{}, nil
}
```

```go
// from examples/tutorial/step6/title.go lines 46-49
// confirmed reports whether the player pressed Enter or tapped.
func confirmed(in engine.Input) bool {
	return in.Pressed.Has(engine.KeyEnter) || in.PrimaryPress.Valid
}
```

The title and the level start each other, so their factories name each other. The factory of the level builds a fresh scene every time, and a try that ends goes to a new level scene and not to a reset of the old one, for the reason of [lesson 3](03-tokens.md):

```go
// from examples/tutorial/step6/main.go lines 182-201
	// The best score outlives every level, so the screens share one session. The title
	// and the level start each other, and so they name each other's factories.
	best := newSession(store, meta)
	var menu, play flow.Factory
	menu = func() flow.Scene {
		return &title{session: best, face: face, size: image.Pt(columns*cell, rows*cell), play: play}
	}
	play = func() flow.Scene {
		return &scene{
			board: loaded.Level, world: world, tile: tile, idle: idle, move: move, face: face,
			pos:     centre(start),
			tracker: collide.NewTracker(world),
			// Collecting removes tokens, so each scene needs its own list.
			tokens:  slices.Clone(tokens),
			chaser:  chaser{pos: route[0], route: route, next: 1},
			session: best, menu: menu, retry: play,
		}
	}
	// The stack of screens is one scene to the runtime. The title is at the bottom.
	return config, flow.New(menu), nil
```

The level's `Update` now returns a `flow.Result`. A cleared level saves the score and waits for Enter, which goes back to the title. The chaser touching the tomato saves the score and replaces the level with a new one:

```go
// from examples/tutorial/step6/main.go lines 291-305
	// A cleared level is over: the chaser no longer matters, and the player leaves it.
	if s.cleared() {
		s.session.finish(s.score)
		if confirmed(in) {
			return flow.Replace(s.menu), nil
		}
		return flow.Result{}, nil
	}
	// Touching the chaser ends the try, and the level starts again with a fresh scene.
	chaserBody := collide.Shape{Footprint: box(s.chaser.pos, chaserHalf)}
	if _, _, touching := collide.Separation(s.body(), chaserBody); touching {
		s.session.finish(s.score)
		return flow.Replace(s.retry), nil
	}
	return flow.Result{}, nil
```

The [game flow guide](../game-flow.md) covers pause screens that sit above a level, rebindable actions, and gamepads.

## Why the scene is rebuilt, and where the best score lives

A rebuilt scene starts clean, so everything that has to outlast a try must live outside it. Here that is the session, which holds the best score and the store that keeps it. The factories close over one session and hand it to every screen that they make:

```go
// from examples/tutorial/step6/session.go lines 25-30
// session is what outlasts a level: the best score and the store that keeps it.
type session struct {
	store platform.Store // Nil when the game cannot save.
	meta  replay.Meta
	best  int
}
```

## Save the best score

`platform.NewStore` opens a place to keep small values, a file in the user's configuration directory on desktop and the browser's local storage on the web. A game that cannot open one plays without saving, and `main` says so and goes on:

```go
// from examples/tutorial/step6/main.go lines 96-101
	// A game that cannot open a store plays without saving.
	store, err := platform.NewStore(gameName)
	if err != nil {
		slog.Warn("tutorial: the best score will not be saved", "error", err)
	}
	config, factory, err := load(root, store)
```

The score is not written bare. `save.Encode` wraps it with a description of the game and its content, which is the name and a hash of the level file, so a score saved for another level is not mistaken for this one:

```go
// from examples/tutorial/step6/session.go lines 15-23
// metaOf names the game and its content, so that a saved score made for another level
// is not mistaken for this one.
func metaOf(root fs.FS) (replay.Meta, error) {
	arena, err := fs.ReadFile(root, "arena.json")
	if err != nil {
		return replay.Meta{}, fmt.Errorf("read arena.json: %w", err)
	}
	return replay.Meta{Game: gameName, Content: replay.ContentHash(arena)}, nil
}
```

```go
// from examples/tutorial/step6/session.go lines 61-79
// finish ends a try: a score above the best becomes the best, and is saved. Calling it
// again with the same score does nothing.
func (s *session) finish(score int) {
	if score <= s.best {
		return
	}
	s.best = score
	if s.store == nil {
		return
	}
	// A score counts tokens, so it is small and not negative.
	data, err := save.Encode(s.meta, binary.BigEndian.AppendUint32(nil, uint32(score))) // #nosec G115
	if err == nil {
		err = s.store.Put(bestKey, data)
	}
	if err != nil {
		slog.Warn("tutorial: the best score could not be saved", "error", err)
	}
}
```

```go
// from examples/tutorial/step6/session.go lines 32-59
// newSession reads the best score from the store. A missing, damaged, or foreign value
// means no best score yet.
func newSession(store platform.Store, meta replay.Meta) *session {
	s := &session{store: store, meta: meta}
	if store == nil {
		return s
	}
	data, err := store.Get(bestKey)
	if errors.Is(err, platform.ErrNotFound) {
		return s
	}
	var payload []byte
	if err == nil {
		var saved replay.Meta
		if saved, payload, err = save.Decode(data); err == nil {
			err = saved.Check(meta)
		}
	}
	if err == nil && len(payload) != 4 {
		err = errors.New("the saved score is truncated")
	}
	if err != nil {
		slog.Warn("tutorial: the best score could not be read", "error", err)
		return s
	}
	s.best = int(binary.BigEndian.Uint32(payload))
	return s
}
```

Reading is as careful as writing. A missing value, a damaged one, one that belongs to another game or level, and one of the wrong length each mean that there is no best score yet, and none of them stops the game. The [replay guide](../replays.md#save-and-load) describes the save format and what else it can carry.

## Prove it is still the same game

A recording stores the input of every tick. Playing it again must reach the same state, and the scene is asked for a number that stands for that state, a hash. The runtime takes one every sixty ticks while recording and compares them on playback, so the first tick at which a replay goes differently is known. The scene provides the hash by implementing `StateHash`:

```go
// from examples/tutorial/step6/main.go lines 308-315
// StateHash digests every piece of state that later updates read, so that a recording can
// check that a replay goes the same way. The runtime finds it through engine.Hasher.
func (s *scene) StateHash() uint64 {
	state := fmt.Appendf(nil, "%v %v %t %v %v %d %v %v",
		s.pos, s.goal, s.walking, s.chaser.pos, s.chaser.next, s.score, s.tokens,
		s.tracker.AppendOverlaps(nil))
	return replay.ContentHash(state)
}
```

The hash has to cover every value that a later update reads: the tomato, its goal, the chaser, the score, the tokens, and the trigger overlaps. A value left out is a value that can differ without the check noticing. The [replay guide](../replays.md#make-a-scene-replayable) lists what a replayable scene may not do, and the [desync guide](../desync.md) shows how to find the first difference when a hash does not match.

The test of this lesson plays a scripted run that presses Enter on the title and collects three tokens, records it, and plays the recording twice from a fresh start, comparing the hashes at every checkpoint:

```go
// from examples/tutorial/step6/main_test.go lines 247-253
	// Each pass plays the recording from a fresh start and compares the hash of the state at
	// every checkpoint with the one that the recording holds.
	for pass := 1; pass <= 2; pass++ {
		if err := replay.Verify(factory, recording, meta); err != nil {
			t.Fatalf("pass %d: %v", pass, err)
		}
	}
```

Run all the tests with `go test ./examples/tutorial/step6`.

## Run it

On the desktop, from the repository root:

```sh
go run ./examples/tutorial/step6
```

For the web:

```sh
go run ./cmd/goje build -target web -name tutorial -o .build/tutorial ./examples/tutorial/step6
python3 -m http.server -d .build/tutorial/web 8080
```

Then open `http://localhost:8080`. Collect a token, lose to the chaser, and reload the page: the best score is still there.

## Package it

`goje package` builds the game and writes release files:

```sh
go run ./cmd/goje package -name tutorial -version 0.1.0 -o .build/tutorial-release ./examples/tutorial/step6
```

`.build/tutorial-release/web` is a static site that you can upload to any host, and `.build/tutorial-release/release` holds `tutorial-0.1.0-web.zip`, the archive of the desktop build for the system that you ran the command on, which is `tutorial-0.1.0-darwin-arm64.tar.gz` on an Apple silicon Mac, `tutorial-0.1.0-linux-amd64.tar.gz` on Linux, or `tutorial-0.1.0-windows-amd64.zip` on Windows, and the file `SHA256SUMS`. `.build/tutorial-release/desktop` holds the desktop application itself. The [building guide](../building.md#what-you-get) lists what each system needs to build it. A release for each system is built on that system, as the [building guide](../building.md#package) describes, and packaging the same sources twice gives the same files.

## Signing and updates

Checksums show that a download is intact, and not who made it. Goje can sign a release with its own Ed25519 key, so that a game or a tool can check that an update is genuine, and the [update channel guide](../update-channel.md) shows the files to host and the check that a game makes. Operating system signing, which is what lets macOS and Windows open a game without a warning, needs an account of your own and a script that runs after the build. The [building guide](../building.md#sign-a-release) and the [signing guide](../signing.md) explain both.

None of that is done here. The archives of this lesson are not signed with a key and not signed or notarized for any operating system, so macOS asks for **Open Anyway** on first start and Windows may show SmartScreen. The program also does not check for updates: its source comment points to the `update` package, and the lesson sets up no update server. The Goje project has not exercised operating system signing against a real identity either, as the signing guide says.

## Try it

The tests are tied to the values that ship with the lesson, and the scripted run of the replay test collects exactly three tokens. A change that alters one of them turns a test red on purpose, and each item below says whether the tests stay green. Adding a fourth token, for example, makes `TestBestScoreIsSavedAndRestored` and `TestClearedLevelReturnsToTitle` fail, because the scripted run no longer clears the level.

- Collect one token, lose to the chaser, and quit. Start again and read the best score on the title.
- Edit `assets/arena.json`, for example by changing the `.` in column 6 of row 6, counting from 0, to a `#`, which is off the tomato's path and the chaser's. Run again and notice that the best score is gone: the saved value belongs to the old level, so it is not used. The tests stay green.
- Delete the best score and start again. On desktop it is the directory `goje/tutorial` inside the directory that Go's `os.UserConfigDir` returns: `~/Library/Application Support/goje/tutorial` on macOS, `$XDG_CONFIG_HOME/goje/tutorial` or `~/.config/goje/tutorial` on Linux, and `%AppData%\goje\tutorial` on Windows. In a browser it is the page's local storage, under keys that start with `goje/tutorial/`, which the browser's site-data settings remove.
- Run `go test -run TestRecordedRunPlaysTheSameTwice -v ./examples/tutorial/step6` to see the replay check on its own.
- Run `go run ./cmd/goje package` as above and open `.build/tutorial-release/web` through `python3 -m http.server -d`.

## What the tutorial leaves out

This is the last lesson. The [tutorial index](README.md) says what the six lessons do not cover and where to read about it.

## Next

Choose a guide from the [documentation index](../README.md), or change the game: add a level, a second chaser, or a menu. Guides used here: [Screens, actions, and saved settings](../game-flow.md), [Record, replay, save, and load](../replays.md), [Build and package a game](../building.md), [Sign a release](../signing.md), and [Run an update channel for your game](../update-channel.md).
