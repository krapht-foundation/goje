package synth

import (
	"encoding/binary"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/krapht-foundation/goje/audio"
)

func TestMelodyParsesNotesRestsAndLengths(t *testing.T) {
	t.Parallel()
	s, err := Melody(audio.Square, 80, "  C4:2 E4:2\tG4 -:2\nC5:4 ")
	if err != nil {
		t.Fatal(err)
	}
	want := []SeqNote{{60, 2}, {64, 2}, {67, 1}, {Rest, 2}, {72, 4}}
	if !slices.Equal(s.Notes, want) || s.Wave != audio.Square || s.Level != 80 {
		t.Errorf("Melody = %+v", s)
	}
	if empty, err := Melody(audio.Sine, 0, " "); err != nil || len(empty.Notes) != 0 {
		t.Errorf("a blank text gave %+v, %v", empty, err)
	}
	for _, spec := range []string{
		"C4:0", "C4:-1", "C4:x", "C4:", "C4:01", "C4:+1", ":2", "-:0", "H4", "C4:1:2", "C4,E4",
		"C4:1025", "r", "R:2", "--", "-4", strings.Repeat("C4:1000 ", 2), strings.Repeat("-", MaxSpec+1),
	} {
		if s, err := Melody(audio.Sine, 100, spec); err == nil {
			t.Errorf("Melody(%.20q) = %+v, want an error", spec, s)
		}
	}
	if _, err := Melody(audio.Sine, 100, strings.Repeat("C4 ", audio.MaxSteps)); err != nil {
		t.Errorf("a melody of exactly %d steps: %v", audio.MaxSteps, err)
	}
	if _, err := Melody(audio.Sine, 100, strings.Repeat("C4 ", audio.MaxSteps+1)); err == nil {
		t.Error("a melody of one step too many was accepted")
	}
}

func TestToScoreLaysSequencesOntoChannels(t *testing.T) {
	t.Parallel()
	lead, _ := Melody(audio.Square, 60, "A4:2 -:2 C5")
	bass, _ := Melody(audio.Triangle, 0, "A2:8")
	score, err := ToScore(120, lead, bass)
	if err != nil {
		t.Fatal(err)
	}
	want := audio.Score{Version: audio.ScoreVersion, Tempo: 120, Steps: 8, Channels: []audio.Channel{
		{Waveform: audio.Square, Notes: []audio.Note{
			{Step: 0, Pitch: 69, Length: 2, Level: 60}, {Step: 4, Pitch: 72, Length: 1, Level: 60},
		}},
		{Waveform: audio.Triangle, Notes: []audio.Note{{Step: 0, Pitch: 45, Length: 8, Level: 100}}},
	}}
	if !slices.EqualFunc(score.Channels, want.Channels, func(a, b audio.Channel) bool {
		return a.Waveform == b.Waveform && slices.Equal(a.Notes, b.Notes)
	}) || score.Steps != 8 || score.Tempo != 120 || score.Version != 1 {
		t.Errorf("ToScore = %+v", score)
	}
	if _, err := audio.EncodeScore(score); err != nil {
		t.Errorf("the score does not encode: %v", err)
	}
	for name, seqs := range map[string][]Seq{
		"no sequence":      nil,
		"five channels":    {lead, lead, lead, lead, lead},
		"a pitch too low":  {{Wave: audio.Sine, Notes: []SeqNote{{audio.MinPitch - 1, 1}}}},
		"a pitch too high": {{Wave: audio.Sine, Notes: []SeqNote{{audio.MaxPitch + 1, 1}}}},
		"a level too high": {{Wave: audio.Sine, Level: 101, Notes: []SeqNote{{60, 1}}}},
		"a negative level": {{Wave: audio.Sine, Level: -1, Notes: []SeqNote{{60, 1}}}},
		"an empty note":    {{Wave: audio.Sine, Notes: []SeqNote{{60, 0}}}},
		"wrapping rests": {{Wave: audio.Sine, Notes: []SeqNote{
			{Rest, 1 << 62}, {Rest, 1 << 62}, {Rest, 1 << 62}, {Rest, 1 << 62}, {60, 1},
		}}},
		"too many steps":    {{Wave: audio.Sine, Notes: []SeqNote{{60, audio.MaxSteps}, {60, 1}}}},
		"an unknown shape":  {{Wave: "saw", Notes: []SeqNote{{60, 1}}}},
		"only rests, empty": {{Wave: audio.Sine}},
	} {
		if s, err := ToScore(120, seqs...); err == nil {
			t.Errorf("%s: ToScore = %+v, want an error", name, s)
		}
	}
	if _, err := ToScore(39, lead); err == nil {
		t.Error("a tempo of 39 was accepted")
	}
	if _, err := ToScore(301, lead); err == nil {
		t.Error("a tempo of 301 was accepted")
	}
}

