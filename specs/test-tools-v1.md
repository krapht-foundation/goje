# Goje test tools, version 1

This document is the contract of three tools that check a game without a window: `enginetest.Trace`, which records a run tick by tick, and `cmd/desync -trace`, which compares two recordings; `cmd/verify`, which runs a game's tests on the native target, under WebAssembly, and on linux/amd64; and `enginetest.Play` with `cmd/shot`, which write a picture of a game's frame. The [testing guide](../docs/testing.md) shows how to use them. `engine/enginetest`, `cmd/verify`, and `cmd/shot` are Preview in [the stability tiers](../docs/stability.md), and `cmd/desync` stays Preview with its new flag. None of them is a subcommand of `goje`, because the subcommands and flags of `goje` are Stable.

## Scope and ownership

Goje owns the text format of a trace, the rules of the comparison, the grammar of the key script, the command lines, and the way `cmd/shot` obtains a scene. The game owns what its scene exposes, which fields its trace adds, which script it plays, and which packages its tests are in. Nothing here changes a state hash, a draw hash, a replay, or a recorded file: a trace reads `Runtime.StateHash` and `Counter.Hash` and defines no hash of its own.

## Trace

A `Trace` records one line for each tick of a run. `Trace.Step(rt, input)` steps the runtime, draws the scene on a `Counter`, and adds a line. A failed step or draw adds nothing. `Trace.Run` steps a list of inputs.

The text form is a header line `# goje trace 1`, which holds the version of the format, and then one line for each tick. A line is fields separated by one space, and a field is `name=value` with a name that has no `=`, and a name and a value that are not empty and have no space or control character. The fields of a line, in order:

| Field | Value |
| --- | --- |
| `tick` | The tick number, counted from 1 by the Trace. |
| `state` | `Runtime.StateHash` after the step, 16 lowercase hex digits, or `-` when the scene is not an `engine.Hasher`. |
| `calls`, `draw` | The `Counter.Calls` in decimal and `Counter.Hash` in 16 hex digits of the frame that the scene draws after the step. |
| `held`, `pressed`, `more`, `morepressed` | `Input.Held`, `Input.Pressed`, `Input.MoreHeld`, and `Input.MorePressed` in lowercase hex without a prefix, `-` when zero. |
| `pointer` | `x,y` in the shortest decimal form that reads back, when `Input.Pointer.Inside`, and `-` otherwise. |
| `other` | The FNV-1a 64-bit hash, in 16 hex digits, of the `%+v` form of the rest of the input (mouse buttons, wheel, touches, gamepads), and `-` when all of it is zero. |
| `px`, when `Trace.Raster` is set | The FNV-style 64-bit hash, in 16 hex digits, of the width and height and of the `NRGBA` pixels of the frame that `Trace.Raster` draws after the step, which hashes a 64-bit word at a time, little-endian, and ends with the remaining bytes. `-` on a tick that `Trace.RasterEvery` does not sample, which is every tick whose number is not a multiple of it. |
| the fields of `Trace.Extra`, then of `Trace.ExtraScene` | The fields that the game's functions return after the tick, in their order. `ExtraScene` gets the scene that the factory of `Trace.Factory` made last. |

**Trace of changes.** With `Trace.Changes` the Trace keeps the line of the first tick, of every tick on which any field other than `tick`, `calls`, `draw`, and `px` differs from the tick before, and of the last tick, and the header is `# goje trace 1 changes`. The `tick` field of each line is above the one before. The ticks without a line have the values of the line before them, and `Len` is the number of the last tick. A reader that knows only `# goje trace 1` refuses this header, and a trace without `Changes` keeps its bytes. `draw`, `calls`, and `px` are not compared on a tick for which either trace has no line of its own.

A trace holds no time, address, path, or machine name, so two traces of equal runs are equal byte for byte on every target for which the scene and the `Counter` are deterministic, and a plain `diff` shows the first difference on the first line that it prints. The `draw` field covers the draw calls and not the pixels, as a `Counter` does.

