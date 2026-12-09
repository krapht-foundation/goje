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

// A level carries its own props, such as a title, and a placement's checks use a declaration of
// the keys and types that a game accepts.
func ExampleBoard_CheckPlacementProps() {
	props, _ := level.NewProps(map[string]any{"ww": 2})
	title, _ := level.NewProps(map[string]any{"title": "Warm up"})
	data, err := level.EncodeDocument(level.Document{
		Rows:       []string{"..."},
		Placements: []level.Placement{{ID: 1, Kind: "box", Props: props}},
		Props:      title,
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
	name, _ := board.Props().Text("title")
	fmt.Println("version", board.Version(), name)
	fmt.Println(board.CheckPlacementProps(map[string]map[string]string{"box": {"w": "int"}}))
	// Output:
	// version 7 Warm up
	// placement ID 1: kind "box": prop "ww" is not one of the declared props
}
