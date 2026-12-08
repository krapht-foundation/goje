package synth

import (
	"bytes"
	"encoding/binary"
	"hash/fnv"
	"math"
	"slices"
	"testing"
	"time"

	"github.com/krapht-foundation/goje/audio"
)

const ms = time.Millisecond

func ones(n int) Buffer {
	b := make(Buffer, n)
	for i := range b {
		b[i] = 1
	}
	return b
}

func crossings(b Buffer) int {
	n := 0
	for i := 1; i < len(b); i++ {
		if (b[i-1] < 0) != (b[i] < 0) {
			n++
		}
	}
	return n
}

func TestSineAndExpAreCloseToTheMathPackage(t *testing.T) {
	t.Parallel()
	var worst float64
	for i := range 20000 {
		f := float64(i) / 20000
		worst = max(worst, math.Abs(sine(f)-math.Sin(2*math.Pi*f)))
	}
	if worst > 1e-9 {
		t.Errorf("sine is off by %g", worst)
	}
	for x := 0.0; x > -60; x -= 0.0137 {
		if got, want := expNeg(x), math.Exp(x); math.Abs(got-want) > 1e-14*want+1e-300 {
			t.Fatalf("expNeg(%g) = %g, want %g", x, got, want)
		}
	}
	for _, x := range []float64{-701, math.Inf(-1), math.NaN()} {
		if expNeg(x) != 0 {
			t.Errorf("expNeg(%g) is not 0", x)
		}
	}
	if expNeg(0) != 1 || expNeg(5) != 1 {
		t.Error("expNeg must be 1 at 0 and not rise above it")
	}
}

func TestToneShapesPitchAndLimits(t *testing.T) {
	t.Parallel()
	sine := Tone(audio.Sine, 440, time.Second)
	if len(sine) != audio.SampleRate || sine[0] != 0 {
		t.Fatalf("sine has %d samples and starts at %v", len(sine), sine[0])
	}
	if c := crossings(sine); c < 878 || c > 882 { // 440 cycles, two crossings each.
		t.Errorf("440 Hz sine crosses zero %d times, want about 880", c)
	}
	for _, tc := range []struct {
		wave     audio.Waveform
		min, max float32
	}{
		{audio.Square, -1, 1}, {audio.Triangle, -1, 1}, {audio.Sawtooth, -1, 1}, {audio.Sine, -1, 1},
	} {
		b := Tone(tc.wave, 100, 100*ms)
		lo, hi := slices.Min(b), slices.Max(b)
		if lo > tc.min*0.99 || hi < tc.max*0.99 || lo < tc.min*1.01 || hi > tc.max*1.01 {
			t.Errorf("%s ranges over [%v, %v]", tc.wave, lo, hi)
		}
	}
	if !slices.Equal(Tone("unknown", 300, 10*ms), Tone(audio.Sine, 300, 10*ms)) {
		t.Error("an unknown waveform does not play as a sine")
	}
	if n := len(Tone(audio.Sine, 1, 2*MaxDuration)); n != MaxFrames {
		t.Errorf("an overlong tone has %d samples, want %d", n, MaxFrames)
	}
	for _, d := range []time.Duration{-time.Second, 0, 10 * time.Microsecond} {
		if n := len(Tone(audio.Sine, 440, d)); n != 0 {
			t.Errorf("duration %v gave %d samples", d, n)
		}
	}
	for _, hz := range []float64{math.NaN(), -5, 0} {
		if slices.Max(Tone(audio.Sine, hz, 10*ms)) != 0 {
			t.Errorf("%v Hz is not silent", hz)
		}
	}
	// Above the Nyquist frequency a tone is clamped to it: alternating samples, not garbage.
	if c := crossings(Tone(audio.Square, 1e9, 10*ms)); c < 470 {
		t.Errorf("a clamped square crosses %d times in 480 samples", c)
	}
}

func TestSawtoothToneMatchesTheScoreOscillator(t *testing.T) {
	t.Parallel()
	hz := 1000.0
	b := Tone(audio.Sawtooth, hz, 10*ms)
	var phase float64
	for i, v := range b {
		want := audio.Sawtooth.OscillateAt(phase, hz/audio.SampleRate)
		if math.Abs(
			float64(v)-want,
		) > 1e-4 { // The phases differ in the last bits, which the jump magnifies.
			t.Fatalf("sample %d is %v, want %v", i, v, want)
		}
		phase += hz / audio.SampleRate
		phase -= math.Floor(phase)
	}
}

