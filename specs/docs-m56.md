# Tutorial, gallery, and API documentation, M56

**Status:** Proposed for M56. See [RFC 0056](../rfcs/0056-m56-docs-and-examples.md).

This specification defines the tutorial, the checks that keep it true, the gallery, the API documentation check, and the trial. It changes no package's behavior.

## Scope and ownership

`examples/tutorial/` owns the programs, `docs/tutorial/` owns the lessons, `docs/gallery.md` and `docs/images/` own the gallery, `scripts/check-tutorial.py` owns the snippet check, and a test in `cmd/goje` owns the API documentation check. The Not covered tier applies to `examples/tutorial`, as to all examples.

## Tutorial

The tutorial is `docs/tutorial/README.md`, which is an index, and six lessons, `01-move.md` to `06-ship.md`. Each lesson opens with what the reader will have at its end and with the directory that holds it, and closes with how to run that directory natively and for the web, a short list of what to try, and a link to the next lesson and to the guides it used.

| Lesson | Directory | Reader learns | Packages |
| --- | --- | --- | --- |
| 1 Move and draw | `examples/tutorial/step1` | The scene, the tick, input, the canvas. The directory is the `goje new` template with its names. | `engine`, `platform`, `project` |
| 2 A level | `step2` | Loading a level from an authored file, drawing its tiles, and walls that stop the tomato by exact collision. | `level`, `engine/collide`, `engine/fixed` |
| 3 Tokens | `step3` | Placements from the level, a trigger zone, collecting, and removing. | `engine/collide`, `level` |
| 4 Score and text | `step4` | A score, text drawn with the built-in font, and a message when the level is cleared. | `ui`, `font` |
| 5 Sound and a sprite | `step5` | A sound when a token is taken, and a walking sprite clip with its frame set by the state. | `audio`, `sprite` |
| 6 Ship it | `step6` | A title screen and a restart with the scene flow, a best score saved between runs, and `goje package` for the desktop and the web, with the update check named and linked. | `engine/flow`, `engine/save`, `update` |

- A chaser that patrols the level appears in lesson 3 and is a plain structure that follows a list of waypoints. Touching it restarts the level. It uses no navigation package, and the lesson links the [navigation guide](../docs/navigation.md) for what a game with many units needs instead.
- Each step is a complete `package main` that builds with `go build` and with `GOOS=js GOARCH=wasm`, has assets in its own `assets` directory, and has a test that steps the scene headlessly with scripted input and checks the lesson's behavior, such as the tomato stopping at a wall or the score after two tokens. Step 6's test also plays a recorded run twice and compares the hashes.
- The tutorial uses fixed-point positions and the engine's input and scene types as the first guide does. It does not use floating point in game state.
- A step uses the packages of its row and may use `engine/rng` where it needs a choice. It uses Stable packages only, so that the tutorial tests the policy.
- Each lesson states the time a reader should plan for it. The numbers come from the trial.
- The lessons say what the tutorial leaves out, and link the guides: navigation, steering, vision, physics, networking, replays and rollback, the editors, and the asset pipeline.

### Snippets

A lesson shows code in fenced `go` blocks. A block whose first line is a comment `// from examples/tutorial/stepN/FILE.go` is checked by `scripts/check-tutorial.py`:

- The file must exist, and every line after the first, with leading and trailing whitespace removed and blank lines ignored, must appear in the file as a run of consecutive lines in the same order, so a lesson can show a part of a function.
- A block that begins with `// from … lines A-B` must match exactly lines A to B of the file after trimming.
- A block with no such first line is illustrative, is not checked, and must not be longer than eight lines.

The script also checks that every `examples/tutorial/stepN` directory is mentioned by exactly one lesson, that each lesson's links resolve, and that the README index lists the six lessons in order. It runs as part of `make docs-check`. It prints each failure with the lesson, the block's line, and the first line that did not match, and exits non-zero.

## API documentation check

