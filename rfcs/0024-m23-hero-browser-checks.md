# RFC 0024: M23 — Hero's browser checks and CI

**Status:** Implemented, except that the hosted run is not yet seen; see [Results](#results).

## Problem and goal

[M20](0021-m20-action-hero.md) shipped Hero with checks that stop short on the web. The Chromium smoke swings, dashes, loses, and restarts, but it never wins a round, never checks that losing focus releases held keys, and never checks that the sounds start. The [gaps registry](../gaps.md) records these as G5, G6, and G7. The registry also shows a worse problem, G14: `make smoke-hero` and `make smoke-goje-new` are not in the CI workflow, so a change can break either and nothing will say so until a maintainer runs them.

M23 closes those four. Its outcome is a Chromium smoke that watches Hero win, proves that a held key does not survive a lost focus, and proves that a swing, a dash, and a loss each start a sound, plus both smokes running on the hosted runner. It also settles the registry's U7: whether the Linux runner behaves like the maintainer's machine.

## Decisions for review

| Decision | Recommendation | Alternative and tradeoff |
| --- | --- | --- |
| How the browser wins | A second smoke build of Hero, tagged `goje_hero_smoke` for WebAssembly, wraps the scene so the autopilot steers it, as the native smoke does. The page then runs a whole game in seconds, and Chromium checks that the victory banner appears. | Win by pixel-reading bot in the test script. It would need the script to see enemies and aim, which duplicates the autopilot in another language. |
| What the autopilot build shares with the native smoke | Move the autopilot's touch-stick input and the cue recorder into a file that both smoke builds use. | Copy them. That would let the two smokes drift. |
| How focus loss is checked | Hold a movement key, blur the canvas, refocus it with the key still physically down, and check that the hero is not moving. The host pauses while blurred, so only a cleared key explains a hero that stays still afterward. | Check the pause alone. It would pass even if the key stayed held. |
| How sounds are checked | Count the Web Audio buffer sources the page starts, and require one more for each swing and dash and at least two more over a loss. This checks that the browser was asked to play, not what it plays. | Record and compare the samples, as the Beacon audio smoke does. That is a bigger tool, and the mixer already has its own smoke. |
| CI | Add both smokes to the check workflow next to the Beacon packaging smoke, under `xvfb-run` for the native half. | Leave them local. Two smokes that nobody runs on a clean machine are not checks. |

## Proposed design

The autopilot build lives in `examples/hero/run_smoke_js.go`, behind `goje_hero_smoke` and `js`, and replaces `run` as the native smoke does. Its scene hosts the game in a nested runtime, feeds it the autopilot's input many ticks per frame until the game ends, forwards the sound requests to the page, and then idles so the banner stays on screen. `make smoke-hero` builds it with `goje build -tags goje_hero_smoke -target web` into its own directory, so the normal web build the smoke plays is unchanged.

The Playwright script gains three checks on the normal build and one on the autopilot build. The focus check runs at the start of a fresh round, before the first wave arrives, so nothing but the hero moves. The sound check installs a counter on `AudioBufferSourceNode.prototype.start` before the page loads.

## Delivery and acceptance

| Slice | Exit check |
| --- | --- |
| Win | In Chromium, the autopilot build shows the victory banner and never the defeat banner. |
| Focus | A held key that outlives a blur does not move the hero after the refocus, and the hero moves again once the key is pressed again. |
| Sound | A Space swing and a Shift dash each start one more source, and an idle loss starts at least two. |
| CI | The check workflow runs `make smoke-hero` and `make smoke-goje-new`, and they pass on the hosted runner. |
| Regression | `make check`, the race tests, `make test-wasm`, and the existing smokes still pass. |

## Out of scope

Comparing audio samples, device audio on desktop, Safari and Firefox, a touch device, a real gamepad, and any change to Hero's rules or numbers. Findings that need those go into the registry.

## Results

- The autopilot web build, in `examples/hero/run_smoke_js.go`, wins a whole game in Chromium in a few seconds. The page checks the victory banner and that the first heart is never empty. It shares the autopilot's input and the cue recorder with the native smoke through `examples/hero/smoke.go`.
- The focus check holds a key through a blur and a refocus and requires the hero to stand still, then to move again on a fresh press. It fails when the loop keeps held keys through a suspension, which I confirmed by making that change.
- The sound check counts Web Audio sources started: one for a Space swing, one for a Shift dash, and at least two over an idle loss.
- Both smokes are in `.github/workflows/check.yml` next to the Beacon packaging smoke. They have not yet run on the hosted runner, so G14 and U7 stay open in the [registry](../gaps.md).
- The sound check counts requests, not samples, and the desktop device output is unchecked. That is G18.
- The first hosted Linux run showed that the web smoke raced the page: it polled screenshots for a slash that is on screen for about 150 ms, and a slow runner missed it. The smoke now pauses the page's clock before the page loads and advances it a frame at a time, so every frame it sees depends on how far it advanced the clock and not on how fast the machine screenshots. The slash appears in the same frames on every run. Web Audio still runs in real time, so the sound checks give the unlocked audio context real time before they start counting. Six runs in a row passed, and two more passed with fourteen busy loops competing for twelve cores. The autopilot build still runs in real time. See G20 in the [registry](../gaps.md).
