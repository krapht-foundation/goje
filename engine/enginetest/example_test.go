package enginetest_test

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/krapht-foundation/goje/engine"
	"github.com/krapht-foundation/goje/engine/enginetest"
)

// A trace of two versions of a game's rules, where the second moves two steps for each key tick,
// names the first tick and the field on which they differ.
func ExampleDiff() {
	run := func(speed int) *enginetest.Trace {
		inputs, _ := enginetest.ParseScript("right:2 .") // Two ticks of the right arrow, then none.
		rt, _ := engine.Start(factory(speed))
		defer rt.Stop()
		var tr enginetest.Trace
		_ = tr.Run(rt, inputs)
		return &tr
	}
	oldRules, newRules := run(1), run(2)
	var text bytes.Buffer
	_ = oldRules.Write(&text)
	for line := range strings.Lines(text.String()) { // The first four fields of each line.
		fmt.Println(strings.Join(strings.Fields(line)[:min(4, len(strings.Fields(line)))], " "))
	}
	d, differs := enginetest.Diff(oldRules, newRules)
	fmt.Println(differs, d)
	// Output:
	// # goje trace 1
	// tick=1 state=0000000000000001 calls=2 draw=556236a72fd9d001
	// tick=2 state=0000000000000002 calls=2 draw=04650ab7b87828c8
	// tick=3 state=0000000000000002 calls=2 draw=04650ab7b87828c8
	// true tick 1, field state: 0000000000000001, then 0000000000000002
}

// ParseScript writes the inputs of a session in one line, and Play draws the frame that the
// session ends on.
func ExamplePlay() {
	inputs, _ := enginetest.ParseScript("right:3")
	r, _ := enginetest.Play(factory(2), nil, 16, 8, 1, inputs)
	fmt.Println(r.Picture().NRGBAAt(6, 2).R, r.Picture().NRGBAAt(5, 2).R)
	// Output: 255 0
}