func TestSweepMovesFromOneFrequencyToTheOther(t *testing.T) {
	t.Parallel()
	b := Sweep(audio.Sine, 200, 800, time.Second)
	first, last := crossings(b[:audio.SampleRate/4]), crossings(b[3*audio.SampleRate/4:])
	// Linear glide: the mean of 200 and 350 Hz over a quarter second, then of 650 and 800 Hz.
	if first < 130 || first > 145 || last < 360 || last > 375 {
		t.Errorf("crossings %d and %d, want about 137 and 367", first, last)
	}
	for i := 1; i < len(b); i++ {
		if math.Abs(float64(b[i]-b[i-1])) > 0.2 { // 800 Hz moves at most 2π·800/48000 per sample.
			t.Fatalf("a jump of %v at sample %d", b[i]-b[i-1], i)
		}
	}
}

func TestNoiseIsTheScoreNoise(t *testing.T) {
	t.Parallel()
	if !slices.Equal(Noise(0, 5*ms), Noise(audio.NoiseSeed, 5*ms)) ||
		!slices.Equal(Noise(0, 5*ms), Tone(audio.Noise, 1234, 5*ms)) {
		t.Error("seed 0, NoiseSeed, and Tone with Noise must give the same samples")
	}
	if slices.Equal(Noise(1, 5*ms), Noise(2, 5*ms)) {
		t.Error("different seeds gave the same noise")
	}
	// A noise note of a score is the same samples at a quarter of full scale between its ramps,
	// within one step of 16 bits: the generator's state is read as float32 here.
	score := audio.Score{Version: audio.ScoreVersion, Tempo: 120, Steps: 2, Channels: []audio.Channel{
		{Waveform: audio.Noise, Notes: []audio.Note{{Step: 0, Pitch: 69, Length: 2, Level: 100}}},
	}}
	clip, err := audio.RenderScore(score)
	if err != nil {
		t.Fatal(err)
	}
	ours := Noise(0, time.Second).Gain(0.25).PCM()
	theirs := clip.PCM()
	for i := 240; i < len(theirs)/2-960; i++ {
		a := int16(binary.LittleEndian.Uint16(ours[2*i:]))
		b := int16(binary.LittleEndian.Uint16(theirs[2*i:]))
		if d := a - b; d < -1 || d > 1 {
			t.Fatalf("sample %d is %d, the score's is %d", i, a, b)
		}
	}
}

func TestMixAndConcat(t *testing.T) {
	t.Parallel()
	got := Mix(Buffer{1, 2, 3}, Buffer{10}, nil, Buffer{100, 200})
	if !slices.Equal(got, Buffer{111, 202, 3}) {
		t.Errorf("Mix = %v", got)
	}
	if len(Mix()) != 0 {
		t.Error("Mix of nothing is not empty")
	}
	if got := Concat(Buffer{1}, nil, Buffer{2, 3}); !slices.Equal(got, Buffer{1, 2, 3}) {
		t.Errorf("Concat = %v", got)
	}
	long := Silence(MaxDuration)
	long[len(long)-1] = 5
	if got := Concat(long, Buffer{7, 7}, long); len(got) != MaxFrames || got[MaxFrames-1] != 5 {
		t.Errorf("Concat of %d samples ends in %v", len(got), got[len(got)-1])
	}
	if got := Concat(
		Silence(MaxDuration-ms),
		ones(100),
	); len(got) != MaxFrames ||
		got[MaxFrames-1] != 1 {
		t.Errorf("Concat cut at %d samples", len(got))
	}
}

