//go:build goje_hero_smoke && goje_smoke && cgo && (darwin || linux)

package main

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/krapht-foundation/goje/audio"
	"github.com/krapht-foundation/goje/engine"
	"github.com/krapht-foundation/goje/internal/platform/desktop"
	"github.com/krapht-foundation/goje/platform"
)

// runAudio plays the audio script of audioSegments through the host's real device callback (the
// null backend, so that no speaker is needed) and compares every buffer that reaches the device
// with
// a reference mixer that the smoke steps in the same way. The host applies requests only between
// buffers, so each buffer must equal the reference rendered after some prefix of the pending
// requests. The comparison is exact: both sides run the same mixer code on the same clips, so any
// difference means that the host mixed something else, such as a wrong gain, pan, or cue, or lost
// a request.
func runAudio(config platform.Config) error {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	var (
		mu        sync.Mutex
		reference audio.Mixer
		pending   []func(*audio.Mixer)
		scratch   []float32
		wrong     bool
		heard     int // Buffers that held sound.
	)
	desktop.AudioNull = true
	desktop.AudioProbe = func(frames []float32) {
		mu.Lock()
		defer mu.Unlock()
		if cap(scratch) < len(frames) {
			scratch = make([]float32, len(frames))
		}
		out := scratch[:len(frames)]
		for k := len(pending); k >= 0; k-- {
			try := reference
			for _, request := range pending[:k] {
				request(&try)
			}
			try.Render(out)
			if slices.Equal(out, frames) {
				if slices.ContainsFunc(frames, func(s float32) bool { return s != 0 }) {
					heard++
				}
				reference, pending = try, pending[k:]
				return
			}
		}
		wrong = true
	}
	desktop.FrameProbe = func(image.Rectangle) error { return nil }
	defer func() { desktop.AudioProbe, desktop.FrameProbe, desktop.AudioNull = nil, nil, false }()

	segment, since := 0, time.Now()
	script := &nativeAudioScript{update: func(tick engine.Tick) {
		mu.Lock()
		defer mu.Unlock()
		// Wait for the device to drain a segment, and a pause after it, before the next.
		if len(pending) > 0 || time.Since(since) < 100*time.Millisecond {
			return
		}
		if segment == len(audioSegments) {
			cancel()
			return
		}
		for _, r := range audioSegments[segment] {
			tick.PlaySoundAt(r.cue, r.gain, r.pan)
			pending = append(
				pending,
				func(m *audio.Mixer) { m.Start(config.Sounds[r.cue], r.gain, r.pan) },
			)
		}
		segment++
		since = time.Now()
	}}
	if err := platform.Run(ctx, config, func() engine.Scene { return script }); err != nil {
		return fmt.Errorf("run native Hero audio smoke: %w", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if segment != len(audioSegments) || wrong || len(pending) > 0 || heard == 0 {
		return fmt.Errorf(
			"native Hero audio smoke: %d of %d segments, mismatch %t, %d requests unheard, %d buffers with sound",
			segment,
			len(audioSegments),
			wrong,
			len(pending),
			heard,
		)
	}
	slog.Info("Native Hero audio smoke passed: every device buffer equals the reference mixer",
		"segments", segment, "buffers_with_sound", heard)
	return nil
}

type nativeAudioScript struct{ update func(engine.Tick) }

func (*nativeAudioScript) Enter() error { return nil }
func (*nativeAudioScript) Exit()        {}
func (s *nativeAudioScript) Update(tick engine.Tick) (engine.Transition, error) {
	s.update(tick)
	return engine.Transition{}, nil
}
func (*nativeAudioScript) Draw(c engine.Canvas) { c.Clear(color.NRGBA{A: 255}) }
