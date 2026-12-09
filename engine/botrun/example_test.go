package botrun_test

import (
	"fmt"
	"os"

	"github.com/krapht-foundation/goje/engine/botrun"
	"github.com/krapht-foundation/goje/engine/rng"
)

// dice is a game of luck: the bot rolls a die each turn and the run is won on reaching 30
// points within 10 turns. A real game builds its simulation here, makes the bot for the seed,
// and lets the bot act inside Step.
func dice(seed uint64) botrun.Game {
	r := rng.New(seed)
	points, turns := 0, 0
	return botrun.Game{
		Step: func() botrun.Outcome {
			points += r.IntN(6) + 1
			turns++
			switch {
			case points >= 30:
				return botrun.Won
			case turns == 10:
				return botrun.Lost
			}
			return botrun.Playing
		},
	}
}

func Example() {
	stats, err := botrun.Run(botrun.Config{Base: 1, Runs: 200, Limit: 1000}, dice)
	if err != nil {
		fmt.Println(err)
		return
	}
	_ = botrun.Table(os.Stdout, []botrun.Row{{Name: "dice", Stats: stats}})
	fmt.Printf("golden run %#x\n", stats.Hash())
	// Output:
	// name  runs  won%  lost%  timeout%  len mean  len min  len p50  len p90  len max
	// dice   200  82.0   18.0       0.0       8.8        6        9       10       10
	// golden run 0x6c373f3117f3ce48
}

func ExampleRatio() {
	fmt.Println(botrun.Ratio(2, 3, 1), botrun.Ratio(37, 8, 0), botrun.Ratio(-1, 8, 2))
	// Output: 0.7 5 -0.13
}
