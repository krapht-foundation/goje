// Command mixerref prints fixed sound and music request scripts and the
// audio.Mixer output for each as JSON. scripts/smoke-mixer.mjs renders the
// same scripts through the browser host's Web Audio graphs and compares them.
package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"os"

	"github.com/krapht-foundation/goje/audio"
)

// block is the Web Audio render quantum. Requests start on block boundaries,
// where the Go mixer can start them between two Render calls.
const block = 128

type request struct {
	Frame int     `json:"frame"`
	Cue   int     `json:"cue"`
	Gain  float32 `json:"gain"`
	Pan   float32 `json:"pan"`
}

type reference struct {
	SampleRate int       `json:"sampleRate"`
	Frames     int       `json:"frames"`
	Clips      [][]int16 `json:"clips"`
	Requests   []request `json:"requests"`
	// Mixed holds interleaved stereo frames, left first.
	Mixed    []float32         `json:"mixed"`
	Music    musicReference    `json:"music"`
	Ducking  duckingReference  `json:"ducking"`
	Ambience ambienceReference `json:"ambience"`
}

// musicRequest drives the music voice: kind is play, stop, or gain.
type musicRequest struct {
	Frame  int     `json:"frame"`
	Kind   string  `json:"kind"`
	Track  int     `json:"track"`
	Gain   float32 `json:"gain"`
	FadeMS int     `json:"fadeMS"`
}

type musicReference struct {
	Frames   int            `json:"frames"`
	Tracks   [][]int16      `json:"tracks"`
	Requests []musicRequest `json:"requests"`
	Mixed    []float32      `json:"mixed"`
}

// duckingReference is a music track under a ducking rule with marked and
// unmarked cues. Cue indexes Clips; a marked cue ducks the music.
type duckingReference struct {
	Frames    int           `json:"frames"`
	Track     []int16       `json:"track"`
	Clips     [][]int16     `json:"clips"`
	Amount    float32       `json:"amount"`
	AttackMS  int           `json:"attackMS"`
	ReleaseMS int           `json:"releaseMS"`
	Requests  []duckRequest `json:"requests"`
	Mixed     []float32     `json:"mixed"`
}

type duckRequest struct {
	Frame int     `json:"frame"`
	Cue   int     `json:"cue"`
	Gain  float32 `json:"gain"`
	Pan   float32 `json:"pan"`
	Duck  bool    `json:"duck"`
}

// ambienceReference is a music track under the ambience voice. Its requests are musicRequests:
// play, gain, and stop drive the ambience voice, and Music is the gain of a track that loops
// beside it from the first frame.
type ambienceReference struct {
	Frames    int            `json:"frames"`
	Tracks    [][]int16      `json:"tracks"`
	Music     int            `json:"music"`
	MusicGain float32        `json:"musicGain"`
	Requests  []musicRequest `json:"requests"`
	Mixed     []float32      `json:"mixed"`
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "mixerref:", err)
		os.Exit(1)
	}
}

func run() error {
	ref := reference{
		SampleRate: audio.SampleRate,
		Frames:     audio.SampleRate / 2,
		Clips: [][]int16{
			synth(audio.SampleRate/4, func(i int, t float64) float64 {
				return 0.6 * (1 - float64(i)/(audio.SampleRate/4)) * math.Sin(2*math.Pi*440*t)
			}),
			synth(audio.SampleRate*3/20, func(_ int, t float64) float64 {
				return 0.4 * math.Copysign(1, math.Sin(2*math.Pi*220*t))
			}),
			noise(audio.SampleRate * 3 / 10),
		},
		// Overlapping voices with different gains and pans, including the
		// pan limits, so both channels of the law are compared.
		Requests: []request{
			{0, 0, 1, 0},
			{10 * block, 1, 0.7, -0.6},
			{20 * block, 2, 0.5, 0.8},
			{30 * block, 0, 0.4, -1},
			{50 * block, 1, 0.9, 1},
			{60 * block, 2, 0.3, -0.25},
			{62 * block, 0, 0.8, 0.5},
		},
	}
	clips, err := clipsOf(ref.Clips)
	if err != nil {
		return err
	}
	ref.Mixed = make([]float32, 2*ref.Frames)
	var mixer audio.Mixer
	next := 0
	for at := 0; at < ref.Frames; at += block {
		for next < len(ref.Requests) && ref.Requests[next].Frame == at {
			r := ref.Requests[next]
			mixer.Start(clips[r.Cue], r.Gain, r.Pan)
			next++
		}
		mixer.Render(ref.Mixed[2*at : 2*min(at+block, ref.Frames)])
	}
	if ref.Music, err = music(); err != nil {
		return err
	}
	if ref.Ducking, err = ducking(ref.Clips); err != nil {
		return err
	}
	if ref.Ambience, err = ambience(); err != nil {
		return err
	}
	if err := json.NewEncoder(os.Stdout).Encode(ref); err != nil {
		return fmt.Errorf("write reference: %w", err)
	}
	return nil
}

