// Package synth builds short sound cues and melodies in code: tones, noise, sweeps, envelopes,
// mixing, pitch variants, and a small sequencer, over mono sample buffers at audio.SampleRate.
// It is for tools and for a game's startup, not for the simulation: a buffer is rendered once,
// turned into an audio.Clip or an audio.Score, and played like any other. The package is
// specified in specs/audio-synth-v1.md.
//
// # Determinism
//
// Every function gives the same samples on every platform Goje supports, which the package's
// golden hashes check natively, under WebAssembly, and on linux/amd64. It does so with three
// rules. Phases are integers, so a tone never drifts. The only operations on samples are
// addition, subtraction, multiplication, division, and the exact scaling functions of package
// math, which IEEE 754 defines to the last bit. And each product that is added to or subtracted
// from something is converted explicitly, float64(a*b), because the Go specification lets a
// compiler fuse a×b+c into one instruction on arm64 and on amd64 with GOAMD64=v3, which rounds
// once instead of twice. The sine and the exponential are written that way instead of calling
// math.Sin and math.Exp, whose algorithms and fusing differ between platforms. The score
// renderer audio.RenderScore, which does call them, gives the same bytes in one build only; see
// ToScore.
//
// # Limits
//
// A buffer made by this package is at most MaxFrames long. Durations, counts, and ratios outside
// what a function accepts are clamped or give an empty buffer, as the function says, and never
// panic or allocate more than MaxFrames samples.
package synth

import (
	"bytes"
	"encoding/binary"
	"math"
	"slices"
	"time"

	"github.com/krapht-foundation/goje/audio"
)

const (
	// MaxDuration is the longest buffer a function of this package makes, the length of the
	// longest music clip, audio.MaxMusicSeconds.
	MaxDuration = audio.MaxMusicSeconds * time.Second
	// MaxFrames is MaxDuration in samples. A buffer from this package is never longer.
	MaxFrames = audio.MaxMusicSeconds * audio.SampleRate
)

// Buffer holds mono samples at audio.SampleRate, nominally in [-1, 1]. Its methods that are not
// named Resample, PCM, ToWAV, or ToCue change it in place and return it, so that a cue reads as
// a chain, and a buffer that a game wants to keep unchanged is copied first with slices.Clone.
// Nothing limits a sample to [-1, 1] until PCM, ToWAV, or ToCue, or Clamp, which a game that
// mixes loud parts calls itself.
type Buffer []float32

// frames converts a duration to a whole number of samples, rounding down, within [0, MaxFrames].
func frames(d time.Duration) int {
	d = min(max(d, 0), MaxDuration)
	return int(int64(d) * audio.SampleRate / int64(time.Second))
}

// Tone returns dur of a waveform at hz. A tone starts its cycle at zero phase, so Sine,
// Triangle, and Sawtooth start at 0. Noise ignores hz and draws from audio.NoiseSeed, as a noise
// note of a score does; the samples equal the score's before its 16-bit rounding, within the
// float32 rounding of the generator's state. An unsupported waveform plays as a sine, as
// audio.Waveform.Oscillate does. hz is clamped to [0, half of audio.SampleRate], with NaN as 0.
// The amplitude is 1; scale it with Gain. A duration beyond MaxDuration is clamped, and one
// below a frame gives an empty buffer.
func Tone(wave audio.Waveform, hz float64, dur time.Duration) Buffer {
	return Sweep(wave, hz, hz, dur)
}

// Sweep is Tone with a frequency that moves linearly from `from` to `to` hertz over dur, as a
// falling blip or a rising alarm does. The phase integrates the frequency, so the glide has no
// jumps. The Sawtooth is band-limited as audio.RenderScore's is.
func Sweep(wave audio.Waveform, from, to float64, dur time.Duration) Buffer {
	b := make(Buffer, frames(dur))
	fill(b, wave, from, to)
	return b
}

// Noise returns dur of white noise from the 32-bit xorshift generator of audio.NoiseSeed,
// started at seed. A seed of 0, which the generator cannot leave, is replaced by
// audio.NoiseSeed, so Noise(0, d) equals Tone(audio.Noise, 0, d). Use a different seed for each
// noise part of one cue, or the parts are the same noise and add up coherently.
func Noise(seed uint32, dur time.Duration) Buffer {
	b := make(Buffer, frames(dur))
	fillNoise(b, seed)
	return b
}

// Silence returns dur of zeros, for a rest between parts of Concat.
func Silence(dur time.Duration) Buffer { return make(Buffer, frames(dur)) }

