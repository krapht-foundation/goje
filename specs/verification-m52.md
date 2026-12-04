# Verification on real systems, M52

**Status:** Proposed for M52. See [RFC 0052](../rfcs/0052-m52-verification-on-real-systems.md).

This specification defines the browser matrix, the system report that a web page and a native program produce, the Linux amd64 run, the field runbook, the release gate, and the form of the record. It adds no engine API.

## Scope and ownership

The scripts under `scripts/` own the matrix. `web/playground/system.html` owns the web report, and `cmd/syscheck` owns the desktop report. `runbook/verification.md` owns the procedures and the release gate. The results are recorded in the RFC, and the registry in [gaps.md](../gaps.md) owns the state of each item.

## Browser matrix

- The environment variable `BROWSER` is `chromium` (the default), `firefox`, or `webkit`. A smoke that supports it launches that browser through Playwright, and prints the browser's name and version in its `passed:` line. An unknown value is an error.
- The scripts that support it are `smoke-web.mjs`, `smoke-input.mjs`, `smoke-hero.mjs`, and `smoke-pwa.mjs`. A check that a browser cannot do, such as a Chromium-only API, is skipped in the others with its name printed, and the skip is recorded in the RFC with its reason.
- `make smoke-browsers` runs the four scripts for `firefox` and `webkit`, and `make smoke-web` and the others keep their Chromium behavior. The browsers install into the same Playwright cache, `.build/playwright`.
- Hero's text and its multisampling are compared by a screenshot of the title screen and of one frame of play in each browser at one size. The comparison is recorded in the RFC as the pixels that differ and a view of both, not as a pass or a fail.

## System report

Both programs write one JSON object with these top-level keys. A key whose value cannot be read has the value `null` and a string in `errors` that names it. A report contains no name, address, account, or identifier of the person. It does contain the browser or operating system version and the graphics renderer, which can identify a machine's model.

| Key | Content |
| --- | --- |
| `schema` | The string `goje-system-report` and `version` 1. |
| `time` | The time the report was made, in UTC. |
| `kind` | `web` or `desktop`. |
| `system` | Web: `userAgent`, `platform`, `language`, `devicePixelRatio`, `screen` and window sizes, `displayMode` (`browser`, `standalone`, `minimal-ui`, or `fullscreen`), `online`, and `serviceWorker` (supported, controlled, scope). Desktop: `os`, `arch`, `goVersion`, and the operating system version. |
| `graphics` | Web: the WebGL version, the vendor and the renderer from the debug extension when it is allowed, the sample count of the default framebuffer with and without `antialias`, the maximum texture size, and whether a canvas can be read back. Desktop: the OpenGL vendor, renderer, version, and the sample count. |
| `audio` | Web: the `AudioContext` state, its sample rate, its base latency, and whether it started without a gesture. Desktop: the output devices that the audio library lists, and whether a tone played without an error. |
| `input` | Web: `maxTouchPoints`, the pointer types seen, and the gamepads that the browser lists with their `id`, `mapping`, button count, and axis count. Desktop: the joysticks that the window library lists with their name, and whether each has a standard mapping, and the number of buttons and axes. |
| `observed` | What a person did during the run: for gamepads, each button index and axis index that moved, with the extreme values; for touch, the largest number of simultaneous points and the position of each tap in canvas fractions; for the keyboard, the key codes pressed. |
| `errors` | The names of the keys that could not be read, and why. |

### Web page

`system.html` is served by the playground server, and needs no build. It prints the report, a **Copy** button, and a **Save** button that downloads `goje-system-<kind>-<time>.json`. It shows live, as a person presses and taps: each gamepad's buttons and axes by index, each touch point, and the last key code. It lists what to try: press every button of the pad, move both sticks, tap with up to five fingers, and press the keys of Hero's controls. The page sends nothing anywhere.

### Native program

`syscheck` is run as `go run ./cmd/syscheck -seconds 20`. It opens a window, reads the graphics strings, lists the audio devices and plays a half-second tone, then for the given time shows the joysticks and their buttons live, and then prints the report to standard output and writes it to the file named by `-out`, or to `goje-system-desktop.json` in the current directory by default. It builds only for the desktop. It has no engine dependency, only the window, graphics, and audio libraries that the desktop host already links.

## Linux amd64 run

`make test-linux-amd64` runs, in a `golang` container with `--platform linux/amd64`, the tests of the packages that pin a hash: `engine/...`, `examples/...`, `level`, and the rollback test. It prints the architecture the tests ran on and fails if it is not `amd64`. It does not run the browser smokes, the desktop smokes, or the relay tests.

## Field runbook and release gate

`runbook/verification.md` has one procedure for each of: Windows x64, Linux desktop, Safari on macOS, Firefox on a desktop, a touch phone, an installed web app window, a real gamepad on desktop and in the browser, and the second maintainer's run of the [release runbook](../runbook/release.md). Each procedure states what to install or open, the steps in order, the expected result, what to run to produce a report, and what to send back. A procedure uses no tool that the system does not ship, other than the project's own binaries and the browser.

The release gate is the list of results that the first production channel needs, each with the registry item it closes: the play checklist on the three desktop systems on hardware (G1, G2), the web build in Safari and Firefox, on a touch phone, and as an installed window (G3, U4, U6), Hero with a real gamepad on desktop and in the browser (U5), and the runbook followed to the end by a second maintainer, with their questions recorded as defects (G4).

## Record

Each result is a row in the RFC's results table with: the system and version, the hardware, the date, the commit, what was run, the report's file name or digest, and the outcome in a sentence. A result for one system is never used for another. Each registry item then has one of these states: `Closed` with the rows that closed it, `Partly` with the rows and what remains, or `Accepted` with the reason and the gate item that requires it.

## Verification

- The four scripts pass in Chromium as before and in Firefox and WebKit, or each failure is recorded.
- A test checks that both reports have the schema above, that missing facts are `null` with an `errors` entry, and that nothing outside the schema is written. A Chromium run of the page, with a synthetic gamepad and synthetic touch, checks that the live panels and the `observed` key show them.
- `make test-linux-amd64` passes with the pinned hashes unchanged.
- `make docs-check` passes, and the checks of M1 to M51 pass.

## References

[RFC 0052](../rfcs/0052-m52-verification-on-real-systems.md), the [release runbook](../runbook/release.md), [RFC 0020](../rfcs/0020-m19-release-rehearsal.md), and the [registry](../gaps.md).