// music renders a script that fades a looping track in, ducks it, replaces it
// with a second track while the gain of the pending track changes, ramps the
// second track, and stops it, with silence after the end.
func music() (musicReference, error) {
	ref := musicReference{
		Frames: 470 * block,
		Requests: []musicRequest{
			{Frame: 0, Kind: "play", Track: 0, Gain: 0.8, FadeMS: 100},
			{Frame: 100 * block, Kind: "gain", Gain: 0.3, FadeMS: 50},
			{Frame: 180 * block, Kind: "play", Track: 1, Gain: 0.6, FadeMS: 100},
			{Frame: 200 * block, Kind: "gain", Gain: 0.9},
			{Frame: 300 * block, Kind: "play", Track: 1, Gain: 0.5, FadeMS: 50},
			{Frame: 380 * block, Kind: "stop", FadeMS: 200},
		},
	}
	tracks, err := renderTracks(scores)
	if err != nil {
		return musicReference{}, err
	}
	for _, clip := range tracks {
		ref.Tracks = append(ref.Tracks, samplesOf(clip))
	}
	ref.Mixed = make([]float32, 2*ref.Frames)
	var mixer audio.Mixer
	next := 0
	for at := 0; at < ref.Frames; at += block {
		for next < len(ref.Requests) && ref.Requests[next].Frame == at {
			switch r := ref.Requests[next]; r.Kind {
			case "play":
				mixer.PlayMusic(tracks[r.Track], r.Gain, r.FadeMS)
			case "gain":
				mixer.SetMusicGain(r.Gain, r.FadeMS)
			default:
				mixer.StopMusic(r.FadeMS)
			}
			next++
		}
		mixer.Render(ref.Mixed[2*at : 2*min(at+block, ref.Frames)])
	}
	return ref, nil
}

// ambience renders a script on the ambience voice beside a looping music track: a fade in, a
// crossfade, a gain change, a crossfade to the track that has just faded out, a replacement
// while a crossfade is still running, which stops the fading track at once, a request for the
// playing track, and a stop, with silence after the end.
func ambience() (ambienceReference, error) {
	ref := ambienceReference{
		Frames: 520 * block, Music: 1, MusicGain: 0.2,
		Requests: []musicRequest{
			{Frame: 0, Kind: "play", Track: 0, Gain: 0.7, FadeMS: 100},
			{Frame: 150 * block, Kind: "play", Track: 1, Gain: 0.5, FadeMS: 200},
			{Frame: 260 * block, Kind: "gain", Gain: 0.8, FadeMS: 50},
			{Frame: 330 * block, Kind: "play", Track: 0, Gain: 0.6, FadeMS: 100},
			{Frame: 350 * block, Kind: "play", Track: 1, Gain: 0.9, FadeMS: 100},
			{Frame: 420 * block, Kind: "play", Track: 1, Gain: 0.4, FadeMS: 20},
			{Frame: 450 * block, Kind: "stop", FadeMS: 100},
		},
	}
	tracks, err := renderTracks(scores)
	if err != nil {
		return ambienceReference{}, err
	}
	for _, clip := range tracks {
		ref.Tracks = append(ref.Tracks, samplesOf(clip))
	}
	ref.Mixed = make([]float32, 2*ref.Frames)
	var mixer audio.Mixer
	mixer.PlayMusic(tracks[ref.Music], ref.MusicGain, 0)
	next := 0
	for at := 0; at < ref.Frames; at += block {
		for next < len(ref.Requests) && ref.Requests[next].Frame == at {
			switch r := ref.Requests[next]; r.Kind {
			case "play":
				mixer.PlayAmbience(tracks[r.Track], r.Gain, r.FadeMS)
			case "gain":
				mixer.SetAmbienceGain(r.Gain, r.FadeMS)
			default:
				mixer.StopAmbience(r.FadeMS)
			}
			next++
		}
		mixer.Render(ref.Mixed[2*at : 2*min(at+block, ref.Frames)])
	}
	return ref, nil
}

