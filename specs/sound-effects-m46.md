# Sound Maker effects, M46

**Status:** Proposed for M46. See [RFC 0046](../rfcs/0046-m46-sound-effects-and-ducking.md).

This is the behavior the [Sound Maker](../docs/playground.md#make-a-sound-effect-in-the-browser) adds to an effect. It extends [`soundmaker.Settings`](../internal/soundmaker/document.go) and [`audio.Waveform`](../audio/score.go). Everything about an effect that this document does not change stays as [RFC 0012](../rfcs/0012-m11-audio-and-sound-maker.md) defined it: mono signed 16-bit PCM at 48 kHz, at most three seconds, attack and release as linear fades, and `Synthesize` giving the same bytes for the same settings in one build.

## Noise

- `audio.Noise` is a waveform with the name `noise`. `Waveform.Valid` reports it, so it is a valid effect waveform. A score channel accepts it from the release that follows [the score noise addition](music-m17.md#score-format-version-1): see there for how a note draws the sequence.
- A noise effect has a sample, before the envelope and the filter, from a 32-bit xorshift generator: `x ^= x << 13; x ^= x >> 17; x ^= x << 5`, starting from the state `0x9E3779B9` at the first sample of every render, and the sample is the signed value of the new state divided by 2³¹, which is uniform in [−1, 1). The sequence does not depend on the pitch, the duration, or any other setting.
- The pitch controls `StartHz` and `EndHz` are not used by a noise effect. They are still validated, so one set of rules applies to every effect, and the page disables them for noise.
- The amplitude, 0.8, and the envelope are those of a tone.

## Sawtooth

- `audio.Sawtooth` is a waveform with the name `sawtooth`. `Waveform.Valid` reports it, so it is a valid effect waveform, and a score channel accepts it too: see [the score format](music-m17.md#score-format-version-1).
- An effect's sample, before the envelope and the filter, is `Waveform.OscillateAt(phase, frequency / 48000)` for the sample's phase and frequency. For a sawtooth that is the ramp `2 × phase` on the first half of the cycle and `2 × phase − 2` on the second, with the two-sample polynomial band-limited step (PolyBLEP) subtracted around the jump at the half; for every other waveform it is `Oscillate`, so the effects that existed before give the same bytes. See [the score rendering rules](music-m17.md#rendering) for the correction.
- A release of Goje from before the sawtooth rejects a sawtooth effect and a score that uses it, in `Validate`, with the message for an unknown waveform.
- The waveform control gains **Sawtooth**. The pitch fields stay on.

## Filters

`Settings` gains `Filter`, `CutoffStartHz`, `CutoffEndHz`, and `Resonance`.

| Field | Value |
| --- | --- |
| `Filter` | `""` for none, or `lowpass`, `highpass`, or `bandpass`. The zero value is no filter. |
| `CutoffStartHz`, `CutoffEndHz` | 20 to 12,000 Hz. The cutoff glides linearly in Hz from the start to the end over the clip, as the pitch does. They are validated only when `Filter` is set. `Default()` sets them to 1,000 so that the page has values to show. |
| `Resonance` | 5 to 100, the filter's Q in tenths, so 5 is 0.5 and 100 is 10. It is validated only when `Filter` is set. A Q of about 0.7, a resonance of 7, has no peak. |

- The filter is a state-variable filter in the topology-preserving form of Zavalishin. For each sample, with the cutoff `fc` in Hz at that sample and `k = 1/Q`: `g = tan(π · fc / 48000)`, `a1 = 1 / (1 + g (g + k))`, `a2 = g a1`, `a3 = g a2`; then `v3 = x − ic2`, `v1 = a1 ic1 + a2 v3`, `v2 = ic2 + a2 ic1 + a3 v3`, `ic1 = 2 v1 − ic1`, `ic2 = 2 v2 − ic2`. The output is `v2` for a low-pass, `x − k v1 − v2` for a high-pass, and `k v1` for a band-pass, whose gain at the cutoff is 1. Both state variables start at 0.
- The filter runs on the oscillator's sample, before the attack and release are applied, and the result is multiplied by 0.8 and the envelope. Then the sample is clamped to [−1, 1] before it is rounded to 16 bits, so a resonance that boosts the signal clips and never wraps.
- A setting with `Filter` unset does not run the filter at all, and its bytes are those that the earlier editor wrote for the same settings. A sine, triangle, or square effect with no filter is unchanged by this milestone.

## Validation

`Settings.Validate` reports the first control outside its bounds, in this order: waveform, pitches, duration, attack and release, filter, cutoffs, resonance. A waveform that is not sine, triangle, square, sawtooth, or noise, a filter that is not one of the four, a cutoff outside 20 to 12,000 Hz, and a resonance outside 5 to 100 are each rejected with a message that names the control and its range. A rejected draft leaves the current effect and its samples untouched, as before.

## The page

- The waveform control gains **Noise**. Choosing it disables the pitch fields, which keep their values.
- A **Filter** control chooses none, low-pass, high-pass, or band-pass. Choosing none disables the cutoff and resonance fields. The cutoff and resonance fields are in Hz and in tenths, with the range in their labels.
- The status text says when a resonance above 30 may clip.
- Everything the page shows is also text. Apply, preview, and download behave as before, and the download is a WAV with the samples the preview plays.

## Hero

Hero's `soundSettings` in its asset test gives the swing a band-pass sweep over noise, rising, and the hit a low-pass sweep over noise, falling, with the same durations as before so the cue timing does not change. The test writes the files and fails when a shipped file differs.

## Verification

- Unit tests: the generator's first values by hand, determinism, a mean near zero over a second of noise, and that it differs from every tone. A low-pass and a high-pass at 1 kHz over a second of noise differ from the unfiltered effect by the energy above and below the cutoff, measured with a DFT of a block, by at least a factor of 10 in the rejected band. A band-pass gain at the cutoff is near 1 on a sine at the cutoff. A glide has more energy at the high end late in a rising sweep. Resonance 100 clamps and does not wrap. Each rejection of `Validate` is checked. Effects without noise or a filter are byte-identical to a pinned effect of the earlier editor.
- A Chromium smoke makes a noise effect and a band-pass effect through the page, downloads them, decodes the WAV and compares it with the preview samples, and checks the page's disabled fields. It also makes a sawtooth effect and checks its first sample, its linear rise, and one jump down per cycle, and applies a score with a sawtooth channel and one with a waveform `saw`, which is rejected.
- A pinned hash of a sawtooth effect, which changes when the band-limiting is removed.

## References

[RFC 0046](../rfcs/0046-m46-sound-effects-and-ducking.md), [RFC 0012](../rfcs/0012-m11-audio-and-sound-maker.md), [`audio/score.go`](../audio/score.go), and [`internal/soundmaker`](../internal/soundmaker/document.go).
