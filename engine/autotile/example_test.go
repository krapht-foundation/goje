package autotile_test

import (
	"fmt"

	"github.com/krapht-foundation/goje/engine/autotile"
)

// A 4 by 3 lake. Variants picks the tile of every water cell from its neighbors once, when the map
// loads, and Rect finds the tile in a sheet of 47 square tiles. A neighbor outside the map counts
// as edge, which is false here, so the lake has a shore at the border.
func Example() {
	const cols = 4
	water := []bool{
		false, true, true, false,
		true, true, true, true,
		false, true, true, false,
	}
	variants := make([]uint8, len(water))
	if err := autotile.Variants(variants, water, cols, false); err != nil {
		fmt.Println(err)
		return
	}
	for y := range len(water) / cols {
		for x := range cols {
			if water[y*cols+x] {
				fmt.Printf("%3d", variants[y*cols+x])
			} else {
				fmt.Print("  .")
			}
		}
		fmt.Println()
	}

	// The tile of the cell at (1, 1) in a sheet of 16 pixel tiles that starts at the origin.
	fmt.Println(autotile.Rect(int(variants[1*cols+1]), 16))
	// Output:
	//   . 10 26  .
	//   2 25 43 13
	//   .  4 34  .
	// (16,48)-(32,64)
}