// fill writes the waveform over dst, whole.
func fill(dst Buffer, wave audio.Waveform, from, to float64) {
	if wave == audio.Noise {
		fillNoise(dst, audio.NoiseSeed)
		return
	}
	var phase uint32 // Cycles, in 2⁻³² units: it wraps exactly, and a rounding cannot drift it.
	for i := range dst {
		hz := from + float64((to-from)*(float64(i)/float64(len(dst))))
		step := clampHz(hz) / audio.SampleRate
		inc := uint32(step * (1 << 32))
		f := float64(phase) / (1 << 32)
		switch wave {
		case audio.Triangle, audio.Square, audio.Sawtooth:
			dst[i] = float32(wave.OscillateAt(f, float64(inc)/(1<<32)))
		default:
			dst[i] = float32(sine(f))
		}
		phase += inc
	}
}

func clampHz(hz float64) float64 {
	if !(hz > 0) { // Also NaN.
		return 0
	}
	return min(hz, audio.SampleRate/2)
}

func fillNoise(dst Buffer, seed uint32) {
	rng := seed
	if rng == 0 {
		rng = audio.NoiseSeed
	}
	for i := range dst {
		rng ^= rng << 13
		rng ^= rng >> 17
		rng ^= rng << 5
		//nolint:gosec // G115: the cast reads the state as signed, as the score renderer does.
		dst[i] = float32(int32(rng)) / (1 << 31)
	}
}

// Mix returns the sum of the parts, each starting at sample 0 and the result as long as the
// longest. It does not limit the sum: give the parts gains whose sum stays near 1, or call Clamp
// or Normalize. Parts of other lengths are summed over their own length only.
func Mix(parts ...Buffer) Buffer {
	n := 0
	for _, p := range parts {
		n = max(n, len(p))
	}
	out := make(Buffer, n)
	for _, p := range parts {
		for i, v := range p {
			out[i] += v
		}
	}
	return out
}

// Concat returns the parts one after another, cut at MaxFrames.
func Concat(parts ...Buffer) Buffer {
	n := 0
	for _, p := range parts {
		n = min(n+len(p), MaxFrames)
	}
	out := make(Buffer, 0, n)
	for _, p := range parts {
		out = append(out, p[:min(len(p), n-len(out))]...)
	}
	return out
}

// Gain multiplies every sample by g.
func (b Buffer) Gain(g float32) Buffer {
	for i := range b {
		b[i] *= g
	}
	return b
}

// Fade ramps the first `in` of the buffer linearly up from zero and the last `out` linearly
// down to zero, taking the smaller gain where the ramps overlap. It is the envelope of a score
// note, a 5 ms `in` and a 20 ms `out`, and the quick way to stop a clip from clicking. A ramp
// longer than the buffer does not reach full gain, and a ramp below a frame does nothing.
func (b Buffer) Fade(in, out time.Duration) Buffer {
	attack, release := frames(in), frames(out)
	for i := range b {
		gain := 1.0
		if i < attack {
			gain = float64(i) / float64(attack)
		}
		if tail := len(b) - 1 - i; tail < release {
			gain = min(gain, float64(tail)/float64(release))
		}
		b[i] = float32(float64(b[i]) * gain)
	}
	return b
}

// ADSR applies an attack-decay-sustain-release envelope: the gain rises linearly from zero to 1
// over attack, falls linearly to sustain (clamped to [0, 1], NaN as 0) over decay, holds there,
// and, over the last release of the buffer, falls linearly from wherever it is to zero. Where
// the stages do not fit, the later ones are cut. A buffer shorter than attack+decay never
// reaches sustain.
func (b Buffer) ADSR(attack, decay time.Duration, sustain float32, release time.Duration) Buffer {
	a, d, r := frames(attack), frames(decay), frames(release)
	s := float64(sustain)
	if !(s > 0) {
		s = 0
	}
	s = min(s, 1)
	for i := range b {
		var gain float64
		switch {
		case i < a:
			gain = float64(i) / float64(a)
		case i-a < d:
			gain = 1 - float64((1-s)*(float64(i-a)/float64(d)))
		default:
			gain = s
		}
		if tail := len(b) - 1 - i; tail < r {
			gain = float64(gain * (float64(tail) / float64(r)))
		}
		b[i] = float32(float64(b[i]) * gain)
	}
	return b
}