func TestEnvelopes(t *testing.T) {
	t.Parallel()
	// The ramps of a score note: 240 frames up, 960 down.
	b := ones(2400).Fade(5*ms, 20*ms)
	if b[0] != 0 || b[120] != 0.5 || b[240] != 1 || b[1439] != 1 || b[len(b)-1] != 0 ||
		b[len(b)-1-480] != 0.5 {
		t.Errorf(
			"fade samples %v %v %v %v %v %v",
			b[0],
			b[120],
			b[240],
			b[1439],
			b[len(b)-1],
			b[len(b)-481],
		)
	}
	// Overlapping ramps take the smaller gain.
	short := ones(101).Fade(time.Second, time.Second)
	if short[50] > 50.0/48000+1e-6 {
		t.Errorf("overlapping ramps give %v", short[50])
	}
	a := ones(20000).ADSR(100*ms, 100*ms, 0.5, 50*ms) // 4800, 4800, and 2400 frames.
	for _, tc := range []struct {
		i    int
		want float32
	}{
		{0, 0}, {2400, 0.5}, {4800, 1}, {7200, 0.75}, {12000, 0.5}, {19999 - 1200, 0.25}, {19999, 0},
	} {
		if math.Abs(float64(a[tc.i]-tc.want)) > 1e-3 {
			t.Errorf("ADSR sample %d is %v, want %v", tc.i, a[tc.i], tc.want)
		}
	}
	if s := ones(10).ADSR(0, 0, float32(math.NaN()), 0); slices.Max(s) != 0 {
		t.Errorf("a NaN sustain is %v, want 0", s)
	}
	if s := ones(10).ADSR(0, 0, 3, 0); slices.Min(s) != 1 {
		t.Errorf("a sustain above 1 is %v, want 1", s)
	}
	d := ones(audio.SampleRate).Decay(100 * ms)
	if math.Abs(float64(d[4800])-math.Exp(-1)) > 1e-6 || d[0] != 1 ||
		math.Abs(float64(d[9600])-math.Exp(-2)) > 1e-6 {
		t.Errorf("decay %v %v %v", d[0], d[4800], d[9600])
	}
	if slices.Max(ones(10).Decay(0)) != 0 {
		t.Error("a zero decay time must silence the buffer")
	}
}

func TestFilterAndLevelHelpers(t *testing.T) {
	t.Parallel()
	step := ones(audio.SampleRate).LowPass(1000)
	want := 1 - math.Exp(-2*math.Pi*1000/audio.SampleRate*4800) // After 100 ms the step has settled.
	if math.Abs(float64(step[4799])-want) > 1e-4 || step[audio.SampleRate-1] < 0.9999 {
		t.Errorf("low-pass step response %v, want %v and then 1", step[4799], want)
	}
	loud := Noise(0, 100*ms)
	quiet := slices.Clone(loud).LowPass(200)
	if energy(quiet) > energy(loud)/20 {
		t.Error("a 200 Hz low-pass left most of the noise")
	}
	for _, hz := range []float64{0, -3, math.NaN()} {
		if slices.Max(ones(50).LowPass(hz)) != 0 {
			t.Errorf("a cutoff of %v passes signal", hz)
		}
	}
	if got := (Buffer{2, -3, 0.5, Buffer{float32(math.NaN())}[0]}).Clamp(); !slices.Equal(
		got,
		Buffer{1, -1, 0.5, 0},
	) {
		t.Errorf("Clamp = %v", got)
	}
	if got := (Buffer{1, -4, 2}).Normalize(0.5); !slices.Equal(got, Buffer{0.125, -0.5, 0.25}) {
		t.Errorf("Normalize = %v", got)
	}
	for _, b := range []Buffer{{}, {0, 0}, {float32(math.Inf(1)), 1}} {
		if got := slices.Clone(b).Normalize(1); !slices.Equal(got, b) {
			t.Errorf("Normalize changed %v to %v", b, got)
		}
	}
	if got := (Buffer{1, 2, 3}).Reverse(); !slices.Equal(got, Buffer{3, 2, 1}) {
		t.Errorf("Reverse = %v", got)
	}
	if got := (Buffer{1, 2}).Gain(-2); !slices.Equal(got, Buffer{-2, -4}) {
		t.Errorf("Gain = %v", got)
	}
}

func energy(b Buffer) float64 {
	var e float64
	for _, v := range b {
		e += float64(v) * float64(v)
	}
	return e
}

