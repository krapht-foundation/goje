package enginetest

import (
	"errors"
	"fmt"
	"image"
	"strconv"
	"strings"

	"github.com/krapht-foundation/goje/engine"
)

// keyWords names the keys that have no single character to type. A letter, a digit, or a
// punctuation key is named by its character, as [engine.KeyFor] reads it.
var keyWords = map[string]engine.Key{
	"left":  {Keys: engine.KeyArrowLeft},
	"right": {Keys: engine.KeyArrowRight},
	"up":    {Keys: engine.KeyArrowUp},
	"down":  {Keys: engine.KeyArrowDown},
	"space": {Keys: engine.KeySpace},
	"enter": {Keys: engine.KeyEnter},
	"esc":   {Keys: engine.KeyEscape},
	"tab":   {Keys: engine.KeyTab},
	"shift": {Keys: engine.KeyShift},
	"ctrl":  {Keys: engine.KeyControl},
	"f1":    {Keys: engine.KeyF1},
	"f2":    {Keys: engine.KeyF2},
	"f3":    {Keys: engine.KeyF3},
	"f4":    {Keys: engine.KeyF4},
	"f5":    {Keys: engine.KeyF5},
	"f6":    {Keys: engine.KeyF6},
}

// maxScriptTicks bounds a script, so that a typo such as "right:99999999999" is an error and not
// a run of billions of ticks.
const maxScriptTicks = 1 << 24

// ParseScript turns a short text into one [engine.Input] per tick, for [Play], [Trace.Run], or a
// loop of Runtime.Step. The text is steps separated by spaces:
//
//   - "right" holds the right arrow for one tick, and "right:30" for 30;
//   - "ctrl+a:5" holds a chord;
//   - "." is one tick with nothing held, and ".:60" is 60.
//
// A key is a word (left, right, up, down, space, enter, esc, tab, shift, ctrl, f1 to f6) or the
// one character that types it, such as "a", "7", or "-". The steps run one after another. A key
// counts as pressed on the first tick that it is held after a tick on which it was not, as a
// host reports it, so "a a" is one press held for two ticks, and "a . a" is two presses. The
// script has keyboard input only; a game that needs the mouse or a touch builds its Inputs by
// hand.
func ParseScript(text string) ([]engine.Input, error) {
	var inputs []engine.Input
	var prev engine.Key
	for step := range strings.FieldsSeq(text) {
		chord, count, err := parseStep(step)
		if err != nil {
			return nil, err
		}
		if len(inputs)+count > maxScriptTicks {
			return nil, fmt.Errorf("script %q: more than %d ticks", step, maxScriptTicks)
		}
		for range count {
			var in engine.Input
			in.PressKey(chord)
			in.Pressed &^= prev.Keys // A key that was already down is held, not pressed.
			in.MorePressed &^= prev.More
			inputs = append(inputs, in)
			prev = chord
		}
	}
	return inputs, nil
}

func parseStep(step string) (engine.Key, int, error) {
	keys, count := step, 1
	if before, after, ok := strings.Cut(step, ":"); ok && before != "" {
		n, err := strconv.Atoi(after)
		if err != nil || n < 1 {
			return engine.Key{}, 0, fmt.Errorf(
				"script step %q: the count after ':' is a number from 1",
				step,
			)
		}
		keys, count = before, n
	}
	if keys == "." {
		return engine.Key{}, count, nil
	}
	var chord engine.Key
	for name := range strings.SplitSeq(keys, "+") {
		k, ok := keyWords[strings.ToLower(name)]
		if r := []rune(name); !ok && len(r) == 1 {
			k = engine.KeyFor(r[0])
		}
		if !k.Valid() {
			return engine.Key{}, 0, fmt.Errorf("script step %q: %q is not a key name", step, name)
		}
		chord.Keys |= k.Keys
		chord.More |= k.More
	}
	return chord, count, nil
}

// Play starts the scene, gives it one tick per input, and draws the frame after the last tick on
// a new [Raster] of width by height logical pixels at the given scale. The atlas is the game's
// launch image, as for [NewRaster], and may be nil. With no inputs it draws the first frame, as
// a host does. It is what a game's own screenshot command or test calls; see
// [ParseScript] for a way to write the inputs.
func Play(
	factory engine.SceneFactory,
	atlas *image.NRGBA,
	width, height, scale int,
	inputs []engine.Input,
) (r *Raster, err error) {
	rt, err := engine.Start(factory)
	if err != nil {
		return nil, fmt.Errorf("play: %w", err)
	}
	defer func() { err = errors.Join(err, rt.Stop()) }()
	for i, in := range inputs {
		if err := rt.Step(in); err != nil {
			return nil, fmt.Errorf("play tick %d: %w", i+1, err)
		}
	}
	r = NewRaster(atlas, width, height, scale)
	if err := rt.Draw(r); err != nil {
		return nil, fmt.Errorf("play: draw: %w", err)
	}
	return r, nil
}
