//go:build goje_hero_smoke && js

package main

import (
	"context"
	"encoding/binary"
	"image/color"
	"math"
	"syscall/js"

	"github.com/krapht-foundation/goje/audio"
	"github.com/krapht-foundation/goje/engine"
	"github.com/krapht-foundation/goje/platform"
)

// audioGap is the ticks of silence the script leaves after a segment's longest cue.
const audioGap = 30

// runAudio plays the audio script in the page that was opened with ?audio, through the same cue
// requests and the same host output that the game uses, and publishes the Go mixer's output of each
// segment for scripts/smoke-hero-audio.mjs to compare with what the page's audio graph rendered.
// The page's first key press unlocks audio, so the script starts on the first Space after that.
func runAudio(config platform.Config) error {
	starts := make([]int, len(audioSegments))
	tick := 30
	for i, segment := range audioSegments {
		starts[i] = tick
		longest := 0
		for _, r := range segment {
			longest = max(longest, len(config.Sounds[r.cue].PCM())/2)
		}
		tick += (longest*60+audio.SampleRate-1)/audio.SampleRate + audioGap
	}
	reference := js.FuncOf(func(_ js.Value, args []js.Value) any {
		var mixer audio.Mixer
		frames := 0
		for _, r := range audioSegments[args[0].Int()] {
			mixer.Start(config.Sounds[r.cue], r.gain, r.pan)
			frames = max(frames, len(config.Sounds[r.cue].PCM())/2)
		}
		out := make([]float32, 2*frames)
		mixer.Render(out)
		raw := make([]byte, 4*len(out))
		for i, sample := range out {
			binary.LittleEndian.PutUint32(raw[4*i:], math.Float32bits(sample))
		}
		bytes := js.Global().Get("Uint8Array").New(len(raw))
		js.CopyBytesToJS(bytes, raw)
		return js.Global().Get("Float32Array").New(bytes.Get("buffer"))
	})
	defer reference.Release()
	js.Global().Set("heroAudioReference", reference)
	js.Global().Set("heroAudioSegments", len(audioSegments))
	script := &audioScript{starts: starts, end: tick}
	return platform.Run(context.Background(), config, func() engine.Scene { return script })
}

// audioScript requests the segments' cues at their ticks after the first Space press and then
// reports in the page's heroAudioDone that every request has been made.
type audioScript struct {
	starts  []int
	end     int
	started bool
	tick    int
	next    int
}

func (*audioScript) Enter() error { return nil }
func (*audioScript) Exit()        {}

func (s *audioScript) Update(tick engine.Tick) (engine.Transition, error) {
	s.started = s.started || tick.Input.Pressed&engine.KeySpace != 0
	if !s.started {
		return engine.Transition{}, nil
	}
	s.tick++
	for s.next < len(s.starts) && s.tick >= s.starts[s.next] {
		for _, r := range audioSegments[s.next] {
			tick.PlaySoundAt(r.cue, r.gain, r.pan)
		}
		s.next++
	}
	if s.tick >= s.end {
		js.Global().Set("heroAudioDone", true)
	}
	return engine.Transition{}, nil
}

func (*audioScript) Draw(c engine.Canvas) { c.Clear(color.NRGBA{A: 255}) }
