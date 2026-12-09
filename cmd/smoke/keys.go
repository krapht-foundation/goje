//go:build !wasm

package main

import (
	"fmt"
	"strings"
)

// key is what the browser's input events need to say that a key moved: the KeyboardEvent code,
// which is what the game reads, the key value, the Windows virtual key code that Chrome wants,
// and the modifier flag that the key sets while held.
type key struct {
	code, value string
	vk          int
	modifier    int
}

// Modifier flags of Input.dispatchKeyEvent.
const (
	modControl = 2
	modShift   = 8
)

var namedKeys = []key{
	{"Enter", "Enter", 13, 0},
	{"Escape", "Escape", 27, 0},
	{"Space", " ", 32, 0},
	{"Tab", "Tab", 9, 0},
	{"Backspace", "Backspace", 8, 0},
	{"Delete", "Delete", 46, 0},
	{"Insert", "Insert", 45, 0},
	{"Home", "Home", 36, 0},
	{"End", "End", 35, 0},
	{"PageUp", "PageUp", 33, 0},
	{"PageDown", "PageDown", 34, 0},
	{"ArrowLeft", "ArrowLeft", 37, 0},
	{"ArrowUp", "ArrowUp", 38, 0},
	{"ArrowRight", "ArrowRight", 39, 0},
	{"ArrowDown", "ArrowDown", 40, 0},
	{"ShiftLeft", "Shift", 16, modShift},
	{"ControlLeft", "Control", 17, modControl},
	{"Minus", "-", 189, 0},
	{"Equal", "=", 187, 0},
	{"Comma", ",", 188, 0},
	{"Period", ".", 190, 0},
	{"Slash", "/", 191, 0},
	{"Backslash", "\\", 220, 0},
	{"BracketLeft", "[", 219, 0},
	{"BracketRight", "]", 221, 0},
	{"Semicolon", ";", 186, 0},
	{"Quote", "'", 222, 0},
	{"Backquote", "`", 192, 0},
}

var keyAliases = map[string]string{
	"esc": "Escape", "left": "ArrowLeft", "right": "ArrowRight", "up": "ArrowUp", "down": "ArrowDown",
	"shift": "ShiftLeft", "control": "ControlLeft", "ctrl": "ControlLeft", "return": "Enter",
}

// lookupKey resolves a step's key name: a KeyboardEvent code in any case, a letter or digit, F1
// to F12, or one of a few aliases such as esc and left.
func lookupKey(name string) (key, error) {
	lower := strings.ToLower(name)
	if alias, ok := keyAliases[lower]; ok {
		lower = strings.ToLower(alias)
	}
	switch {
	case len(lower) == 1 && lower[0] >= 'a' && lower[0] <= 'z':
		return key{"Key" + strings.ToUpper(lower), lower, int(lower[0] - 'a' + 'A'), 0}, nil
	case len(lower) == 1 && lower[0] >= '0' && lower[0] <= '9':
		return key{"Digit" + lower, lower, int(lower[0]), 0}, nil
	case len(lower) == 4 && strings.HasPrefix(lower, "key") && lower[3] >= 'a' && lower[3] <= 'z':
		return lookupKey(lower[3:])
	case len(lower) == 6 && strings.HasPrefix(lower, "digit") && lower[5] >= '0' && lower[5] <= '9':
		return lookupKey(lower[5:])
	}
	var n int
	if _, err := fmt.Sscanf(
		lower,
		"f%d",
		&n,
	); err == nil && n >= 1 && n <= 12 &&
		lower == fmt.Sprintf("f%d", n) {
		return key{fmt.Sprintf("F%d", n), fmt.Sprintf("F%d", n), 111 + n, 0}, nil
	}
	for _, k := range namedKeys {
		if strings.EqualFold(k.code, lower) {
			return k, nil
		}
	}
	return key{}, fmt.Errorf("unknown key %q", name)
}
