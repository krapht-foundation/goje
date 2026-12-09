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
| the fields of `Trace.Extra` | The fields that the game's function returns after the tick, in its order. |

A trace holds no time, address, path, or machine name, so two traces of equal runs are equal byte for byte on every target for which the scene and the `Counter` are deterministic, and a plain `diff` shows the first difference on the first line that it prints. The `draw` field covers the draw calls and not the pixels, as a `Counter` does.

`ReadTrace` reads the text form. It refuses a first line that is not the header, and a word that is not a valid `name=value`. It skips blank lines. It does not check the names of the fields, so a trace of another version of a game, with other `Extra` fields, can be read and compared.

`Diff(a, b)` compares the traces line by line, and each line field by field, in order, and returns the first `Difference` or false. A difference has the tick of the line, the name of the field, and the two values. A field that one line lacks has the value `(none)`. Two fields at the same place with different names are named `a/b`. A trace that ends before the other differs at the first tick that only the other has, with the field `tick` and the value `(end)` for the trace that ended. The comparison reads the text and not the meaning, so `Extra` fields in a different order differ.

`cmd/desync -trace A.txt B.txt` reads two traces and prints the `Difference` on one line, as `tick 12, field draw: aaaa, then bbbb`, or `The traces are equal: N ticks.`. It exits with 0 when the traces differ, 1 when they are equal, and 2 for a usage error or a file that is not a trace, which are the exit codes that `desync` has for two reports. The flag `-limit` does not apply to traces.

## Key script

`ParseScript` turns a text of steps separated by spaces into one `engine.Input` for each tick. A step is a chord and a count: `right`, `right:30`, `ctrl+a:5`. `.` is a tick with no key, `.:60` is 60. A key is one of `left`, `right`, `up`, `down`, `space`, `enter`, `esc`, `tab`, `shift`, `ctrl`, `f1` to `f6`, in either case, or one character that `engine.KeyFor` knows. A count is a whole number from 1, and a script is at most 2²⁴ ticks. A key is in `Pressed` on the first tick that it is held after a tick on which it was not, so `a a` is one press that is held two ticks, and `a . a` is two presses. Any other text is an error that names the step. The script has keyboard input only. Pointer, touch, wheel, and gamepad input need an `engine.Input` built by hand.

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
| `GOJE_SHOT_SCALE` | Physical pixels to a logical one. 0 or unset is 1. |

A bad value, a bad script, or a failed `Update` or `Draw` makes `Run` return an error, and `Run` returns nil when the file was written. The launch image is the one that `platform.Pack` made, with no development overlay, so the picture shows the game and not F3.

`shot [-C DIR] [-ticks N] [-keys SCRIPT] [-scale N] [-out FILE.png] [PACKAGE [GAME ARGS...]]` checks the script, then runs `go run -tags goje_shot PACKAGE GAME ARGS...` in DIR with the variables set, with the output a scratch file, and then copies the scratch file to the output file, `shot.png` by default. It sets `CGO_ENABLED=0` unless the environment names it, because nothing opens a window and the build is then faster and needs no C compiler. The scale is from 1 to 16. A game that exits without calling `platform.Run` makes the command fail with a message that says so, and does not leave an old picture at the output file for a new one. Exit status: 0 when the picture was written, 1 when the game failed to build or run, 2 for a usage error.

**Limits.**

- One picture of the frame after the last tick. A game that wants many pictures along a session, such as one after each screen, calls `Runtime.Step` and `Raster` in its own program; the guide shows the recipe.
- Keyboard input only. There is no pointer, touch, or gamepad script.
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
