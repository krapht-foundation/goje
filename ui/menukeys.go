package ui

import "github.com/krapht-foundation/goje/engine"

// MenuKeys is the keyboard of a Menu. The zero value is the default: Arrow Up and
// Arrow Down move the selection, Enter activates, Escape cancels, and nothing
// repeats. A game with rebindable keys sets the fields from its bindings, for
// example from action.Map.Keys, so that the menu follows them.
type MenuKeys struct {
	// Up, Down, and Accept replace the default keys when they are not the zero
	// Key. Each may name several keys, which any of them triggers. Cancel adds
	// to Escape, which always cancels because it is the way out of every screen.
	Up, Down, Accept, Cancel engine.Key
	// Repeat makes a held Up or Down key keep moving the selection, with
	// engine.Repeater timing from RepeatDelay and RepeatRate ticks, zero for
	// engine.RepeatDelay and engine.RepeatRate. Accept and Cancel never repeat.
	// The counter that times the repeat lives in the Menu, so a game may assign a whole MenuKeys
	// value to Menu.Keys on every tick without restarting it.
	Repeat                  bool
	RepeatDelay, RepeatRate uint16
}

// step reads one tick of keys, counting repeats in r, and returns the edges the menu acts on.
func (k *MenuKeys) step(r *engine.Repeater, in *engine.Input) (up, down, accept, cancel bool) {
	moved := engine.Key{Keys: in.Pressed, More: in.MorePressed}
	if k.Repeat {
		r.Delay, r.Rate = k.RepeatDelay, k.RepeatRate
		moved.Keys, moved.More = r.Step(in)
	}
	return moved.Intersects(orDefault(k.Up, engine.KeyArrowUp)),
		moved.Intersects(orDefault(k.Down, engine.KeyArrowDown)),
		in.KeyPressedAny(orDefault(k.Accept, engine.KeyEnter)),
		in.KeyPressedAny(k.Cancel) || in.Pressed.Has(engine.KeyEscape)
}

func orDefault(k engine.Key, def engine.Keys) engine.Key {
	if k == (engine.Key{}) {
		return engine.Key{Keys: def}
	}
	return k
}
