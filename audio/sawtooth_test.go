package audio

import (
	"bytes"
	"encoding/binary"
	"hash/fnv"
	"math"
	"testing"
)

func TestSawtoothRampsThroughZeroAndJumpsHalfwayThrough(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ phase, want float64 }{
		{0, 0}, {0.125, 0.25}, {0.25, 0.5}, {0.5, -1}, {0.75, -0.5}, {0.875, -0.25},
	} {
		if got := Sawtooth.Oscillate(tc.phase); got != tc.want {
			t.Errorf("Oscillate(%v) = %v, want %v", tc.phase, got, tc.want)
		}
	}
	if !Sawtooth.Valid() || Waveform("saw").Valid() {
		t.Error("Valid must accept sawtooth and refuse saw")
	}
}

func TestOscillateAtMatchesOscillateForEveryOtherShape(t *testing.T) {
	t.Parallel()
	for _, w := range []Waveform{Sine, Triangle, Square, Noise, "unknown"} {
		for _, step := range []float64{0, 0.01, 0.3} {
			for phase := 0.0; phase < 1; phase += 1.0 / 97 {
				if got, want := w.OscillateAt(phase, step), w.Oscillate(phase); got != want {
					t.Fatalf("%s OscillateAt(%v, %v) = %v, want %v", w, phase, step, got, want)
				}
			}
		}
	}
}

// The correction must bring the sawtooth closer to the same ramp with its harmonics above the
// Nyquist frequency left out, which is what a band-limited sawtooth is.
func TestOscillateAtBandLimitsTheSawtooth(t *testing.T) {
	t.Parallel()
	const hz = 3000.0 // The 8th harmonic is above 24 kHz.
	step := hz / SampleRate
	harmonics := int(SampleRate / 2 / hz)
	var naive, limited float64
	phase := 0.0
	const frames = SampleRate / 10
	for range frames {
		var ideal float64
		for k := 1; k <= harmonics; k++ {
			// The ramp 2t−1, t = phase + ½, is −(2/π) Σ sin(2πkt)/k.
			ideal -= 2 / math.Pi * math.Sin(2*math.Pi*float64(k)*(phase+0.5)) / float64(k)
		}
		naive += math.Pow(Sawtooth.Oscillate(phase)-ideal, 2)
		limited += math.Pow(Sawtooth.OscillateAt(phase, step)-ideal, 2)
		phase += step
		phase -= math.Floor(phase)
	}
	naive, limited = math.Sqrt(naive/frames), math.Sqrt(limited/frames)
	t.Logf("RMS distance to the band-limited ramp: naive %.4f, corrected %.4f", naive, limited)
	if limited > naive/2 {
		t.Errorf("corrected distance %.4f is not under half of the naive %.4f", limited, naive)
	}
}

func TestOscillateAtStaysInRangeAtEveryStep(t *testing.T) {
	t.Parallel()
	for _, step := range []float64{-1, 0, 1e-6, 0.087, 0.49, 0.5, 3, math.NaN()} {
		for phase := 0.0; phase < 1; phase += 1.0 / 1009 {
			if v := Sawtooth.OscillateAt(phase, step); !(v >= -1.5 && v <= 1.5) {
				t.Fatalf("OscillateAt(%v, %v) = %v", phase, step, v)
			}
		}
	}
}

func sawScore(waves ...Waveform) Score {
	s := Score{Version: ScoreVersion, Tempo: 120, Steps: 8}
	for i, w := range waves {
		s.Channels = append(s.Channels, Channel{Waveform: w, Notes: []Note{
			{Step: 0, Pitch: 57 + 5*i, Length: 3, Level: 100},
			{Step: 4, Pitch: 84, Length: 2, Level: 60},
		}})
	}
	return s
}

func TestSawtoothScoreRoundTripsAndRenders(t *testing.T) {
	t.Parallel()
	data, err := EncodeScore(sawScore(Sawtooth))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(data, []byte(`"waveform": "sawtooth"`)) {
		t.Fatalf("canonical form lacks the waveform: %s", data)
	}
	s, err := DecodeScore(data)
	if err != nil || s.Channels[0].Waveform != Sawtooth {
		t.Fatalf("round trip: %v, %v", s, err)
	}
	clip, err := RenderScore(s)
	if err != nil {
		t.Fatal(err)
	}
	pcm := clip.PCM()
	at := func(i int) int { return int(int16(binary.LittleEndian.Uint16(pcm[2*i:]))) }
	// A4 at full level: after the attack the ramp is at 2×phase, and a quarter-cycle in, at 0.5
	// of the 0.25 channel amplitude. A4 has 109.09 frames per quarter cycle.
	if got := at(0); got != 0 {
		t.Errorf("first frame is %d, want 0", got)
	}
	peak, low := 0, 0
	for i := noteAttack; i < 6000; i++ {
		peak, low = max(peak, at(i)), min(low, at(i))
	}
	if peak < 8000 || peak > 8192 || low > -7900 || low < -8192 {
		t.Errorf("peaks %d and %d, want almost ±8192", peak, low)
	}
	if _, err := DecodeScore(bytes.Replace(data, []byte("sawtooth"), []byte("saw"), 1)); err == nil {
		t.Error("DecodeScore accepted the unknown waveform saw")
	}
}

// TestRenderScoreGoldens pins the FNV-1a hash of one rendered loop per shape. The square, triangle,
// noise, and sine hashes were taken from the release before Sawtooth and must not move: adding a
// shape changes no existing score. All five hold on native, WebAssembly, and linux/amd64, so a
// platform whose math.Sin or math.Exp2 rounded differently would show here.
func TestRenderScoreGoldens(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		score Score
		want  uint64
	}{
		{"sawtooth", sawScore(Sawtooth), 0xa1974c60660e5cc2},
		{"square", sawScore(Square), 0x24f0ed5392b303a5},
		{"triangle", sawScore(Triangle), 0x96a1b9db88f5085c},
		{"noise", sawScore(Noise), 0xd3fe3c316ba7463f},
		{"sine", sawScore(Sine), 0x1af98977cbe0fa75},
	} {
		clip, err := RenderScore(tc.score)
		if err != nil {
			t.Fatal(err)
		}
		h := fnv.New64a()
		h.Write(clip.PCM())
		if h.Sum64() != tc.want {
			t.Errorf("%s: hash %#x, want %#x", tc.name, h.Sum64(), tc.want)
		}
	}
}
