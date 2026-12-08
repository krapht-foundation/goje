package synth

import (
	"errors"
	"fmt"
	"math"
	"strconv"
)

// Rest is the pitch of a SeqNote that makes no sound.
const Rest = 0

// MaxPitch is the highest MIDI note number, G9.
const MaxPitch = 127

// semitone[r] is 2^(r/12), the equal-tempered ratio of r semitones, to more digits than a float64
// holds. A table of constants, and an exact scaling by a power of two, give a frequency that is
// the same on every platform; math.Exp2 does not promise that.
var semitone = [12]float64{
	1.000000000000000000000000000000,
	1.059463094359295264561825294946,
	1.122462048309372981433533049679,
	1.189207115002721066717499970560,
	1.259921049894873164767210607278,
	1.334839854170034364830831881184,
	1.414213562373095048801688724210,
	1.498307076876681498799280732030,
	1.587401051968199474751705639272,
	1.681792830507429086062250952466,
	1.781797436280678609480452411181,
	1.887748625363386993283826313335,
}

// Hz returns the frequency of a MIDI note number in equal temperament: 69 is A4 at 440 Hz, 60 is
// middle C. A number outside [0, MaxPitch] is clamped.
func Hz(pitch int) float64 {
	n := min(max(pitch, 0), MaxPitch) - 69
	octave := n / 12
	if n%12 < 0 {
		octave--
	}
	return math.Ldexp(440*semitone[n-12*octave], octave)
}

// Pitch returns the MIDI note number of a note name in scientific pitch notation: a letter A to G
// in either case, an optional sharp (#) or flat (b), and an octave, so that C4 is middle C (60)
// and A4 is 69. Octaves run from -1 (C-1 is 0) up to the highest name, G9 (127).
func Pitch(name string) (int, error) {
	if name == "" {
		return 0, errors.New("note name is empty")
	}
	// The semitones above C of A to G.
	semis := [7]int{9, 11, 0, 2, 4, 5, 7}
	letter := name[0] &^ 0x20 // Upper case.
	if letter < 'A' || letter > 'G' {
		return 0, fmt.Errorf("note %q: want a letter from A to G first", name)
	}
	semi, rest := semis[letter-'A'], name[1:]
	if rest != "" && rest[0] == '#' {
		semi, rest = semi+1, rest[1:]
	} else if rest != "" && rest[0] == 'b' {
		semi, rest = semi-1, rest[1:]
	}
	octave, err := strconv.Atoi(rest)
	// Atoi also takes a plus sign and leading zeros; a name has the octave as Itoa writes it.
	if err != nil || strconv.Itoa(octave) != rest {
		return 0, fmt.Errorf("note %q: want an octave from -1 to 9 after the letter", name)
	}
	if pitch := 12*(octave+1) + semi; pitch >= 0 && pitch <= MaxPitch {
		return pitch, nil
	}
	return 0, fmt.Errorf("note %q is outside C-1 to G9", name)
}

// Note returns the frequency in hertz of a note name, as Pitch reads it: Note("A4") is 440.
func Note(name string) (float64, error) {
	pitch, err := Pitch(name)
	if err != nil {
		return 0, err
	}
	return Hz(pitch), nil
}
