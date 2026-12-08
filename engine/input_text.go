package engine

// Typing turns the keys of an Input into the characters a text field takes, one
// tick at a time. It is key-based, not a text input: it knows the US layout, so
// a player on another layout types the letters of the physical keys, and it
// knows nothing of caps lock, composition, or the clipboard. For a game that
// needs those, a host would have to report text, which Input does not. What it
// gives is deterministic: the same recorded keys type the same text on every
// target, and a replay needs nothing beyond the keys it already records.
//
// The keys that type are the letters, the digits, Space, and the punctuation
// keys of MoreKeys. Shift, read from Held, gives capitals and the shifted
// symbols of the US layout. Backspace and Enter are reported as flags. A held
// key repeats with Repeater, which is how an operating system repeats a typed
// key, so a held Backspace deletes a character per repeat. A Typing is a value
// a scene keeps and the zero value is ready; its counters are state that a
// rollback must save.
type Typing struct {
	// Repeater times the repeats of held keys; set its Delay and Rate to change
	// them.
	Repeater Repeater
}

// Typed is what the keys of one tick typed.
type Typed struct {
	// Runes are the typed characters. When several keys act on one tick, which
	// Input cannot order, they come in the order of the key bits: Keys first,
	// then MoreKeys.
	Runes []rune
	// Backspace is true when Backspace acted, by a press or a repeat.
	Backspace bool
	// Enter is true when Enter was pressed. It does not repeat.
	Enter bool
}

// Step reads one tick of input and returns what it typed. Call it exactly once
// per Update. The result's Runes reuse the storage of buf, which a scene keeps
// between ticks to avoid an allocation; a nil buf allocates.
func (t *Typing) Step(in *Input, buf []rune) Typed {
	keys, more := t.Repeater.Step(in)
	typed := Typed{
		Runes:     buf[:0],
		Backspace: more.Has(KeyBackspace),
		Enter:     in.Pressed.Has(KeyEnter),
	}
	shift := 0
	if in.Held.Has(KeyShift) {
		shift = 1
	}
	for i := range typedKeys.keys {
		if keys>>i&1 != 0 && typedKeys.keys[i][0] != 0 {
			typed.Runes = append(typed.Runes, typedKeys.keys[i][shift])
		}
	}
	for i := range typedKeys.more {
		if more>>i&1 != 0 && typedKeys.more[i][0] != 0 {
			typed.Runes = append(typed.Runes, typedKeys.more[i][shift])
		}
	}
	return typed
}
