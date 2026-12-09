// Package botrun plays a game many times with a scripted bot and reports how the runs went.
// It is the balance instrument of a game: a designer asks how often a bot wins a level, how
// long a run lasts, and what a change of a number does to both, and a test pins the answer.
//
// The package owns the loop and the arithmetic, and the game owns everything else. The game
// supplies a factory that builds one run for a seed. The run is a few functions: a step that
// lets the bot act and advances the game by one tick or turn, and optionally a length and a
// score to read at the end. The package knows no game rules, no bot, and no level, so it
// works for a tick-based tower defense and a turn-based roguelike alike.
//
// A run that never ends is stopped after Config.Limit steps and counted as TimedOut, so a
// bot that gets stuck costs a bounded amount of time and shows up in the table instead of
// hanging a test.
//
// The result is deterministic. The seeds are Base, Base+1, and so on, the runs are kept in
// seed order whatever the number of workers, and every aggregate uses integer arithmetic, so
// a table, a percentile, and Stats.Hash are the same on every desktop and browser target as
// long as the game is. Nothing here reads a clock, a random generator, or the environment.
// See specs/botrun-v1.md for the contract.
package botrun

import (
	"errors"
	"sync"
	"sync/atomic"
)

// Outcome says how a run ended.
type Outcome uint8

// The outcomes. The numbers are part of Stats.Hash and never change.
const (
	// Playing is what Game.Step returns while the run goes on. It is never the outcome of a
	// finished run.
	Playing Outcome = iota
	// Won is a run that the bot won.
	Won
	// Lost is a run that the bot lost: it died, ran out of lives, or was beaten.
	Lost
	// TimedOut is a run that was still going after Config.Limit steps.
	TimedOut
)

// String returns the lowercase name of the outcome, as "won", or "outcome N" for a number
// that is not an outcome.
func (o Outcome) String() string {
	switch o {
	case Playing:
		return "playing"
	case Won:
		return "won"
	case Lost:
		return "lost"
	case TimedOut:
		return "timed out"
	}
	return "outcome " + itoa(int64(o))
}

// Game is one run of a game, made for one seed by the factory that Run calls. A Game is used
// by one goroutine, from its first Step to the Length and Score calls after the last.
type Game struct {
	// Step lets the bot act and advances the game by one tick or turn. It returns Playing
	// while the run goes on, and Won or Lost when it is over. Run does not call Step again
	// after it returned something other than Playing.
	Step func() Outcome
	// Length returns the length of the run in the game's own unit, such as ticks or turns, and
	// is called once, after the run ended or timed out. When it is nil, the length is the
	// number of Step calls.
	Length func() int64
	// Score returns what the game counts as the result of the run, such as lives left or the
	// deepest floor, and is called once, after the run ended or timed out. When it is nil, the
	// score is 0.
	Score func() int64
}

// Config says how many runs to play and how to stop a runaway.
type Config struct {
	// Base is the seed of the first run. Run i plays the seed Base+i, wrapping at 2^64.
	Base uint64
	// Runs is the number of runs, at least 1.
	Runs int
	// Limit is the most Step calls that one run may take, at least 1. A run that has not
	// ended after Limit steps is TimedOut.
	Limit int64
	// Workers is the number of runs played at once. Zero or one plays them one after another
	// on the calling goroutine. A larger number needs a factory and steps that share no
	// mutable state between runs, and gives the same Stats as one worker.
	Workers int
}

// Result is how one run went.
type Result struct {
	Seed    uint64
	Outcome Outcome
	// Length is Game.Length, or the number of steps when Game.Length is nil.
	Length int64
	// Score is Game.Score, or 0 when Game.Score is nil.
	Score int64
}

// Stats is every run of one Run call, in seed order.
type Stats struct {
	Results []Result
}

var (
	errNoFactory = errors.New("botrun: the factory is nil")
	errRuns      = errors.New("botrun: Config.Runs must be at least 1")
	errLimit     = errors.New("botrun: Config.Limit must be at least 1")
)

// Run plays cfg.Runs runs of the game that factory makes, and returns them in seed order.
// The factory is called once for each seed, with the seed. It returns an error only for a
// Config that is not valid. A panic in the factory or in a step is not recovered.
//
// A game that wants more than the length and the score from each run, such as a count of
// the towers built, keeps the Game value or its own state in a slice indexed by seed-Base
// inside the factory, and reads it after Run returns. Each index is written by one run only,
// so this is safe with several workers.
func Run(cfg Config, factory func(seed uint64) Game) (Stats, error) {
	switch {
	case factory == nil:
		return Stats{}, errNoFactory
	case cfg.Runs < 1:
		return Stats{}, errRuns
	case cfg.Limit < 1:
		return Stats{}, errLimit
	}
	results := make([]Result, cfg.Runs)
	play := func(i int) {
		seed := cfg.Base + uint64(i) //nolint:gosec // G115: i is a non-negative index.
		results[i] = playOne(seed, factory(seed), cfg.Limit)
	}
	workers := min(cfg.Workers, cfg.Runs)
	if workers <= 1 {
		for i := range results {
			play(i)
		}
		return Stats{results}, nil
	}
	var next atomic.Int64
	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			for {
				i := int(next.Add(1) - 1)
				if i >= len(results) {
					return
				}
				play(i)
			}
		})
	}
	wg.Wait()
	return Stats{results}, nil
}

func playOne(seed uint64, g Game, limit int64) Result {
	var steps int64
	out := Playing
	for steps < limit && out == Playing {
		out = g.Step()
		steps++
	}
	if out == Playing {
		out = TimedOut
	}
	r := Result{Seed: seed, Outcome: out, Length: steps}
	if g.Length != nil {
		r.Length = g.Length()
	}
	if g.Score != nil {
		r.Score = g.Score()
	}
	return r
}
