package botrun_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/krapht-foundation/goje/engine/botrun"
	"github.com/krapht-foundation/goje/engine/rng"
)

// race is a game with a known shape: a bot walks n steps, where n comes from the seed, and
// the run is won when the walk is a multiple of 3 steps and lost otherwise.
func race(seed uint64) botrun.Game {
	r := rng.New(seed)
	need := int64(r.IntN(20) + 1)
	var at int64
	return botrun.Game{
		Step: func() botrun.Outcome {
			at++
			switch {
			case at < need:
				return botrun.Playing
			case need%3 == 0:
				return botrun.Won
			}
			return botrun.Lost
		},
		Score: func() int64 { return need },
	}
}

func TestSeedsAreBasePlusIndexAndGameIsBuiltOncePerSeed(t *testing.T) {
	var seen []uint64
	st, err := botrun.Run(
		botrun.Config{Base: 1000, Runs: 4, Limit: 10},
		func(seed uint64) botrun.Game {
			seen = append(seen, seed)
			return botrun.Game{Step: func() botrun.Outcome { return botrun.Won }}
		},
	)
	if err != nil || !slices.Equal(seen, []uint64{1000, 1001, 1002, 1003}) {
		t.Fatalf("seeds %v, err %v", seen, err)
	}
	for i, r := range st.Results {
		if r.Seed != 1000+uint64(i) || r.Outcome != botrun.Won || r.Length != 1 {
			t.Errorf("result %d is %+v", i, r)
		}
	}
	last, _ := botrun.Run(
		botrun.Config{Base: ^uint64(0), Runs: 2, Limit: 1},
		func(uint64) botrun.Game {
			return botrun.Game{Step: func() botrun.Outcome { return botrun.Won }}
		},
	)
	if last.Results[0].Seed != ^uint64(0) || last.Results[1].Seed != 0 {
		t.Errorf("the seeds do not wrap: %+v", last.Results)
	}
}

func TestRunawayRunStopsAtLimitAndIsTimedOut(t *testing.T) {
	steps := 0
	st, _ := botrun.Run(botrun.Config{Runs: 1, Limit: 50}, func(uint64) botrun.Game {
		return botrun.Game{Step: func() botrun.Outcome { steps++; return botrun.Playing }}
	})
	if r := st.Results[0]; steps != 50 || r.Outcome != botrun.TimedOut || r.Length != 50 {
		t.Fatalf("%d steps, result %+v", steps, r)
	}
}

func TestRunThatEndsOnTheLastAllowedStepIsNotTimedOut(t *testing.T) {
	mk := func(end int) func(uint64) botrun.Game {
		return func(uint64) botrun.Game {
			n := 0
			return botrun.Game{Step: func() botrun.Outcome {
				n++
				if n == end {
					return botrun.Lost
				}
				return botrun.Playing
			}}
		}
	}
	a, _ := botrun.Run(botrun.Config{Runs: 1, Limit: 5}, mk(5))
	b, _ := botrun.Run(botrun.Config{Runs: 1, Limit: 5}, mk(6))
	if a.Results[0].Outcome != botrun.Lost || b.Results[0].Outcome != botrun.TimedOut {
		t.Fatalf("limit step: %v, one past it: %v", a.Results[0].Outcome, b.Results[0].Outcome)
	}
}

func TestLengthHookOverridesStepCount(t *testing.T) {
	st, _ := botrun.Run(botrun.Config{Runs: 1, Limit: 9}, func(uint64) botrun.Game {
		return botrun.Game{
			Step:   func() botrun.Outcome { return botrun.Won },
			Length: func() int64 { return 777 },
		}
	})
	if st.Results[0].Length != 777 {
		t.Fatalf("length %d", st.Results[0].Length)
	}
}

func TestWorkersGiveTheSameStatsAsOne(t *testing.T) {
	cfg := botrun.Config{Base: 5, Runs: 200, Limit: 100}
	one, _ := botrun.Run(cfg, race)
	cfg.Workers = 8
	many, _ := botrun.Run(cfg, race)
	if !slices.Equal(one.Results, many.Results) || one.Hash() != many.Hash() {
		t.Fatal("eight workers changed the results")
	}
}

