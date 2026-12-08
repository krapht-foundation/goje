package soundmaker_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"math"
	"math/cmplx"
	"slices"
	"strings"
	"testing"

	"github.com/krapht-foundation/goje/audio"
	"github.com/krapht-foundation/goje/internal/soundmaker"
)

func sample(pcm []byte, i int) int {
	return int(int16(binary.LittleEndian.Uint16(pcm[2*i:])))
}

func TestExportDecodesToTheSynthesizedSamples(t *testing.T) {
	t.Parallel()
	for _, wave := range []soundmaker.Waveform{soundmaker.Sine, soundmaker.Triangle, soundmaker.Square} {
		doc := soundmaker.New()
		s := soundmaker.Default()
		s.Waveform, s.DurationMS = wave, 3000 // The longest legal clip.
		if err := doc.Apply(s); err != nil {
			t.Fatalf("%s: %v", wave, err)
		}
		first, err := doc.ExportWAV()
		if err != nil {
			t.Fatal(err)
		}
		second, _ := doc.ExportWAV()
		if !bytes.Equal(first, second) {
			t.Fatalf("%s: repeated export differs", wave)
		}
		clip, err := audio.DecodeWAV(bytes.NewReader(first))
		if err != nil || !bytes.Equal(clip.PCM(), doc.PCM()) ||
			len(clip.PCM()) != 2*3*audio.SampleRate {
			t.Fatalf("%s: decoded %d bytes, err %v", wave, len(clip.PCM()), err)
		}
	}
}

func TestEnvelopeAndPitch(t *testing.T) {
	t.Parallel()
	doc := soundmaker.New()
	s := soundmaker.Settings{
		Waveform:   soundmaker.Square,
		StartHz:    480,
		EndHz:      480,
		DurationMS: 100,
		AttackMS:   20,
		ReleaseMS:  30,
	}
	if err := doc.Apply(s); err != nil {
		t.Fatal(err)
	}
	pcm := doc.PCM()
	n := len(pcm) / 2
	if n != 100*48 {
		t.Fatalf("%d samples, want 4800", n)
	}
	peak := int(math.Round(0.8 * 32767))
	// The square is at full gain between the fades, and silent at both ends.
	if sample(pcm, 0) != 0 || sample(pcm, n-1) != 0 {
		t.Fatalf("clip does not fade from and to silence: %d, %d", sample(pcm, 0), sample(pcm, n-1))
	}
	if got := sample(pcm, 20*48+10); got != peak && got != -peak {
		t.Fatalf("sustain sample %d, want ±%d", got, peak)
	}
	// Halfway through the attack the gain is one half.
	if got := sample(pcm, 10*48); math.Abs(math.Abs(float64(got))-float64(peak)/2) > 1 {
		t.Fatalf("mid-attack sample %d, want ±%d", got, peak/2)
	}
	// 480 Hz at 48 kHz is exactly 100 samples per cycle: 50 high, 50 low.
	// Sample 1000 is a whole number of cycles in, past the attack.
	cycle := 1000
	if sample(pcm, cycle+10) != peak || sample(pcm, cycle+60) != -peak {
		t.Fatalf("square half cycles wrong: %d, %d", sample(pcm, cycle+10), sample(pcm, cycle+60))
	}
}

