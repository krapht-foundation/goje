package audio_test

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"log"

	"github.com/krapht-foundation/goje/audio"
)

// resample plays clip at ratio times its speed: 2 is an octave up and half as long. It reads
// the samples with linear interpolation, once, at startup, and returns a clip like any other.
func resample(clip audio.Clip, ratio float64) (audio.Clip, error) {
	pcm := clip.PCM()
	in := len(pcm) / 2
	at := func(i int) float64 { return float64(int16(binary.LittleEndian.Uint16(pcm[2*i:]))) }
	out := make([]byte, 0, 2*int(float64(in)/ratio)+2)
	for k := 0; float64(k)*ratio < float64(in-1); k++ {
		pos := float64(k) * ratio
		i := int(pos)
		v := at(i) + (at(i+1)-at(i))*(pos-float64(i))
		out = binary.LittleEndian.AppendUint16(out, uint16(int16(v)))
	}
	wav, err := audio.EncodeWAV(out)
	if err != nil {
		return audio.Clip{}, err
	}
	return audio.DecodeWAV(bytes.NewReader(wav))
}

// A cue has no playback rate, so a game that wants a whoosh to follow a speed makes a few
// pitched copies at startup and picks the nearest one when it plays the cue.
func Example_pitchVariants() {
	var pcm []byte
	for i := range audio.SampleRate / 10 { // A 0.1 s saw, the stand-in for a whoosh.
		pcm = binary.LittleEndian.AppendUint16(pcm, uint16(int16(i%100*300-15000)))
	}
	wav, err := audio.EncodeWAV(pcm)
	if err != nil {
		log.Fatal(err)
	}
	whoosh, err := audio.DecodeWAV(bytes.NewReader(wav))
	if err != nil {
		log.Fatal(err)
	}
	ratios := []float64{0.8, 1, 1.25, 1.6}
	cues := make(
		[]audio.Clip,
		0,
		len(ratios),
	) // Cue 0 is the slowest copy, and the last one the fastest.
	for _, ratio := range ratios {
		variant, err := resample(whoosh, ratio)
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
