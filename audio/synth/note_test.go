package synth

import (
	"math"
	"strconv"
	"strings"
	"testing"
)

func TestPitchReadsNoteNames(t *testing.T) {
	t.Parallel()
	for name, want := range map[string]int{
		"C4": 60, "A4": 69, "c4": 60, "a4": 69, "C-1": 0, "G9": 127, "C1": 24, "C8": 108,
		"C#4": 61, "Db4": 61, "Bb3": 58, "b3": 59, "E#4": 65, "Cb4": 59, "B#3": 60, "F#-1": 6,
	} {
		if got, err := Pitch(name); err != nil || got != want {
			t.Errorf("Pitch(%q) = %d, %v, want %d", name, got, err, want)
		}
	}
	for _, name := range []string{
		"", "H4", "C", "C#", "C+4", "C04", "C-0", "C 4", "C4 ", "C4x", "Cb-1", "G#9", "C10",
		"A99999999999999999999", "#4", "-1", "Cbb4", "C##4",
	} {
		if got, err := Pitch(name); err == nil {
			t.Errorf("Pitch(%q) = %d, want an error", name, got)
		}
	}
}

func TestHzIsEqualTemperedAndExactAtAs(t *testing.T) {
	t.Parallel()
	for pitch, want := range map[int]float64{69: 440, 81: 880, 57: 220, 45: 110, 93: 1760, 9: 13.75} {
		if got := Hz(pitch); got != want {
			t.Errorf("Hz(%d) = %v, want exactly %v", pitch, got, want)
		}
	}
	for pitch := 0; pitch <= MaxPitch; pitch++ {
		want := 440 * math.Exp2(float64(pitch-69)/12)
		if got := Hz(pitch); math.Abs(got-want) > 1e-12*want {
			t.Errorf("Hz(%d) = %v, want %v", pitch, got, want)
		}
	}
	if Hz(-5) != Hz(0) || Hz(500) != Hz(MaxPitch) {
		t.Error("Hz does not clamp")
	}
	if got, err := Note("C4"); err != nil || math.Abs(got-261.6255653005986) > 1e-9 {
		t.Errorf("Note(C4) = %v, %v", got, err)
	}
	if _, err := Note("nope"); err == nil {
		t.Error("Note accepted nope")
	}
}

func FuzzPitch(f *testing.F) {
	for _, s := range []string{"C4", "Bb-1", "G9", "", "C+4", "A99999999999999999999", "f#3"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, name string) {
		pitch, err := Pitch(name)
		if err != nil {
			return
		}
		if pitch < 0 || pitch > MaxPitch || !(Hz(pitch) > 0) {
			t.Fatalf("Pitch(%q) = %d", name, pitch)
		}
		// A name that parses is in the canonical shape: a letter, an optional accidental, and
		// the octave as strconv writes it.
		rest := strings.TrimLeft(name[1:], "#b")
		if _, err := strconv.Atoi(rest); err != nil || len(name)-len(rest) > 2 {
			t.Fatalf("Pitch(%q) accepted a malformed name", name)
		}
	})
}
