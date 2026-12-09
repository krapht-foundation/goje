package enginetest

import (
	"errors"
	"fmt"
	"image"
	"math"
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
// host reports it, so "a a" is one press held for two ticks, and "a . a" is two presses.
//
// Four more steps drive the pointer, with X and Y in logical pixels as decimals, which may be
// negative, and a count that defaults to 1:
//
//   - "move:X,Y:N" puts the pointer at X,Y for N ticks;
//   - "press:X,Y:N" moves to X,Y and holds the left button for N ticks, with the press edge on
//     the first;
//   - "release:N" lets go of the left button at the last position, with the release edge on the
//     first of N ticks;
//   - "click:X,Y" is one tick of "press" and one of "release".
//
// After a pointer step every later tick keeps the pointer inside the view at its position, and a
// held button stays held through key steps and "." until a "release", so a drag is
// "press:10,10 move:50,50:10 release". A "release" with no pointer step before it is an error.
// A script has no touch, wheel, right button, or gamepad input; a game that needs them builds its
// Inputs by hand.
func ParseScript(text string) ([]engine.Input, error) {
	var inputs []engine.Input
	var prev engine.Key
	var ptr engine.Pointer
	held := false
	add := func(chord engine.Key, edge func(*engine.Input)) {
		var in engine.Input
		in.PressKey(chord)
		in.Pressed &^= prev.Keys // A key that was already down is held, not pressed.
		in.MorePressed &^= prev.More
		in.Pointer, in.PrimaryHeld = ptr, held
		if edge != nil {
			edge(&in)
		}
		inputs = append(inputs, in)
		prev = chord
	}
	for step := range strings.FieldsSeq(text) {
		if ps, ok, err := parsePointerStep(step); ok || err != nil {
			if err != nil {
				return nil, err
			}
			if len(inputs)+ps.count > maxScriptTicks {
				return nil, fmt.Errorf("script %q: more than %d ticks", step, maxScriptTicks)
			}
			if ps.kind == "release" && !ptr.Inside {
				return nil, fmt.Errorf("script step %q: release needs a move or a press before it", step)
			}
			if ps.kind != "release" {
				ptr = engine.Pointer{X: ps.x, Y: ps.y, Inside: true}
			}
			held = ps.kind == "press" || (held && ps.kind == "move")
			for i := range ps.count {
				var edge func(*engine.Input)
				switch {
				case ps.kind == "press" && i == 0:
					edge = func(in *engine.Input) { in.PrimaryPress = engine.MousePress{X: ptr.X, Y: ptr.Y, Valid: true} }
				case ps.kind == "click" && i == 0:
					held = true
					edge = func(in *engine.Input) { in.PrimaryPress = engine.MousePress{X: ptr.X, Y: ptr.Y, Valid: true} }
				case ps.kind == "click":
					held = false
					edge = func(in *engine.Input) { in.PrimaryRelease = engine.MousePress{X: ptr.X, Y: ptr.Y, Valid: true} }
				case ps.kind == "release" && i == 0:
					edge = func(in *engine.Input) { in.PrimaryRelease = engine.MousePress{X: ptr.X, Y: ptr.Y, Valid: true} }
				}
				add(engine.Key{}, edge)
			}
			continue
		}
		chord, count, err := parseStep(step)
		if err != nil {
			return nil, err
		}
		if len(inputs)+count > maxScriptTicks {
			return nil, fmt.Errorf("script %q: more than %d ticks", step, maxScriptTicks)
		}
		for range count {
			add(chord, nil)
		}
	}
	return inputs, nil
}

type pointerStep struct {
	kind  string // "move", "press", "release", or "click"; a click lasts two ticks.
	x, y  float64
	count int
}

// parsePointerStep reads a step that starts with a pointer word. ok is false for any other step.
func parsePointerStep(step string) (ps pointerStep, ok bool, err error) {
	parts := strings.Split(step, ":")
	ps = pointerStep{kind: parts[0], count: 1}
	switch ps.kind {
	case "move", "press", "click":
		most := 3 // The name, the position, and a count; a click has no count.
		if ps.kind == "click" {
			most = 2
		}
		fail := func() (pointerStep, bool, error) {
			return ps, true, fmt.Errorf(
				"script step %q: use %s:X,Y with decimal coordinates, and at most one count",
				step,
				ps.kind,
			)
		}
		if len(parts) < 2 || len(parts) > most {
			return fail()
		}
		xs, ys, cut := strings.Cut(parts[1], ",")
		var ex, ey error
		ps.x, ex = strconv.ParseFloat(xs, 64)
		ps.y, ey = strconv.ParseFloat(ys, 64)
		if !cut || ex != nil || ey != nil || math.IsNaN(ps.x+ps.y) || math.IsInf(ps.x+ps.y, 0) {
			return fail()
		}
		parts = parts[2:]
	case "release":
		parts = parts[1:]
	default:
		return ps, false, nil
	}
	if len(parts) > 1 {
		return ps, true, fmt.Errorf("script step %q: too many ':' parts", step)
	}
	if len(parts) == 1 {
		n, err := strconv.Atoi(parts[0])
		if err != nil || n < 1 {
			return ps, true, fmt.Errorf("script step %q: the count after ':' is a number from 1", step)
		}
		ps.count = n
	}
	if ps.kind == "click" {
		ps.count = 2
	}
	return ps, true, nil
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
