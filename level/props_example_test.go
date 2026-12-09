package level_test

import (
	"fmt"
	"strings"

	"github.com/krapht-foundation/goje/level"
)

// A placement carries a material, a health, and a flag for the game to read. A level that uses
// props is written as version 6, with the keys in order.
func ExampleNewProps() {
	props, err := level.NewProps(map[string]any{"material": "wood", "hp": 4, "heavy": true})
	if err != nil {
		fmt.Println(err)
		return
	}
	data, err := level.EncodeDocument(level.Document{
		Rows:       []string{"..."},
		Placements: []level.Placement{{ID: 1, Kind: "block", X: 1, Props: props}},
	})
	if err != nil {
		fmt.Println(err)
		return
	}
	board, err := level.Decode(strings.NewReader(string(data)))
	if err != nil {
		fmt.Println(err)
		return
	}
	for p := range board.Placements() {
		hp, _ := p.Props.Int("hp")
		material, _ := p.Props.Text("material")
		fmt.Println("version", board.Version(), p.Kind, material, hp)
	}
	_, err = level.NewProps(map[string]any{"hp": 1.5})
	fmt.Println(err)
	// Output:
	// version 6 block wood 4
	// prop "hp": a value is an int, a string, or a bool
}
