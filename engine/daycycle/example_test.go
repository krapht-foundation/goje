package daycycle_test

import (
	"fmt"
	"image/color"

	"github.com/krapht-foundation/goje/engine/daycycle"
)

// A day that runs from 6 AM to 2 AM at 24 ticks a minute, and a light that follows it. The clock
// and the curve use integers only, so the time and the color are the same on every target.
func Example() {
	clock, err := daycycle.NewClock(24, 6*60, 26*60)
	if err != nil {
		fmt.Println(err)
		return
	}
	night := color.NRGBA{R: 88, G: 96, B: 160, A: 255}
	day := color.NRGBA{R: 255, G: 255, B: 255, A: 255}
	light, err := daycycle.NewCurve(
		daycycle.Key{Minute: 5 * 60, Color: night},
		daycycle.Key{Minute: 9 * 60, Color: day},
		daycycle.Key{Minute: 21 * 60, Color: night},
	)
	if err != nil {
		fmt.Println(err)
		return
	}

	fmt.Println(clock.Label(), light.At(clock.OfDay()))
	clock.Advance(24 * 90) // An hour and a half of game time.
	fmt.Println(clock.Label(), light.At(clock.OfDay()))
	clock.Advance(24 * 60 * 30) // Far past the end: the clock stops at 2 AM until NewDay.
	fmt.Println(clock.Label(), "ended:", clock.Ended())
	clock.NewDay()
	fmt.Println("day", clock.Day, clock.Label())
	// Output:
	// 6:00 AM {130 136 184 255}
	// 7:30 AM {192 195 219 255}
	// 2:00 AM ended: true
	// day 2 6:00 AM
}
