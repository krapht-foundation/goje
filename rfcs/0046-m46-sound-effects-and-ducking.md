# RFC 0046: M46 — Sound and music tools

**Status:** Implemented. See [Results](#results). The behavior is in [the sound effects specification](../specs/sound-effects-m46.md) and [the ducking specification](../specs/audio-ducking-m46.md).

## Problem and goal

The Sound Maker has three oscillators, so every cue is a pitch that glides. [RFC 0021](0021-m20-action-hero.md) found the cost: Hero's swing and hit cues are short tone sweeps, because a whoosh and a thump are noise, and the editor could not make noise ([G9](../gaps.md)). The mixer has a music voice and sound voices, and a game that wants the music to dip while an important cue plays has to guess when the cue ends and send two music gain requests of its own, which the audio host does not keep in step with the cue.

The goal is that a developer can make a whoosh, a hit, and a click in the Sound Maker with no tool outside it, and can ask the mixer to lower the music while a cue plays, on desktop and in the browser.

## What the milestone adds

- **A noise waveform.** An effect can be white noise from a fixed generator, so the same settings give the same bytes.
- **Simple filters.** An effect can pass through a low-pass, high-pass, or band-pass filter whose cutoff glides from a start to an end, as the pitch does, with a resonance control. A sweep of a band-pass over noise is a whoosh, and a low-pass over noise is a thump.
- **Ducking in the mixer.** A game configures one rule: while a sound that it marked as ducking plays, the music voice is multiplied by an amount between 0 and 1, with its own attack and release. A game that sets nothing hears the mixer of M17 exactly.
- **Hero's cues redone.** Hero's swing and hit cues are filtered noise, and the ducking and the new waveform are checked in the mixer smoke on both hosts.

## Decisions

| Decision | Direction | Consequence |
| --- | --- | --- |
| Noise is an effect waveform only | `noise` is a waveform of effects. A music score keeps sine, triangle, and square. | The score format and every file written for it are unchanged. A noise instrument for scores is possible later. |
| Fixed noise | The generator is a 32-bit xorshift with a constant seed, restarted for every render. | An effect is a pure function of its settings. Two noise effects with the same length and filter are the same, and a game that wants variety changes a setting. |
| Pitch and noise | The pitch controls are not used by a noise effect, and the editor disables them. | The settings stay one struct and one validation. |
| The filter | One state-variable filter, with the cutoff gliding linearly in Hz and the output clamped to full scale. It applies to every waveform. | A filtered tone, such as a muffled square, comes free. Resonance can push the output past full scale, which the clamp makes a click, so the editor tells the author to lower the level, not a limiter. |
| No new file | The Sound Maker still exports a WAV and has no settings file. A game's cue settings live in its own tests or build step, as Hero's do. | No format to migrate. The cost is the one that the guide already states: the settings are noted down by the author. |
| One duck rule | The mixer has one ducking rule for the music voice, set by a request, and a sound request can be marked as ducking. | It covers the common case, a cue over music, without a bus graph. A game that needs more than one duck or a second target is out of scope. |
| Ducking is the mixer's | The ducking gain is stepped per frame by the mixer, by the length of the marked voices, and not by the game. | The dip starts and ends with the cue on the exact frame in the Go mixer, and within the browser's scheduling in Web Audio. |
| No bus gain | There is no master or per-bus volume. A game multiplies its gains and uses `SetMusicGain`, as the [guide](../docs/audio.md#volume-and-mute) says. | The mixer stays a pool of voices. Buses may follow if a game needs them. |

## Plan

1. [`specs/sound-effects-m46.md`](../specs/sound-effects-m46.md) and [`specs/audio-ducking-m46.md`](../specs/audio-ducking-m46.md).
2. `audio` and `internal/soundmaker`: the noise waveform and the filter, with tests, and the unchanged bytes of every effect that uses neither.
3. The Sound Maker page and bridge: the noise choice, the filter controls, and the disabled pitch fields.
4. `audio.Mixer`, `internal/sound`, `engine`, and both hosts: ducking.
5. Hero's cue settings and its sound files, and a test that fails when a file drifts.
6. `cmd/mixerref` and `scripts/smoke-mixer.mjs`: a ducking script compared between the Go mixer and the Web Audio graph.
7. The guides and the registry: `docs/audio.md`, `docs/playground.md`, G9, and the ROADMAP.

## Evidence required

- **Effects.** A noise effect is the same bytes on every render and differs from a tone of the same length. Its samples are inside the range of 16 bits, and a long one has a mean near zero and a flat spectrum. A low-pass at 500 Hz of noise has far less energy above 4 kHz than the unfiltered one, and a high-pass the reverse. Each rejection of the new settings is tested. An effect with no noise and no filter is byte-identical to what the earlier editor wrote, and every shipped cue that uses neither is unchanged.
- **Sound Maker.** A Chromium smoke makes a noise effect and a filtered one through the page, downloads them, decodes the WAV and compares it with the preview samples, and checks the energy above and below the cutoff.
- **Mixer.** Go tests check the duck gain exactly: the frame on which the dip starts, the slope of the attack and the release, a dip that lasts as long as the longest marked voice, a new marked voice during a release, the effect of `Reset`, a mixer with no rule being identical to M17, and zero allocations. The same tests pass as WebAssembly.
- **Hosts.** `scripts/smoke-mixer.mjs` renders a ducking script in the Go mixer and in the Web Audio graph and requires the two to agree within 2% RMS, as for the other scripts. The native Beacon audio smoke checks that the device callback equals a reference mixer for a ducking request.
- **Hero.** Hero's swing and hit cues come from noise settings in the Sound Maker's own package, a test fails when a file drifts, and the smoke that checks every cue is requested still passes on desktop and web.
- Every M1 to M45 test and pinned hash is unchanged, and the mixer's budget in `docs/audio.md` still holds.

## Results

- `audio.Noise` and the filter are in `internal/soundmaker`, and the Sound Maker page has the noise choice, the filter controls, and the disabled fields. Effects with a triangle or a square and no filter keep the bytes of the earlier editor, which tests pin from hashes taken before the change. The sine is not pinned, because `math.Sin` may differ in the last bit between processors, and Hero's checked-in files cover it.
- Hero's swing is noise through a band-pass sweeping from 600 to 3,000 Hz, and its hit is noise through a low-pass sweeping from 2,500 to 200 Hz, with the old durations. Only those two files changed, and G9 is closed.
- The mixer has `SetDucking` and `StartDucking`, the queue has a ducking request and a flag on sound requests, and `engine` has `DuckOutput`, `Tick.SetDucking`, and `Tick.PlaySoundDucking`. Both hosts apply them. The browser host has a duck gain node between the music's gain node and the destination.
- `make smoke-mixer` renders the ducking script in the browser's graph and agrees with the Go mixer within 0.16% RMS. A control render with no ducking is rejected, so the comparison detects a missing dip. The native Beacon audio smoke checks the device against a reference mixer for a ducking request.
- A rule with an amount of 1 does not release a dip that is in progress. The specification says so.

## Not checked

- No unit test runs the browser host's ducking code, so the mixer smoke is its only check.
- `make benchmark-mixer` was not rerun.

## Risks and open questions

- **Browser ducking is scheduled, not sampled.** The browser knows how long a marked clip is and not when a voice was cut by the voice limit, so it can hold a dip a little longer than the Go mixer. The smoke bounds the difference for the normal case and the specification states the other.
- **Floating-point reproducibility.** The filter uses `math.Tan`. Hero's sound files are compared byte for byte, so a platform whose `math.Tan` rounds differently would fail the drift test. Hero's cues use few filter settings, and the check runs on arm64 here and on amd64 in CI.
- **Resonance clipping.** A high resonance can clip. The editor says so and the sample is clamped, which is audible.
- **No bus.** A game that wants a master volume still multiplies gains itself.

## Out of scope

- Noise in music scores and any change to the score format.
- Buses, master volume, sends, reverb, delay, and other effects.
- More than one duck rule, ducking of sounds by sounds, and a side-chain level detector.
- Opening a WAV in the Sound Maker to recover settings.
- Pink, brown, or seeded noise.
