# Gaps and uncertainties

This registry tracks what the project knows it has not done and what it believes without having checked. A **gap** is a check, feature, or fix that is missing. An **uncertainty** is a claim, a number, or an assumption that nobody has verified, so the project may be wrong about it. Entries stay here after they are closed, so the history of what was once unknown is not lost.

## How to keep it

- Add an entry when a milestone, review, or investigation finds a gap or an uncertainty, in the same change that finds it. Link the RFC, commit, or file that shows it.
- Give each entry the next number in its table. Never reuse a number or renumber.
- Keep a status that is one of **Open**, **Planned** (a named RFC will close it), **Accepted** (known and deliberately left), or **Closed** (with the commit or RFC that closed it).
- Say what would settle the entry: the check to run, the person to ask, or the decision to make. An entry without that is a complaint, not a record.
- Move the status when work changes it. Do not delete rows.

## Gaps

| ID | Gap | Found in | Status | What would close it |
| --- | --- | --- | --- | --- |
| G1 | Windows x64 and Linux have not been run on physical hardware, including the first-run prompts of each. They are verified only on hosted runners. | [RFC 0020](rfcs/0020-m19-release-rehearsal.md) | Accepted until the first stable release | Run the staged build on each system and record what the prompts say. |
| G2 | The play checklist for timeout, restart, audio, and exit status has not been run on the staged build, and the staged web ZIPs have not been played by hand. | [RFC 0020](rfcs/0020-m19-release-rehearsal.md) | Accepted until the first stable release | Play the staged build and ZIPs against the checklist in the [release runbook](runbook/release.md). |
| G3 | The web build has not been run in Safari or Firefox, on a touch device, or as an installed app window. | [RFC 0020](rfcs/0020-m19-release-rehearsal.md) | Accepted until the first stable release | Open the staged web build on each and record what differs from Chromium. |
| G4 | No maintainer other than the author has followed the release runbook, and there is no go or no-go list for a production channel. | [RFC 0020](rfcs/0020-m19-release-rehearsal.md) | Accepted until the first stable release | A second maintainer follows the runbook and the project writes the list. |
| G5 | The Chromium smoke for Hero did not win a round. The autopilot that wins ran only in the native smoke. | [RFC 0021](rfcs/0021-m20-action-hero.md) | Closed by [RFC 0024](rfcs/0024-m23-hero-browser-checks.md) | Done: an autopilot web build reaches the victory banner in Chromium. |
| G6 | Hero's smokes did not check that losing focus releases held keys. | [RFC 0021](rfcs/0021-m20-action-hero.md) | Closed by [RFC 0024](rfcs/0024-m23-hero-browser-checks.md) | Done: a key held through a blur does not move the hero, and the check fails when the host keeps held keys. |
| G7 | Hero's sounds were not checked in the browser. | [RFC 0021](rfcs/0021-m20-action-hero.md) | Closed by [RFC 0024](rfcs/0024-m23-hero-browser-checks.md) | Done: a swing, a dash, and a loss each start Web Audio sources. This checks the requests, not the samples; see G18. |
| G8 | Hero's art, level, and sounds come from the editors' documents, driven by a test, not from hand sessions in the browser editors. | [RFC 0021](rfcs/0021-m20-action-hero.md) | Accepted | Re-author one asset by hand in each editor and compare it with the generated file. |
| G9 | The Sound Maker has no noise waveform, so Hero's swing and hit cues are tone sweeps. | [RFC 0021](rfcs/0021-m20-action-hero.md) | Open | Add a noise waveform to the Sound Maker, or decide that tones are enough. |
| G10 | `engine.Transition` hides its fields, so a test can see a restart only by counting factory calls. | [RFC 0021](rfcs/0021-m20-action-hero.md) | Open | A second game that needs to inspect a transition, then an accessor. |
| G11 | The courtyard still builds its launch image by hand and does not use `platform.Pack`. Its project assets and tests address fixed coordinates. | [RFC 0022](rfcs/0022-m21-shared-game-plumbing.md) | Accepted | Change the courtyard's layout together with its authored files, if that ever pays. |
| G12 | The desktop build of a `goje new` scaffold is vetted but never opened, and its sound is never played. The smoke covers the web build and does not press Space. | [RFC 0023](rfcs/0023-m22-start-your-own-game.md) | Open | Run a scaffold's native build and check that it presents a frame. |
| G13 | Goje has no release version, so `goje new` requires `-replace DIR`, and `go mod tidy` in a new game needs the network or a warm module cache. | [RFC 0023](rfcs/0023-m22-start-your-own-game.md) | Open until the first release | Publish a release, then test `goje new` without `-replace`. |
| G14 | CI did not run `make smoke-hero` or `make smoke-goje-new`. They had passed only on a maintainer's machine. | This registry | Planned: [RFC 0024](rfcs/0024-m23-hero-browser-checks.md). Both are in the workflow now. | See both pass on the hosted runner. |
| G15 | The browser text-mark defect, from WebGL multisampling, was fixed. | [RFC 0022](rfcs/0022-m21-shared-game-plumbing.md) | Closed in `046f1f0` | Done. |
| G16 | Beacon, the outpost, and Hero each stacked their launch image by hand with different gaps. | [RFC 0022](rfcs/0022-m21-shared-game-plumbing.md) | Closed in `046f1f0` | Done: they use `platform.Pack`. |
| G17 | There was no way to start a game without copying Beacon by hand. | [RFC 0023](rfcs/0023-m22-start-your-own-game.md) | Closed in `5fa3ba4` | Done: `goje new` and the first-game guide. |
| G18 | Neither the browser nor the desktop smokes compare Hero's audio samples, and the desktop smoke does not check what reaches the device. | [RFC 0024](rfcs/0024-m23-hero-browser-checks.md) | Open | Record Hero's output and compare it with the mixer's reference, as the Beacon audio smoke does. |
| G19 | The workflow that splits the Ubuntu checks into parallel jobs and scopes pull requests to their change has not run on the hosted runners. Only its Make targets were run, on macOS. | [`check.yml`](.github/workflows/check.yml) | Open | See a pull request with a Go change, a pull request with only Markdown, and a push to `main` pass on the hosted runners, with the scoped and full targets each running where [CONTRIBUTING.md](CONTRIBUTING.md#scoped-checks) says. |

## Uncertainties

| ID | Uncertainty | Found in | Status | What would settle it |
| --- | --- | --- | --- | --- |
| U1 | Hero's difficulty. It was tuned with scripted players, and nobody has played it. The win rates for a real beginner and a real expert are unknown. | [RFC 0021](rfcs/0021-m20-action-hero.md) | Open | Have several people play it, and compare their win rates and hearts left with the scripted curve. |
| U2 | Whether scripted input lag and 8-direction movement stand in for human play. The bots' reaction and aim may be unlike a person's. | [RFC 0021](rfcs/0021-m20-action-hero.md) | Open | The same playtest as U1; adjust the bots to match what people do. |
| U3 | Hero's other numbers, such as the swing's hit window, the dash cooldown, hurt immunity, and knockback, are first guesses that were not tuned. | [RFC 0021](rfcs/0021-m20-action-hero.md) | Open | The playtest of U1, with a note on which moments felt unfair. |
| U4 | Whether the touch layout, with the swing button at the bottom right and the stick on the left half, is comfortable on a real phone. Only synthetic taps in Chromium have touched it. | [RFC 0021](rfcs/0021-m20-action-hero.md) | Open | Play Hero on a phone, and record misses and thumb reach. |
| U5 | Whether Hero's gamepad mapping works with a real pad. Only unit tests with synthetic pad state have exercised it. | [RFC 0021](rfcs/0021-m20-action-hero.md) | Open | Play Hero on a real pad in the browser and on desktop. |
| U6 | Whether turning WebGL multisampling off costs anything in Safari, Firefox, or on other GPUs, and whether text there is clean. It was checked only in Chromium on macOS. | [RFC 0022](rfcs/0022-m21-shared-game-plumbing.md) | Open | The browser checks of G3, with the Hero text check. |
| U7 | Whether the Linux hosted runner shows the same behavior for the Hero smokes, which use a null audio device, framebuffer reads, and a Chromium page. They have run only on macOS. | [RFC 0021](rfcs/0021-m20-action-hero.md) | Planned: [RFC 0024](rfcs/0024-m23-hero-browser-checks.md) | The hosted run of G14. |
| U8 | Whether the `go` directive that `goje new` writes, the toolchain's own patch version such as `1.27.4`, is too strict for someone with an earlier 1.27 release. | [RFC 0023](rfcs/0023-m22-start-your-own-game.md) | Open | Try `goje new` output with the oldest Go 1.27 release. |
| U9 | How `goje new` behaves against a published release. `go mod tidy` rewrote the required version to a pseudo-version from the replaced checkout, and nobody has seen it resolve a real tag. | [RFC 0023](rfcs/0023-m22-start-your-own-game.md) | Open until the first release | The test of G13. |
| U10 | Whether `fixed.Num`'s 8 fractional bits are enough for velocities, slopes, and angles in physics. [RFC 0025](rfcs/0025-m24-fixed-point-math.md) measured a model of the rounding and added `Fine` for velocities. Slopes and angles are not yet tried, and no game uses `Fine` yet. | [ROADMAP.md](ROADMAP.md) | Planned | The first physics scene that integrates motion with `Fine` (M35), and the angle tables of M25. |
| U11 | Whether an entity and component model would pay off over plain structs. Three games use plain structs, and no measurement compares the two. | [ROADMAP.md](ROADMAP.md) | Open | The comparison on the skirmish and Hero that M39 calls for. |
| U12 | Whether a fixed-point physics engine built in-house can reach the scale and quality the games need at an acceptable cost. Nothing beyond sliding, knockback, and crowds has been tried. | [ROADMAP.md](ROADMAP.md) | Open | The stacking and bouncing scene and benchmark of M35. |
| U13 | Whether the milestone order and scope of the roadmap match what game authors need. It was written from the repository, with no outside users. | [ROADMAP.md](ROADMAP.md) | Open | Feedback from people who build a game with `goje new`. |
| U14 | Whether the scoped targets select every package a change affects. A test that reads another package's files through a path built at run time, or a file that only a non-Go tool reads, is not seen. | [CONTRIBUTING.md](CONTRIBUTING.md#scoped-checks) | Open | Compare the scoped and full runs of the same changes over several pull requests, and add each missed case to `scripts/changed.py`. |