`ReadTrace` reads the text form. It refuses a first line that is not the header, and a word that is not a valid `name=value`. It skips blank lines. It does not check the names of the fields, so a trace of another version of a game, with other `Extra` fields, can be read and compared.

`DiffSkip(a, b, names...)` is `Diff` that does not compare the fields with the given names. `Diff(a, b)` compares the traces line by line, and each line field by field, in order, and returns the first `Difference` or false. A difference has the tick of the line, the name of the field, and the two values. A field that one line lacks has the value `(none)`. Two fields at the same place with different names are named `a/b`. A trace that ends before the other differs at the first tick that only the other has, with the field `tick` and the value `(end)` for the trace that ended. The comparison reads the text and not the meaning, so `Extra` fields in a different order differ.

`cmd/desync -trace A.txt B.txt` reads two traces and prints the `Difference` on one line, as `tick 12, field draw: aaaa, then bbbb`, or `The traces are equal: N ticks.`. It exits with 0 when the traces differ, 1 when they are equal, and 2 for a usage error or a file that is not a trace, which are the exit codes that `desync` has for two reports, and which stay so that a script written for them keeps working. `-check` makes the exit status that of `diff`: 0 when the traces are equal, 1 when they differ, 2 for an error, with the same output line. `-skip F,F` leaves the fields with those names out of the comparison. `-check` and `-skip` are errors without `-trace`, and `-limit` does not apply to traces.

**Test helpers.** `Trace.WriteFile(path)` writes the text form to a file. `TraceTest(t, tr, rt, inputs)` skips the test unless the environment variable `TRACE_OUT` is not empty, and else runs the inputs and writes the trace to that file. `replay.Recording.Inputs()` yields the input of each recorded tick in order, so a recording can feed `Trace.Step`; it changes no encoding of a recording.

## Key script

`ParseScript` turns a text of steps separated by spaces into one `engine.Input` for each tick. A step is a chord and a count: `right`, `right:30`, `ctrl+a:5`. `.` is a tick with no key, `.:60` is 60. A key is one of `left`, `right`, `up`, `down`, `space`, `enter`, `esc`, `tab`, `shift`, `ctrl`, `f1` to `f6`, in either case, or one character that `engine.KeyFor` knows. A count is a whole number from 1, and a script is at most 2²⁴ ticks. A key is in `Pressed` on the first tick that it is held after a tick on which it was not, so `a a` is one press that is held two ticks, and `a . a` is two presses. Any other text is an error that names the step. The script has keyboard and left-button pointer input only. Touch, wheel, right-button, and gamepad input need an `engine.Input` built by hand.

**Pointer steps.** Four more steps drive the pointer, with `X,Y` in logical pixels as decimals that may be negative, and a count that defaults to 1. The words are not key names. `move:X,Y[:N]` puts the pointer at X,Y for N ticks. `press:X,Y[:N]` moves to X,Y and holds the left button for N ticks, and the first of them has `PrimaryPress{X, Y, Valid}`. `release[:N]` lets go of the button at the last pointer position, and the first of its N ticks has `PrimaryRelease{X, Y, Valid}`. `click:X,Y` is one `press` tick and one `release` tick, and has no count. From the first pointer step on, every tick has `Pointer{X, Y, Inside: true}` at the last position, key steps and `.` included, and `PrimaryHeld` is true from a `press` until a `release`. A script with no pointer step produces the inputs that it produced before. A `release` with no earlier `move`, `press`, or `click` is an error, as are coordinates that are not finite decimals, a missing or extra part, and a count that is not a whole number from 1; each error names the step. A drag is `press:10,10 move:50,50:10 release`.

## cmd/verify

`verify [-C DIR] [-wasm] [-amd64] [-timeout D] [PACKAGE ...]` runs `go test -count=1` for the packages, `./...` by default, in the module at DIR, one target after another, and prints one table with a row for each target and the columns target, result, duration, and note. The targets:

