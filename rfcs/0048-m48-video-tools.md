# RFC 0048: M48 — Video tools

**Status:** Proposed. This RFC decides that Goje does not build video tools now, and names what would reopen the question.

## Problem and goal

The roadmap planned tools for capturing and cutting gameplay video, for trailers and for bug reports, and left the question open: "A reference game should ask for them before the project builds them." M48 is the point to decide, so that the roadmap neither carries a promise that nobody needs nor drops a tool that a game depends on.

The goal is a decision with its reasons, made from what Goje already has, so that the next person who wants a recording knows what exists and what it would cost to add more.

## What exists

- **Replays.** [`engine/replay`](../specs/replay-v1.md) records the input of every tick with state hashes, and plays a session back to the same state when a scene is deterministic. The outpost records a match and plays it again, and Hero's tests replay a recording. A replay is at most 2 MiB, and it is exact: a bug that a player hit is reproduced by the file, with every tick available to step through.
- **Reports.** A host collects counters and a bounded trace with `platform.Diagnostics`. [M49](../ROADMAP.md) is planned to add a diagnostic report that a player can send.
- **Pixels.** The native smokes read the OpenGL back buffer, and the Chromium smokes take canvas screenshots. Neither is a tool for players.
- **The platforms.** A browser build can be recorded with the browser's own tools or with any screen recorder, and a desktop build with the recorder of the operating system.

## Decision

**Video tools are not built.** No reference game, editor, or milestone asks for them: Beacon, the courtyard, the outpost, the skirmish, and Hero are checked by smokes and replays, none ships a trailer, and no gap in [the registry](../gaps.md) is a missing recording. The cost is not small, and the two uses that the roadmap named have better answers already:

| Use | Answer today | Why a Goje video tool would not be better |
| --- | --- | --- |
| A bug report | A replay and, from M49, a diagnostic report | A replay is a few kilobytes, reproduces the state exactly, and lets a developer step to the tick. A video shows what a player saw and cannot be stepped or replayed. |
| A trailer | The operating system's recorder, or the browser's | A game's own frame rate and window are what a recorder captures. A frame-exact trailer needs an offline renderer, which no game needs yet. |

What a tool would cost, from the smallest:

| Option | Work | Why not now |
| --- | --- | --- |
| A **Record** button in the browser host, using the canvas's `captureStream` and `MediaRecorder` | About a hundred lines and a download | The web build only. The frames are timed by the browser, so the file differs on every run, and the codec is the browser's choice. A game has to give it a place in its interface. A recorder in the operating system does the same. |
| A **frame export** that plays a replay offline and writes one PNG per tick | A headless render loop and a readback on both hosts, and a command | It is the one option that gives a deterministic trailer, with an external encoder such as `ffmpeg` joining the frames. It is a feature with no user yet, and a renderer that runs without a window is a larger change than it looks. |
| A **cut** tool that trims a replay or a video to a range | A seekable replay, which needs snapshots at intervals, or an encoder | The replay format has checkpoints and an optional start state, and no seek. A video cut needs an encoder, and Go's standard library has none. |
| An **encoder** inside Goje | A dependency on cgo and a codec library, or a pure Go codec | It breaks the build's reproducibility and the pure Go web build, for a feature that the platforms already have. |

## What would reopen it

A new milestone, with its own RFC, should open when one of these is true:

1. A reference game or a studio's game needs a trailer with a fixed frame rate that a screen recorder cannot give. The first step is then the frame export above, from a replay, and not an encoder.
2. M49 finds that a replay and a diagnostic report are not enough to reproduce a player's bug, and a picture would have been.
3. A game in the repository wants a replay seek or a replay trim for its own interface. That is a change to [the replay format](../specs/replay-v1.md), and it does not need a video.

## Consequences

- The ROADMAP row for M48 records "not built", and the open decision about video tools is marked decided here. The Tools row no longer says that video tools are planned.
- No code, format, or document of the framework changes. [`docs/playground.md`](../docs/playground.md) and the guides already tell a developer how to record a replay.
- The first sentence of the roadmap's open-decision row stays true: a tool is built when a game asks.

## Out of scope

- Any implementation of the options above.
- Animated GIF or sprite sheet export of a running game, which the Pixel Art Maker's sheet export already covers for sprites.
- Screen capture permissions on desktop or in the browser.
