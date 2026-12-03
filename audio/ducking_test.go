package audio

import (
	"math"
	"testing"
)

// silentCue is n frames of silence, so a marked cue ducks the music without
// adding to the mix.
func silentCue(n int) Clip { return Clip{pcm: make([]byte, 2*n)} }

// hum is a music track of the constant 0.5, so a rendered sample is the music
// gain times the ducking gain over 2.
func hum() Clip { return Clip{pcm: samples(16384)} }

func wantFrames(t *testing.T, got []float32, want func(k int) float32) {
	t.Helper()
	for k, v := range got {
		if w := want(k); math.Abs(float64(v-w)) > 2e-5 {
			t.Fatalf("frame %d is %v, want %v", k, v, w)
		}
	}
}

func TestDuckingAttackHoldAndRelease(t *testing.T) {
	t.Parallel()
	const attack, release, hold = 1 * fadeFrame, 2 * fadeFrame, 100
	var m Mixer
	m.PlayMusic(hum(), 1, 0)
	m.SetDucking(0.25, 1, 2)
	m.StartDucking(silentCue(hold), 1, 0)
	got := renderLeft(t, &m, hold+release+10)
	wantFrames(t, got, func(k int) float32 {
		d := float32(1)
		switch {
		case k < attack:
			d = 1 - 0.75*float32(k+1)/attack
		case k < hold:
			d = 0.25
		case k < hold+release:
			d = 0.25 + 0.75*float32(k-hold+1)/release
		}
		return 0.5 * d
	})
}

func TestDuckingAmountZeroAndOne(t *testing.T) {
	t.Parallel()
	var m Mixer
	m.PlayMusic(hum(), 1, 0)
	m.SetDucking(0, 0, 0)
	m.StartDucking(silentCue(4), 1, 0)
	got := renderLeft(t, &m, 6)
	wantFrames(t, got, func(k int) float32 { return map[bool]float32{true: 0, false: 0.5}[k < 4] })

	m.SetDucking(1, 10, 10)
	m.StartDucking(silentCue(4), 1, 0)
	wantFrames(t, renderLeft(t, &m, 6), func(int) float32 { return 0.5 })

	m.SetDucking(float32(math.NaN()), 10, 10)
	m.StartDucking(silentCue(4), 1, 0)
	wantFrames(t, renderLeft(t, &m, 6), func(int) float32 { return 0.5 })
}

func TestDuckingTimeZeroMovesInOneFrame(t *testing.T) {
	t.Parallel()
	var m Mixer
	m.PlayMusic(hum(), 1, 0)
	m.SetDucking(0.5, 0, 0)
	m.StartDucking(silentCue(3), 1, 0)
	wantFrames(
		t,
		renderLeft(t, &m, 5),
		func(k int) float32 { return map[bool]float32{true: 0.25, false: 0.5}[k < 3] },
	)
}

func TestDuckingSecondCueDuringReleaseExtendsDip(t *testing.T) {
	t.Parallel()
	var m Mixer
	m.PlayMusic(hum(), 1, 0)
	m.SetDucking(0.5, 0, 10) // Releases 0.5 over 480 frames: 1/960 a frame.
	m.StartDucking(silentCue(10), 1, 0)
	renderLeft(t, &m, 10+96) // The release is 96 frames in: d is 0.5 + 96/960.
	m.StartDucking(silentCue(5), 1, 0)
	wantFrames(t, renderLeft(t, &m, 8), func(k int) float32 {
		if k < 5 {
			return 0.25 // The attack is instant.
		}
		return 0.5 * (0.5 + float32(k-4)/960)
	})
}

func TestDuckingEndsWithVoiceReplacementAndReset(t *testing.T) {
	t.Parallel()
	var m Mixer
	m.PlayMusic(hum(), 1, 0)
	m.SetDucking(0.5, 0, 0)
	m.StartDucking(silentCue(100), 1, 0)
	for range MaxVoices {
		m.Start(silentCue(100), 1, 0) // The 17th voice replaces the marked one.
	}
	wantFrames(t, renderLeft(t, &m, 4), func(int) float32 { return 0.5 })

	m.StartDucking(silentCue(100), 1, 0)
	m.Reset()
	wantFrames(t, renderLeft(t, &m, 4), func(int) float32 { return 0.5 })
}

func TestDuckingStepsWithoutMusic(t *testing.T) {
	t.Parallel()
	var m Mixer
	m.SetDucking(0.5, 0, 0)
	m.StartDucking(silentCue(10), 1, 0)
	renderLeft(t, &m, 5)
	m.PlayMusic(hum(), 1, 0)
	wantFrames(
		t,
		renderLeft(t, &m, 8),
		func(k int) float32 { return map[bool]float32{true: 0.25, false: 0.5}[k < 5] },
	)
}

func TestDuckingMultipliesMusicFades(t *testing.T) {
	t.Parallel()
	var m Mixer
	m.SetDucking(0.5, 0, 0)
	m.StartDucking(silentCue(10*fadeFrame), 1, 0)
	m.PlayMusic(hum(), 1, 1)
	got := renderLeft(t, &m, fadeFrame+2)
	wantFrames(
		t,
		got,
		func(k int) float32 { return 0.25 * float32(min(k, fadeFrame)) / fadeFrame },
	)
}

// TestDuckingIdleMatchesPlainMixer pins the music voice to the arithmetic it had
// before ducking: a sample is the PCM value times the gain, with the gain
// ramped by the same recurrence.
func TestDuckingIdleMatchesPlainMixer(t *testing.T) {
	t.Parallel()
	track := Clip{pcm: samples(100, -2000, 30000, 7, -32768)}
	for _, rule := range []bool{false, true} {
		var m Mixer
		if rule {
			m.SetDucking(1, 5, 5)
			m.StartDucking(silentCue(50), 1, 0)
		}
		m.PlayMusic(track, 0.8, 1)
		got := renderLeft(t, &m, 2*fadeFrame)
		gain, ramp, pcm := float32(0), fadeFrame, []int16{100, -2000, 30000, 7, -32768}
		for k, v := range got {
			want := float32(pcm[k%len(pcm)]) / 32768 * gain
			if v != max(-1, min(1, want)) {
				t.Fatalf("rule %v frame %d is %v, want %v", rule, k, v, want)
			}
			if ramp > 0 {
				gain += (0.8 - gain) / float32(ramp)
				ramp--
			}
		}
	}
}

func TestDuckingAllocatesNothing(t *testing.T) {
	var m Mixer
	m.PlayMusic(hum(), 1, 0)
	cue := silentCue(64)
	dst := make([]float32, 128)
	if allocs := testing.AllocsPerRun(100, func() {
		m.SetDucking(0.3, 2, 2)
		m.StartDucking(cue, 1, 0)
		m.Render(dst)
	}); allocs != 0 {
		t.Fatalf("ducking allocated %v times per run", allocs)
	}
}

func TestDuckingLastsAsLongAsLongestMarkedVoice(t *testing.T) {
	t.Parallel()
	var m Mixer
	m.PlayMusic(hum(), 1, 0)
	m.SetDucking(0.5, 0, 0)
	m.StartDucking(silentCue(3), 1, 0)
	m.StartDucking(silentCue(7), 1, 0)
	m.Start(silentCue(20), 1, 0) // An unmarked voice does not extend the dip.
	wantFrames(
		t,
		renderLeft(t, &m, 9),
		func(k int) float32 { return map[bool]float32{true: 0.25, false: 0.5}[k < 7] },
	)
}
