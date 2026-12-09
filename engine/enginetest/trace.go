package enginetest

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/krapht-foundation/goje/engine"
)

// traceHeader is the first line of an encoded Trace. Its number is the version of the format.
const traceHeader = "# goje trace 1"

// changesHeader is the first line of a trace that holds only the ticks on which something changed.
const changesHeader = traceHeader + " changes"

// traceOutEnv names the environment variable that TraceTest reads.
const traceOutEnv = "TRACE_OUT"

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
//   - px, when Raster is set: a hash of the pixels of the frame, "-" on a tick that is not sampled;
//   - the fields that Extra and ExtraScene return, in this order.
//
// The text form, which Write produces and ReadTrace reads, is one header line and then one line
// per tick of space-separated name=value pairs. It holds no time, address, or path, so two traces
// of equal runs are equal byte for byte, and a plain diff shows the first difference on its first
// line. The draw hash covers the draw calls and not the pixels, so it is the same on every
// target for a deterministic scene, as a [Counter] is. The draw hash holds the atlas coordinates
// of every image call, so a game that repacks its sprite sheet changes it on the first tick; set
// Raster to add a hash of the pixels, which a repack does not change.
//
// With Changes set, a line is kept only for the first tick, the ticks on which the state hash, the
// input, or an extra field differs from the tick before, and the last tick, which makes the trace
// of a long idle run small. The header then reads "# goje trace 1 changes", and [Diff] compares a
// trace of this kind with one of the other kind tick by tick.
//
// The zero Trace is ready. It is not safe for concurrent use.
type Trace struct {
	// Extra, when not nil, is called after each tick and returns more fields for its line, such as
	// the position or the health that a game exposes, so that a difference names a value and not
	// only a hash. Step returns an error for a field that is not valid. Keep the names and their
	// order the same on every tick.
	Extra func() []Field

	// ExtraScene, when not nil, is called after each tick, after Extra, with the scene that
	// [Trace.Factory] made last, and returns more fields. It is nil-safe to leave unset. The scene
	// is nil until the runtime has entered a scene made by Factory.
	ExtraScene func(scene engine.Scene) []Field

	// Raster, when not nil, makes Step also draw the frame on it and add the field px, a hash of
	// its pixels and size. Unlike draw, px does not hold atlas coordinates, so it stays the same
	// when a sprite sheet is repacked, provided that the Raster was made with the same pictures.
	// Step calls Reset on it before each sampled frame.
	Raster *Raster

	// RasterEvery, when above 1, samples the pixels on every RasterEvery-th tick only; the other
	// ticks have px=-. A frame costs a software render, so a long run wants an interval.
	RasterEvery int

	// Changes keeps only the lines on which something changed, as the type's comment says. Set it
	// before the first Step.
	Changes bool

	lines    [][]Field
	frame    Counter
	ticks    int
	scene    engine.Scene
	prev     []Field // The fields that Changes compares, of the last tick.
	tailOpen bool    // The last line is a tick that did not change and is kept as the end.
	sparse   bool    // The lines are those of a trace with Changes.
}

// Len returns the number of ticks of the run, which is more than the number of lines of a trace
// with Changes.
func (t *Trace) Len() int { return t.ticks }

// Factory returns a factory that makes the scenes of factory and notes the last one, for
// ExtraScene. Start the runtime with it. A scene that a transition creates from another factory
// is not noted.
func (t *Trace) Factory(factory engine.SceneFactory) engine.SceneFactory {
	return func() engine.Scene {
		t.scene = factory()
		return t.scene
	}
}

