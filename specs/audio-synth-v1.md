# Audio synthesis, version 1

This document is the contract of the package [`audio/synth`](../audio/synth), which builds sound cues and melodies in code. It extends the [audio mixer contract](audio-mixer-m15.md), the [music contract](music-m17.md), and the [Sound Maker effects contract](sound-effects-m46.md), and it needs no change to any of them: its results are ordinary clips, WAV files, and scores. The [audio guide](../docs/audio.md#build-cues-with-the-synth-package) shows how a game uses it.

## Scope and ownership

Goje owns the package, its limits, and its determinism rule. The game owns what it builds, when, and whether it keeps the result as files. The package is Preview, as [the stability guide](../docs/stability.md) lists. It is for tools and for a game's startup. It does not play sound, read files, filter in real time, or take part in the simulation, and a streaming synthesizer, a polyphonic voice, and a sampler are out of scope.

Six games of [the review of the twelve outside games](../gaps.md) wrote between about 45 and 280 lines each of tone, envelope, sweep, noise, and mixing code before they could make a cue. This package is that code once.

## Contract

### Buffers

- `Buffer` is `[]float32` of mono samples at `audio.SampleRate` (48 kHz), nominally in [-1, 1]. Nothing limits the samples until `Clamp`, `PCM`, `ToWAV`, or `ToCue`.
- A buffer made by the package is at most `MaxFrames` samples, `audio.MaxMusicSeconds` (64) seconds. `MaxDuration` is the same limit as a duration. A duration is converted as `floor(duration × 48000 / 1 s)` after it is clamped to [0, `MaxDuration`], so a negative duration, and one under a frame, give an empty buffer. No input makes a function panic, or allocate more than `MaxFrames` samples for its result.
- A function that makes a buffer allocates only that buffer. A method that changes a buffer allocates nothing and returns the receiver. The methods that change in place are `Gain`, `Fade`, `ADSR`, `Decay`, `LowPass`, `Clamp`, `Normalize`, and `Reverse`. `Resample`, `PCM`, `ToWAV`, and `ToCue` leave the receiver unchanged.

### Sources

- `Tone(wave, hz, dur)` is `Sweep(wave, hz, hz, dur)`. `Sweep(wave, from, to, dur)` moves the frequency linearly from `from` at the first sample to `to` at the end over `dur`: the frequency of sample `i` of `n` is `from + (to − from) × i / n`. The frequency is clamped to [0, 24,000] Hz with NaN as 0.
- The phase is a 32-bit unsigned integer in units of 2⁻³² cycles that advances by `floor(frequency / 48000 × 2³²)` per sample from zero, so a tone starts its cycle at zero and never drifts.
- The sample is `Waveform.OscillateAt(phase, step)` with `step` the increment in cycles for `Triangle`, `Square`, and `Sawtooth`, so the sawtooth is band-limited as [a score's](music-m17.md#rendering) is. `Sine` and any unsupported waveform give the package's sine, which is within 7 × 10⁻¹⁰ of `sin(2π × phase)`. `Noise` ignores the frequency and gives the noise below.
- `Noise(seed, dur)` is the 32-bit xorshift generator of `audio.NoiseSeed`, started at `seed`: each sample is the signed value of the next state divided by 2³¹, rounded to `float32`. A seed of 0, which the generator cannot leave, is replaced by `audio.NoiseSeed`, so `Noise(0, d)` equals `Tone(audio.Noise, hz, d)`. A noise note of a score is the same sequence at `audio.NoiseSeed`, which a test compares sample by sample to within one step of 16 bits.
- `Silence(dur)` is zeros.

### Joining and shaping

- `Mix(parts...)` sums the parts from sample 0, in argument order, into a buffer as long as the longest. It does not limit the sum. `Concat(parts...)` joins them, cut at `MaxFrames`.
- `Gain(g)` multiplies every sample by `g`.
- `Fade(in, out)` multiplies sample `i` of `n` by the smaller of `i / in` while `i < in`, and `(n − 1 − i) / out` while `n − 1 − i < out`, with `in` and `out` in samples. A score note's envelope is `Fade(5 ms, 20 ms)`.
- `ADSR(attack, decay, sustain, release)` multiplies by a gain that rises from 0 to 1 over `attack` samples, falls linearly to `sustain` over `decay` samples, holds `sustain`, and over the last `release` samples is multiplied by `(n − 1 − i) / release`. `sustain` is clamped to [0, 1], NaN as 0. Stages that do not fit are cut, in order.
- `Decay(tau)` multiplies sample `i` by `rⁱ` with `r = e^(−1 / tau)` and `tau` in samples, so the gain is `e^(−t / tau)`. A `tau` of 0 or less silences the buffer.
- `LowPass(hz)` is the one-pole filter `y += a × (x − y)` with `a = 1 − e^(−2π × hz / 48000)`, a cutoff clamped to [0, 24,000] Hz with NaN as 0. A cutoff of 0 gives silence.
- `Clamp` limits to [-1, 1] and replaces NaN with 0. `Normalize(peak)` scales so the largest absolute sample is `peak`, and leaves a silent buffer, and one with a NaN or infinite sample, as it is. `Reverse` reverses the order.
- `Resample(ratio)` returns `ceil((n − 1) / ratio)` samples, at most `MaxFrames`, where sample `k` reads the input at position `k × ratio` by linear interpolation, and positions past the last sample give the last sample. A ratio that is zero, negative, or NaN, and fewer than two input samples, give an empty buffer. There is no anti-aliasing filter.

### Output

- `PCM` gives packed little-endian signed 16-bit samples, each clamped to [-1, 1] with NaN as 0 and rounded as `round(v × 32767)`, as `audio.RenderScore` rounds. `ToWAV` is `audio.EncodeWAV(PCM())` and `ToCue` decodes that WAV with `audio.DecodeWAV`, so both have the limits of a sound clip: not empty and at most `audio.MaxSoundSeconds` (3) seconds.

### Notes and sequences

- `Hz(pitch)` is the equal-tempered frequency of a MIDI note number clamped to [0, `MaxPitch`] (127), with 69 at exactly 440 Hz: `440 × 2^((pitch − 69) mod 12 / 12)` from a table of the twelve ratios, scaled by a power of two. `Pitch(name)` reads a letter from A to G in either case, an optional `#` or `b`, and an octave from -1 to 9 written as `strconv.Itoa` writes it, with C4 as 60 and G9 as the highest name, 127. `Note(name)` is `Hz(Pitch(name))`. A name that does not fit is an error.
- A `SeqNote` is a MIDI pitch, or `Rest` (0), held for 1 to `audio.MaxSteps` sixteenth notes. A `Seq` is a waveform, a level from 1 to 100 where 0 means 100, and notes in order with no overlap. `Melody(wave, level, text)` reads notes separated by white space as `NAME` or `-` for a rest, each with an optional `:N`, N from 1, written as `strconv.Itoa` writes it, for the length, 1 when left out. The text is at most `MaxSpec` (`audio.MaxScoreBytes`) bytes and at most `audio.MaxSteps` steps in all, so its result is bounded by the text.
- `ToScore(tempo, seqs...)` gives a score of the sequences, one channel each, as long as the longest in steps, with a rest as a gap, and checks it with `Score.Validate`: a tempo, pitch, level, length, or count of channels that a score refuses is an error, and so is a note whose length is outside 1 to `audio.MaxSteps`, whatever its pitch, so lengths cannot overflow a sum.
- `Seq.Render(tempo)` accepts what `ToScore(tempo, seq)` accepts and gives `steps × floor(48000 × 15 / tempo)` samples. Each note is the sequence's waveform at `Hz(pitch)` from zero phase, with `Fade(5 ms, 20 ms)` and the gain `0.25 × level / 100`, which is the amplitude and the envelope of a score note, so a sequence rendered here and by `audio.RenderScore` agrees to within one step of 16 bits. A rest is zeros.

### Determinism

Every function gives bit-identical samples on every platform Goje supports, and so `Seq.Render`, unlike `audio.RenderScore`, does too. This holds because every computation uses only:

- integers, for phases and counts;
- the IEEE 754 operations of the Go language, `+`, `−`, `×`, `÷`, and conversions, which round to the last bit;
- the functions `math.Floor`, `math.Ceil`, `math.Round`, and `math.Ldexp`, which are exact;
- the constants `math.Pi`, `math.Ln2`, and a table of the twelve semitone ratios, which the compiler rounds once.

The package does not call `math.Sin`, `math.Exp`, or `math.Exp2`, whose algorithms and fusing differ between architectures: its sine is the Taylor series to the thirteenth power on a quarter cycle and its exponential a range reduction by `ln 2` and the series to the fourteenth power, scaled with `Ldexp`. And each product that is added to or subtracted from a value is converted, as `float64(a × b)`, because the Go specification allows a compiler to fuse `a × b + c` into one instruction, as the arm64 compiler does and the amd64 compiler does with `GOAMD64=v3`. A new function keeps these rules. `audio.RenderScore`, which does call `math.Sin` and `math.Exp2`, is the same in one build only, as [the music contract](music-m17.md#rendering) said before this package. The floating-point rule of a score is therefore the rule of the Sound Maker's effects, and this package has the stricter one.

## Limits

A buffer is at most 64 seconds, 3,072,000 samples, about 12 MB. The melody text is at most 64 KiB and its notes at most 1,024 steps. A clip is at most 3 seconds, a score at most the limits of its format.

## Verification

- Unit tests check each function against values worked out by hand: the first samples and the shape of each waveform, the zero crossings of a tone and of a sweep, a noise sequence against `audio.RenderScore`'s, the envelopes at their stage boundaries, the decay at `tau` and at `2 × tau`, the low-pass step response, `Normalize`, `Resample` at the ratios of the guide's pitch variants and at an octave, `PCM` rounding and clamping, the WAV and clip limits, every rejection of `Pitch`, `Melody`, and `ToScore`, and that `Seq.Render` agrees with `audio.RenderScore` for four waveforms. Another test counts allocations: none for a method that changes in place and one for each function that makes a buffer.
- `TestGoldens` pins FNV-1a hashes of the 16-bit output of every function and of a composite cue, and `TestScalarKernelsAreBitIdentical` pins a hash of the exact `float64` results of the sine and the exponential, which are the platform-sensitive parts and would show a fused multiplication before any rounding hides it. All pass, with the same constants, natively, under WebAssembly, and on linux/amd64. `audio/synth` is in `LINUX_AMD64_PACKAGES` and `WASM_PACKAGES` of the Makefile.
- `go test -fuzz FuzzPitch`, `FuzzMelody`, and `FuzzBuffers ./audio/synth` fuzz the note names, the melody text and what it renders to, and every function that takes a number, for panics and for the limits.
- The Examples, `Example`, `Example_pitchVariants`, `ExampleMelody`, and `ExampleNote`, are the code that [the audio guide](../docs/audio.md#build-cues-with-the-synth-package) shows, and `go test` checks their output.

## References

[The audio guide](../docs/audio.md), [the mixer contract](audio-mixer-m15.md), [the music contract](music-m17.md), [the Sound Maker effects contract](sound-effects-m46.md), [`audio/synth`](../audio/synth), and [`audio/score.go`](../audio/score.go).
