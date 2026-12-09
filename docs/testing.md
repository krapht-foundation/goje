# Test a Goje game

A Goje scene is a value with four methods and no clock, so a test can run it without a window, a GPU, a browser, or a sound card. This guide shows what to write: a test of one rule, a run of many ticks, a check of what a frame draws, a pinned hash, a recorded session that must keep verifying, and the commands that run the same tests under WebAssembly and on linux/amd64. It ends with what such a test cannot tell you. The snippets were compiled and run in a scratch module against this checkout, and the [Example tests](#example-tests-to-copy-from) of the framework run on every target.

## Test one rule with a zero Tick

Call `Update` directly. A zero `engine.Tick` with an `Input` is enough, and its sound and image methods do nothing on it, so a scene that asks for a sound does not panic:

```go
func TestSpaceStartsAJump(t *testing.T) {
	s := &play{}
	if _, err := s.Update(engine.Tick{Input: engine.Input{Pressed: engine.KeySpace}}); err != nil {
		t.Fatal(err)
	}
	if !s.jumping {
		t.Fatal("Space did not start a jump")
	}
}
```

The test sits in the same package as the scene, so it can read the fields that the rule changed. A test outside the `engine` package cannot set `Tick.Number`, because the field is not exported. `Input` holds only values, so a test builds the tick it wants: `Held` for keys that are down, `Pressed` for the tick on which a key went down, `Pointer` and `PrimaryPress` for the mouse, `Touches` and `Gamepads` for the other devices. A [`flow`](game-flow.md) stack is tested the same way: `flow.New(root)()` makes the scene, and [`flow.Top`](../engine/flow/example_test.go) says which screen is on top after an update.

## Step a run with engine.Runtime

`engine.Start` builds the scene from its factory, calls `Enter`, and returns a `*engine.Runtime`. Each `Step` gives the scene one tick with real tick numbers, and applies a transition such as `engine.Restart()` or `engine.Replace`:

```go
rt, err := engine.Start(newPlay)
if err != nil {
	t.Fatal(err)
}
defer rt.Stop()
for i := range 600 {
	if err := rt.Step(script(i)); err != nil {
		t.Fatalf("tick %d: %v", i+1, err)
	}
}
hash, ok := rt.StateHash() // The hash of the active scene; false when it is not an engine.Hasher.
```

`script(i)` is a function that returns the `Input` of tick `i+1`, so a test describes a whole session in a few lines, such as the right arrow held for 100 ticks and then nothing. A scene that fails in `Update` makes `Step` return its error. A scene that fails in `Enter` makes `Start` return it, as the [runtime guide](runtime.md#run-a-scene-without-a-window) says. To hear what the scene asked for, pass `Runtime.SetSoundOutput` an `engine.SoundOutput` that records the cues of `Play`.

## Count and hash what a frame draws

`enginetest.Counter` is an `engine.Canvas` that draws nothing. It counts the draw calls of a frame in `Calls` and folds every call and every argument into `Hash()`, so two frames have the same hash only when they made the same calls with the same numbers. Call `Reset` before each frame:

```go
var frame enginetest.Counter
if err := rt.Draw(&frame); err != nil {
	t.Fatal(err)
}
t.Logf("%d calls, hash %016x", frame.Calls, frame.Hash())
```

Use it for "the camera moved, so the frame changed", "the light changed the picture", or "this frame costs 40 calls and not 4,000". The [life sim guide](lifesim.md#test-it) uses it for a lit frame.

## Look at a frame with enginetest.Raster

`enginetest.NewRaster(atlas, width, height, scale)` is a canvas that draws into an `*image.NRGBA` in software. Pass nil for the atlas when the scene draws only rectangles and lines; pass the image that `platform.Pack` returns when it draws images and text, as the [runtime guide](runtime.md#look-at-a-frame) shows:

```go
r := enginetest.NewRaster(nil, 320, 180, 1)
if err := rt.Draw(r); err != nil {
	t.Fatal(err)
}
if got := r.Picture().NRGBAAt(104, 14); got.R != 255 {
	t.Errorf("pixel (104, 14) is %v, want the hero's red", got)
}
if path := os.Getenv("SHOT"); path != "" {
	_ = r.SavePNG(path) // Look at the picture: SHOT=play.png go test.
}
```

Call `Reset` before each further frame, because a `Raster` keeps every call since the last one. `Picture` returns an image that the `Raster` owns and overwrites on the next call, so copy it to keep it. A test that reads a few pixels, or checks that an area is not empty, is stable. A golden PNG of a whole frame is a convenience, not an exact check: the arithmetic is the same on every supported target, but the picture is a reference of what a host should draw and not the pixels of a GPU, as [the runtime guide](runtime.md#check-the-pixels-a-host-draws) explains. For an exact "same picture" use `Counter`.

## Pin a golden hash

A hash that a test pins turns "the rules did not change" into one comparison. Put the pin in a test file next to the scene, run a fixed script with `Runtime.Step`, and compare `rt.StateHash()` with a constant. Write the reason beside the constant, so that a later change moves the number on purpose:

```go
// goldenHash is the state after the 600 ticks of script. When it moves on purpose, write
// here what changed and why, and put the same words in the commit.
const goldenHash uint64 = 0xca16711d1e42d0a3

hash, _ := rt.StateHash()
if hash != goldenHash {
	t.Errorf("hash %#x, want %#x", hash, goldenHash)
}
```

The hash is only as good as the state it covers. A scene that implements `StateHash` through [`statefields`](state.md) covers every field that it visits, and [`desync.CheckState`](#check-that-the-field-list-matches-the-hash) finds a field that the hash covers and the field list omits. Two limits are worth knowing:

- A pin cannot see a change that does not alter the state after your script. In a trial game that pinned the state after 1,500 ticks, a change of an enemy's hit points moved the pin, but a change of a tower's damage from 7 to 8 did not, because the outcome of that run did not depend on the difference. A pin is a smoke alarm. Write a test for each rule that matters, and use the [per-tick trace](#compare-two-versions-tick-by-tick) when you change code that must not change behavior.
- A pinned number is the same on every target for a deterministic scene, so the same test runs under [WebAssembly and on linux/amd64](#run-the-tests-on-every-target). When it differs there, the scene reads something that is not input: a map in iteration order, a float in the rules, an address. The [replay guide](replays.md#what-to-put-in-a-hash) lists them.

A recording also depends on what its [`replay.Meta` identity](replays.md#add-a-seed-or-a-binding-table-to-the-identity) holds. If you fold your key bindings into it, adding an action changes the identity, and an old recording is refused with `replay.ErrContentMismatch` and not replayed.

## Verify a recorded session

Record a session once, keep it as a fixture, and verify it on every run. `replay.Record` wraps the factory, the runtime steps as usual, and `Finish` returns the recording:

```go
meta := replay.Meta{Game: "play", Content: replay.ContentHash([]byte("level 1"))}
rec, err := replay.NewRecorder(meta, nil, 600)
if err != nil {
	t.Fatal(err)
}
rt, err := engine.Start(replay.Record(newPlay, rec))
if err != nil {
	t.Fatal(err)
}
for i := range 600 {
	if err := rt.Step(script(i)); err != nil {
		t.Fatal(err)
	}
}
rt.Stop()
recording := rec.Finish()
if len(recording.Checkpoints) == 0 {
	t.Fatal("the recording has no checkpoints, so Verify checks nothing")
}
data, _ := replay.Encode(recording) // Write it to testdata/session.replay once and commit it.
```

The test that runs on every change reads the fixture and verifies it:

```go
rec, err := replay.Decode(data) // data is testdata/session.replay.
if err != nil {
	t.Fatal(err)
}
err = replay.Verify(newPlay, rec, meta)
var divergence *replay.DivergenceError
if errors.As(err, &divergence) {
	t.Fatalf("the session diverged at tick %d: %s", divergence.Tick, divergence.Detail)
}
if err != nil {
	t.Fatal(err)
}
```

`Verify` plays the recording through `engine.Start` and `Runtime.Step` and compares the state hash at every checkpoint, which is every 60 ticks and the last tick. The check about `Checkpoints` matters: a scene without `StateHash`, or a wrapper that hides it, records no checkpoints, and `Verify` then passes whatever the rules do. The [replay guide](replays.md#forward-the-hash-from-an-outer-scene) explains the wrapper case. When a game's rules change on purpose, the fixture fails, and you record it again and say why in the commit. The [Example of `engine/replay`](../engine/replay/example_test.go) records a session, encodes and decodes it, and shows a changed rule failing at tick 60.

## Check that the field list matches the hash

A [desync report](desync.md) is only as good as the field list behind it. `desync.CheckDescriber` runs a scripted session and fails when two ticks have the same hash and different field lists, or the other way round, which means the hash covers state that the list omits:

```go
scene := newPlay()
_ = scene.Enter()
desync.CheckDescriber(t, 300, func(tick int) engine.Scene {
	scene.Update(engine.Tick{Input: script(tick - 1)}) // Advance the run to this tick.
	return scene
})
```

For each tick from 1 to 300 the function advances the run and returns the scene, and the check compares the dump and the hash with those of every earlier tick. `desync.CheckState` is the same check for a simulation that is not a scene. Write the script so that every field changes at least once; a field that never changes cannot be caught. The [desync Example](../engine/desync/example_test.go) shows a walker that omits a field and the failure that follows.

## Run the tests on every target

A deterministic game gives the same hash natively, under WebAssembly, and on linux/amd64, and that is the cheapest check that nothing in the rules depends on the machine. Run the tests for the packages that your game's rules live in.

`cmd/verify` runs all three and prints one table. It is a Preview command, and you install it with a release tag:

```sh
go install github.com/krapht-foundation/goje/cmd/verify@v0.5.0
cd my-game && verify -wasm -amd64
```

Inside a module that requires Goje, `go run github.com/krapht-foundation/goje/cmd/verify -wasm -amd64` does the same with no install, and it takes the tool's version from `go.mod`, so the tool and the engine always match. `cmd/shot` and `cmd/smoke` run the same way. A game that `goje new` writes has the targets `make verify-native-wasm` (no docker), `make verify`, `make shot`, and `make smoke` that run the three tools like this; `make check` stays free of docker.
```text
TARGET       RESULT  DURATION  NOTE
native       pass    600ms
js/wasm      pass    2.4s
linux/amd64  pass    18.2s
```

Without a flag it runs only the native target. `-wasm` adds the WebAssembly run, which needs Node and the `go_js_wasm_exec` helper that comes with the Go toolchain. `-amd64` adds the container run, which needs docker with a reachable daemon. It mounts your module read-only and runs the official `golang` image at the version of your `go.mod`, so it needs nothing from the Goje checkout, and it ignores a `go.work`. A target that you asked for and that cannot run is printed as `SKIPPED` with the reason, such as "Node is not on PATH", and the command exits with 1, because the game was not verified there. A `go.mod` that has a `replace` to a path on your machine is skipped on linux/amd64 for the same reason: the container cannot see the path. A failure shows the last 40 lines of that target's output under the table. Name packages to run fewer than `./...`, `-C DIR` to run in another module, and `-timeout` to change the 30 minutes that each target may take. The container run builds what `go.mod` says: a game that passes natively only because a `go.work` points at a newer Goje than the one in `go.mod` fails there, which is the build that a user of the game gets. The commands below are what `verify` runs.

Natively:

```sh
go test -count=1 ./...
```

Under WebAssembly, with Node and the test runner that comes with the Go toolchain:

```sh
GOOS=js GOARCH=wasm go test -count=1 -exec="$(go env GOROOT)/lib/wasm/go_js_wasm_exec" ./...
```

On linux/amd64 in a container, which can show a difference between the arm64 and the amd64 compilers. The first run downloads the module and builds in the cache volumes, so later runs are fast:

```sh
docker run --rm --platform linux/amd64 -v "$PWD:/src:ro" -v goje-linux-amd64-cache:/cache -w /src \
  -e CGO_ENABLED=0 -e GOTOOLCHAIN=auto -e GOCACHE=/cache/build -e GOMODCACHE=/cache/mod \
  -e GOFLAGS=-buildvcs=false golang:1.27 go test -count=1 ./...
```

`CGO_ENABLED=0` is there because the container has no window system, and a test of the rules does not need one. If several people or agents use one Docker daemon, serialize the runs with a lock, for example `flock /tmp/goje-docker.lock docker run ...`. Keep the rules in packages that do not import `platform`, so that they need no window system and can run under WebAssembly too.

These runs check the rules and the hashes. They do not run the browser or the window: see [what a headless test does not prove](#what-a-headless-test-proves).

## Compare two versions tick by tick

A pin tells you that a run ended in the same state, and a recording tells you that it passed through the same checkpoints. When you port a game to a new Goje version, refactor its rules, or move it to another target, you want to know that every tick is the same, and when it is not, which tick and which value differ first. `enginetest.Trace` records one line for each tick of a scripted run, and two traces compare with a plain `diff` or with `desync -trace`:

```go
func TestTrace(t *testing.T) {
	rt, err := engine.Start(newPlay)
	if err != nil {
		t.Fatal(err)
	}
	defer rt.Stop()
	inputs, err := enginetest.ParseScript("right:100 . space right:50 .:200")
	if err != nil {
		t.Fatal(err)
	}
	tr := &enginetest.Trace{}
	tr.Extra = func() []enginetest.Field { // Optional: values that you can read, so a difference names one.
		return []enginetest.Field{{Name: "x", Value: strconv.Itoa(hero.X)}, {Name: "hp", Value: strconv.Itoa(hero.HP)}}
	}
	enginetest.TraceTest(t, tr, rt, inputs) // Skips unless TRACE_OUT names a file; else runs and writes it.
}
```

`TraceTest` skips the test unless the environment variable `TRACE_OUT` is set, so the test costs nothing in a normal run, and writes the trace to that file when it is. A run that is not a key script, such as the inputs of a bot, goes to `Trace.Step` one tick at a time, and `Trace.WriteFile(path)` writes the file. The inputs of a recording are `rec.Inputs()`, which yields one `engine.Input` for each tick, so `for in := range rec.Inputs() { tr.Step(rt, in) }` traces a recorded session.

The file starts with a header and then has one line for each tick:

```text
# goje trace 1
tick=1 state=0000000000000002 calls=2 draw=04650ab7b87828c8 held=2 pressed=2 more=- morepressed=- pointer=- other=- x=2 hp=10
```

`state` is the scene's `StateHash`, `calls` and `draw` are the number of draw calls and the `Counter` hash of the frame that the scene draws after the tick, the next five fields are the input that the tick got, and your own fields come last. The text holds no time, address, or path, so two equal runs give equal files. Run the test before the change and after, or on two targets, with the output in two files, and compare them:

```sh
TRACE_OUT=/tmp/before.txt go test -count=1 -run TestTrace ./game   # In the old tree.
TRACE_OUT=/tmp/after.txt go test -count=1 -run TestTrace ./game    # In the new tree.
desync -trace /tmp/before.txt /tmp/after.txt
```

```text
tick 1, field state: 0000000000000002, then 0000000000000003
```

`desync -trace` names the first tick and the first field on which the traces differ: here the new rules moved the hero 3 pixels on the first tick where the old moved 2, so the state differs at tick 1. When the state agrees and only the `draw` field differs, the rules are the same and the drawing changed. It exits with 0 when the traces differ, 1 when they are equal, and 2 when a file is not a trace, which is the reverse of `diff`; the default stays so that a script that relies on it keeps working. `desync -trace -check A B` exits like `diff` and `cmp`: 0 when the traces are equal, 1 when they differ, 2 for an error, and it prints the same one line, so `desync -trace -check before.txt after.txt` works as a `make` gate. `-skip calls,draw` leaves the named fields out of the comparison, which proves that the state of two versions is the same when you changed the drawing on purpose. `diff` works too, and its first line is the same tick. Both trees need the test file: copy it into a checkout of the old version, which works when the test uses only the APIs that both versions have. `ParseScript` writes the input of the session in one line, `right:30` for 30 ticks of the right arrow, `.:60` for 60 ticks with no key, `ctrl+a` for a chord; a key is pressed on the first tick that it is held after a tick that it was not, as a host reports it. A pointer is a step too: `move:40,30`, `press:40,30`, `release`, and `click:40,30` (see `ParseScript`). A game that needs a touch, the wheel, or a gamepad builds its `Input` values by hand and gives them to `Trace.Step`.

### Tame the draw hash, the size, and the scene

- **Atlas repacks.** The `draw` field holds the atlas coordinates of every image call, so a game that repacks its sprite sheet changes it from tick 1 while the picture is the same. Set `tr.Raster = enginetest.NewRaster(atlas, w, h, 1)` and the line gets a `px` field, the hash of the pixels of the frame, which a repack does not change. Compare with `desync -trace -skip calls,draw` and let `px` carry the picture. A frame costs a software render: about 0.13 ms at 320×180 and 0.36 ms at 640×360 on one machine, so 150,000 ticks take about 20 s and 55 s. Set `tr.RasterEvery = 10` to sample every tenth tick, which leaves `px=-` on the others; a sampling every 10 to 60 ticks finds a changed picture in a long run at a small cost, and the first tick of a change is then between two samples.
- **Long idle runs.** A trace of 150,000 ticks is about 31 MB. Set `tr.Changes = true` before the first `Step`, and the trace keeps the first tick, each tick on which the state hash, the input, or an extra field differs from the tick before, and the last tick. The header reads `# goje trace 1 changes`. `calls`, `draw`, and `px` do not make a line, so a change of the picture alone is seen only on a tick that is kept. `desync -trace` compares a trace of changes with a full one tick by tick, and compares `calls`, `draw`, and `px` only on the ticks that both hold.
- **The scene.** `Extra` has no scene. Start the runtime with `tr.Factory(newPlay)` and set `tr.ExtraScene = func(s engine.Scene) []enginetest.Field { ... }` to read the scene that the factory made last. A scene that a transition creates from another factory is not noted, so start the trace in the scene that you want to read, or use `Extra` with a variable of your own.

Choose what a line holds by what you want to promise:

- The state hash, for the rules. Add the fields that you can read directly, such as positions, health, and gold, so that a difference names a value and not only a number. Keep the names and their order the same on every tick.
- The draw call count and `Counter.Hash()`, which are in every line, for the picture. A game that repacks its atlas sets `Trace.Raster`, which adds a `px` field with a hash of the pixels.
- The camera, the selection, the queued messages, and the last cues played, for the presentation that is not in the hash. Add them as `Extra` fields.

Scripts that reach every screen are better than one long walk: one trace covered the camera keys, the wheel, a pinch, a drag, and the touch pad, and another the title, the pause menu, and the result screens. List the differences that you wanted, such as a menu that now repeats a held arrow, and check that the trace differs there and nowhere else. A run that stays equal on the first 1,500 ticks of two levels and on the bots' tables is strong evidence for a port.

For hashes alone, `desync.Trace` plays a recording through a factory and returns the state after each tick, and `desync.FirstDifference` finds the first tick on which two lists of hashes differ. The [Example of `FirstDifference`](../engine/desync/example_test.go) shows a refactored scene that has a bug on its fourth tick. `Trace` stops at the first checkpoint that does not match, so the list of the scene that fails is shorter. The tool [`cmd/desync`](desync.md#compare-two-reports) also compares the reports of two players.

## Take a screenshot without a window

`shot` plays a game with scripted keys and writes a PNG of the last frame, so that you can look at the game on a machine with no display, or in a script. It is a Preview command, installed like `verify`, and it needs no change in your game as long as its `main` calls `platform.Run`:

```sh
go install github.com/krapht-foundation/goje/cmd/shot@v0.5.0
cd my-game
shot -keys "enter . right:40 space" -ticks 120 -scale 2 -out play.png
shot -keys "enter space:30 f3 . click:40,60" -at 0,60,120 -out play.png # Writes play-0.png, play-60.png, play-120.png.
```

`-keys` is the script that [`ParseScript`](#compare-two-versions-tick-by-tick) reads, keys and pointer steps alike, and `-ticks` is the number of ticks to play: the length of the script when it is 0, fewer to cut the script, more to let the game run on after it. `-at` is a list of tick counts in increasing order, such as `0,60,300`, and writes one picture after each, named by putting the tick before the extension of `-out`: `play-60.png` for `-out play.png`. The run ends at the last one, so `-at` and `-ticks` do not go together, and tick 0 is the first frame. A pointer step is `move:X,Y`, `press:X,Y`, `release`, or `click:X,Y`, with `X,Y` in logical pixels, so `press:20,20 move:80,60:10 release` is a drag; the pointer and a held button last until the script changes them. The optional argument is the game's main package, `.` by default, and the arguments after it go to the game. A command cannot read a scene out of another program, so `shot` runs `go run -tags goje_shot` on your game. With that tag, `platform.Run` draws the scene on an `enginetest.Raster` and writes the picture, instead of opening a window; without the tag it is the `Run` that you know, and nothing changes in a normal build. The build sets `CGO_ENABLED=0`, so it needs no C compiler and no display.

Know what the picture is. It is the reference picture of `Raster`, so a GPU can differ from it at the edge of a quad by a step of a channel. It shows the frames that you ask for, from keyboard and left-button input only: there is no touch or gamepad script, and no sound. A game that reads a flag in `main` does so as usual, but `platform.NewStore` keeps its values in memory during a `shot` run, so a saved best time on your machine does not appear in the picture and nothing is saved. A game that opens its own files still reads them.

If the game set `Config.DevOverlay`, the panel is in the pictures after the script presses its key (F3 by default, as in `f3` in the script), at the corner the game chose. The rates and times in it read 0, so that a picture is the same on every run; the tick, the state hash, the view size, and the game's own lines are real. And it is a way to look at the game, not a golden image: compare frames with `Counter.Hash`.

When you want a picture after each screen, a few at different ticks, or a scene that your `main` does not hand to `platform.Run`, write a small program in the game, `cmd/shots/main.go`, that does the same with the engine. This is the recipe, which is what one of the ported games wrote for itself:

```go
// Command shots writes a picture of the game after each step of a script: go run ./cmd/shots OUTDIR
package main

import (
	"image"
	"log"
	"os"
	"path/filepath"

	"github.com/krapht-foundation/goje/engine"
	"github.com/krapht-foundation/goje/engine/enginetest"

	"example.com/mygame/internal/game"
)

func main() {
	cfg, factory, err := game.Setup(os.DirFS("assets")) // The code that main also calls.
	if err != nil {
		log.Fatal(err)
	}
	rt, err := engine.Start(factory)
	if err != nil {
		log.Fatal(err)
	}
	defer rt.Stop()
	r := enginetest.NewRaster(cfg.Image.(*image.NRGBA), cfg.Width, cfg.Height, 2)
	for _, step := range []struct{ name, keys string }{
		{"title", "."}, {"play", "enter . right:40"}, {"jump", "space .:10"},
	} {
		inputs, err := enginetest.ParseScript(step.keys)
		if err != nil {
			log.Fatal(err)
		}
		for _, in := range inputs {
			if err := rt.Step(in); err != nil {
				log.Fatal(err)
			}
		}
		r.Reset()
		if err := rt.Draw(r); err != nil {
			log.Fatal(err)
		}
		if err := r.SavePNG(filepath.Join(os.Args[1], step.name+".png")); err != nil {
			log.Fatal(err)
		}
	}
}
```

`enginetest.Play(factory, atlas, width, height, scale, inputs)` is the short form for one picture: it starts the scene, plays the inputs, and returns the `Raster`. Put the code that builds the `Config` and the factory in a function that `main` and `cmd/shots` both call, as the recipe does with `game.Setup`; `Config.Image` is an `image.Image`, and the recipe asserts the `*image.NRGBA` that `platform.Pack` returned. Tests can write the same pictures: set an environment variable such as `SHOT=play.png` and call `SavePNG`, as [the Raster section](#look-at-a-frame-with-enginetestraster) shows.

## Play the web build in a browser

`smoke` plays the web build of your game in a headless browser, so that a script can check what no unit test does: that the page starts, that keys, the mouse, the wheel, and touch reach the game through a real browser, that the game's state moves, and that the page logs no error. It is a Preview command, installed like `verify`, and it needs a Chrome, Chromium, or Edge on the machine and nothing else: no Node, no Playwright, and no download. It checks the whole step file first, serves `dist/web` on a loopback port, starts the browser with a temporary profile, and exits with 1 at the first step that fails.

```sh
go install github.com/krapht-foundation/goje/cmd/smoke@v0.5.0
cd my-game
goje build -target web
smoke smoke.txt
```

The step file has one step on each line, and `#` starts a comment. This one plays the [top-down template](topdown.md): the title does not change the hash, walking does, and the pause screen stops it again.

```text
wait 10
expect-hash-equal           # The title screen is still.
key Enter
key ArrowRight 30           # Hold the key for 30 ticks.
expect-hash-changed         # The player walked, so the state hash is not the one from the title.
key Escape
wait 5
expect-hash-changed
wait 20
expect-hash-equal           # Paused: nothing moves.
screenshot pause.png
expect-no-console-error
```

The steps are `wait N` (ticks) and `wait Nms`; `key NAME [TICKS]`, `keydown`, and `keyup`; `move`, `click X Y [right]`, `drag`, `wheel X Y DY [DX]`, `touch X Y [X2 Y2]`, and `pinch X Y FROM TO` (two fingers FROM pixels apart that move to TO apart), with points in logical pixels; `reload`, which loads the page again and keeps the local storage, so a saved game can be continued; `storage set KEY BASE64` and `storage clear`, which seed the local storage before the page loads and must come first in the file; `expect-hash-changed`, `expect-hash-equal`, `expect-tick-at-least N`, and `expect-no-console-error`; the value steps `expect KEY VALUE`, `expect-changed KEY`, `expect-unchanged KEY`, `expect-match KEY REGEXP`, and `expect-at-least KEY N`; and `screenshot FILE.png`. A key is a `KeyboardEvent` code such as `ArrowLeft`, `Enter`, `KeyA`, or `F1`, or a short form such as `a`, `esc`, and `left`. `smoke -h` lists them all, and the [specification](../specs/smoke-tool-v1.md) says exactly what each one does. A failing step prints its number, its line, and the reason, and writes `failure.png` to the `-out` directory, `dist/smoke` unless you name another:

```text
smoke: step 2, line 3, "expect-hash-changed": the state hash is still af63bc4c8601b62c at tick 13, the same as at the last hash expectation
  the page at the failure: failure.png
```

The hash steps read `window.gojeDebug`, a read-only object that the web host publishes only when the page address has `?debug=1`, and `smoke` adds that to the address itself. It holds `tick`, the number of updates run; `hash`, `Runtime.StateHash` as 16 hexadecimal digits, or `""` when the scene is not an `engine.Hasher`; `width` and `height`, the logical size; and `values`, the text values that the game publishes (below). A page without `?debug=1` has none of it, and the host runs as it did before. Your own Playwright script can read the same object. The game must be built with a Goje release that has the hook, and its `main` must call `platform.Run`; a build without it fails with a message that says so.

A state hash also moves when a timer or gravity moves the game, so `expect-hash-changed` cannot show that a key or a tap did anything. For that, publish the values a player would see with `platform.Config.Debug`, a function that returns a `map[string]string`. The host calls it only when a script reads `window.gojeDebug.values`, on the host loop, so it may read the scene; it must not change it. Capture the scene in the factory, as a test does:

```go
var current *play
config.Debug = func() map[string]string {
	if current == nil {
		return nil
	}
	return map[string]string{"x": strconv.Itoa(current.x), "score": strconv.Itoa(current.score)}
}
factory := func() engine.Scene { current = newPlay(); return current }
```

Then a step file can say `key ArrowRight 10`, `expect-changed x`, or `expect-at-least score 3`. `expect-changed` and `expect-unchanged` compare with the value at the last expectation on that key, or at the start; a key that the game does not publish fails and lists the keys that it does. The function has no effect on the desktop or without `?debug=1`, and it changes no frame, hash, or recording.

Three things to know when you write the steps. First, a state hash covers the rules and not the menu cursor, so `expect-hash-changed` after a key that only moves a cursor fails, correctly: put it after an action that changes the game. The first hash step compares with the hash when the page loaded and not with an earlier expectation, and its message says so. A hash step on a scene that is not an `engine.Hasher`, such as the default scaffold's, or on a title or lobby that has no hash, fails and says that there is nothing to compare; such a scene can use the other steps, the value steps, and the console check. Second, a run is timed by the wall clock, 60 ticks to a second, so the hash after a run is not a value to pin. Pin hashes in a `Runtime.Step` test, where the run is exact, and use `smoke` for "changed", "equal", and "no error". Third, `reload` keeps the hash and value baselines, so `expect-hash-equal` after it checks that a saved game came back as it was, and the tick starts again at 0.

A game that reads its role from the address, such as an online game, starts in it with `-query`: `smoke -query 'role=host&relay=ws://127.0.0.1:8089&room=a' smoke.txt` adds those parameters after `debug=1`. A game that continues from a save can be given one with `storage set goje/GAME/KEY BASE64`, where the key is the full local-storage key (the store writes `goje/` and the game name before the key) and the value is the standard base64 text that the store writes.

The tool covers Chrome, Chromium, and Edge. Firefox and WebKit are not covered. The page is drawn with a software WebGL when the machine has no GPU, and sound is muted, so the picture is not a GPU's and nothing is heard. It has no text entry, gamepad, or second page in this version, and a touch has at most two fingers; a game that needs one of those can still use a Playwright script, and the `window.gojeDebug` object works there too. `-scale N` sizes the page and the screenshots to N times the logical size, `-browser` names the program to start, `-web` names the directory when it is not `dist/web`, and `-out` names the directory for pictures when it is not `dist/smoke`. When no browser is found, `smoke` says so and exits with 3.

## Balance a game with a bot

A scripted bot that plays a level many times tells you how hard the level is, and a pin of its results turns "I changed a number" into a visible test diff. [`engine/botrun`](../engine/botrun/botrun.go) is the loop for that. Your game keeps the rules and the bot. You give the package a factory that builds one run for a seed, and a step function in which the bot acts and the game advances by one tick or one turn:

```go
stats, err := botrun.Run(botrun.Config{Base: 1000, Runs: 60, Limit: 60 * 60 * 40}, func(seed uint64) botrun.Game {
	s := sim.New(world, seed)
	b := &Balanced{}
	return botrun.Game{
		Step: func() botrun.Outcome {
			if s.Tick%6 == 0 { // The bot looks at the screen a few times a second.
				b.Act(s)
			}
			s.Step()
			switch s.Status {
			case sim.Won:
				return botrun.Won
			case sim.Lost:
				return botrun.Lost
			}
			return botrun.Playing
		},
		Length: func() int64 { return int64(s.Tick) },
		Score:  func() int64 { return int64(s.Lives) },
	}
})
```

Run `i` plays the seed `Base+i`, so a table can be reproduced from its first seed. A run that is still `Playing` after `Limit` steps stops and is counted as `TimedOut`, so a bot that gets stuck shows up as a column and does not hang the test. The runs are kept in seed order, and `Workers: 8` plays eight at a time and gives the same result as one, as long as the runs share no mutable state. If the game's bot or world analysis keeps a cache, guard it as the trial game did with a mutex, or leave `Workers` at 0.

`stats.Count(botrun.Won)` counts the runs of an outcome. `stats.Length(...)` and `stats.Score(...)` give a `Summary` with the count, sum, min, max, mean, and the 50th, 90th, and 99th percentiles of the runs with the outcomes you list, or of all runs. `stats.Score(botrun.Won).Mean(1)` is the mean score of the won runs. The percentiles are always one of the measured values, and the means and shares go through `botrun.Ratio`, which rounds half away from zero with integers, so a number in a report is the same on every target and does not depend on how a float rounds. A statistic that only your game has, such as the towers built or the cause of a death, stays in your game: keep the game of each seed in a slice indexed by `seed-Base` inside the factory, and read it after `Run`.

`botrun.Table(os.Stdout, []botrun.Row{{Name: "Meadow balanced", Stats: stats}})` prints one line for each row with the runs, the share won, lost, and timed out, and the length statistics, and the score statistics when the game gives a score, in fixed-width columns (the score columns are cut here):

```
name                   runs   won%  lost%  timeout%  len mean  len min  len p50  len p90  len max
Meadow balanced          60   90.0   10.0       0.0   15853.1    15039    15867    16048    16104
Bastion Keep balanced    60   73.3   26.7       0.0   20452.8    14186    21453    21734    21816
```

To pin a balance, pin the hash and the table of a small run, such as 16 seeds of each level, in a test, and write the reason beside the constants as for a [state hash](#pin-a-golden-hash). A change of a rule, a level, or a bot then fails the test, and the failure shows the table that moved. Keep the pin small and the bounds that say "the balanced bot wins most levels but not all" in separate tests, with wide margins, so that a test fails for a reason: a bound states a design, and a pin states a measurement.

```go
// goldenBalance is Stats.Hash of 16 seeds of one level and bot. When it moves on purpose,
// write here what changed and why.
const goldenBalance uint64 = 0x25d11cfc3f304dc2

if got := stats.Hash(); got != goldenBalance {
	t.Errorf("hash %#x, want %#x\n", got, goldenBalance)
	botrun.Table(os.Stderr, rows)
}
```

The hash is the same natively, under WebAssembly, and on linux/amd64 when your game is, so the same test runs on all three targets. The limits are the ones of any pin: it does not say whether the numbers are good, and a bot plays only the strategy it was written for, so it finds a level that is too hard or too easy for that strategy and not one that is dull to play. The package is Preview. The [specification](../specs/botrun-v1.md) is the contract, and the [package example](../engine/botrun/example_test.go) runs a small game.

## Check your own tests by breaking the code

A test that has never failed has not been shown to work. After you write a test, change the rule it is for, run the test, and see it fail, then undo the change. Do it for each test and write down the change, as the ports did:

- Raise a stat by one, drop a clamp, swap the order of two updates, use the wrong sign, read the wrong key.
- A test that still passes is blind to that change. Either the test is too weak, or the change does not matter. Both are worth knowing: a pinned hash that survives a damage change shows what the pin cannot see.

You can break the code without touching the file, with the Go tool's overlay. Copy the file, change it, and name the copy in a JSON file:

```sh
sed 's/s.X++/s.X += 2/' game/game.go > /tmp/mutant.go
printf '{"Replace": {"%s": "/tmp/mutant.go"}}' "$PWD/game/game.go" > /tmp/overlay.json
go test -count=1 -overlay /tmp/overlay.json ./game   # Must fail.
go test -count=1 ./game                              # Must pass.
```

The first run saw the mutant and the second the real file. The keys of `Replace` are absolute paths. A test that fails to compile because of the mutant does not count as caught: check that the output is an assertion of yours. A fixture that your own test writes will be re-recorded by the mutant, so commit the fixture and have the test only read it.

## What a headless test proves

| A test of this kind | Proves | Does not prove |
| --- | --- | --- |
| `Update` with a zero Tick and a synthetic `Input` | A rule gives the answer you wrote for that input. | That a host delivers that input: real key repeat, focus, a touch, and a gamepad layout differ from what you built by hand. |
| `Runtime.Step` and `StateHash` | The same inputs give the same state, on every target that you run it on. | That the scene is fun, or that its timing feels right at 60 updates a second on a slow machine. |
| `replay.Verify` of a fixture | The recorded session still ends where it did, and passes each checkpoint. | A rule that the session never exercised. A recording without checkpoints proves nothing. |
| `enginetest.Counter` | The scene made the same draw calls with the same arguments. | That the calls look right: a frame can have the same hash and be ugly, or have a different hash and look the same. |
| `enginetest.Raster` | The scene draws about what the contract says, in the pixels you read. | The pixels of a GPU, which differ at an edge by a step of a channel, or the browser's scaling for the device pixel ratio. |
| `enginetest.Trace` and `desync -trace` | Two runs agree on the state, the draw calls, and the input of every tick, or you are told the first tick and field that differ. | That the fields you left out agree: a trace is as wide as its `Extra` fields. The draw hash covers calls, not pixels. |
| `shot` | What the Go code draws on the reference canvas after your keys. | What a GPU, a browser, or a display shows, and the mouse, touch, and sound. |
| `smoke` | That the web build starts in a Chromium-based browser, that keys, the mouse, the wheel, and touch reach the game, that the state hash moves or stays as you expect, and that the page logs no error. | The pixels of a GPU, Firefox or WebKit, sound, a gamepad, or a hash to pin, because the run is timed by the wall clock. |
| A recorded `SoundOutput` | The scene asked for the cue you expected, at the gain and pan you expected. | That a sound is audible, mixed at a good volume, or free of clicks. Nobody hears a headless test. |
| WebAssembly and linux/amd64 runs | The deterministic rules agree on three targets. | The browser: WebGL, focus, the page's own keys, and the loading of assets. Neither run opens a window. |

Everything on the right needs a person, or a browser run that you write for your game. The framework's own browser checks are the `smoke-*` targets of its Makefile, and the [verification runbook](../runbook/verification.md) lists what a person should check on each system. When you report on a game, say which of these you did not do.

## Example tests to copy from

Each Example is a test that `go test` runs and that compares its printed output, so a guide can link to it without going stale. Packages with one:

| Package | What its Example shows |
| --- | --- |
| [`engine/flow`](../engine/flow/example_test.go) | A title that replaces itself with the game, a pause pushed over it, and a picker that hands back an answer with `PopWith`. |
| [`engine/replay`](../engine/replay/example_test.go) | Record, encode, decode, and verify a session, and fail at the tick where the rules changed. |
| [`engine/action`](../engine/action/example_test.go) | Rebindable actions, an axis, saving the bindings, and a `Capture` for a rebind screen. |
| [`engine/view`](../engine/view/example_test.go) | A follow camera, the cell under the pointer, the cells to draw, and the draw order of upright things. |
| [`engine/statefields`](../engine/statefields/example_test.go) | One `Fields` method for the hash, the field list, and a versioned snapshot. |
| [`engine/save`](../engine/save/example_test.go) | A save envelope, the content check, and a damaged file refused. |
| [`engine/desync`](../engine/desync/example_test.go) | `CheckState` finding a field that the walker omits, and `FirstDifference` finding the tick of a bug. |
| [`engine/inventory`](../engine/inventory/example_test.go) | A bag with a hotbar: add, take, cycle, and the binary form. |
| [`engine/autotile`](../engine/autotile/example_test.go) | The tile variant of each cell of a small lake, and its rectangle in a sheet. |
| [`engine/daycycle`](../engine/daycycle/example_test.go) | A day clock, its label, and a light color that follows it. |
| [`engine/botrun`](../engine/botrun/example_test.go) | A bot that plays 200 seeds of a dice game, the table of the runs, and the hash that pins them. |

Other packages with an Example are `audio`, `ui/slots`, `engine/rigid`, `engine/curve`, `engine/ode`, and `engine/ring`.
