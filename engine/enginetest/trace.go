package enginetest

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/krapht-foundation/goje/engine"
)

// traceHeader is the first line of an encoded Trace. Its number is the version of the format.
const traceHeader = "# goje trace 1"

// Field is one name=value pair on a line of a Trace. The name and the value are not empty and
// hold no space or control character, and a name holds no "=".
type Field struct{ Name, Value string }

// Trace records one line per tick of a run, so that two runs of a game, on two targets or in two
// versions of the code, can be compared tick by tick and the first difference can be named. Each
// line holds, in this order:
//
//   - tick, the number of the tick, counted from 1 by the Trace;
//   - state, the scene's [engine.Runtime.StateHash] in 16 hex digits, or "-" when the scene is no
//     [engine.Hasher];
//   - calls and draw, the draw call count and the [Counter] hash of the frame that the scene
//     draws after the tick;
//   - held, pressed, more, and morepressed, the keys of the tick's input in hex, "-" for none;
//   - pointer, "x,y" when the pointer is inside the viewport and "-" otherwise;
//   - other, a hash of the rest of the input (buttons, touches, gamepads, wheel), "-" when it is
//     all zero;
//   - the fields that Extra returns, in its order.
//
// The text form, which Write produces and ReadTrace reads, is one header line and then one line
// per tick of space-separated name=value pairs. It holds no time, address, or path, so two traces
// of equal runs are equal byte for byte, and a plain diff shows the first difference on its first
// line. The draw hash covers the draw calls and not the pixels, so it is the same on every
// target for a deterministic scene, as a [Counter] is.
//
// The zero Trace is ready. It is not safe for concurrent use.
type Trace struct {
	// Extra, when not nil, is called after each tick and returns more fields for its line, such as
	// the position or the health that a game exposes, so that a difference names a value and not
	// only a hash. Step returns an error for a field that is not valid. Keep the names and their
	// order the same on every tick.
	Extra func() []Field

	lines [][]Field
	frame Counter
}

// Len returns the number of ticks recorded.
func (t *Trace) Len() int { return len(t.lines) }

// Step gives the runtime one tick with the input, draws the frame on a Counter, and adds the
// line of the tick. A failed Step or Draw adds nothing and returns the error.
func (t *Trace) Step(rt *engine.Runtime, in engine.Input) error {
	tick := len(t.lines) + 1
	if err := rt.Step(in); err != nil {
		return fmt.Errorf("trace tick %d: %w", tick, err)
	}
	t.frame.Reset()
	if err := rt.Draw(&t.frame); err != nil {
		return fmt.Errorf("trace tick %d: draw: %w", tick, err)
	}
	state := "-"
	if h, ok := rt.StateHash(); ok {
		state = hex16(h)
	}
	line := []Field{
		{"tick", strconv.Itoa(tick)},
		{"state", state},
		{"calls", strconv.Itoa(t.frame.Calls)},
		{"draw", hex16(t.frame.Hash())},
		{"held", hexOrDash(uint64(in.Held))},
		{"pressed", hexOrDash(uint64(in.Pressed))},
		{"more", hexOrDash(uint64(in.MoreHeld))},
		{"morepressed", hexOrDash(uint64(in.MorePressed))},
		{"pointer", pointer(in.Pointer)},
		{"other", other(in)},
	}
	if t.Extra != nil {
		for _, f := range t.Extra() {
			if err := f.check(); err != nil {
				return fmt.Errorf("trace tick %d: %w", tick, err)
			}
			line = append(line, f)
		}
	}
	t.lines = append(t.lines, line)
	return nil
}

// Run calls Step for each input in turn and stops at the first error.
func (t *Trace) Run(rt *engine.Runtime, inputs []engine.Input) error {
	for _, in := range inputs {
		if err := t.Step(rt, in); err != nil {
			return err
		}
	}
	return nil
}

func (f Field) check() error {
	bad := func(s string) bool {
		return s == "" || strings.ContainsFunc(s, func(r rune) bool { return r <= ' ' || r == 0x7f })
	}
	if bad(f.Name) || strings.Contains(f.Name, "=") || bad(f.Value) {
		return fmt.Errorf(
			"trace field %q=%q: the name and the value need text without spaces, and the name no '='",
			f.Name,
			f.Value,
		)
	}
	return nil
}

func hex16(v uint64) string { return fmt.Sprintf("%016x", v) }

func hexOrDash(v uint64) string {
	if v == 0 {
		return "-"
	}
	return strconv.FormatUint(v, 16)
}

