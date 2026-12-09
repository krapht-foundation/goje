# Make a game with Goje: the tutorial

This tutorial builds one small game in six lessons: a tomato that walks around a room, collects tokens, avoids a chaser, keeps a score, makes a sound, opens on a title screen, remembers its best score, and ships to the desktop and the web. It is for a reader who knows Go and has not used Goje. Every lesson is a complete program that you can run, and each one shows only what changed from the one before.

## The lessons

1. [Move and draw](01-move.md) opens a window, moves the tomato by key and tap, and explains the scene, the tick, and the canvas. About 15 minutes.
2. [A level](02-level.md) loads a room from a file, moves the game to fixed-point positions, and lets the engine's collision stop the tomato at walls. About 15 minutes.
3. [Tokens](03-tokens.md) places tokens and a patrolling chaser from the level, collects tokens with trigger zones, and restarts by building the scene again. About 15 minutes.
4. [Score and text](04-score.md) counts the tokens and draws a score bar and a message with the built-in font. About 15 minutes.
5. [Sound and a sprite](05-sound.md) plays a sound for each token and gives the chaser the animated sprite. About 15 minutes.
6. [Ship it](06-ship.md) adds a title screen, saves the best score, checks the game with a recording, and packages it for the desktop and the web. About 15 minutes.

The times are estimates for a person who reads each lesson and runs its commands. No person has timed them yet. The trial so far was run by an AI assistant, whose speed says nothing about a person's, so the figures stay estimates until a person has followed the tutorial.

## Before you start

You need the Go version in Goje's [`go.mod`](../../go.mod), which is Go 1.27.4 or newer, and a clone of the Goje repository at the release that the lessons were written for:

```sh
git clone --depth 1 --branch v0.5.0 https://github.com/krapht-foundation/goje.git
cd goje
```

The programs live in the checkout, in `examples/tutorial`, and each lesson names its own directory. They are part of the Goje module, so you run them from the repository root with `go run ./examples/tutorial/stepN`, where `N` is the lesson's number, and you need no `go.mod` of your own. A desktop window needs cgo, a C compiler, and a graphics driver with OpenGL 3.3, and Linux needs the X11 and OpenGL development libraries, as the [playground guide](../playground.md#prerequisites) lists. For the web, the lessons build with `goje build -target web` and serve the result with `python3 -m http.server` (Python 3), and a browser with WebGL 2 opens it.

To build the game in a project of your own instead, install the tool with `go install github.com/krapht-foundation/goje/cmd/goje@v0.5.0` and run `goje new my-game`, as [Start your first game](../first-game.md) shows. The program of lesson 1 is that scaffold with only the name changed, and each later lesson shows what changes in the scene and its files, so you can apply the changes to your copy. The lesson programs are also in your module cache once a game requires Goje, but that copy is read-only and belongs to Goje's module, so `go run` on it works only from a checkout. Copy a step's files into your own module to build from them.

## How the lessons are kept true

Every program is tested without a window. Each test steps the scene with scripted input and checks what its lesson claims, such as the tomato stopping flush against a wall, the score after two tokens, or a recorded run that plays the same twice. `make test` runs them, and so does the check that runs on every change.

Every piece of code in a lesson is checked against the program. A code block that begins with a comment of the form `// from examples/tutorial/stepN/FILE.go` must appear in that file, and one that names `lines A-B` must be exactly those lines, so a lesson cannot drift from the code that it describes. Any other block is only an illustration, and the checker limits it to eight lines. `scripts/check-tutorial.py` makes these checks, and it also checks that each program is named by exactly one lesson, that every link resolves, and that this index lists the six lessons in order. It runs as part of `make docs-check`.

## What the tutorial leaves out

The tutorial uses a small part of Goje, so that one game fits in an afternoon. These are the guides for what it does not cover:

- Navigation: the chaser follows a list of waypoints and plans no route. The [navigation guide](../navigation.md) covers weighted routes and flow fields for crowds.
- Steering: units that keep apart and move as a crowd are in the [navigation guide](../navigation.md#keep-agents-apart).
- Vision: fog of war and what a unit can see are in the [vision guide](../vision.md).
- Physics: the tomato moves by exact collision and has no mass or momentum. The [dynamics guide](../dynamics.md) adds velocity, gravity, friction, and bounce.
- Networking: the [online guide](../online.md) puts a scene on lockstep and the [rollback guide](../rollback.md) shows prediction.
- Replays and rollback: lesson 6 only records one run to check it. The [replay guide](../replays.md) covers recording, playing, and saving games, and the [rollback guide](../rollback.md) covers the rest.
- The editors: the lessons edit one JSON file by hand. The [Level Builder](../levels.md) and the [other browser tools](../playground.md) draw levels, tiles, sprites, clips, sounds, and fonts.
- The asset pipeline: the tutorial embeds its assets as they are. The [asset guide](../assets.md) declares, checks, locks, and hot-reloads them.

[Start your first game](../first-game.md) is the page before this one. The [stability guide](../stability.md) says which packages the tutorial relies on will stay as they are.
