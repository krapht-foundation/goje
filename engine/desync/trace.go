package desync

import (
	"errors"
	"fmt"

	"github.com/krapht-foundation/goje/engine"
	"github.com/krapht-foundation/goje/engine/replay"
)

// TickState is the state of a run after one tick. Hash is 0 and Dump is empty
// for a scene that is not an engine.Hasher or engine.Describer.
type TickState struct {
	Tick int
	Hash uint64
	Dump Dump
}

// Window calls step for each tick from from to to, both counted from 1, and
// returns the results in order. It stops at the first error and returns what it
// has with that error. A game that rebuilds its state from a snapshot and the
// recorded payloads supplies a step that applies the payloads of the tick.
func Window(
	from, to int,
	step func(tick int) (hash uint64, dump Dump, err error),
) ([]TickState, error) {
	if from < 1 || to < from {
		return nil, fmt.Errorf("window %d to %d is not a range of ticks from 1", from, to)
	}
	var out []TickState
	for tick := from; tick <= to; tick++ {
		hash, dump, err := step(tick)
		if err != nil {
			return out, fmt.Errorf("window tick %d: %w", tick, err)
		}
		out = append(out, TickState{Tick: tick, Hash: hash, Dump: dump})
	}
	return out, nil
}

// Trace plays rec with replay.Play and returns the state after each tick from
// from to to, both counted from 1. It stops at the first playback error and
// returns what it has with the error. It follows the scene that factory made
// first, so a recording that replaces its scene is traced only until then.
func Trace(
	factory engine.SceneFactory,
	rec *replay.Recording,
	meta replay.Meta,
	from, to int,
) ([]TickState, error) {
	if factory == nil {
		return nil, errors.New("trace: nil factory")
	}
	var scene engine.Scene
	player, err := replay.Play(func() engine.Scene {
		scene = factory()
		return scene
	}, rec, meta)
	if err != nil {
		return nil, fmt.Errorf("trace: %w", err)
	}
	if to > player.Ticks() {
		return nil, fmt.Errorf("trace: tick %d is after the last recorded tick %d", to, player.Ticks())
	}
	runtime, err := engine.Start(player.Factory())
	if err != nil {
		return nil, fmt.Errorf("trace: %w", err)
	}
	states, err := Window(from, to, func(tick int) (uint64, Dump, error) {
		for player.Played() < tick {
			if stepErr := runtime.Step(engine.Input{}); stepErr != nil {
				return 0, Dump{}, stepErr
			}
		}
		var hash uint64
		if hasher, ok := scene.(engine.Hasher); ok {
			hash = hasher.StateHash()
		}
		dump, _, captureErr := Capture(scene)
		return hash, dump, captureErr
	})
	if err != nil {
		err = fmt.Errorf("trace: %w", err)
	}
	return states, errors.Join(err, runtime.Stop())
}

// FirstDifference returns the index of the first hash that differs between a
// and b, or -1. A list that is a proper prefix of the other differs at the
// length of the shorter. With a hash for every tick, it is the tick on which
// two runs parted.
func FirstDifference(a, b []uint64) int {
	for i := range min(len(a), len(b)) {
		if a[i] != b[i] {
			return i
		}
	}
	if len(a) != len(b) {
		return min(len(a), len(b))
	}
	return -1
}
