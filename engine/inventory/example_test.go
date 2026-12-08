package inventory_test

import (
	"fmt"

	"github.com/krapht-foundation/goje/engine/inventory"
)

// A bag of 12 slots whose first 3 are the hotbar. The game owns the item numbers and the stack
// limit; the bag carries plain integers, so it hashes and saves with the scene.
func Example() {
	const (
		turnip inventory.Item = iota + 1
		hoe
	)
	bag, err := inventory.New(12, 3)
	if err != nil {
		fmt.Println(err)
		return
	}

	bag.Add(hoe, 1, 1, 0)              // A tool goes to any slot, the hotbar first.
	left := bag.Add(turnip, 45, 20, 3) // Pickups go to the backpack: from slot 3 on.
	fmt.Println("turnips held:", bag.Count(turnip), "left over:", left)
	fmt.Println("slot 0:", bag.Current().Item == hoe, "slot 3:", bag.Slots[3])

	// Take empties the last slots first, so that the hotbar empties last.
	fmt.Println("take 30:", bag.Take(turnip, 30), "then", bag.Count(turnip), "slot 3:", bag.Slots[3])
	fmt.Println("take 99:", bag.Take(turnip, 99), "then", bag.Count(turnip))

	bag.Cycle(-1) // The selection wraps around the hotbar.
	fmt.Println("selected:", bag.Selected)

	// The binary form is stable, so it can sit in a save, and decoding restores the same hash.
	data, _ := bag.AppendBinary(nil)
	var loaded inventory.Bag
	if err := loaded.UnmarshalBinary(data); err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println("same hash after a load:", loaded.Hash() == bag.Hash())
	// Output:
	// turnips held: 45 left over: 0
	// slot 0: true slot 3: {1 20}
	// take 30: true then 15 slot 3: {1 15}
	// take 99: false then 15
	// selected: 2
	// same hash after a load: true
}
