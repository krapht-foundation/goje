# RFC 0056: M56 — Docs and examples

**Status:** Proposed. The lessons, the checks, the gallery, and the trial are in [the docs and examples specification](../specs/docs-m56.md).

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
