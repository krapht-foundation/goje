package audio

import "testing"

func TestAmbienceFadesInAndOutAndStops(t *testing.T) {
	t.Parallel()
	track := Clip{pcm: samples(16384)}
	var m Mixer
	m.PlayAmbience(track, 1, 1)
	for k, v := range renderLeft(t, &m, fadeFrame+2) {
		if want := 0.5 * float32(min(k, fadeFrame)) / fadeFrame; !near(v, want) {
			t.Fatalf("fade in frame %d is %v, want %v", k, v, want)
		}
	}
	m.SetAmbienceGain(0.5, 0)
	if got := renderLeft(t, &m, 1); !near(got[0], 0.25) {
		t.Fatalf("gain 0.5 rendered %v, want 0.25", got[0])
	}
	m.StopAmbience(1)
	m.SetAmbienceGain(1, 0) // Ignored while stopping.
	stop := renderLeft(t, &m, fadeFrame+2)
	if !near(stop[0], 0.25) || stop[fadeFrame] != 0 || stop[fadeFrame+1] != 0 ||
		m.ambience.cur.pcm != nil {
		t.Fatalf("stop rendered %v ... %v", stop[0], stop[fadeFrame:])
	}
	m.PlayAmbience(Clip{}, 1, 0)
	if m.ambience.cur.pcm != nil {
		t.Fatal("a zero clip started")
	}
}

func TestAmbienceCrossfadesAndSameTrackOnlyMovesGain(t *testing.T) {
	t.Parallel()
	day, night := Clip{pcm: samples(16384)}, Clip{pcm: samples(-16384)}
	var m Mixer
	m.PlayAmbience(day, 1, 0)
	m.PlayAmbience(day, 0.5, 0) // The playing track: gain only, no restart.
	if got := renderLeft(t, &m, 1); !near(got[0], 0.25) {
		t.Fatalf("same track rendered %v, want 0.25", got[0])
	}
	m.PlayAmbience(night, 1, 2)
	// Both tracks play at once: day falls from 0.25 to 0 as night rises from 0 to -0.5.
	for k, v := range renderLeft(t, &m, 3*fadeFrame) {
		f := min(
			float32(k),
			2*fadeFrame,
		) / (2 * fadeFrame) // A frame is summed before its ramps advance.
		want := 0.25*(1-f) - 0.5*f
		if !near(v, want) {
			t.Fatalf("crossfade frame %d is %v, want %v", k, v, want)
		}
	}
	if m.ambience.old.pcm != nil {
		t.Fatal("the faded out track was not released")
	}
	// A third track while night is rising cuts the fading one and fades night out.
	m.PlayAmbience(day, 1, 2)
	m.PlayAmbience(night, 1, 0)
	m.PlayAmbience(day, 1, 0)
	if got := renderLeft(t, &m, 1); !near(got[0], 0.5) || m.ambience.old.pcm != nil {
		t.Fatalf("a replacement with no fade rendered %v", got[0])
	}
}

func TestAmbienceSameTrackKeepsItsPosition(t *testing.T) {
	t.Parallel()
	track := Clip{pcm: samples(16384, 8192)}
	var m Mixer
	m.PlayAmbience(track, 1, 0)
	renderLeft(t, &m, 1)
	m.PlayAmbience(track, 1, 0)
	if got := renderLeft(t, &m, 1); !near(got[0], 0.25) {
		t.Fatalf("the playing track restarted: %v, want 0.25", got[0])
	}
}

func TestAmbienceIsNotDuckedAndMixesWithMusic(t *testing.T) {
	t.Parallel()
	var m Mixer
	m.PlayMusic(Clip{pcm: samples(8192)}, 1, 0)
	m.PlayAmbience(Clip{pcm: samples(16384)}, 1, 0)
	m.SetDucking(0, 0, 1000)
	m.StartDucking(Clip{pcm: samples(0, 0, 0, 0)}, 1, 0)
	got := renderLeft(t, &m, 2)
	// The ducked music falls to nothing at once, and the ambience stays at 0.5.
	if !near(got[0], 0.5) || !near(got[1], 0.5) {
		t.Fatalf("ducked music with ambience rendered %v, want 0.5", got)
	}
	m.Reset()
	if got := renderLeft(t, &m, 1); !near(got[0], 0.5+0.25*(1-m.duck.depth)) {
		t.Fatalf("Reset stopped a loop: %v", got[0])
	}
}

func TestIdleAmbienceDoesNotChangeMusicOutput(t *testing.T) {
	t.Parallel()
	play := func(ambient bool) []float32 {
		var m Mixer
		m.PlayMusic(Clip{pcm: samples(1000, -2000, 3000)}, 0.7, 2)
		if ambient {
			m.PlayAmbience(Clip{pcm: samples(5)}, 1, 0)
			m.StopAmbience(0)
		}
		dst := make([]float32, 4*fadeFrame)
		m.Render(dst)
		return dst
	}
	a, b := play(false), play(true)
	for i := range a {
		if a[i] != b[i] {
			t.Fatalf("sample %d differs: %v and %v", i, a[i], b[i])
		}
	}
}

func TestAmbienceDoesNotAllocate(t *testing.T) {
	a, b := Clip{pcm: samples(1, 2, 3)}, Clip{pcm: samples(-4, 5)}
	var m Mixer
	dst := make([]float32, 2*fadeFrame)
	if allocs := testing.AllocsPerRun(100, func() {
		m.PlayAmbience(a, 1, 1)
		m.Render(dst)
		m.PlayAmbience(b, 0.5, 1)
		m.SetAmbienceGain(0.7, 0)
		m.Render(dst)
		m.Render(dst)
		m.StopAmbience(1)
		m.Render(dst)
	}); allocs != 0 {
		t.Fatalf("ambience allocated %v times per run", allocs)
	}
}
