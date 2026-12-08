package loop_test

import (
	"math"
	"testing"

	"github.com/krapht-foundation/goje/engine"
	"github.com/krapht-foundation/goje/internal/platform/loop"
)

func TestMoreKeysFollowTheKeyRules(t *testing.T) {
	var host loop.Loop
	host.MoreKeyDown(engine.KeyE, false)
	host.MoreKeyUp(engine.KeyE) // A press shorter than a tick keeps its edge.
	host.MoreKeyDown(engine.KeyBackspace, false)
	host.MoreKeyDown(engine.KeyBackspace, true) // An operating system repeat is not an edge.
	first := host.NextInput()
	if first.MorePressed != engine.KeyE|engine.KeyBackspace || first.MoreHeld != engine.KeyBackspace {
		t.Fatalf("first tick: pressed %#x, held %#x", first.MorePressed, first.MoreHeld)
	}
	second := host.NextInput()
	if second.MorePressed != 0 || second.MoreHeld != engine.KeyBackspace || second.Held != 0 {
		t.Fatalf("second tick: pressed %#x, held %#x", second.MorePressed, second.MoreHeld)
	}
	host.SetActive(false)
	host.MoreKeyDown(engine.KeyZ, false)
	host.SetActive(true)
	if in := host.NextInput(); in.MoreHeld != 0 || in.MorePressed != 0 {
		t.Fatalf("a suspended loop kept keys: %+v", in)
	}
}

func TestMoreLetter(t *testing.T) {
	inKeys := map[byte]bool{
		'A': true,
		'D': true,
		'F': true,
		'H': true,
		'R': true,
		'S': true,
		'W': true,
	}
	seen := engine.MoreKeys(0)
	for c := byte('A'); c <= 'Z'; c++ {
		got := loop.MoreLetter(c)
		if inKeys[c] != (got == 0) {
			t.Errorf("MoreLetter(%q) = %#x", c, got)
		}
		if seen&got != 0 {
			t.Errorf("MoreLetter(%q) repeats a key", c)
		}
		seen |= got
	}
	if loop.MoreLetter('B') != engine.KeyB || loop.MoreLetter('Z') != engine.KeyZ ||
		loop.MoreLetter('T') != engine.KeyT || loop.MoreLetter('a') != 0 {
		t.Fatal("letters map to the wrong keys")
	}
}

func TestScrollIsSummedAndConsumedByOneTick(t *testing.T) {
	var host loop.Loop
	host.Scroll(0, 1)
	host.Scroll(0.25, -0.4)
	if got := host.NextInput().Wheel; got != (engine.Wheel{X: 30, Y: 72}) {
		t.Fatalf("wheel = %+v, want {30 72}", got)
	}
	if got := host.NextInput().Wheel; got != (engine.Wheel{}) {
		t.Fatalf("wheel after a tick = %+v, want zero", got)
	}
	host.Scroll(1e300, math.NaN())
	if got := host.NextInput().Wheel; got.X != 1<<24 || got.Y != 0 {
		t.Fatalf("wheel of a runaway event = %+v", got)
	}
	host.Scroll(0, 1)
	host.SetActive(false)
	host.Scroll(0, 1)
	host.SetActive(true)
	if got := host.NextInput().Wheel; got != (engine.Wheel{}) {
		t.Fatalf("suspension kept the wheel: %+v", got)
	}
}
