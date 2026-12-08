package engine

import "strings"

// Key names keys of either set, Keys or MoreKeys, so that a game need not know
// which set holds a letter. A Key with one bit set in total is one key; a Key
// may also carry several, as a set. The zero Key is no key, and Keys compare
// with ==.
type Key struct {
	Keys Keys
	More MoreKeys
}

// Valid reports whether the Key is exactly one key.
func (k Key) Valid() bool {
	return k.Keys != 0 && k.More == 0 && k.Keys&(k.Keys-1) == 0 ||
		k.Keys == 0 && k.More != 0 && k.More&(k.More-1) == 0
}

// KeyFor returns the key that types r on a US layout without Shift: the letters
// a to z, in either case, the digits, the space, and the punctuation keys that
// MoreKeys has. It returns the zero Key for any other rune. Like the key names,
// it follows physical positions, not the layout of the player.
func KeyFor(r rune) Key {
	if 'A' <= r && r <= 'Z' {
		r += 'a' - 'A'
	}
	if r == 0 {
		return Key{}
	}
	for i, c := range &typedKeys.keys {
		if c[0] == r {
			return Key{Keys: 1 << i}
		}
	}
	for i, c := range &typedKeys.more {
		if c[0] == r {
			return Key{More: 1 << i}
		}
	}
	return Key{}
}

// Intersects reports whether k and other have a key in common.
func (k Key) Intersects(other Key) bool { return k.Keys&other.Keys != 0 || k.More&other.More != 0 }

// KeyPressedAny reports whether any key of k is in Pressed or MorePressed.
func (in *Input) KeyPressedAny(k Key) bool {
	return in.Pressed&k.Keys != 0 || in.MorePressed&k.More != 0
}

// KeyHeld reports whether every key of k is in Held or MoreHeld.
func (in *Input) KeyHeld(k Key) bool { return in.Held.Has(k.Keys) && in.MoreHeld.Has(k.More) }

// KeyPressed reports whether every key of k is in Pressed or MorePressed.
func (in *Input) KeyPressed(
	k Key,
) bool {
	return in.Pressed.Has(k.Keys) && in.MorePressed.Has(k.More)
}

// PressKey adds k to Held and Pressed, as the host does for a key that goes
// down, so a test or a bot can synthesize input without knowing which set holds
// the key.
func (in *Input) PressKey(k Key) {
	in.Held |= k.Keys
	in.Pressed |= k.Keys
	in.MoreHeld |= k.More
	in.MorePressed |= k.More
}

// HoldKey adds k to Held only: the key was already down at the previous tick.
func (in *Input) HoldKey(k Key) {
	in.Held |= k.Keys
	in.MoreHeld |= k.More
}

// typedKeys holds, for each bit of Keys and MoreKeys, the rune the key types
// without and with Shift on a US layout, and zero for a key that types nothing.
var typedKeys = buildTypedKeys()

type typedTable struct {
	keys [32][2]rune
	more [64][2]rune
}

func buildTypedKeys() (t typedTable) {
	letters := [...]Keys{KeyA, KeyD, KeyF, KeyH, KeyR, KeyS, KeyW}
	for i, c := range "adfhrsw" {
		t.keys[bitIndex(uint64(letters[i]))] = [2]rune{c, c - 'a' + 'A'}
	}
	for i, c := range strings.ToLower(MoreKeyLetters) {
		t.more[i] = [2]rune{c, c - 'a' + 'A'}
	}
	const shifted = "!@#$%^&*("
	for i := range 9 {
		t.keys[bitIndex(uint64(Key1))+i] = [2]rune{'1' + rune(i), rune(shifted[i])}
	}
	t.keys[bitIndex(uint64(KeySpace))] = [2]rune{' ', ' '}
	punctuation := []struct {
		key        MoreKeys
		plain, alt rune
	}{
		{Key0, '0', ')'},
		{KeyMinus, '-', '_'},
		{KeyEqual, '=', '+'},
		{KeyComma, ',', '<'},
		{KeyPeriod, '.', '>'},
		{KeySlash, '/', '?'},
		{KeyBackslash, '\\', '|'},
		{KeyBracketLeft, '[', '{'},
		{KeyBracketRight, ']', '}'},
		{KeySemicolon, ';', ':'},
		{KeyQuote, '\'', '"'},
		{KeyBackquote, '`', '~'},
	}
	for _, p := range punctuation {
		t.more[bitIndex(uint64(p.key))] = [2]rune{p.plain, p.alt}
	}
	return t
}

func bitIndex(bit uint64) int {
	i := 0
	for ; bit > 1; bit >>= 1 {
		i++
	}
	return i
}