// Decay multiplies the buffer by an exponential fall, e^(−t/tau), so that it is at 37% after tau
// and at 1% after about 4.6 tau, the shape of a struck or plucked sound. A tau of zero or below
// silences the buffer. Follow it with Fade for a click-free end: the fall alone does not reach
// zero.
func (b Buffer) Decay(tau time.Duration) Buffer {
	t := float64(frames(tau))
	if t == 0 {
		clear(b)
		return b
	}
	ratio, gain := expNeg(-1/t), 1.0
	for i := range b {
		b[i] = float32(float64(b[i]) * gain)
		gain = float64(gain * ratio)
	}
	return b
}

// LowPass runs the buffer through a one-pole low-pass filter with a cutoff of hz, clamped to
// [0, half of audio.SampleRate] with NaN as 0, which falls by 6 dB per octave above it. It
// turns white noise into a rumble or a whoosh and softens a bright tone. A cutoff of 0 gives
// silence.
func (b Buffer) LowPass(hz float64) Buffer {
	a := 1 - expNeg(-2*math.Pi*clampHz(hz)/audio.SampleRate)
	var y float64
	for i, x := range b {
		y += float64(a * (float64(x) - y))
		b[i] = float32(y)
	}
	return b
}

// Clamp limits every sample to [-1, 1], with NaN as 0, the range of a 16-bit sample.
func (b Buffer) Clamp() Buffer {
	for i, v := range b {
		switch {
		case v > 1:
			b[i] = 1
		case v < -1:
			b[i] = -1
		case v != v:
			b[i] = 0
		}
	}
	return b
}

// Normalize scales the buffer so that its largest absolute sample is peak. A silent buffer, and
// one with a NaN or infinite sample, is left as it is.
func (b Buffer) Normalize(peak float32) Buffer {
	var top float32
	for _, v := range b {
		top = max(top, v, -v)
	}
	if top == 0 || math.IsInf(float64(top), 0) || top != top {
		return b
	}
	return b.Gain(peak / top)
}

// Reverse plays the buffer backwards, for a suck-in from a blast.
func (b Buffer) Reverse() Buffer {
	slices.Reverse(b)
	return b
}

// Resample returns the buffer played at ratio times its speed, so that ratio 2 sounds an octave
// higher and lasts half as long, and 0.5 an octave lower and twice as long. It reads between
// samples by linear interpolation and does not filter, so a ratio above 1 folds the highest
// partials of a bright sound back as aliasing; LowPass the buffer first to avoid it. A ratio
// that is zero, negative, or NaN, and a buffer of fewer than two samples, give an empty buffer;
// the result is cut at MaxFrames. It is how a game makes the pitch variants of a cue at startup,
// as the Example of this package shows.
func (b Buffer) Resample(ratio float64) Buffer {
	if len(b) < 2 || !(ratio > 0) {
		return nil
	}
	n := int(min(math.Ceil(float64(len(b)-1)/ratio), MaxFrames))
	out := make(Buffer, n)
	for k := range out {
		pos := float64(k) * ratio
		i := int(pos)
		if i >= len(b)-1 {
			out[k] = b[len(b)-1]
			continue
		}
		v := float64(b[i])
		out[k] = float32(v + float64((float64(b[i+1])-v)*(pos-float64(i))))
	}
	return out
}

// PCM returns the packed little-endian signed 16-bit samples that audio.EncodeWAV takes, with
// each sample limited to [-1, 1] (NaN as 0) and rounded as round(v × 32767), the way
// audio.RenderScore rounds.
func (b Buffer) PCM() []byte {
	pcm := make([]byte, 2*len(b))
	for i, v := range b {
		x := float64(v)
		switch {
		case x > 1:
			x = 1
		case x < -1:
			x = -1
		case x != x:
			x = 0
		}
		//nolint:gosec // G115: |x| <= 1, so the rounded value fits int16.
		q := uint16(int16(math.Round(x * 32767)))
		binary.LittleEndian.PutUint16(pcm[2*i:], q)
	}
	return pcm
}

// ToWAV returns the buffer as a WAV file that audio.DecodeWAV accepts, for a tool that writes the
// cues of a game to its assets. It fails for an empty buffer and one longer than
// audio.MaxSoundSeconds.
func (b Buffer) ToWAV() ([]byte, error) { return audio.EncodeWAV(b.PCM()) }

// ToCue returns the buffer as a clip for platform.Config.Sounds, with the limits of ToWAV.
func (b Buffer) ToCue() (audio.Clip, error) {
	wav, err := b.ToWAV()
	if err != nil {
		return audio.Clip{}, err
	}
	return audio.DecodeWAV(bytes.NewReader(wav))
}