func TestInvalidSettingsKeepTheCurrentSound(t *testing.T) {
	t.Parallel()
	doc := soundmaker.New()
	before, want := slices.Clone(doc.PCM()), doc.Settings()
	valid := soundmaker.Default()
	bad := map[string]func(*soundmaker.Settings){
		"waveform":      func(s *soundmaker.Settings) { s.Waveform = "saw" },
		"low pitch":     func(s *soundmaker.Settings) { s.StartHz = soundmaker.MinHz - 1 },
		"high pitch":    func(s *soundmaker.Settings) { s.EndHz = soundmaker.MaxHz + 1 },
		"short":         func(s *soundmaker.Settings) { s.DurationMS = soundmaker.MinDurationMS - 1 },
		"long":          func(s *soundmaker.Settings) { s.DurationMS = soundmaker.MaxDurationMS + 1 },
		"negative":      func(s *soundmaker.Settings) { s.AttackMS = -1 },
		"envelope fit":  func(s *soundmaker.Settings) { s.AttackMS, s.ReleaseMS = 100, 51 },
		"envelope wrap": func(s *soundmaker.Settings) { s.AttackMS, s.ReleaseMS = math.MaxInt, math.MaxInt },
		"filter":        func(s *soundmaker.Settings) { s.Filter = "notch" },
		"low cutoff":    func(s *soundmaker.Settings) { *s = filtered(*s, soundmaker.Lowpass, 19, 1000, 7) },
		"high cutoff":   func(s *soundmaker.Settings) { *s = filtered(*s, soundmaker.Lowpass, 1000, 12001, 7) },
		"low Q":         func(s *soundmaker.Settings) { *s = filtered(*s, soundmaker.Lowpass, 1000, 1000, 4) },
		"high Q":        func(s *soundmaker.Settings) { *s = filtered(*s, soundmaker.Lowpass, 1000, 1000, 101) },
	}
	for name, mutate := range bad {
		s := valid
		mutate(&s)
		if err := doc.Apply(s); err == nil {
			t.Fatalf("%s: accepted %+v", name, s)
		}
		if doc.Settings() != want || !bytes.Equal(doc.PCM(), before) {
			t.Fatalf("%s: rejected apply changed the document", name)
		}
	}
}

func TestEncodeWAVRejectsUnplayableClips(t *testing.T) {
	t.Parallel()
	for name, pcm := range map[string][]byte{
		"empty": nil, "partial": make([]byte, 3), "too long": make([]byte, 2*3*audio.SampleRate+2),
	} {
		if _, err := audio.EncodeWAV(pcm); err == nil {
			t.Fatalf("%s: encoded", name)
		}
	}
}

func filtered(s soundmaker.Settings, f soundmaker.Filter, from, to, q int) soundmaker.Settings {
	s.Filter, s.CutoffStartHz, s.CutoffEndHz, s.Resonance = f, from, to, q
	return s
}

func TestValidationOrderAndMessages(t *testing.T) {
	t.Parallel()
	s := filtered(soundmaker.Default(), soundmaker.Lowpass, 10, 13000, 200)
	s.Waveform, s.StartHz = "saw", 1
	for _, want := range []string{
		"waveform", "start pitch must be 20-10000 Hz", "duration must be 10-3000 ms",
		"attack and release", "filter", "start cutoff must be 20-12000 Hz",
		"end cutoff must be 20-12000 Hz", "resonance must be 5-100",
	} {
		err := s.Validate()
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("got %v, want a message containing %q", err, want)
		}
		switch want {
		case "waveform":
			s.Waveform = soundmaker.Noise
		case "start pitch must be 20-10000 Hz":
			s.StartHz = 440
		case "duration must be 10-3000 ms":
			s.DurationMS = 100
		case "attack and release":
			s.AttackMS, s.ReleaseMS = 0, 0
			s.Filter = "notch"
		case "filter":
			s.Filter = soundmaker.Lowpass
		case "start cutoff must be 20-12000 Hz":
			s.CutoffStartHz = 20
		case "end cutoff must be 20-12000 Hz":
			s.CutoffEndHz = 12000
		}
		if want == "start pitch must be 20-10000 Hz" {
			s.DurationMS = 5
		}
		if want == "duration must be 10-3000 ms" {
			s.AttackMS, s.ReleaseMS = 100, 100
		}
	}
	// The pitches of a noise effect are validated although unused.
	n := soundmaker.Default()
	n.Waveform, n.StartHz = soundmaker.Noise, 1
	if n.Validate() == nil {
		t.Fatal("noise accepted an out-of-range pitch")
	}
	// Cutoff and resonance matter only with a filter.
	if err := soundmaker.Default().Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestUnfilteredEffectsKeepTheEarlierEditorBytes(t *testing.T) {
	t.Parallel()
	// Hashes were taken from the editor before noise and filters existed. The
	// sine is left out: math.Sin may differ in the last bit between CPUs.
	for wave, want := range map[soundmaker.Waveform]string{
		soundmaker.Triangle: "71b9b1c5bce691a9726f3be805002b25636870bc0a13fee62576e7259f348f51",
		soundmaker.Square:   "0361624200466652cbf545bfa35e99acb4d17be1020f81e4750ba2b673ee9950",
	} {
		pcm, err := soundmaker.Synthesize(soundmaker.Settings{
			Waveform: wave, StartHz: 300, EndHz: 1700, DurationMS: 250, AttackMS: 7, ReleaseMS: 40,
		})
		if err != nil {
			t.Fatal(err)
		}
		if sum := sha256.Sum256(pcm); hex.EncodeToString(sum[:]) != want {
			t.Fatalf("%s: hash %x changed", wave, sum)
		}
	}
}

