package ui_test

import (
	"fmt"
	"image"
	"testing"

	"github.com/krapht-foundation/goje/engine"
	"github.com/krapht-foundation/goje/ui"
)

func keyMenu(keys ui.MenuKeys) *ui.Menu {
	return &ui.Menu{
		Bounds: image.Rect(0, 0, 100, 100),
		Items:  []string{"a", "b", "c", "d", "e", "f", "g", "h", "i", "j"},
		Keys:   keys,
	}
}

func TestMenuKeysRepeatAHeldArrow(t *testing.T) {
	m := keyMenu(ui.MenuKeys{Repeat: true, RepeatDelay: 3, RepeatRate: 2})
	var moves []int
	for tick := range 8 {
		before := m.Selected
		in := engine.Input{Held: engine.KeyArrowDown}
		if tick == 0 {
			in.Pressed = engine.KeyArrowDown
		}
		m.Update(in)
		if m.Selected != before {
			moves = append(moves, tick)
		}
	}
	if want := []int{0, 3, 5, 7}; len(moves) != len(want) ||
		moves[0] != want[0] || moves[1] != want[1] || moves[2] != want[2] || moves[3] != want[3] {
		t.Fatalf("the selection moved on ticks %v, want %v", moves, want)
	}
	// Without Repeat a held arrow moves once.
	m = keyMenu(ui.MenuKeys{})
	for tick := range 40 {
		in := engine.Input{Held: engine.KeyArrowDown}
		if tick == 0 {
			in.Pressed = engine.KeyArrowDown
		}
		m.Update(in)
	}
	if m.Selected != 1 {
		t.Fatalf("a held arrow moved the selection to %d without Repeat", m.Selected)
	}
}

func TestMenuKeysTakeBindingsOfEitherSet(t *testing.T) {
	m := keyMenu(ui.MenuKeys{
		Up:     engine.Key{More: engine.KeyK},
		Down:   engine.KeyFor('j'),
		Accept: engine.KeyFor('e'),
		Cancel: engine.KeyFor('q'),
	})
	var in engine.Input
	in.PressKey(engine.KeyFor('j'))
	m.Update(in)
	in = engine.Input{}
	in.PressKey(engine.KeyFor('j'))
	m.Update(in)
	in = engine.Input{}
	in.PressKey(engine.KeyFor('k'))
	m.Update(in)
	if m.Selected != 1 {
		t.Fatalf("selected %d, want 1", m.Selected)
	}
	// The default keys no longer move it, and Escape still cancels.
	m.Update(engine.Input{Pressed: engine.KeyArrowDown})
	if m.Selected != 1 {
		t.Fatal("a replaced default key still moves the selection")
	}
	if _, cancelled := m.Update(engine.Input{Pressed: engine.KeyEscape}); !cancelled {
		t.Fatal("Escape does not cancel")
	}
	in = engine.Input{}
	in.PressKey(engine.KeyFor('q'))
	if _, cancelled := m.Update(in); !cancelled {
		t.Fatal("the Cancel key does not cancel")
	}
	in = engine.Input{}
	in.PressKey(engine.KeyFor('e'))
	if got, _ := m.Update(in); got != 1 {
		t.Fatalf("the Accept key activated %d, want 1", got)
	}
	if got, _ := m.Update(engine.Input{Pressed: engine.KeyEnter}); got != -1 {
		t.Fatal("Enter activates when Accept is replaced")
	}
}

func TestMenuKeysAssignedWholeEveryTickStillRepeat(t *testing.T) {
	m := keyMenu(ui.MenuKeys{})
	var moves []int
	for tick := range 8 {
		m.Keys = ui.MenuKeys{Repeat: true, RepeatDelay: 3, RepeatRate: 2}
		before := m.Selected
		in := engine.Input{Held: engine.KeyArrowDown}
		if tick == 0 {
			in.Pressed = engine.KeyArrowDown
		}
		m.Update(in)
		if m.Selected != before {
			moves = append(moves, tick)
		}
	}
	if want := []int{0, 3, 5, 7}; fmt.Sprint(moves) != fmt.Sprint(want) {
		t.Fatalf("the selection moved on ticks %v, want %v", moves, want)
	}
}
