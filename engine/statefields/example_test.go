package statefields_test

import (
	"fmt"

	"github.com/krapht-foundation/goje/engine/statefields"
)

type bed struct {
	Crop uint8
	Days int16
	Wet  bool
}

type garden struct {
	Gold    int32
	Beds    []bed
	Weather uint8 // Added in version 2.
}

const maxBeds = 64

// Fields is the one description of the garden's state. The package runs it as the hash, the field
// list, the snapshot writer, and the snapshot reader, so the four cannot drift apart.
func (f *garden) Fields(v *statefields.Visitor) {
	statefields.Int(v, "gold", &f.Gold)
	n := statefields.Len(v, "beds", len(f.Beds), maxBeds)
	if len(f.Beds) != n { // Only a reader changes the length.
		f.Beds = make([]bed, n)
	}
	for i := range f.Beds {
		p := &f.Beds[i]
		v.Enter("bed", i)
		statefields.Int(v, "crop", &p.Crop)
		statefields.Int(v, "days", &p.Days)
		statefields.Bool(v, "wet", &p.Wet)
		v.Leave()
	}
	if v.Since(2) {
		statefields.Int(v, "weather", &f.Weather)
	}
}

// One Fields method gives a hash, a named field list, and a versioned snapshot that restores to
// the same hash. A snapshot written at version 1 leaves out the field added in version 2, and
// reading it keeps the value that a fresh garden has.
func Example() {
	f := &garden{Gold: 50, Beds: []bed{{Crop: 1, Days: 3, Wet: true}, {}}, Weather: 2}

	statefields.Describe(f, func(path string, value uint64) {
		if path == "gold" || path == "bed[0].days" || path == "weather" {
			fmt.Println(path, value)
		}
	})

	data, err := statefields.Snapshot(f, 2)
	if err != nil {
		fmt.Println(err)
		return
	}
	// Restore into a fresh value and keep it only when Restore succeeds.
	loaded := &garden{}
	if err := statefields.Restore(loaded, data, 2); err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println("same hash after a load:", statefields.Hash(f) == statefields.Hash(loaded))

	old, _ := statefields.Snapshot(f, 1)
	fromOld := &garden{Weather: 1}
	if err := statefields.Restore(fromOld, old, 2); err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println("weather from a version 1 save:", fromOld.Weather)

	// A snapshot cut short is refused with an error that names the problem.
	fmt.Println(statefields.Restore(&garden{}, data[:len(data)-1], 2) != nil)
	// Output:
	// gold 50
	// bed[0].days 3
	// weather 2
	// same hash after a load: true
	// weather from a version 1 save: 1
	// true
}
