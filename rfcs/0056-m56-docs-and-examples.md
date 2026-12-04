# RFC 0056: M56 — Docs and examples

**Status:** Implemented. The trial was run by an assistant and not by a person; see [Results](#results). The lessons, the checks, the gallery, and the trial are in [the docs and examples specification](../specs/docs-m56.md).

## Problem and goal

Goje has a guide for most of its parts and one start: [`goje new`](../docs/first-game.md) makes a tomato that walks around a room. Between that start and a game like [Hero](../docs/hero.md) there is no path. A reader who wants to add a level, a collision, a sound, a menu, a save, and a package has to find those in nine specifications and forty guides, and the code of the reference games is written for reference and not for reading in order. The [README](../README.md) lists the games in prose and shows none of them. The registry's rule is that Stable packages carry doc comments, which `revive` enforces for most of the exported names, but nothing checks that each Stable package has a package comment, that a guide mentions it, or that the examples in the guides still compile.

The roadmap asks for a tutorial series that builds a small game step by step, a gallery of the reference games, and API documentation checked for completeness. Its evidence is that a person who has not seen the code finishes the tutorial, and the time they took is recorded.

The goal is a tutorial that cannot rot, because every lesson is a program that CI builds and every snippet is checked against it; a gallery that shows what each reference game is and how to run it; an API check that fails when a Stable package is undocumented; and a trial in which someone who has not seen the code follows the tutorial from nothing, with the time recorded.

## What exists

- [`goje new`](../cmd/goje/template/main.go.txt) writes a 200-line game with a tilemap level, a sprite, a sound, and the input and scene types, and a [guide](../docs/first-game.md) that reads it.
- Four reference games and a playground: [Beacon](../specs/beacon-m18.md), the [courtyard](../docs/playground.md), the skirmish and [outpost](../docs/playground.md#the-outpost), and [Hero](../docs/hero.md), each with its own guide or specification and smoke checks.
- Guides for each system: [levels](../docs/levels.md), [collision](../docs/collision.md), [navigation](../docs/navigation.md), [audio](../docs/audio.md), [animation](../docs/animation.md), [text and UI](../docs/text-and-ui.md), [game flow](../docs/game-flow.md), [replays](../docs/replays.md), [online](../docs/online.md), and [building](../docs/building.md).
- A [stability guide](../docs/stability.md) with a table of the 70 packages and their tiers, and a test that keeps the table complete.
- Doc comments on nearly every exported name. A scan of the 24 Stable library packages found 21 constant and variable groups, and a handful of `Error` methods, that a per-name check might flag. A group whose members each have their own comment is complete, and the check must see that.
- No screenshots in the repository except the brand assets, and no lesson that is a complete program.

## What the milestone adds

- **A tutorial of six lessons.** It builds one small game, a tomato that collects tokens in a walled level while a chaser patrols, from the `goje new` start to a packaged build. Each lesson ends in a complete program under `examples/tutorial/stepN` that builds and runs. The text of a lesson shows only what changed.
- **A snippet check.** A fenced Go block in a lesson that is marked with a file is checked to occur in that file, so a lesson cannot show code that the program no longer has.
- **A gallery.** `docs/gallery.md` shows each reference game and tool with a screenshot, what it demonstrates, the packages it uses, how to run it on both targets, and its specification. The screenshots come from a script, so they can be made again.
- **An API completeness check.** A test fails when a Stable or Preview library package has no package comment, an exported name has no comment, or a Stable package is named in no guide.
- **A trial.** Someone who has not seen the code follows the lessons from an empty directory, and the steps, the questions, and the time are recorded. Because no outside person is at hand, the first trial is run by an assistant that is given only the documentation, as [M19](0020-m19-release-rehearsal.md) planned for its independent trial, and it is labeled as that. The trial with a person stays a gate item.

## Decisions

| Decision | Direction | Consequence |
| --- | --- | --- |
| The tutorial is code first | Every lesson is a directory that builds, and the text is written from the diff between two steps. | The tutorial cannot be out of date without a failing build. A reader can start at any lesson. |
| One game, six steps | A tomato collects tokens in a level and avoids a chaser. The steps are: move and draw, a level and collision, tokens, score and text, sound and an animated sprite, and a menu, a saved best score, and a packaged build. | The game is small enough to finish in a sitting, and it touches the packages that most games need: `engine`, `level`, `collide`, `ui`, `audio`, `sprite`, `flow`, `save`, and `platform`. |
| It starts from `goje new` | Step 1 is the scaffold, byte for byte except for the names. | The first command a reader runs is the first lesson's start, and there is one template to keep. |
| The tutorial teaches the web and the desktop at once | Each lesson says how to run it on both, and the last builds both. | The project's rule that shared behavior is verified on both targets holds for the tutorial. |
| Snippets are checked, screenshots are generated | A script verifies the snippets, and another makes the gallery's images. | The documentation stays true by checking, as the specifications do. |
| Completeness is a test | The API check runs with `go test` and reads the same tier table as the tier test. | A new Stable package without documentation fails the same gate as one without a tier. |
| The trial is labeled | An assistant's run is recorded as that. | The roadmap's evidence is met in part, and the gate says what remains. |

## Plan

1. [`specs/docs-m56.md`](../specs/docs-m56.md): the lessons, the checks, the gallery, and the trial.
2. `examples/tutorial/step1` to `step6`, the lessons in `docs/tutorial/`, and `scripts/check-tutorial.py`.
3. The API completeness test, and the fixes it forces.
4. The gallery and its screenshot script.
5. The trial, the record, the registry, and the roadmap.

## Evidence required

- **Tutorial.** Each step builds natively and for WebAssembly, the tests of the steps pass, step 6 packages with `goje package`, and the web build of step 6 plays in Chromium: a smoke moves the tomato, collects a token, and sees the score. The snippet check passes and fails on a deliberately changed snippet.
- **API check.** The test passes on the repository after the documentation that it finds missing is written, and fails on a scratch package without a comment.
- **Gallery.** Each entry's run command works on this machine, each screenshot is made by the script, and every link resolves.
- **Trial.** The trial follows the lessons with the documentation alone, with times recorded for each lesson, every question or stuck point listed, and each one answered by a documentation change or a defect in the registry.
- **Docs.** `make docs-check` passes, the README links the tutorial and the gallery, and the checks of M1 to M55 pass with the pinned hashes unchanged.

## Results

- **Tutorial.** `examples/tutorial/step1` to `step6` build natively and for WebAssembly, and their tests pass natively and as WebAssembly. Step 1 is the `goje new` output with only the name changed. The steps add a level with exact collision, tokens and a patrolling chaser, a score with text, a sound and a second sprite, and a title, a saved best score, and a package. `make smoke-tutorial` plays step 6 in Chromium, packages it for the desktop and the web, signs the release, and checks that `goje manifest` reproduces `update.json`. The six lessons and their index are in `docs/tutorial`. The snippet check passes on them, with unit tests for each of its failure cases.
- **API check.** The test passes after comments were added for the `Key` and `Gamepad` constants of `engine`, two constants of `engine/matchlog`, and three of `tile`, and a sentence naming `diagnostics`, which no guide mentioned. It fails for each of its rules on fixture packages.
- **Gallery.** `make gallery` writes the 12 images in about 8 seconds. Each is at most 800 pixels wide and at most 84,638 bytes. Five runs gave equal bytes for all 12. The first version of the Level Builder image was not stable, for two reasons: the script took the picture before the editor had read the level, and Chromium rasterized rounded corners differently in about one run of five. The script now waits for the editor's status and starts the editors with software rasterization. The three flags were tested together, and which of them matters is not known.
- **Trial.** An assistant was given only the documentation and followed all six lessons on a MacBook with macOS 27.2.1, on `arm64` with Go 1.27.4. It finished with a packaged game whose checksums verify. Its machine time was 150 seconds in all, which says nothing about a person's time. It found ten problems, and all ten are fixed in the lessons: a try-it that was false, because it left a test red, which led to each try-it now being marked green or red after it was run in a scratch copy; the location of the saved best score and the names of the release files; where the `goje` binary comes from; that `fixed.One` is 256; that placement IDs must be unique; which number `TextScale` is; an unexplained reference in the audio guide; and the lack of any description of what each step shows. The lessons' planned time of 15 minutes is an estimate for a person and is marked as unmeasured.

## Deviations from the specification

- The Level Builder, Tile Maker, Pixel Art Maker, Sprite Clip Editor, Sound Maker, and Font Editor have no desktop build, so their gallery entries say so and give one command.
- Step 1 uses whole pixels and a hand-written wall test, because it is the `goje new` template. Steps 2 to 6 use fixed-point positions and `engine/collide`.
- Step 6 names `update` in its comment and in lesson 6, and does not import it.
- The snippet check counts a mention of an earlier step's directory in prose as a second mention, so each lesson names only its own directory.

## Not checked

- A person following the tutorial, and the time it takes. The assistant did not see, hear, or play the game, so what the lessons say the screen shows and sounds like was written from the code.
- The gallery in Firefox or WebKit, on another machine, or with another Chromium.
- Whether the tutorial's tests should derive their scripted runs from the constants, so that more of the try-its stay green.

## Risks and open questions

- **An assistant is not a person.** It does not tire, does not skip, and reads everything. Its time is a lower bound, and a person will find questions that it does not. The gap says so.
- **Screenshots are binary files.** Each is small, but they grow the repository, and a change in the art changes them. The script keeps them reproducible, and the gallery uses the fewest that show a game.
- **The tutorial game is a second place to maintain.** Its steps use Stable packages, so a break that the stability policy permits breaks the tutorial first, which is the point of building it.
- **The tutorial has to be small.** Six steps that each fit in a sitting leave out navigation, networking, physics, and the editors, which the guides cover. The tutorial says what it leaves out and links the guide.

## Out of scope

- Video, an interactive playground in the documentation, and a hosted documentation site.
- A tutorial for each editor, and translating the documentation.
- Rewriting the existing guides, except where the completeness check or the trial shows a defect.
- A trial with a person, which the gate keeps.
