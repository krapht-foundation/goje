# RFC 0052: M52 — Verification on real systems

**Status:** Implemented for the checks a program can do. The checks that need a person with a device are accepted, as listed in [Results](#results). The tools, the matrix, and the record format are in [the verification specification](../specs/verification-m52.md).

## Problem and goal

The registry lists checks that every earlier milestone deferred because they need something that a hosted runner or one development machine does not have: [G1](../gaps.md) Windows and Linux on hardware with their first-run prompts, [G2](../gaps.md) the play checklist on the staged build, [G3](../gaps.md) Safari, Firefox, a touch device, and an installed app window, [G4](../gaps.md) a second maintainer following the release runbook, [U4](../gaps.md) the touch layout on a phone, [U5](../gaps.md) a real gamepad, and [U6](../gaps.md) multisampling and text outside Chromium. The roadmap asks for each of them to be closed, or accepted with reasons.

Some of these checks can be done by a program on the development machine: Firefox and WebKit can be driven like Chromium, and a Linux build on another processor architecture can run the determinism tests. The rest need a person with a device: a Windows PC, a Linux desktop, a phone, a gamepad, Safari itself, and a second maintainer. A maintainer on one macOS laptop cannot honestly mark those done. This milestone therefore has two jobs. It does every check that a machine can do, and records the result. It makes the checks that need a person cheap, repeatable, and comparable, so that each result is a file a person can send back rather than a story, and it records for each remaining item why it is accepted until then and what it blocks.

## What the milestone adds

- **A browser matrix.** The browser smokes that exercise the engine, input, the Hero game, and the installed-app files run in Firefox and in WebKit as well as Chromium, selected by an environment variable. Differences that the runs find are fixed, or recorded as gaps with their cause.
- **A system report for the web.** A page, `system.html`, collects the facts that matter for the open questions, and shows live gamepad and touch input so that a person can press, tap, and see it. It produces a JSON report to copy or save.
- **A system report for the desktop.** `cmd/syscheck` opens a window and reports the graphics driver, the audio devices and a played tone, the gamepads and their buttons as they are pressed, and the operating system, as the same JSON.
- **A Linux amd64 run.** The determinism tests and pinned hashes run on `linux/amd64` in a container from a development machine of another architecture.
- **A field runbook.** `runbook/verification.md` gives each system a short procedure that a person who did not write Goje can follow, says what to send back, and ends in the release gate that the first production channel needs.
- **A record.** The results go in this RFC and the registry in a fixed form: the system, the version, the hardware, the date, the report, and the outcome.

## Decisions

| Decision | Direction | Consequence |
| --- | --- | --- |
| Do not claim what was not run | Every check has one of four states: run by a program here, run by a person on a device with a report, accepted with a reason, or open. Nothing is closed on the basis of another system. | The registry stays honest. A Chromium result is not written down as a Safari result. |
| Playwright's WebKit stands for Safari only as far as it goes | A WebKit run is recorded as WebKit and closes only the questions that it answers: the engine's behavior with the canvas, input events, the service worker, and text. It does not close G3's Safari item. | A person with Safari, or a maintainer who enables Safari's remote automation, closes the rest. |
| Reports are data | The web page and `syscheck` print the same JSON shape. A person's result is the report plus a line saying what they saw. | Results from different people compare, and a maintainer can diff two systems. |
| No new engine surface | The reports use the browser's APIs and, on the desktop, the libraries that the desktop host already links. No hook is added to the engine or the hosts. | The milestone does not change what a game can see. A fact that only the host could tell is read by `syscheck` itself with the same libraries. |
| Fix what the browsers show, within reason | A defect that Firefox or WebKit shows is fixed when the fix is small and local. A larger one becomes a gap with a reproduction. | The milestone stays a verification, and it does not become a port. |
| Accept with a reason, and gate | The items that need a person are accepted until the first stable release for stated reasons, and the release gate lists them as required before any production channel. | The roadmap's "closed or accepted with reasons" is met without pretending that hardware was used. M55's go or no-go list inherits the gate. |
| The second maintainer is a procedure | The runbook is written for a person who does not know the project, and the record has a place for their questions. | When a second maintainer exists, the check is one afternoon. |

## Plan

1. [`specs/verification-m52.md`](../specs/verification-m52.md): the matrix, the report format, the tools, the gate, and the record.
2. Install Firefox and WebKit for Playwright, make the smokes choose a browser, run the matrix, and fix or record each difference.
3. `web/playground/system.html` and `cmd/syscheck`, with tests of the report's shape and a Chromium run of the page.
4. The Linux amd64 run of the determinism tests.
5. `runbook/verification.md`, the record in this RFC, and the update of the registry and the roadmap.

## Evidence required

- **Browsers.** `smoke-web`, `smoke-input`, `smoke-hero`, and `smoke-pwa` pass in Chromium, Firefox, and WebKit, or each failure has a cause and a gap. Hero's text and the multisampling setting are compared in the three browsers with the same screenshots, and the result for [U6](../gaps.md) says what differs.
- **Reports.** The web page produces a valid report in the three browsers, and with synthetic touch and a synthetic gamepad in Chromium it shows them. `syscheck` produces a valid report on this machine. A test checks the shape of both.
- **Linux amd64.** The pinned hashes of Hero, the skirmish, collision, navigation, dynamics, and the rollback test are the same on `linux/amd64` as on this machine.
- **Runbook.** Every system in the matrix has a procedure with an expected result and a place for the report. The release gate is written. The runbook is read against the reports for completeness: each open registry item appears in a procedure.
- **Registry.** G1 to G4 and U4 to U6 each have a state with its evidence or its reason. No item is closed by a check that did not exercise it.
- The checks of M1 to M51 pass.

## Results

All runs were on one Apple M4 Pro MacBook with macOS 27.2.1, headless for the browsers, on 2026-12-04 and the days before.

| System | What ran | Outcome |
| --- | --- | --- |
| Chromium 159, headless, software WebGL | `smoke-web`, `smoke-input`, `smoke-hero`, `smoke-pwa`, `smoke-system` | Pass. |
| Firefox 159, headless, Apple GPU | The same five | Pass. `smoke-input` skips multi-touch and touch cancel, and `smoke-system` skips touch and clipboard, because Playwright injects raw touch only in Chromium. |
| WebKit 27.2, headless, Apple GPU | The same five | Pass, with the same skips. This is the WebKit engine, not Safari. |
| linux/amd64 in a container, emulated | `make test-linux-amd64`: `engine`, `examples`, `level`, and the collision, navigation, and dynamics benches | Pass. Hero's golden hash `0xebbf40ea4140148c` and every pinned hash are unchanged on amd64. |
| macOS arm64, native | `go run ./cmd/syscheck -seconds 3` | A valid report: Apple M4 Pro OpenGL 4.1 Metal, one output device, tone played with no error, no joystick. |

- **WebGL.** Every browser gives the playground a WebGL 2 context, and none falls back. The game's own context asks for no antialiasing, so it has 0 samples in all three. A context that asks for it has 4.
- **U6.** Hero's title screen and one frame of play at 800 × 450 are pixel-identical in the three browsers, 0 of 360,000 pixels differ in each pair. The engine draws its own text, so the result is the same in all three. A non-integer scale, a device pixel ratio of 2, and other GPUs were not compared.
- **Defects found and fixed.** The installed-app smoke opened a manifest URL that Firefox downloads, so it now opens an icon. The outpost touch tap in `smoke-web` used a tap that lifts within one tick, so the game never saw it in Firefox and WebKit. The outpost pad Start press was shorter than one tick and made the smoke flaky in a full run, so it is held until the pause menu changes.
- **Registry.** G3 and U6 are partly closed. G1, G2, G4, U4, and U5 are accepted, each with the gate item that requires it, and G42 records the limits of these runs.

## Not checked

- Windows, Linux on hardware, Safari, Firefox on Windows or Linux, a touch device, an installed window, a real gamepad, and a second maintainer. The runbook is untested by anyone but its author.
- `syscheck` on Windows and Linux, and with no display or audio device.
- A headed browser. These runs were headless, and Chromium used software rendering.

## Risks and open questions

- **WebKit is not Safari.** Playwright's WebKit build is the engine's, without Safari's own policies for audio start, storage, and install. G3's Safari item stays open until Safari runs it.
- **Firefox on a desktop may behave differently from Firefox on Windows or Linux.** The matrix runs it on the development machine.
- **A report can be wrong in the same way as the program that wrote it.** A report says what the browser or the library claims, such as the graphics renderer string, which a driver can hide.
- **People's results arrive when they arrive.** This milestone ends with the kit and the record, and the registry items that need a person remain accepted. If a maintainer has the devices, they can run the kit and add the results afterward, with no change to this RFC but its record.
- **Linux in a container is not Linux on hardware.** The container shares the host's kernel and has no display, so it checks the architecture and the toolchain, not the first-run behavior or the graphics driver.

## Out of scope

- Buying or borrowing devices, and signing or notarization, which [M54](../ROADMAP.md) covers.
- Android and iOS packages, which [M53](../ROADMAP.md) decides.
- The playtest of Hero's difficulty, [U1 to U3](../gaps.md), which needs players and not systems.
- A cloud device farm or a continuous run of the matrix.
- Changes to the engine's rendering, input, or audio to remove a difference between browsers beyond a small local fix.