- `native` always runs, with the `go` command on `PATH`.
- `js/wasm`, with `-wasm`, runs the same command with `GOOS=js GOARCH=wasm` and `-exec` set to `lib/wasm/go_js_wasm_exec` in the `GOROOT` of the `go` command. It needs Node on `PATH`.
- `linux/amd64`, with `-amd64`, runs `go test -count=1` in `docker run --rm --platform linux/amd64` with the module mounted read-only at `/src`, the image `golang:V`, and a volume named `goje-verify-cache` for the build and module caches. `V` is the version of the `toolchain` line of `go.mod`, or else of its `go` line, or `latest` when it has neither. The container sets `CGO_ENABLED=0`, `GOWORK=off`, `GOFLAGS=-buildvcs=false`, and `GOTOOLCHAIN=auto`. It needs nothing from the Goje checkout: Go downloads the module that `go.mod` requires.

The result is `pass`, `FAIL`, or `SKIPPED`. A target that was asked for and cannot run is `SKIPPED` with the reason in the note, and it counts as a failure, because the game was not verified on it. The reasons that the command names are: `go` missing; Node missing, or the toolchain without `go_js_wasm_exec`; docker missing or its daemon not reachable; and a `go.mod` that has a `replace` to a path on the machine, which the container cannot see. After the table, the last 40 lines of the output of each failed target are printed. The exit status is 0 when every requested target passed, 1 otherwise, and 2 for a usage error or a directory with no `go.mod`.

**Limits.** The container run builds what `go.mod` says and ignores `go.work`, so a game that builds only because a `go.work` points at a newer Goje checkout than the one in `go.mod` fails there, and that failure is correct: a user who downloads the game gets the container's build. The run does not take a lock; if several people or agents share one docker daemon, wrap the command in `flock`. The first container run downloads the image and the modules, and the later ones use the volume. The command does not run a browser, a window, or a GPU, as the [testing guide](../docs/testing.md#what-a-headless-test-proves) says.

## Taking a picture

`enginetest.Play(factory, atlas, width, height, scale, inputs)` starts the scene, steps one tick for each input, draws the frame that follows on a new `Raster`, and returns it. The `Raster` has the rules and the limits that [its documentation](../engine/enginetest/raster.go) states: it is the reference picture and not the pixels of a GPU.

**How a command obtains a game's scene.** A command is another program than the game, and the scene factory and the launch image exist only inside the game's `main`: the game builds them and passes them to `platform.Run`. A command cannot read them from outside. `platform.Run` is the one place that sees the factory, the logical size, and the launch image together, so a build with the tag `goje_shot` makes `Run` take a picture there, after it has packed the launch image and before it opens the host, instead of opening a window. Without the tag, the file `shot_off.go` makes the hook do nothing, and `Run` is what it was. The game needs no change, as long as its `main` calls `platform.Run`. A game whose `main` does not, such as one that builds its own host, uses `enginetest.Play` in its own small program instead.

With the tag, `Run` reads these environment variables, and does nothing different when `GOJE_SHOT_OUT` is empty or unset:

| Variable | Meaning |
| --- | --- |
| `GOJE_SHOT_OUT` | The PNG file to write. A non-empty value turns the hook on. |
| `GOJE_SHOT_KEYS` | A key script. |
| `GOJE_SHOT_TICKS` | The number of ticks to play, a whole number from 0 to 2²⁴. 0 or unset is the length of the script. A smaller number cuts the script, and a larger one adds ticks with no key. |
| `GOJE_SHOT_AT` | A list of tick counts separated by commas, each a whole number from 0 to 2²⁴ and larger than the one before. Each gets a picture after that many ticks, 0 being the first frame, in the file that `GOJE_SHOT_OUT` names with `-N` before its extension, `shot-60.png` for `shot.png` and 60. The run ends at the last one. It cannot be set together with a non-zero `GOJE_SHOT_TICKS`. Unset or empty is one picture in `GOJE_SHOT_OUT` itself. |
| `GOJE_SHOT_SCALE` | Physical pixels to a logical one. 0 or unset is 1. |