// scores are the music tracks of the scripts.
var scores = []audio.Score{
	{Version: audio.ScoreVersion, Tempo: 300, Steps: 2, Channels: []audio.Channel{
		{Waveform: audio.Sine, Notes: []audio.Note{{Step: 0, Pitch: 57, Length: 2, Level: 100}}},
	}},
	{Version: audio.ScoreVersion, Tempo: 300, Steps: 4, Channels: []audio.Channel{
		{Waveform: audio.Triangle, Notes: []audio.Note{{Step: 0, Pitch: 64, Length: 3, Level: 90}}},
		{Waveform: audio.Square, Notes: []audio.Note{{Step: 1, Pitch: 52, Length: 3, Level: 40}}},
	}},
}

// ducking renders a music track under a rule that a marked cue, an unmarked
// cue, a marked cue, and a second marked cue during the first one's release
// trigger in turn.
func ducking(cues [][]int16) (duckingReference, error) {
	ref := duckingReference{
		Frames: 400 * block, Clips: cues, Amount: 0.3, AttackMS: 20, ReleaseMS: 100,
		Requests: []duckRequest{
			{20 * block, 0, 1, 0, true},
			{150 * block, 1, 0.9, -0.5, false},
			{200 * block, 1, 0.8, 0.5, true},
			{262 * block, 2, 0.7, 0, true},
		},
	}
	tracks, err := renderTracks(scores[:1])
	if err != nil {
		return duckingReference{}, err
	}
	ref.Track = samplesOf(tracks[0])
	clips, err := clipsOf(cues)
	if err != nil {
		return duckingReference{}, err
	}
	ref.Mixed = make([]float32, 2*ref.Frames)
	var mixer audio.Mixer
	mixer.PlayMusic(tracks[0], 0.8, 0)
	mixer.SetDucking(ref.Amount, ref.AttackMS, ref.ReleaseMS)
	next := 0
	for at := 0; at < ref.Frames; at += block {
		for next < len(ref.Requests) && ref.Requests[next].Frame == at {
			r := ref.Requests[next]
			if r.Duck {
				mixer.StartDucking(clips[r.Cue], r.Gain, r.Pan)
			} else {
				mixer.Start(clips[r.Cue], r.Gain, r.Pan)
			}
			next++
		}
		mixer.Render(ref.Mixed[2*at : 2*min(at+block, ref.Frames)])
	}
	return ref, nil
}

func renderTracks(scores []audio.Score) ([]audio.Clip, error) {
	tracks := make([]audio.Clip, len(scores))
	for i, s := range scores {
		clip, err := audio.RenderScore(s)
		if err != nil {
			return nil, fmt.Errorf("render score %d: %w", i, err)
		}
		tracks[i] = clip
	}
	return tracks, nil
}

func samplesOf(clip audio.Clip) []int16 {
	samples := make([]int16, len(clip.PCM())/2)
	for j := range samples {
		samples[j] = int16(
			binary.LittleEndian.Uint16(clip.PCM()[2*j:]),
		) // #nosec G115 -- PCM bit pattern.
	}
	return samples
}

// clipsOf builds clips from 16-bit samples through the WAV codec.
func clipsOf(samples [][]int16) ([]audio.Clip, error) {
	clips := make([]audio.Clip, len(samples))
	for i, s := range samples {
		pcm := make([]byte, 0, 2*len(s))
		for _, v := range s {
			pcm = binary.LittleEndian.AppendUint16(pcm, uint16(v)) // #nosec G115 -- PCM bit pattern.
		}
		wav, err := audio.EncodeWAV(pcm)
		if err != nil {
			return nil, fmt.Errorf("encode clip %d: %w", i, err)
		}
		if clips[i], err = audio.DecodeWAV(bytes.NewReader(wav)); err != nil {
			return nil, fmt.Errorf("decode clip %d: %w", i, err)
		}
	}
	return clips, nil
}

// synth samples f(i, seconds) for n frames as 16-bit PCM.
func synth(n int, f func(i int, t float64) float64) []int16 {
	out := make([]int16, n)
	for i := range out {
		out[i] = int16(math.Round(32767 * f(i, float64(i)/audio.SampleRate)))
	}
	return out
}

// noise is a decaying burst from a fixed linear congruential generator.
func noise(n int) []int16 {
	seed := uint32(1)
	return synth(n, func(i int, _ float64) float64 {
		seed = seed*1664525 + 1013904223
		return 0.5 * (1 - float64(i)/float64(n)) * (float64(seed>>8)/(1<<23) - 1)
	})
}