func TestResample(t *testing.T) {
	t.Parallel()
	b := Tone(audio.Sine, 440, 100*ms)
	// The counts of the guide's pitch variants: 4,800 samples at four ratios.
	for ratio, want := range map[float64]int{0.8: 5999, 1: 4799, 1.25: 3840, 1.6: 3000} {
		if got := len(b.Resample(ratio)); got != want {
			t.Errorf("ratio %v gives %d samples, want %d", ratio, got, want)
		}
	}
	octave := b.Resample(2)
	for k := range octave {
		if octave[k] != b[2*k] {
			t.Fatalf("ratio 2 sample %d is %v, want %v", k, octave[k], b[2*k])
		}
	}
	if c := crossings(octave); c < 86 || c > 90 { // 88 half cycles in 100 ms at 880 Hz.
		t.Errorf("octave up crosses zero %d times, want about 88", c)
	}
	half := (Buffer{0, 1, 0}).Resample(0.5)
	if !slices.Equal(half, Buffer{0, 0.5, 1, 0.5}) {
		t.Errorf("ratio 0.5 gives %v", half)
	}
	for _, r := range []float64{0, -1, math.NaN()} {
		if b.Resample(r) != nil {
			t.Errorf("ratio %v gave samples", r)
		}
	}
	if (Buffer{1}).Resample(1) != nil || Buffer(nil).Resample(1) != nil {
		t.Error("fewer than two samples gave samples")
	}
	if n := len(ones(1000).Resample(1e-300)); n != MaxFrames {
		t.Errorf("a tiny ratio gave %d samples, want %d", n, MaxFrames)
	}
	if n := len(ones(1000).Resample(math.Inf(1))); n != 0 {
		t.Errorf("an infinite ratio gave %d samples", n)
	}
}

func TestPCMAndCue(t *testing.T) {
	t.Parallel()
	pcm := (Buffer{0, 1, -1, 0.5, 7, -7, float32(math.NaN())}).PCM()
	var got []int16
	for i := 0; i < len(pcm); i += 2 {
		got = append(got, int16(binary.LittleEndian.Uint16(pcm[i:])))
	}
	if !slices.Equal(got, []int16{0, 32767, -32767, 16384, 32767, -32767, 0}) {
		t.Errorf("PCM = %v", got)
	}
	cue, err := Tone(audio.Triangle, 300, 50*ms).ToCue()
	if err != nil || len(cue.PCM()) != 2*2400 {
		t.Fatalf("ToCue: %d bytes, %v", len(cue.PCM()), err)
	}
	wav, err := Tone(audio.Triangle, 300, 50*ms).ToWAV()
	if err != nil {
		t.Fatal(err)
	}
	if back, err := audio.DecodeWAV(
		bytes.NewReader(wav),
	); err != nil ||
		!bytes.Equal(back.PCM(), cue.PCM()) {
		t.Errorf("ToWAV does not decode to ToCue's clip: %v", err)
	}
	if _, err := Buffer(nil).ToCue(); err == nil {
		t.Error("an empty buffer became a cue")
	}
	if _, err := Silence((audio.MaxSoundSeconds + 1) * time.Second).ToWAV(); err == nil {
		t.Error("a four-second buffer became a WAV")
	}
	if _, err := Silence(audio.MaxSoundSeconds * time.Second).ToCue(); err != nil {
		t.Errorf("a three-second buffer: %v", err)
	}
}

func TestTransformsAllocateNothingAndConstructorsOnlyTheOutput(t *testing.T) {
	b := Tone(audio.Sine, 440, 10*ms)
	for name, f := range map[string]func(){
		"Gain":      func() { b.Gain(0.5) },
		"Fade":      func() { b.Fade(ms, ms) },
		"ADSR":      func() { b.ADSR(ms, ms, 0.5, ms) },
		"Decay":     func() { b.Decay(ms) },
		"LowPass":   func() { b.LowPass(500) },
		"Clamp":     func() { b.Clamp() },
		"Normalize": func() { b.Normalize(1) },
		"Reverse":   func() { b.Reverse() },
	} {
		if n := testing.AllocsPerRun(10, f); n != 0 {
			t.Errorf("%s allocates %v times", name, n)
		}
	}
	for name, f := range map[string]func(){
		"Tone":     func() { Tone(audio.Sawtooth, 440, 10*ms) },
		"Sweep":    func() { Sweep(audio.Square, 440, 880, 10*ms) },
		"Noise":    func() { Noise(7, 10*ms) },
		"Resample": func() { b.Resample(1.3) },
		"PCM":      func() { b.PCM() },
		"Mix":      func() { Mix(b, b) },
	} {
		if n := testing.AllocsPerRun(10, f); n != 1 {
			t.Errorf("%s allocates %v times, want 1", name, n)
		}
	}
}