// Render must give what RenderScore gives for the same sequence, up to the rounding of the sine
// and of the pitch, which is below one step of 16 bits, and exactly for the length, so that a
// game may switch between the two.
func TestRenderMatchesRenderScore(t *testing.T) {
	t.Parallel()
	for _, wave := range []audio.Waveform{audio.Sine, audio.Square, audio.Triangle, audio.Noise} {
		s, err := Melody(wave, 70, "A4:2 -:1 C5:3 E5:1 -:1")
		if err != nil {
			t.Fatal(err)
		}
		got, err := s.Render(150)
		if err != nil {
			t.Fatal(err)
		}
		score, _ := ToScore(150, s)
		clip, err := audio.RenderScore(score)
		if err != nil {
			t.Fatal(err)
		}
		pcm, ref := got.PCM(), clip.PCM()
		if len(pcm) != len(ref) || len(got) != 8*(audio.SampleRate*15/150) {
			t.Fatalf("%s: %d bytes, %d in the score", wave, len(pcm), len(ref))
		}
		// A phase that differs by a billionth moves a square's edge by a sample at most, so
		// count the samples that differ more than one step instead of comparing them all.
		bad := 0
		for i := 0; i < len(pcm); i += 2 {
			a := int16(binary.LittleEndian.Uint16(pcm[i:]))
			b := int16(binary.LittleEndian.Uint16(ref[i:]))
			if a-b < -1 || a-b > 1 {
				bad++
			}
		}
		if bad > 3 {
			t.Errorf("%s: %d samples differ from RenderScore by more than one step", wave, bad)
		}
		t.Logf("%s: %d samples differ by more than one step", wave, bad)
	}
}

func TestRenderRestsAreSilentAndSawtoothWorks(t *testing.T) {
	t.Parallel()
	s, _ := Melody(audio.Sawtooth, 100, "-:2 C3:2")
	b, err := s.Render(120)
	if err != nil {
		t.Fatal(err)
	}
	step := audio.SampleRate * 15 / 120
	if len(b) != 4*step || slices.Max(b[:2*step]) != 0 || slices.Min(b[:2*step]) != 0 {
		t.Fatalf("length %d, rest peak %v", len(b), slices.Max(b[:2*step]))
	}
	if peak := slices.Max(b[2*step:]); peak < 0.2 || peak > 0.25 {
		t.Errorf("a full-level note peaks at %v, want almost a quarter", peak)
	}
	if _, err := (Seq{Wave: audio.Sine, Notes: []SeqNote{{200, 1}}}).Render(120); err == nil {
		t.Error("Render accepted a pitch the score refuses")
	}
}

func FuzzMelody(f *testing.F) {
	for _, s := range []string{"C4:2 E4", "-:3", "C4:1025", "x", "", "C4:99999999999999999999"} {
		f.Add(s, 120)
	}
	f.Fuzz(func(t *testing.T, spec string, tempo int) {
		s, err := Melody(audio.Triangle, 50, spec)
		if err != nil {
			return
		}
		total := 0
		for _, n := range s.Notes {
			if n.Steps < 1 || n.Pitch < 0 || n.Pitch > MaxPitch {
				t.Fatalf("Melody(%q) made %+v", spec, n)
			}
			total += n.Steps
		}
		if total > audio.MaxSteps {
			t.Fatalf("Melody(%q) has %d steps", spec, total)
		}
		if b, err := s.Render(tempo); err == nil && (len(b) > MaxFrames || len(b) == 0) {
			t.Fatalf("Render gave %d samples", len(b))
		}
	})
}

func FuzzBuffers(f *testing.F) {
	f.Add(440.0, 880.0, int64(1e8), 1.5, uint32(1))
	f.Add(-1.0, 1e300, int64(-1), 0.0, uint32(0))
	f.Fuzz(func(t *testing.T, from, to float64, ns int64, ratio float64, seed uint32) {
		// Keep the work small: the limits are tested by the unit tests, these are for panics.
		d := time.Duration(min(max(ns, -1), int64(50*time.Millisecond)))
		b := Sweep(audio.Sawtooth, from, to, d)
		b = Mix(b, Noise(seed, d), Tone(audio.Triangle, from, d))
		b.Fade(d/3, d/5).ADSR(d/7, d/9, 0.5, d/11).Decay(d / 4).LowPass(from).Clamp().Normalize(1)
		if r := b.Resample(ratio); len(r) > MaxFrames {
			t.Fatalf("Resample gave %d samples", len(r))
		}
		if len(b.PCM()) != 2*len(b) {
			t.Fatal("PCM has the wrong length")
		}
	})
}
