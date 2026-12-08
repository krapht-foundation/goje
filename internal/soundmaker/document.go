// Package soundmaker owns the Sound Maker's effect settings and music score
// documents, their deterministic synthesis, and their export. It does not
// choose files or own preview state.
package soundmaker

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"

	"github.com/krapht-foundation/goje/audio"
)

// Waveform selects the oscillator shape that effects and scores share.
type Waveform = audio.Waveform

// The supported oscillator shapes.
const (
	Sine     = audio.Sine
	Triangle = audio.Triangle
	Square   = audio.Square
	Sawtooth = audio.Sawtooth
	Noise    = audio.Noise
)

// Filter selects the state-variable filter output; the zero value is none.
type Filter string

// The supported filters.
const (
	Lowpass  Filter = "lowpass"
	Highpass Filter = "highpass"
	Bandpass Filter = "bandpass"
)

// Bounds on every control. Pitch stays well under the 24 kHz Nyquist limit.
const (
	MinHz         = 20
	MaxHz         = 10000
	MinDurationMS = 10
	MaxDurationMS = 3000 // Matches the three-second clip limit.
	MinCutoffHz   = 20
	MaxCutoffHz   = 12000
	MinResonance  = 5   // A filter Q of 0.5, in tenths.
	MaxResonance  = 100 // A filter Q of 10.

	// noiseSeed is the generator state at the first sample of every render.
	noiseSeed = audio.NoiseSeed

	samplesPerMS = audio.SampleRate / 1000
	// Square waves at full scale are harsh and clip easily when mixed later.
	amplitude = 0.8
)

// Settings describe one effect. Pitch glides linearly from StartHz to EndHz
// over the clip; attack and release are linear fades measured in milliseconds.
// A noise effect ignores the pitches. A Filter glides its cutoff the same way;
// Resonance is the filter's Q in tenths. See specs/sound-effects-m46.md.
type Settings struct {
	Waveform      Waveform
	StartHz       int
	EndHz         int
	DurationMS    int
	AttackMS      int
	ReleaseMS     int
	Filter        Filter
	CutoffStartHz int
	CutoffEndHz   int
	Resonance     int
}

// Default is the effect a new document starts with.
func Default() Settings {
	return Settings{
		Waveform:   Sine,
		StartHz:    880,
		EndHz:      440,
		DurationMS: 150,
		AttackMS:   5,
		ReleaseMS:  60,
		// Unused until a filter is chosen; they seed the page's fields.
		CutoffStartHz: 1000,
		CutoffEndHz:   1000,
		Resonance:     7,
	}
}

// Validate reports the first control outside its bounds.
func (s Settings) Validate() error {
	if !s.Waveform.Valid() {
		return fmt.Errorf("waveform %q is not sine, triangle, square, sawtooth, or noise", s.Waveform)
	}
	for _, pitch := range []struct {
		name string
		hz   int
	}{{"start pitch", s.StartHz}, {"end pitch", s.EndHz}} {
		if pitch.hz < MinHz || pitch.hz > MaxHz {
			return fmt.Errorf("%s must be %d-%d Hz", pitch.name, MinHz, MaxHz)
		}
	}
	if s.DurationMS < MinDurationMS || s.DurationMS > MaxDurationMS {
		return fmt.Errorf("duration must be %d-%d ms", MinDurationMS, MaxDurationMS)
	}
	if s.AttackMS < 0 || s.ReleaseMS < 0 {
		return errors.New("attack and release must not be negative")
	}
	// Subtract rather than add so absurd inputs cannot overflow.
	if s.AttackMS > s.DurationMS-s.ReleaseMS {
		return errors.New("attack and release must fit within the duration")
	}
	switch s.Filter {
	case "":
		return nil
	case Lowpass, Highpass, Bandpass:
	default:
		return fmt.Errorf("filter %q is not lowpass, highpass, or bandpass", s.Filter)
	}
	for _, cutoff := range []struct {
		name string
		hz   int
	}{{"start cutoff", s.CutoffStartHz}, {"end cutoff", s.CutoffEndHz}} {
		if cutoff.hz < MinCutoffHz || cutoff.hz > MaxCutoffHz {
			return fmt.Errorf("%s must be %d-%d Hz", cutoff.name, MinCutoffHz, MaxCutoffHz)
		}
	}
	if s.Resonance < MinResonance || s.Resonance > MaxResonance {
		return fmt.Errorf("resonance must be %d-%d tenths", MinResonance, MaxResonance)
	}
	return nil
}