// Step gives the runtime one tick with the input, draws the frame on a Counter, and adds the
// line of the tick. A failed Step or Draw adds nothing and returns the error.
func (t *Trace) Step(rt *engine.Runtime, in engine.Input) error {
	tick := t.ticks + 1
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
	if t.Raster != nil {
		px := "-"
		if tick%max(t.RasterEvery, 1) == 0 {
			t.Raster.Reset()
			if err := rt.Draw(t.Raster); err != nil {
				return fmt.Errorf("trace tick %d: draw: %w", tick, err)
			}
			px = hex16(pixelHash(t.Raster.Picture()))
		}
		line = append(line, Field{"px", px})
	}
	var extra []Field
	if t.Extra != nil {
		extra = t.Extra()
	}
	if t.ExtraScene != nil {
		extra = append(extra, t.ExtraScene(t.scene)...)
	}
	for _, f := range extra {
		if err := f.check(); err != nil {
			return fmt.Errorf("trace tick %d: %w", tick, err)
		}
	}
	line = append(line, extra...)
	t.ticks = tick
	if !t.Changes {
		t.lines = append(t.lines, line)
		return nil
	}
	t.sparse = true
	key := slices.DeleteFunc(slices.Clone(line), isPicture)
	if t.tailOpen {
		t.lines = t.lines[:len(t.lines)-1] // The tick before it is dropped when this one changes.
	}
	t.lines = append(t.lines, line)
	t.tailOpen = t.prev != nil && slices.Equal(t.prev[1:], key[1:])
	t.prev = key
	return nil
}

// isPicture reports the fields that a trace with Changes does not compare.
func isPicture(f Field) bool {
	return f.Name == "calls" || f.Name == "draw" || f.Name == "px"
}

// pixelHash hashes the size and the pixels of a picture, a 64-bit word at a time with the FNV-1a
// step and a shift that carries the high bits down, which is several times faster than a byte at
// a time. It is not FNV-1a and is only for comparing traces.
func pixelHash(img *image.NRGBA) uint64 {
	const prime = 1099511628211
	h := uint64(14695981039346656037)
	mix := func(v uint64) { h = (h ^ v) * prime; h ^= h >> 29 }
	mix(uint64(img.Rect.Dx())<<32 | uint64(img.Rect.Dy())) // #nosec G115 -- A size is never negative.
	pix := img.Pix
	for ; len(pix) >= 8; pix = pix[8:] {
		mix(binary.LittleEndian.Uint64(pix))
	}
	for _, b := range pix {
		mix(uint64(b))
	}
	return h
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
	if t.sparse {
		b.WriteString(changesHeader + "\n")
	} else {
		b.WriteString(traceHeader + "\n")
	}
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

// WriteFile creates the file at path, or truncates it, and writes the trace to it.
func (t *Trace) WriteFile(path string) (err error) {
	f, err := os.Create(path) // #nosec G304 G703 -- The caller names the file.
	if err != nil {
		return fmt.Errorf("write trace: %w", err)
	}
	defer func() {
		if cerr := f.Close(); err == nil && cerr != nil {
			err = fmt.Errorf("write trace: %w", cerr)
		}
	}()
	return t.Write(f)
}

// TraceTest is the body of a game's trace test. It skips the test unless the environment variable
// TRACE_OUT names a file, runs the inputs through the runtime on tr, and writes the trace to the
// file, so that the same test serves as a check and as the recorder of a trace for desync. Set
// the fields of tr, such as Extra, before the call, and stop the runtime after it. The test fails
// when a step or the write fails.
func TraceTest(tb testing.TB, tr *Trace, rt *engine.Runtime, inputs []engine.Input) {
	tb.Helper()
	path := os.Getenv(traceOutEnv)
	if path == "" {
		tb.Skip("set " + traceOutEnv + " to write the trace")
	}
	if err := tr.Run(rt, inputs); err != nil {
		tb.Fatal(err)
	}
	if err := tr.WriteFile(path); err != nil {
		tb.Fatal(err)
	}
}

// ReadTrace reads the text form that Write produces. It returns an error for a missing header
// or a line that is not a list of name=value pairs, and, in a trace of changes, for a line whose
// first field is not a tick above the one before.
func ReadTrace(r io.Reader) (*Trace, error) {
	sc := bufio.NewScanner(r)
	sc.Buffer(nil, 1<<20)
	t := &Trace{}
	switch {
	case !sc.Scan():
		if err := sc.Err(); err != nil {
			return nil, fmt.Errorf("read trace: %w", err)
		}
		return nil, errors.New("read trace: the first line is not " + strconv.Quote(traceHeader))
	case sc.Text() == traceHeader:
	case sc.Text() == changesHeader:
		t.sparse = true
	default:
		return nil, errors.New("read trace: the first line is not " + strconv.Quote(traceHeader))
	}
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
		if t.sparse {
			tick, err := strconv.Atoi(line[0].Value)
			if line[0].Name != "tick" || err != nil || tick <= t.ticks {
				return nil, fmt.Errorf(
					"read trace: line %d: a trace of changes needs a tick above %d first",
					n,
					t.ticks,
				)
			}
			t.ticks = tick
		}
		t.lines = append(t.lines, line)
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("read trace: %w", err)
	}
	if !t.sparse {
		t.ticks = len(t.lines)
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
// The result is false when the traces are equal. A trace of changes counts as a line for every
// tick, the last line that it holds; the fields calls, draw, and px are compared only on a tick
// that both traces hold a line for, because the other ticks have no value of their own.
func Diff(a, b *Trace) (Difference, bool) { return DiffSkip(a, b) }

// DiffSkip is Diff that leaves out the fields with the given names, such as "calls" and "draw"
// to compare the state of two runs whose drawing differs. A skipped field is not compared on any
// tick, and an extra field of another trace is skipped by its name as well.
func DiffSkip(a, b *Trace, skip ...string) (Difference, bool) {
	ca, cb := cursor{t: a}, cursor{t: b}
	for tick := 1; tick <= max(a.ticks, b.ticks); tick++ {
		la, ea, oka := ca.at(tick)
		lb, eb, okb := cb.at(tick)
		switch {
		case !oka:
			return Difference{Tick: tick, Field: "tick", A: "(end)", B: lb[0].Value}, true
		case !okb:
			return Difference{Tick: tick, Field: "tick", A: la[0].Value, B: "(end)"}, true
		}
		drop := skip
		if !ea || !eb {
			drop = append(slices.Clone(skip), "calls", "draw", "px")
		}
		la, lb = without(la, drop), without(lb, drop)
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
				return Difference{Tick: tick, Field: name, A: fa.Value, B: fb.Value}, true
			}
		}
	}
	return Difference{}, false
}