// hash is the FNV-1a hash of the 16-bit samples, which is the form a cue ships in.
func hash(b Buffer) uint64 {
	h := fnv.New64a()
	h.Write(b.PCM())
	return h.Sum64()
}

// whoosh is a cue in the way a game builds one: a low-passed noise that rises and falls under a
// falling tone.
func whoosh() Buffer {
	return Mix(
		Noise(7, 400*ms).LowPass(900).Gain(2).ADSR(80*ms, 120*ms, 0.4, 150*ms),
		Sweep(audio.Sawtooth, 700, 90, 400*ms).Decay(150*ms).Gain(0.3).Fade(2*ms, 30*ms),
	).Clamp()
}

// TestGoldens pins the samples of the whole package, as FNV-1a hashes of the 16-bit output. The
// values are the same natively, under WebAssembly, and on linux/amd64: the package computes with
// operations that IEEE 754 defines exactly, see the package documentation. Each of them is
// shown to fail when its function changes, for instance when float64() is removed from sine.
func TestGoldens(t *testing.T) {
	t.Parallel()
	rise := Concat(Tone(audio.Sine, 440, 20*ms), Silence(5*ms), Tone(audio.Triangle, 660, 20*ms))
	for _, tc := range []struct {
		name string
		b    Buffer
		want uint64
	}{
		{"sine", Tone(audio.Sine, 440, 50*ms), 0x26731f8f5aea4172},
		{"square", Tone(audio.Square, 523.25, 50*ms), 0x8c8d4a975519ed15},
		{"triangle", Tone(audio.Triangle, 330, 50*ms), 0x4426a76cf213b86e},
		{"sawtooth", Tone(audio.Sawtooth, 1500, 50*ms), 0x55ec20d24386f632},
		{"noise", Noise(123, 50*ms), 0x11a0a66711f0fc73},
		{"sweep", Sweep(audio.Sine, 900, 100, 80*ms), 0x88dbdc2f505c86a1},
		{"concat", rise, 0x157dd37c71b43881},
		{"adsr", Tone(audio.Square, 220, 100*ms).ADSR(10*ms, 20*ms, 0.6, 30*ms), 0x6932e627a4360a06},
		{"decay", Tone(audio.Sine, 880, 100*ms).Decay(25 * ms), 0xce2716910a890dd6},
		{"lowpass", Noise(0, 50*ms).LowPass(1234), 0x945fc609c60a0050},
		{"resample", rise.Resample(1.2599210498948732), 0x6b43a71f391a2bf9},
		{"normalize", Mix(Tone(audio.Sine, 300, 10*ms), Tone(audio.Square, 450, 10*ms)).Normalize(0.8), 0xd9aad06f50050369},
		{"reverse", Tone(audio.Sawtooth, 200, 10*ms).Fade(ms, 2*ms).Reverse(), 0x48e9042b13743520},
		{"whoosh", whoosh(), 0x67422f6e0005d6b6},
	} {
		if got := hash(tc.b); got != tc.want {
			t.Errorf("%s: hash %#x, want %#x", tc.name, got, tc.want)
		}
	}
}

func TestOnePlatformGivesOneNote(t *testing.T) {
	t.Parallel()
	if !slices.Equal(whoosh(), whoosh()) {
		t.Fatal("the same calls gave different samples")
	}
}

// TestScalarKernelsAreBitIdentical hashes the exact float64 results of sine and expNeg, before any
// rounding to float32 or 16 bits could hide a difference. A compiler that fuses a×b+c, as the
// arm64 one does, changes these bits unless the product is converted, as mathx.go does.
func TestScalarKernelsAreBitIdentical(t *testing.T) {
	t.Parallel()
	h := fnv.New64a()
	for i := range 4096 {
		f := float64(i) / 4096
		for _, v := range []float64{sine(f), expNeg(-f * 30), expNeg(-f * f * 5e-4)} {
			h.Write(binary.LittleEndian.AppendUint64(nil, math.Float64bits(v)))
		}
	}
	if got, want := h.Sum64(), uint64(0xcd606d0c51026bb5); got != want {
		t.Errorf("hash %#x, want %#x", got, want)
	}
}