func TestInvalidConfigIsRefused(t *testing.T) {
	ok := func(uint64) botrun.Game { return botrun.Game{} }
	for name, c := range map[string]struct {
		cfg botrun.Config
		f   func(uint64) botrun.Game
	}{
		"no runs":    {botrun.Config{Runs: 0, Limit: 1}, ok},
		"no limit":   {botrun.Config{Runs: 1}, ok},
		"no factory": {botrun.Config{Runs: 1, Limit: 1}, nil},
	} {
		if _, err := botrun.Run(c.cfg, c.f); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestSummarizeUsesNearestRankAndExactSums(t *testing.T) {
	v := make([]int64, 100)
	for i := range v {
		v[i] = int64(100 - i) // Unsorted on purpose.
	}
	if s := botrun.Summarize(
		v,
	); s.N != 100 || s.Sum != 5050 || s.Min != 1 || s.Max != 100 || s.P50 != 50 || s.P90 != 90 ||
		s.P99 != 99 {
		t.Errorf("1..100: %+v", s)
	}
	// Ten values: the 90th percentile is the 9th, and the median is the 5th, the lower middle.
	if s := botrun.Summarize(
		[]int64{10, 20, 30, 40, 50, 60, 70, 80, 90, 100},
	); s.P50 != 50 || s.P90 != 90 ||
		s.P99 != 100 {
		t.Errorf("ten values: %+v", s)
	}
	if s := botrun.Summarize([]int64{-4}); s.P50 != -4 || s.P99 != -4 || s.Min != -4 || s.Sum != -4 {
		t.Errorf("one value: %+v", s)
	}
	if (botrun.Summarize(nil) != botrun.Summary{}) {
		t.Error("an empty list is not all zero")
	}
}

func TestRatioRoundsHalfAwayFromZeroExactly(t *testing.T) {
	for _, c := range []struct {
		num, den int64
		places   int
		want     string
	}{
		{1, 8, 2, "0.13"},
		{-1, 8, 2, "-0.13"},
		{1, 3, 1, "0.3"},
		{2, 3, 1, "0.7"},
		{1999, 1000, 2, "2.00"},
		{-1, 1000, 1, "0.0"},
		{7, 1, 0, "7"},
		{5, 2, 0, "3"},
		{3750, 100, 1, "37.5"},
		{0, 5, 1, "0.0"},
		{1, 0, 1, "-"},
		{1, -3, 1, "-"},
		{-1 << 63, 1, 0, "-9223372036854775808"},
	} {
		if got := botrun.Ratio(c.num, c.den, c.places); got != c.want {
			t.Errorf("Ratio(%d, %d, %d) = %q, want %q", c.num, c.den, c.places, got, c.want)
		}
	}
}

// goldenRace pins the race game over 40 seeds. When a change of the game moves it on purpose,
// write here what changed and why.
const goldenRace uint64 = 0x25d11cfc3f304dc2

func TestHashCoversEveryFieldOfEveryRun(t *testing.T) {
	st, _ := botrun.Run(botrun.Config{Base: 1, Runs: 40, Limit: 100}, race)
	h := st.Hash()
	if h != goldenRace {
		t.Errorf("hash %#x, want %#x", h, goldenRace)
	}
	for name, edit := range map[string]func(*botrun.Result){
		"seed":    func(r *botrun.Result) { r.Seed++ },
		"outcome": func(r *botrun.Result) { r.Outcome = botrun.TimedOut },
		"length":  func(r *botrun.Result) { r.Length++ },
		"score":   func(r *botrun.Result) { r.Score++ },
	} {
		c := botrun.Stats{Results: slices.Clone(st.Results)}
		edit(&c.Results[39])
		if c.Hash() == h {
			t.Errorf("a change of the last run's %s keeps the hash", name)
		}
	}
	if (botrun.Stats{Results: st.Results[:39]}).Hash() == h {
		t.Error("dropping a run keeps the hash")
	}
	if n := testing.AllocsPerRun(20, func() { _ = st.Hash() }); n != 0 {
		t.Errorf("Hash allocates %v times", n)
	}
}

func TestStatsFilterByOutcome(t *testing.T) {
	st := botrun.Stats{Results: []botrun.Result{
		{Outcome: botrun.Won, Length: 10, Score: 3},
		{Outcome: botrun.Lost, Length: 20, Score: 0},
		{Outcome: botrun.Won, Length: 30, Score: 5},
		{Outcome: botrun.TimedOut, Length: 99, Score: 7},
	}}
	if st.Count(botrun.Won) != 2 || st.Count(botrun.Playing) != 0 {
		t.Error("Count")
	}
	if s := st.Score(botrun.Won); s.N != 2 || s.Sum != 8 || s.Mean(1) != "4.0" {
		t.Errorf("score of won: %+v", s)
	}
	if s := st.Length(botrun.Lost, botrun.TimedOut); s.N != 2 || s.Max != 99 {
		t.Errorf("length of lost and timed out: %+v", s)
	}
	if st.Length().N != 4 {
		t.Error("no filter must take every run")
	}
}

type failWriter struct{}

func (failWriter) Write([]byte) (int, error) { return 0, errors.New("disk full") }

func TestTableIsFixedWidthAndOmitsAnUnusedScore(t *testing.T) {
	st, _ := botrun.Run(botrun.Config{Base: 1, Runs: 40, Limit: 100}, func(seed uint64) botrun.Game {
		g := race(seed)
		g.Score = nil
		return g
	})
	var b strings.Builder
	if err := botrun.Table(&b, []botrun.Row{{"short", st}, {"a much longer name", st}}); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSuffix(b.String(), "\n"), "\n")
	if len(lines) != 3 || strings.Contains(b.String(), "score") {
		t.Fatalf("table:\n%s", b.String())
	}
	for _, l := range lines {
		if len(l) != len(lines[0]) || strings.HasSuffix(l, " ") {
			t.Fatalf("line %q is not as wide as the header or ends in a space:\n%s", l, b.String())
		}
	}
	if !strings.HasPrefix(lines[1], "short   ") ||
		!strings.HasPrefix(lines[2], "a much longer name  ") {
		t.Fatalf("names are not left-aligned:\n%s", b.String())
	}
	if err := botrun.Table(failWriter{}, nil); err == nil {
		t.Error("a write error is lost")
	}
}

const goldenTable = `name  runs  won%  lost%  timeout%  len mean  len min  len p50  len p90  len max  score mean  score min  score p50  score p90  score max
race    40  27.5   72.5       0.0       9.2        1        8       16       19         9.2          1          8         16         19
`

func TestTableOfAKnownGame(t *testing.T) {
	st, _ := botrun.Run(botrun.Config{Base: 1, Runs: 40, Limit: 100}, race)
	var b strings.Builder
	_ = botrun.Table(&b, []botrun.Row{{"race", st}})
	if b.String() != goldenTable {
		t.Errorf("table:\n%s", b.String())
	}
}
