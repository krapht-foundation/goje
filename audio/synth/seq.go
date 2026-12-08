package synth

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/krapht-foundation/goje/audio"
)

// SeqNote is one sound of a melody: a MIDI Pitch, or Rest, held for Steps sixteenth notes.
type SeqNote struct {
	Pitch int
	Steps int
}

// Seq is a monophonic melody on one waveform: its notes follow one another with no overlap, as
// the notes of an audio.Channel do. It renders to samples with Render or, with others, to a
// score with ToScore, and both read it the same way.
type Seq struct {
	Wave audio.Waveform
	// Level is the loudness from 1 to 100 percent of a score channel's amplitude, a quarter of
	// full scale; 0 means 100.
	Level int
	Notes []SeqNote
}

// MaxSpec bounds the text Melody reads, in bytes, so that a hostile string cannot allocate much.
const MaxSpec = audio.MaxScoreBytes

// Melody returns a Seq from a text of notes separated by white space. A note is a name as Pitch
// reads it, or - for a rest, followed by :N for N sixteenth notes, 1 when left out, so that
// "C4:2 E4:2 G4 -:2 C5:4" is two eighth notes, a sixteenth, an eighth rest, and a quarter note.
// The text is at most MaxSpec bytes and its notes at most audio.MaxSteps steps long in all. A
// bad token is an error that names it.
func Melody(wave audio.Waveform, level int, spec string) (Seq, error) {
	if len(spec) > MaxSpec {
		return Seq{}, fmt.Errorf("melody: text exceeds %d bytes", MaxSpec)
	}
	s := Seq{Wave: wave, Level: level}
	total := 0
	for tok := range strings.FieldsSeq(spec) {
		name, length, hasLength := strings.Cut(tok, ":")
		steps := 1
		if hasLength {
			n, err := strconv.Atoi(length)
			if err != nil || strconv.Itoa(n) != length || n < 1 {
				return Seq{}, fmt.Errorf("melody: %q: want a length of 1 step or more after the colon", tok)
			}
			steps = n
		}
		if total += steps; total > audio.MaxSteps {
			return Seq{}, fmt.Errorf("melody: more than %d steps", audio.MaxSteps)
		}
		pitch := Rest
		if name != "-" {
			var err error
			if pitch, err = Pitch(name); err != nil {
				return Seq{}, fmt.Errorf("melody: %w", err)
			}
		}
		s.Notes = append(s.Notes, SeqNote{Pitch: pitch, Steps: steps})
	}
	return s, nil
}

// length is the number of steps from the first note to the end of the last; it assumes valid notes.
func (s Seq) length() int {
	n := 0
	for _, note := range s.Notes {
		n += note.Steps
	}
	return n
}

func (s Seq) level() int {
	if s.Level == 0 {
		return audio.MaxLevel
	}
	return s.Level
}

// ToScore returns a looping score of the sequences, one channel each, at tempo beats per minute.
// The loop is as long as the longest sequence, and a shorter one rests for the remainder. A rest
// is a gap between the notes of the channel. The score is checked with audio.Score.Validate, so a
// tempo, a pitch outside audio.MinPitch to audio.MaxPitch, a level, a length, or a count of
// channels that a score does not take is an error that names it.
//
// The score is rendered by audio.RenderScore, whose sine and pitch use math.Sin and math.Exp2.
// Their rounding is the platform's, so a score's samples are the same in one build, and agree
// across platforms but for the last bit of a sample, where a Seq's Render is bit-identical.
func ToScore(tempo int, seqs ...Seq) (audio.Score, error) {
	score := audio.Score{Version: audio.ScoreVersion, Tempo: tempo}
	for _, s := range seqs {
		ch := audio.Channel{Waveform: s.Wave}
		step := 0
		for i, note := range s.Notes {
			if note.Steps < 1 || note.Steps > audio.MaxSteps {
				return audio.Score{}, fmt.Errorf(
					"sequence note %d: length must be 1-%d steps", i, audio.MaxSteps)
			}
			if note.Pitch != Rest {
				ch.Notes = append(ch.Notes, audio.Note{
					Step: step, Pitch: note.Pitch, Length: note.Steps, Level: s.level(),
				})
			}
			step += note.Steps
		}
		score.Steps = max(score.Steps, step)
		score.Channels = append(score.Channels, ch)
	}
	if err := score.Validate(); err != nil {
		return audio.Score{}, fmt.Errorf("sequence: %w", err)
	}
	return score, nil
}

// Render returns the sequence at tempo beats per minute as samples, with the loudness and the
// envelope of a score channel, a 5 ms rise and a 20 ms fall in each note, but through this
// package's tones, so the samples are bit-identical on every platform. It accepts what ToScore
// accepts for one channel. The length is the sequence's steps of floor(48000 × 15 / tempo)
// samples each, like a score's.
func (s Seq) Render(tempo int) (Buffer, error) {
	if _, err := ToScore(tempo, s); err != nil {
		return nil, err
	}
	step := audio.SampleRate * 15 / tempo
	out := make(Buffer, s.length()*step)
	amp := float32(0.25) * float32(s.level()) / audio.MaxLevel
	at := 0
	for _, note := range s.Notes {
		n := note.Steps * step
		if note.Pitch != Rest {
			part := out[at*step : at*step+n]
			fill(part, s.Wave, Hz(note.Pitch), Hz(note.Pitch))
			part.Fade(5*time.Millisecond, 20*time.Millisecond).Gain(amp)
		}
		at += note.Steps
	}
	return out, nil
}