func pointer(p engine.Pointer) string {
	if !p.Inside {
		return "-"
	}
	return strconv.FormatFloat(p.X, 'g', -1, 64) + "," + strconv.FormatFloat(p.Y, 'g', -1, 64)
}

// other summarizes the parts of an Input that have no field of their own.
func other(in engine.Input) string {
	in.Held, in.Pressed, in.MoreHeld, in.MorePressed, in.Pointer = 0, 0, 0, 0, engine.Pointer{}
	if in == (engine.Input{}) {
		return "-"
	}
	h := uint64(14695981039346656037) // FNV-1a, 64 bits.
	for _, b := range fmt.Appendf(nil, "%+v", in) {
		h = (h ^ uint64(b)) * 1099511628211
	}
	return hex16(h)
}

// Write encodes the trace as text, which ReadTrace reads back.
func (t *Trace) Write(w io.Writer) error {
	var b strings.Builder
	b.WriteString(traceHeader + "\n")
	for _, line := range t.lines {
		for i, f := range line {
			if i > 0 {
				b.WriteByte(' ')
			}
			b.WriteString(f.Name + "=" + f.Value)
		}
		b.WriteByte('\n')
	}
	if _, err := io.WriteString(w, b.String()); err != nil {
		return fmt.Errorf("write trace: %w", err)
	}
	return nil
}

// ReadTrace reads the text form that Write produces. It returns an error for a missing header
// or a line that is not a list of name=value pairs.
func ReadTrace(r io.Reader) (*Trace, error) {
	sc := bufio.NewScanner(r)
	sc.Buffer(nil, 1<<20)
	if !sc.Scan() || sc.Text() != traceHeader {
		if err := sc.Err(); err != nil {
			return nil, fmt.Errorf("read trace: %w", err)
		}
		return nil, errors.New("read trace: the first line is not " + strconv.Quote(traceHeader))
	}
	t := &Trace{}
	for n := 2; sc.Scan(); n++ {
		var line []Field
		for word := range strings.FieldsSeq(sc.Text()) {
			name, value, ok := strings.Cut(word, "=")
			if f := (Field{name, value}); !ok || f.check() != nil {
				return nil, fmt.Errorf("read trace: line %d: %q is not name=value", n, word)
			}
			line = append(line, Field{name, value})
		}
		if len(line) == 0 {
			continue
		}
		t.lines = append(t.lines, line)
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("read trace: %w", err)
	}
	return t, nil
}

// Difference is the first place where two traces differ.
type Difference struct {
	// Tick is the number of the tick whose lines differ, or the first tick that only one trace has.
	Tick int
	// Field is the name of the first field that differs. It is "tick" when one trace ends first.
	Field string
	// A and B are the values in the first and the second trace. "(end)" stands for a trace that
	// has no such tick, and "(none)" for a line that has no such field.
	A, B string
}

// String returns the difference as one line.
func (d Difference) String() string {
	return fmt.Sprintf("tick %d, field %s: %s, then %s", d.Tick, d.Field, d.A, d.B)
}

// Diff compares two traces line by line and field by field, and returns the first difference.
// The result is false when the traces are equal.
func Diff(a, b *Trace) (Difference, bool) {
	for i := range max(len(a.lines), len(b.lines)) {
		if i >= len(a.lines) {
			return Difference{
				Tick:  tickOf(b.lines[i], i),
				Field: "tick",
				A:     "(end)",
				B:     b.lines[i][0].Value,
			}, true
		}
		if i >= len(b.lines) {
			return Difference{
				Tick:  tickOf(a.lines[i], i),
				Field: "tick",
				A:     a.lines[i][0].Value,
				B:     "(end)",
			}, true
		}
		la, lb := a.lines[i], b.lines[i]
		for j := range max(len(la), len(lb)) {
			fa, fb := Field{"", "(none)"}, Field{"", "(none)"}
			if j < len(la) {
				fa = la[j]
			}
			if j < len(lb) {
				fb = lb[j]
			}
			if fa != fb {
				name := fa.Name
				switch {
				case fa.Name == "":
					name = fb.Name
				case fb.Name != "" && fb.Name != fa.Name:
					name = fa.Name + "/" + fb.Name
				}
				return Difference{Tick: tickOf(la, i), Field: name, A: fa.Value, B: fb.Value}, true
			}
		}
	}
	return Difference{}, false
}

func tickOf(line []Field, i int) int {
	if n, err := strconv.Atoi(line[0].Value); err == nil && line[0].Name == "tick" {
		return n
	}
	return i + 1
}