// Synthesize renders the settings to packed little-endian signed 16-bit mono
// PCM at audio.SampleRate. The same settings give the same bytes in one build.
func Synthesize(s Settings) ([]byte, error) {
	if err := s.Validate(); err != nil {
		return nil, err
	}
	return render(s), nil
}

// render assumes validated settings.
func render(s Settings) []byte {
	n := s.DurationMS * samplesPerMS
	attack, release := s.AttackMS*samplesPerMS, s.ReleaseMS*samplesPerMS
	pcm := make([]byte, 2*n)
	var phase float64 // Cycles; integrating frequency keeps the glide continuous.
	rng := uint32(noiseSeed)
	var ic1, ic2 float64           // Filter state.
	k := 10 / float64(s.Resonance) // 1/Q; unused, and possibly infinite, without a filter.
	for i := range n {
		gain := 1.0
		if i < attack {
			gain = float64(i) / float64(attack)
		}
		if tail := n - 1 - i; tail < release {
			gain = min(gain, float64(tail)/float64(release))
		}
		freq := float64(s.StartHz) + float64(s.EndHz-s.StartHz)*float64(i)/float64(n)
		var x float64
		if s.Waveform == Noise {
			rng ^= rng << 13
			rng ^= rng >> 17
			rng ^= rng << 5
			//nolint:gosec // G115: the cast reads the state as signed.
			signed := int32(rng)
			x = float64(signed) / (1 << 31)
		} else {
			x = s.Waveform.OscillateAt(phase, freq/audio.SampleRate)
		}
		if s.Filter != "" {
			fc := float64(s.CutoffStartHz) + float64(s.CutoffEndHz-s.CutoffStartHz)*float64(i)/float64(n)
			g := math.Tan(math.Pi * fc / audio.SampleRate)
			a1 := 1 / (1 + g*(g+k))
			a2 := g * a1
			a3 := g * a2
			v3 := x - ic2
			v1 := a1*ic1 + a2*v3
			v2 := ic2 + a2*ic1 + a3*v3
			ic1, ic2 = 2*v1-ic1, 2*v2-ic2
			switch s.Filter {
			case Lowpass:
				x = v2
			case Highpass:
				x = x - k*v1 - v2
			default:
				x = k * v1
			}
		}
		// Clamp so a resonant filter clips instead of wrapping around.
		v := max(-1, min(1, amplitude*gain*x))
		//nolint:gosec // G115: |v| <= 1, so the rounded value fits int16.
		binary.LittleEndian.PutUint16(pcm[2*i:], uint16(int16(math.Round(v*32767))))
		phase += freq / audio.SampleRate
		phase -= math.Floor(phase)
	}
	return pcm
}

// Document holds the current effect. Its zero value is not usable; call New.
type Document struct {
	settings Settings
	pcm      []byte
}

// New returns a document holding the default effect.
func New() *Document {
	return &Document{settings: Default(), pcm: render(Default())}
}

// Settings returns the current effect.
func (d *Document) Settings() Settings { return d.settings }

// PCM returns the samples the preview plays and the export encodes. The slice
// is shared and MUST NOT be modified.
func (d *Document) PCM() []byte { return d.pcm }

// Apply replaces the effect. An invalid candidate leaves the current effect
// and its samples untouched.
func (d *Document) Apply(s Settings) error {
	pcm, err := Synthesize(s)
	if err != nil {
		return err
	}
	d.settings, d.pcm = s, pcm
	return nil
}

// ExportWAV encodes the current samples as a playable WAV file.
func (d *Document) ExportWAV() ([]byte, error) { return audio.EncodeWAV(d.pcm) }