// without returns the line with the named fields removed, and the line itself when none is.
func without(line []Field, names []string) []Field {
	if len(names) == 0 ||
		!slices.ContainsFunc(line, func(f Field) bool { return slices.Contains(names, f.Name) }) {
		return line
	}
	return slices.DeleteFunc(
		slices.Clone(line),
		func(f Field) bool { return slices.Contains(names, f.Name) },
	)
}

// cursor reads the line of each tick, in increasing order, from a trace of either kind.
type cursor struct {
	t    *Trace
	next int
}

// at returns the line of the tick, whether the trace holds a line for exactly this tick, and
// false when the trace ended before it. A tick in a gap of a trace of changes gets the line before
// it, with its own tick number.
func (c *cursor) at(tick int) (line []Field, exact, ok bool) {
	if tick > c.t.ticks {
		return nil, false, false
	}
	if !c.t.sparse {
		return c.t.lines[tick-1], true, true
	}
	for c.next < len(c.t.lines) && tickOf(c.t.lines[c.next]) <= tick {
		c.next++
	}
	line = c.t.lines[c.next-1]
	if tickOf(line) == tick {
		return line, true, true
	}
	line = slices.Clone(line)
	line[0].Value = strconv.Itoa(tick)
	return line, false, true
}

func tickOf(line []Field) int {
	if n, err := strconv.Atoi(line[0].Value); err == nil {
		return n
	}
	return 0
}
