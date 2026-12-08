package engine_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/krapht-foundation/goje/engine"
)

type ambienceLog struct{ soundLog }

func (a *ambienceLog) PlayAmbience(track int, gain float32, fadeMS int) {
	a.soundLog = append(a.soundLog, fmt.Sprintf("ambience %d %v %d", track, gain, fadeMS))
}

func (a *ambienceLog) StopAmbience(fadeMS int) {
	a.soundLog = append(a.soundLog, fmt.Sprintf("stop ambience %d", fadeMS))
}

func (a *ambienceLog) SetAmbienceGain(gain float32, fadeMS int) {
	a.soundLog = append(a.soundLog, fmt.Sprintf("ambience gain %v %d", gain, fadeMS))
}

func TestTickAmbienceReachesAmbienceOutputOnly(t *testing.T) {
	r, err := engine.Start(func() engine.Scene {
		return &testScene{update: func(tick engine.Tick) (engine.Transition, error) {
			tick.PlayAmbience(1, 0.5, 200)
			tick.SetAmbienceGain(0.25, 100)
			tick.StopAmbience(300)
			return engine.Transition{}, nil
		}}
	})
	if err != nil {
		t.Fatal(err)
	}
	var plain soundLog
	r.SetSoundOutput(&plain)
	if err := r.Step(engine.Input{}); err != nil || len(plain) != 0 {
		t.Fatalf("an output without ambience got %q, %v", plain, err)
	}
	var log ambienceLog
	r.SetSoundOutput(&log)
	if err := r.Step(engine.Input{}); err != nil {
		t.Fatal(err)
	}
	if want := []string{
		"ambience 1 0.5 200",
		"ambience gain 0.25 100",
		"stop ambience 300",
	}; !slices.Equal(
		log.soundLog,
		want,
	) {
		t.Fatalf("ambience requests %q, want %q", log.soundLog, want)
	}
}