// noise returns a flat-envelope effect over noise: a full second, no fades.
func noise(f soundmaker.Filter, from, to, q int) soundmaker.Settings {
	s := soundmaker.Settings{Waveform: soundmaker.Noise, StartHz: 440, EndHz: 440, DurationMS: 1000}
	if f != "" {
		s = filtered(s, f, from, to, q)
	}
	return s
}

func render(t *testing.T, s soundmaker.Settings) []byte {
	t.Helper()
	pcm, err := soundmaker.Synthesize(s)
	if err != nil {
		t.Fatal(err)
	}
	return pcm
}

// energy is the DFT power of samples [from, from+size) summed over the bins
// whose frequency lies in [lo, hi) Hz.
func energy(pcm []byte, from, size int, lo, hi float64) float64 {
	var total float64
	for bin := 1; bin < size/2; bin++ {
		hz := float64(bin) * audio.SampleRate / float64(size)
		if hz < lo || hz >= hi {
			continue
		}
		var sum complex128
		for i := range size {
			sum += complex(float64(sample(pcm, from+i)), 0) *
				cmplx.Exp(complex(0, -2*math.Pi*float64(bin*i)/float64(size)))
		}
		total += real(sum)*real(sum) + imag(sum)*imag(sum)
	}
	return total
}

func TestNoiseGenerator(t *testing.T) {
	t.Parallel()
	pcm := render(t, noise("", 0, 0, 0))
	// The first states of 0x9E3779B9 by hand: the envelope is flat, so the
	// samples are the generator's scaled by the amplitude.
	x := uint32(0x9E3779B9)
	for i := range 3 {
		x ^= x << 13
		x ^= x >> 17
		x ^= x << 5
		want := math.Round(0.8 * float64(int32(x)) / (1 << 31) * 32767)
		if got := sample(pcm, i); got != int(want) || (i == 0 && want == 0) {
			t.Fatalf("sample %d is %d, want %v", i, got, want)
		}
	}
	if sample(pcm, 0) != 16598 {
		t.Fatalf("first sample %d, want the pinned 16598", sample(pcm, 0))
	}
	// The sequence ignores the pitch and the duration.
	other := noise("", 0, 0, 0)
	other.StartHz, other.EndHz, other.DurationMS = 20, 9000, 500
	if !bytes.Equal(render(t, other), pcm[:len(pcm)/2]) {
		t.Fatal("pitch or duration changed the noise")
	}
	if !bytes.Equal(render(t, noise("", 0, 0, 0)), pcm) {
		t.Fatal("noise is not deterministic")
	}
	var sum float64
	for i := range len(pcm) / 2 {
		sum += float64(sample(pcm, i))
	}
	if mean := sum / float64(len(pcm)/2); math.Abs(mean) > 0.02*32767*0.8 {
		t.Fatalf("mean %v is not near zero", mean)
	}
	for _, wave := range []soundmaker.Waveform{soundmaker.Sine, soundmaker.Triangle, soundmaker.Square} {
		s := noise("", 0, 0, 0)
		s.Waveform = wave
		if bytes.Equal(render(t, s), pcm) {
			t.Fatalf("noise equals %s", wave)
		}
	}
}