A bad value, a bad script, or a failed `Update` or `Draw` makes `Run` return an error, and `Run` returns nil when the file was written. When `Config.DevOverlay` is set, the hook appends the overlay's font to the launch image as a host does, and offers the overlay every tick's input, so the toggle key of the overlay, F3 unless `ToggleKey` says otherwise, shows the panel in the pictures after the script presses it, at the configured corner. The rates and times of the panel are 0, because no clock took part, so a picture is deterministic; the tick, the state hash, the view size and scale, and the lines of the game and of the scene are those of the run. A game without `DevOverlay`, and a script that never presses the key, get the pictures that they got before. While the hook runs, `platform.NewStore` returns the store of `platform.NewMemoryStore`, so a picture does not read or write the developer's saves.

`shot [-C DIR] [-ticks N | -at N,N,...] [-keys SCRIPT] [-scale N] [-out FILE.png] [PACKAGE [GAME ARGS...]]` checks the script, then runs `go run -tags goje_shot PACKAGE GAME ARGS...` in DIR with the variables set, with the output a scratch file, and then copies the scratch file to the output file, `shot.png` by default. It sets `CGO_ENABLED=0` unless the environment names it, because nothing opens a window and the build is then faster and needs no C compiler. The scale is from 1 to 16. A game that exits without calling `platform.Run` makes the command fail with a message that says so, and does not leave an old picture at the output file for a new one. Exit status: 0 when the picture was written, 1 when the game failed to build or run, 2 for a usage error.

**Limits.**

- One picture after the last tick, or one after each tick of `-at`, from a single run. A game whose `main` does not hand its scene to `platform.Run` calls `Runtime.Step` and `Raster` in its own program; the guide shows the recipe.
- Keyboard and left-button pointer input only, through the script's pointer steps. There is no right button, wheel, touch, or gamepad script.
- The state before the game's `Run` is the game's own: a game that reads a file, a flag, or the clock in `main` does it as usual, and its picture is as deterministic as that is. A game that reads the wall clock in its scene is not a good subject, as for a replay.
- No sound, and no browser. The picture shows what the Go code draws and not what a browser, a GPU, or a display does with it, which are what the browser smokes and a person's eyes are for.
- The picture is of `Raster`, so a rotated image and the edge of a quad can differ from a host by a step of a channel.

## Errors and limits

Every error of these tools says what was wrong and where: the step of a script, the line of a trace, the field of an `Extra`. A trace of a hundred thousand ticks is a text file of about 150 bytes for each tick, and `ReadTrace` accepts lines up to 1 MiB.

## Verification

The tests of `engine/enginetest` run on the native target, under `GOOS=js GOARCH=wasm`, and on linux/amd64, because a trace's text is deterministic. The commands are native and Go-toolchain programs, and their tests run natively: `cmd/shot` builds a scratch game under `cmd/shot/testdata/game` and checks the pixels of its picture for different scripts and ticks, `cmd/verify` runs a scratch module and checks the table and the exit status, and `cmd/desync` compares trace files. `cmd/verify` was also run, read-only, against two outside games on all three targets: the container run skipped one for its local `replace` and failed the other, whose `go.mod` pins an older Goje than its `go.work` builds. The pictures were checked by pixel and not by eye, so how good a game looks is not covered.

## References

- [Test a Goje game](../docs/testing.md)
- [`engine/enginetest`](../engine/enginetest/trace.go), [`cmd/verify`](../cmd/verify/main.go), [`cmd/shot`](../cmd/shot/main.go), [`platform/shot_on.go`](../platform/shot_on.go)
- [Stability tiers](stability-m55.md)