A test in `cmd/goje` reads the tier table of [`docs/stability.md`](../docs/stability.md) and, for each Stable and Preview package that is not `package main`, parses its non-test files with `go/parser` and `go/doc` and fails when:

- the package has no package comment, or its first sentence does not start with `Package NAME`;
- an exported function, method, type, constant, or variable has no doc comment. A name in a group counts as documented if the group has a comment or the name's own spec has one. A method named `Error`, `String`, `Len`, `Less`, `Swap`, `Unwrap`, or `Is`, which implements a standard interface, may go without a comment;
- a Stable package is named in no file under `docs/`, `README.md`, or `specs/`, by its import path or its package name followed by a dot and an identifier, so that every Stable package is reachable from a guide.

The test reports each failure with the package and the name. The repository passes it after the documentation that it finds is written, and a scratch package in a test fails it for each case.

## Gallery

`docs/gallery.md` has one entry for each of: Beacon, the courtyard, the outpost, the skirmish, Hero, the tutorial game, the Level Builder, the Tile Maker, the Pixel Art Maker, the Sprite Clip Editor, the Sound Maker, and the Font Editor. An entry has, in this order, a screenshot, a sentence on what it is, what it shows of Goje, the packages it uses most, how to run it with the command that exists on both targets, its specification or guide, and its tier of stability, which is Not covered for the games and Preview for the tools.

- Screenshots are PNG files under `docs/images/`, at most 800 pixels wide and 150 KiB each, named by the entry, and made by `scripts/gallery.mjs`, which builds each target as its Make target does, opens it in Chromium with a paused clock and a fixed viewport, drives it by the same keys or taps that the smokes use to reach a recognizable frame, and writes the file. The script is deterministic: running it twice gives the same bytes on the same machine and browser.
- A screenshot of a game is a frame of play, not a title screen, unless the game has no play.
- The gallery says that the images come from the script, and with what browser, and `make gallery` runs it.
- `docs/gallery.md` and the README link to each other and to the tutorial.

## Trial

The trial gives someone who has not seen the code the repository's documentation, an empty directory, and a machine with Go, and asks them to follow `docs/tutorial/README.md` to the end, running each lesson natively and for the web. The observer records, for each lesson: the start and end times, each point where the reader was stuck or asked a question with the text of the question, each command that failed with its output, and any step that the text did not make clear. The record has the person's background in one line and the machine.

- **Labeled as an assistant** when the reader is an assistant given only the documentation: it may read the documentation and the tutorial code, and it may not read the framework's source except through the documentation's links, the error messages of the tools, and `go doc`. It may not ask the author.
- Every question or stuck point becomes a documentation change, a change to a program, or a registry entry, and the record says which.
- The recorded times go into the lessons' planned times and into the RFC. A trial with a person is run from [the verification runbook](../runbook/verification.md) when one is available, and its result is added to the RFC's record.

## Verification

- `go build`, `go vet`, and `go test` for `./examples/tutorial/...`, and `GOOS=js GOARCH=wasm go vet ./examples/tutorial/...` and the WebAssembly tests where they run.
- A Chromium smoke of step 6's web build: it starts, a token is collected by scripted input, and the score changes. `goje package` of step 6 gives desktop and web archives, and the signed-manifest path of [M17](update-m17.md) accepts them.
- `scripts/check-tutorial.py` passes on the lessons, and fails when a checked snippet is edited in a scratch copy.
- The API documentation test passes, and fails for a scratch package for each rule.
- `scripts/gallery.mjs` writes each image twice with equal bytes, and `make docs-check` passes.
- The trial's record exists, and each of its findings has a disposition.
- The checks of M1 to M55 pass, and the pinned hashes are unchanged.

## References

[RFC 0056](../rfcs/0056-m56-docs-and-examples.md), [`docs/first-game.md`](../docs/first-game.md), [`docs/stability.md`](../docs/stability.md), [RFC 0020](../rfcs/0020-m19-release-rehearsal.md), and the [verification runbook](../runbook/verification.md).