func TestFiltersRejectTheirStopBand(t *testing.T) {
	t.Parallel()
	const block = 2048
	from := 24000 // Past any transient; the effect has no envelope.
	plain := render(t, noise("", 0, 0, 0))
	low := render(t, noise(soundmaker.Lowpass, 1000, 1000, 7))
	high := render(t, noise(soundmaker.Highpass, 1000, 1000, 7))
	const nyquist = audio.SampleRate / 2
	ratio := func(filtered []byte, lo, hi float64) float64 {
		return energy(filtered, from, block, lo, hi) / energy(plain, from, block, lo, hi)
	}
	if r := ratio(low, 4000, nyquist); r > 0.1 {
		t.Fatalf("low-pass passes %v of the energy above the cutoff", r)
	}
	if r := ratio(low, 20, 300); r < 0.5 {
		t.Fatalf("low-pass keeps only %v of the energy below the cutoff", r)
	}
	if r := ratio(high, 20, 250); r > 0.1 {
		t.Fatalf("high-pass passes %v of the energy below the cutoff", r)
	}
	if r := ratio(high, 4000, nyquist); r < 0.5 {
		t.Fatalf("high-pass keeps only %v of the energy above the cutoff", r)
	}
}

func TestBandpassGainAtTheCutoffIsOne(t *testing.T) {
	t.Parallel()
	s := soundmaker.Settings{
		Waveform: soundmaker.Sine, StartHz: 1000, EndHz: 1000, DurationMS: 500,
		Filter: soundmaker.Bandpass, CutoffStartHz: 1000, CutoffEndHz: 1000, Resonance: 20,
	}
	pcm := render(t, s)
	var peak int
	for i := 12000; i < 24000; i++ {
		peak = max(peak, sample(pcm, i))
	}
	if gain := float64(peak) / (0.8 * 32767); math.Abs(gain-1) > 0.05 {
		t.Fatalf("band-pass gain at the cutoff is %v, want about 1", gain)
	}
}

func TestCutoffGlides(t *testing.T) {
	t.Parallel()
	pcm := render(t, noise(soundmaker.Lowpass, 200, 8000, 7))
	const block = 1024
	early := energy(pcm, 2000, block, 3000, 12000)
	late := energy(pcm, len(pcm)/2-2000-block, block, 3000, 12000)
	if late < 10*early {
		t.Fatalf("high-end energy early %v, late %v: the cutoff does not rise", early, late)
	}
}

func TestResonanceClampsInsteadOfWrapping(t *testing.T) {
	t.Parallel()
	// A low-pass at its cutoff with a Q of 10 boosts a sine tenfold.
	s := soundmaker.Settings{
		Waveform: soundmaker.Sine, StartHz: 1000, EndHz: 1000, DurationMS: 200,
		Filter: soundmaker.Lowpass, CutoffStartHz: 1000, CutoffEndHz: 1000, Resonance: 100,
	}
	pcm := render(t, s)
	var clipped bool
	prev := 0
	for i := range len(pcm) / 2 {
		v := sample(pcm, i)
		clipped = clipped || v == 32767 || v == -32767
		if i > 0 && (v-prev > 60000 || prev-v > 60000) {
			t.Fatalf("sample %d jumps from %d to %d: the value wrapped", i, prev, v)
		}
		prev = v
	}
	if !clipped {
		t.Fatal("the resonant effect never reached full scale")
	}
}

func TestScoresAcceptNoise(t *testing.T) {
	t.Parallel()
	s := audio.Score{
		Version: audio.ScoreVersion, Tempo: 120, Steps: 16,
		Channels: []audio.Channel{{Waveform: audio.Noise}},
	}
	if err := s.Validate(); err != nil {
		t.Fatalf("a score rejected noise: %v", err)
	}
}

func TestSawtoothEffectIsBandLimitedAndPinned(t *testing.T) {
	t.Parallel()
	s := soundmaker.Settings{
		Waveform:   soundmaker.Sawtooth,
		StartHz:    300,
		EndHz:      1700,
		DurationMS: 250,
		AttackMS:   7,
		ReleaseMS:  40,
	}
	pcm, err := soundmaker.Synthesize(s)
	if err != nil {
		t.Fatal(err)
	}
	// Taken from this release, whose sawtooth subtracts the PolyBLEP step: a plain ramp gives
	// another hash.
	const want = "624376a9634a1fea87113165028e9a76f824b2b078e095188f4d36e084abf02c"
	if sum := sha256.Sum256(pcm); hex.EncodeToString(sum[:]) != want {
		t.Fatalf("sawtooth effect hash %x changed", sum)
	}
}
