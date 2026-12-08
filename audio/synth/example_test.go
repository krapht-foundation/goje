package synth_test

import (
	"fmt"
	"log"
	"time"

	"github.com/krapht-foundation/goje/audio"
	"github.com/krapht-foundation/goje/audio/synth"
)

// A cue is a few parts built, mixed, and shaped: a falling square blip over a short puff of noise.
func Example() {
	blip := synth.Sweep(audio.Square, 880, 200, 120*time.Millisecond).
		Decay(40 * time.Millisecond).Gain(0.4)
	puff := synth.Noise(7, 60*time.Millisecond).LowPass(2000).Gain(0.5).Fade(0, 40*time.Millisecond)
	cue, err := synth.Mix(blip, puff).Fade(time.Millisecond, 10*time.Millisecond).ToCue()
	if err != nil {
		log.Fatal(err)
	}
	// A game passes cue in platform.Config.Sounds.
	fmt.Println(len(cue.PCM())/2, "samples")
	// Output: 5760 samples
}

// A cue has no playback rate, so a game that wants a whoosh to follow a speed makes a few pitched
// copies at startup and picks the nearest one when it plays the cue.
func Example_pitchVariants() {
	whoosh := synth.Noise(1, 100*time.Millisecond).
		LowPass(1500).
		Fade(20*time.Millisecond, 40*time.Millisecond)
	ratios := []float64{0.8, 1, 1.25, 1.6}
	cues := make(
		[]audio.Clip,
		0,
		len(ratios),
	) // Cue 0 is the slowest copy, and the last one the fastest.
	for _, ratio := range ratios {
		variant, err := whoosh.Resample(ratio).ToCue()
		if err != nil {
			log.Fatal(err)
		}
		cues = append(cues, variant)
	}
	for i, cue := range cues {
		fmt.Println(i, len(cue.PCM())/2)
	}
	// Output:
	// 0 5999
	// 1 4799
	// 2 3840
	// 3 3000
}

// A melody is written as note names and lengths in sixteenth notes. It plays as samples, or becomes
// a score that a game renders as music, or that the Sound Maker opens.
func ExampleMelody() {
	lead, err := synth.Melody(audio.Square, 60, "A4:2 C5:2 E5:2 -:2 A4:4 -:4")
	if err != nil {
		log.Fatal(err)
	}
	bass, err := synth.Melody(audio.Triangle, 80, "A2:8 E2:8")
	if err != nil {
		log.Fatal(err)
	}
	score, err := synth.ToScore(120, lead, bass)
	if err != nil {
		log.Fatal(err)
	}
	theme, err := audio.RenderScore(score) // A game passes theme in platform.Config.Music.
	if err != nil {
		log.Fatal(err)
	}
	samples, err := lead.Render(120) // The lead alone, bit-identical on every platform.
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(score.Steps, len(score.Channels), len(theme.PCM())/2, len(samples))
	// Output: 16 2 96000 96000
}

func ExampleNote() {
	for _, name := range []string{"A4", "C4", "Bb3", "C#5"} {
		hz, err := synth.Note(name)
		if err != nil {
			log.Fatal(err)
		}
		fmt.Printf("%s %.2f\n", name, hz)
	}
	_, err := synth.Note("H4")
	fmt.Println(err)
	// Output:
	// A4 440.00
	// C4 261.63
	// Bb3 233.08
	// C#5 554.37
	// note "H4": want a letter from A to G first
}
