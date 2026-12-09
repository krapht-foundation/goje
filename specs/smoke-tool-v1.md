# Goje browser smoke tool, version 1

This document is the contract of `cmd/smoke`, a command that plays the web build of a game in a headless browser, and of the debug hook that the web host publishes for it. The [testing guide](../docs/testing.md#play-the-web-build-in-a-browser) shows how to use them. `cmd/smoke` is Preview in [the stability tiers](../docs/stability.md), and it is not a subcommand of `goje`, because the subcommands and flags of `goje` are Stable. The hook is an addition to the Stable `platform` package's web host, and it is off unless the page asks for it.

## Scope and ownership

Goje owns the hook, the grammar of the step file, the command line, and the way the browser is found and driven. The game owns what its scene hashes, which keys and points its screens use, and its steps. The tool reads the state hash that the runtime already defines and defines none of its own. Nothing here changes a state hash, a replay, a save, or a file format.

The tool checks what a unit test cannot: that the page starts, that keys, the mouse, and touch reach the game through a real browser, that the game's state moves when it should, and that the page logs no error. It does not check that a frame looks right: a screenshot step writes the picture for a person or another program to judge.

## The debug hook

When the page address has the query parameter `debug` with the value `1` (as in `/?debug=1`), `browser.Run` defines `window.gojeDebug` after the first scene has been entered. With the parameter absent or with any other value, nothing is defined, no listener is added, and the host does what it did before the hook existed. The object is frozen and its properties are read-only:

| Property | Value |
| --- | --- |
| `tick` | The number of updates that have started since the page loaded, as a number. It counts the update that returned an error. It advances only while the game runs, so a hidden or unfocused page stops it. |
| `hash` | `Runtime.StateHash` of the active scene as 16 lowercase hexadecimal digits, or the empty string when the scene is not an `engine.Hasher`. A number cannot hold 64 bits, so it is text. |
| `width`, `height` | The logical size that `platform.Config` gave, in pixels. |

Each read asks the session, so the value is current whenever the page script runs, and nothing is computed unless a script reads it. The hash is computed on read, not once a frame. The object is removed when the host stops. The hook only reads: it has no way to press a key, change the state, or reach the scene.

The count of ticks is a field of the host's session, and the hash is read through `Session.StateHash`. The check of the query is `driver.DebugRequested`, which is tested natively.

## Command line

`smoke [-web DIR] [-browser PROGRAM] [-scale N] [-out DIR] [-timeout D] STEPS.txt`

| Flag | Meaning |
| --- | --- |
| `-web DIR` | The web build, `dist/web` by default: the directory that `goje build -target web` writes, which has `index.html` and `game.wasm`. |
| `-browser PROGRAM` | The Chromium-based browser to start, found on the `PATH` when it is a name. Without it the tool looks for `google-chrome`, `google-chrome-stable`, `chromium`, `chromium-browser`, `chrome`, `microsoft-edge`, `microsoft-edge-stable`, and `msedge` on the `PATH`, then for Chrome, Chromium, and Edge in their usual places on macOS and Windows. |
| `-scale N` | CSS pixels to a logical pixel, from 1 to 8, 1 by default. The page is sized to the logical size times N, so the canvas fills it exactly, and a screenshot has the same size. |
| `-out DIR` | The directory for screenshots and for `failure.png`, the current directory by default. |
| `-timeout D` | The longest that one wait or other step may take, 20 seconds by default. |

The tool parses the whole step file before it starts anything, so a typo fails at once. Exit status: 0 when every step passed, 1 when a step failed or the browser could not be started or driven, 2 for a usage error, a step file error, or a web directory without a build, and 3 when no browser was found. The message for 3 says to install Chrome, Chromium, or Edge or to name one with `-browser`. A failing step prints its number, its line in the file, and its text, with the reason, and the tool writes `failure.png` to the `-out` directory first; a failure that comes with console errors lists the first five.

## Steps

A step file has one step on each line. Blank lines and everything from a `#` are ignored. Numbers for points are logical pixels and may have a fraction. A count of ticks is a whole number from 0 to 1,000,000, and a tick is 1/60 second of game time.

| Step | Effect |
| --- | --- |
| `wait N` | Waits until the game has run N more ticks. |
| `wait Nms` | Waits N milliseconds of wall-clock time. |
| `key NAME [TICKS]` | Presses the key, holds it for TICKS ticks (2 when omitted), and releases it. |
| `keydown NAME`, `keyup NAME` | Presses or releases a key and does not wait. A held Shift or Control sets its modifier flag on the events of the keys that follow, which is what the host reads for them. |
| `move X Y` | Moves the mouse. |
| `click X Y [right]` | Moves the mouse, presses the left or right button, waits 2 ticks, and releases. |
| `drag X1 Y1 X2 Y2` | Presses the left button at point 1, moves to point 2 in eight steps one tick apart, and releases. |
| `wheel X Y DY [DX]` | Turns the wheel at the point by DY pixels (negative scrolls up, as in a browser) and DX, then waits 3 ticks, because the browser delivers a wheel event a frame or two later. |
| `touch X Y` | A tap: a touch at the point for 2 ticks. |
| `touch X1 Y1 X2 Y2` | A touch at point 1 that moves to point 2 in eight steps one tick apart. |
| `expect-hash-changed` | Fails when the state hash equals the hash at the last hash expectation, or at the start for the first. Afterwards the hash it saw is the new baseline. |
| `expect-hash-equal` | Fails when the state hash differs from that baseline. The baseline stays. |
| `expect-no-console-error` | Fails when the page has logged an error since it loaded: a `console.error` call, an uncaught exception, or an error entry of the browser's log, such as a request that failed. |
| `screenshot FILE.png` | Writes the page as it is now, at the size of the logical size times `-scale`, to FILE.png under `-out`. |

A key name is a `KeyboardEvent.code` such as `ArrowLeft`, `Enter`, `Escape`, `Space`, `KeyA`, `Digit1`, or `F1`, in any case, with the short forms `a`, `1`, `esc`, `left`, `right`, `up`, `down`, `shift`, `ctrl`, and `return`. The names the host reads as keys of `engine.Keys` and `engine.MoreKeys` are in the table of the tool, from letters, digits, arrows, and function keys F1 to F12 to the punctuation keys and the editing keys. The first key in the file that the tool does not know is an error.

An `expect-hash-*` step on a scene that is not an `engine.Hasher` fails and says so, since there is nothing to compare. A hash that covers only the rules does not change when a menu cursor moves or a screen opens, so a step such as `expect-hash-changed` after `key ArrowDown` on a title screen fails correctly; it belongs after an action that changes the game's state.

## How the browser is driven

The tool serves the web directory with Go's file server on `127.0.0.1` and a free port, starts the browser headless with a fresh, temporary profile and `--remote-debugging-port=0`, reads the port and path from the `DevToolsActivePort` file in the profile, and speaks the Chrome DevTools Protocol over a WebSocket to a page that it opens. Nothing is installed and no other program is needed: no Node, no Playwright, and no download. The profile is deleted and the browser is stopped when the run ends, also after a failure.

The tool has its own small WebSocket client, a few dozen lines in `cmd/smoke`, and does not use `netlink/ws`. The DevTools Protocol sends text frames, fragmented messages, and messages of megabytes, and `netlink/ws` rejects all three by design, because it is a trust boundary for the relay's small binary frames. The client trusts its peer, which is the browser that the command started on the loopback interface, and does not check extensions or the accept key.

What the tool sets up and why:

- The page is sized with `Emulation.setDeviceMetricsOverride` to the logical size times `-scale`, with a device pixel ratio of 1.
- Focus emulation is on, because the game pauses while its page is not focused and a headless page never is.
- The browser starts with its audio muted, background throttling off, and software WebGL allowed, so a machine without a GPU can run a game that needs WebGL 2. The sandbox is turned off only for the root user on Linux, as in a container.
- Keys are sent as raw key events with the code and the virtual key code. The mouse is sent as mouse events at the point, and touch as touch events, which the page sees as pointer events with the type `touch`. Touch emulation is turned on at the first touch step.
- A wait polls `window.gojeDebug.tick` every few milliseconds. A wait that does not see the tick advance within `-timeout` fails and says that the game may have stopped or its page is hidden.
- The page address is `/?debug=1`. A page that does not define `window.gojeDebug` within 30 seconds fails with a message that names the likely causes: a game built with a Goje release without the hook, or a `main` that does not call `platform.Run`.

## Limits

- **Chromium only.** The tool drives Chrome, Chromium, and Edge. Firefox and WebKit have no DevTools Protocol of this kind and are not covered, so a bug that only they show is not found.
- **A software canvas is not a GPU.** A headless run draws with a software WebGL, so it proves that the page works and not what a GPU shows, and it does not play or check sound.
- **Ticks are wall-clock.** A wait for N ticks takes about N/60 second, and the exact tick at which an input arrives is not fixed, so a state hash after a run depends on timing and is not a value to pin. Use hash steps for "changed" and "equal", and pin hashes with `Runtime.StateHash` in a test, where the run is exact.
- **Not covered by version 1:** a pinch or other multi-touch gesture, text entry, a gamepad, seeding local storage, a second page for online play, and a window that is visible.

## Design notes

The design rests on a few games, and these choices have the least evidence, so they may change in a minor release:

- The step vocabulary comes from the browser checks of two games, the tower-defense game and the roguelike, with the throwaway scripts of ten others as a check that nothing common is missing. Only the tower-defense game needed a pinch and a seeded local storage, which is why neither is in version 1.
- The baseline of the two hash steps is the hash at the last hash expectation, with one baseline for the run. It is the least that lets `expect-hash-equal` follow a step that moved the game. Both games checked "changed" far more often than "equal".
- The three ticks after a wheel, the two ticks of a click or tap, and the eight steps of a drag are what made a game see the event reliably in the checks that were run. They are not derived from the host.

## Verification

The tests of `cmd/smoke` run natively. They check the step grammar and the key names, the WebSocket client against a server that fragments messages, sends a ping, and sends a message of 70,000 bytes, and the whole command against a small page that defines `window.gojeDebug` the way the host does: each kind of input must change the page's hash, a held modifier must reach the page, and a console error, a hash that stayed, and a hash that moved must each fail with the right step. Those tests skip when the machine has no Chromium-based browser. `scripts/smoke-tool.sh` builds the default game and the top-down template with `goje new -replace` and `goje build`, plays both with the step files in `cmd/smoke/testdata`, and checks that a failing expectation exits with 1 and writes `failure.png`. The tests of `internal/platform/driver` check the tick count and the query. The hook itself runs in a browser only; the script and a build of a game exercise it.

## References

- [Test a Goje game](../docs/testing.md#play-the-web-build-in-a-browser)
- [`cmd/smoke`](../cmd/smoke/main.go), [`internal/platform/browser/debug_js.go`](../internal/platform/browser/debug_js.go), [`scripts/smoke-tool.sh`](../scripts/smoke-tool.sh)
- [Test tools](test-tools-v1.md) and [stability tiers](stability-m55.md)
