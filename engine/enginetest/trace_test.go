package enginetest_test

import (
	"bytes"
	"image/color"
	"strings"
	"testing"

	"github.com/krapht-foundation/goje/engine"
	"github.com/krapht-foundation/goje/engine/enginetest"
)

// walker moves right by speed on each tick that the right arrow is held. It draws a 4x4 square
// at its position on a 16x8 view.
type walker struct {
	x, speed int
}

func (w *walker) Enter() error { return nil }
func (w *walker) Exit()        {}
func (w *walker) Update(t engine.Tick) (engine.Transition, error) {
	if t.Input.Held&engine.KeyArrowRight != 0 {
		w.x += w.speed
	}
	return engine.Transition{}, nil
}

func (w *walker) Draw(c engine.Canvas) {
	c.Clear(color.NRGBA{A: 255})
	c.Rect(float32(w.x), 2, 4, 4, color.NRGBA{R: 255, A: 255})
}
func (w *walker) StateHash() uint64 { return uint64(w.x) }

func factory(speed int) engine.SceneFactory {
	return func() engine.Scene { return &walker{speed: speed} }
}

func record(
	t *testing.T,
	speed int,
	script string,
	extra func() []enginetest.Field,
) *enginetest.Trace {
	t.Helper()
	inputs, err := enginetest.ParseScript(script)
	if err != nil {
		t.Fatal(err)
	}
	rt, err := engine.Start(factory(speed))
	if err != nil {
		t.Fatal(err)
	}
	defer rt.Stop()
	tr := &enginetest.Trace{Extra: extra}
	if err := tr.Run(rt, inputs); err != nil {
		t.Fatal(err)
	}
	return tr
}

func encode(t *testing.T, tr *enginetest.Trace) string {
	t.Helper()
	var b bytes.Buffer
	if err := tr.Write(&b); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func TestTraceTextIsStableAndRoundTrips(t *testing.T) {
	tr := record(t, 1, "right:2 .", nil)
	got := encode(t, tr)
	want := "# goje trace 1\n" +
		"tick=1 state=0000000000000001 calls=2 draw=" + field(got, 1, "draw") + " held=" + field(got, 1, "held") +
		" pressed=" + field(got, 1, "pressed") + " more=- morepressed=- pointer=- other=-\n"
	if !strings.HasPrefix(got, want) {
		t.Fatalf("first line:\n%s\nwant prefix:\n%s", got, want)
	}
	if h := field(
		got,
		1,
		"held",
	); h == "-" || field(got, 2, "pressed") != "-" ||
		field(got, 3, "held") != "-" {
		t.Errorf(
			"input columns: tick 1 held %q, tick 2 pressed %q, tick 3 held %q",
			h,
			field(got, 2, "pressed"),
			field(got, 3, "held"),
		)
	}
	if again := encode(t, record(t, 1, "right:2 .", nil)); again != got {
		t.Errorf("two equal runs gave different text:\n%s\n%s", got, again)
	}
	back, err := enginetest.ReadTrace(strings.NewReader(got))
	if err != nil {
		t.Fatal(err)
	}
	if encode(t, back) != got || back.Len() != 3 {
		t.Errorf("round trip changed the trace or its length %d", back.Len())
	}
}

// field returns the value of a field on the nth line after the header, from the encoded text.
func field(text string, n int, name string) string {
	for w := range strings.FieldsSeq(strings.Split(text, "\n")[n]) {
		if v, ok := strings.CutPrefix(w, name+"="); ok {
			return v
		}
	}
	return "(missing)"
}

func TestDiffNamesTheFirstDifferentTickAndField(t *testing.T) {
	a := record(t, 1, "right:5", nil)
	if d, ok := enginetest.Diff(a, record(t, 1, "right:5", nil)); ok {
		t.Fatalf("equal runs differ: %v", d)
	}
	// Speed 2 changes the state on tick 1 already, and the draw hash with it.
	d, ok := enginetest.Diff(a, record(t, 2, "right:5", nil))
	if !ok || d.Tick != 1 || d.Field != "state" || d.A != "0000000000000001" ||
		d.B != "0000000000000002" {
		t.Errorf("speed: %+v, %v", d, ok)
	}
	// A different script differs first in the held keys of tick 3.
	d, ok = enginetest.Diff(a, record(t, 1, "right:2 .:3", nil))
	if !ok || d.Tick != 3 || d.Field != "state" {
		t.Errorf("script: %+v, %v", d, ok)
	}
	// A shorter trace differs where it ends.
	d, ok = enginetest.Diff(a, record(t, 1, "right:3", nil))
	if !ok || d.Tick != 4 || d.Field != "tick" || d.A != "4" || d.B != "(end)" {
		t.Errorf("shorter: %+v, %v", d, ok)
	}
	d, ok = enginetest.Diff(record(t, 1, "right:3", nil), a)
	if !ok || d.Tick != 4 || d.A != "(end)" || d.B != "4" {
		t.Errorf("longer: %+v, %v", d, ok)
	}
}

func TestDiffOfExtraFields(t *testing.T) {
	n := 0
	extra := func(v int) func() []enginetest.Field {
		return func() []enginetest.Field {
			n++
			return []enginetest.Field{{Name: "hp", Value: string(rune('0' + v + n/3))}}
		}
	}
	n = 0
	a := record(t, 1, "right:6", extra(1))
	n = 0
	b := record(t, 1, "right:6", extra(1))
	if d, ok := enginetest.Diff(a, b); ok {
		t.Fatalf("equal: %v", d)
	}
	n = 0
	c := record(t, 1, "right:6", extra(2)) // hp differs on every tick.
	if d, ok := enginetest.Diff(a, c); !ok || d.Tick != 1 || d.Field != "hp" {
		t.Errorf("extra: %+v, %v", d, ok)
	}
	// A field that one line has and the other lacks is named, and so is a renamed one.
	if d, ok := enginetest.Diff(
		a,
		record(t, 1, "right:6", nil),
	); !ok || d.Field != "hp" ||
		d.B != "(none)" {
		t.Errorf("missing: %+v, %v", d, ok)
	}
}

func TestTraceRejectsBadFields(t *testing.T) {
	rt, err := engine.Start(factory(1))
	if err != nil {
		t.Fatal(err)
	}
	defer rt.Stop()
	for _, f := range []enginetest.Field{{"", "1"}, {"a b", "1"}, {"a=b", "1"}, {"hp", ""}, {"hp", "1 2"}} {
		tr := &enginetest.Trace{Extra: func() []enginetest.Field { return []enginetest.Field{f} }}
		if err := tr.Step(rt, engine.Input{}); err == nil || tr.Len() != 0 {
			t.Errorf("field %+v: err %v, %d lines", f, err, tr.Len())
		}
	}
}

func TestInputColumns(t *testing.T) {
	rt, err := engine.Start(factory(1))
	if err != nil {
		t.Fatal(err)
	}
	defer rt.Stop()
	var tr enginetest.Trace
	for _, in := range []engine.Input{
		{Pointer: engine.Pointer{X: 3.5, Y: 4, Inside: true}},
		{PrimaryHeld: true},
		{MoreHeld: engine.KeyB, MorePressed: engine.KeyB},
	} {
		if err := tr.Step(rt, in); err != nil {
			t.Fatal(err)
		}
	}
	text := encode(t, &tr)
	if field(text, 1, "pointer") != "3.5,4" || field(text, 1, "other") != "-" ||
		field(text, 2, "pointer") != "-" || field(text, 2, "other") == "-" ||
		field(text, 3, "more") != "1" || field(text, 3, "morepressed") != "1" {
		t.Errorf("columns:\n%s", text)
	}
}

func TestReadTraceRejects(t *testing.T) {
	for name, text := range map[string]string{
		"empty":     "",
		"no header": "tick=1\n",
		"no equals": "# goje trace 1\ntick=1 state\n",
		"bad name":  "# goje trace 1\n=1\n",
	} {
		if _, err := enginetest.ReadTrace(strings.NewReader(text)); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestParseScript(t *testing.T) {
	in, err := enginetest.ParseScript("right:2 . a a .:2 ctrl+a")
	if err != nil {
		t.Fatal(err)
	}
	if len(in) != 8 {
		t.Fatalf("%d ticks, want 8", len(in))
	}
	if in[0].Held != engine.KeyArrowRight || in[0].Pressed != engine.KeyArrowRight ||
		in[1].Held != engine.KeyArrowRight || in[1].Pressed != 0 || in[2] != (engine.Input{}) {
		t.Errorf("right:2 gave %+v %+v %+v", in[0], in[1], in[2])
	}
	if in[3].Held != engine.KeyA || in[3].Pressed != engine.KeyA || in[4].Held != engine.KeyA ||
		in[4].Pressed != 0 {
		t.Errorf("a a: %+v %+v", in[3], in[4])
	}
	if last := in[7]; last.Held != engine.KeyControl|engine.KeyA ||
		last.Pressed != engine.KeyControl|engine.KeyA {
		t.Errorf("chord: %+v", last)
	}
	more, err := enginetest.ParseScript("i")
	if err != nil || more[0].MoreHeld != engine.KeyI || more[0].MorePressed != engine.KeyI {
		t.Errorf("a MoreKey: %+v, %v", more, err)
	}
	for _, bad := range []string{"nope", "right:0", "right:x", "right:99999999999", "a+nope", "ab"} {
		if _, err := enginetest.ParseScript(bad); err == nil {
			t.Errorf("%q: no error", bad)
		}
	}
}

func TestPlayDrawsTheFrameAfterTheLastTick(t *testing.T) {
	in, err := enginetest.ParseScript("right:3")
	if err != nil {
		t.Fatal(err)
	}
	r, err := enginetest.Play(factory(2), nil, 16, 8, 1, in)
	if err != nil {
		t.Fatal(err)
	}
	// Three ticks at speed 2 put the square at x = 6.
	if got := r.Picture().NRGBAAt(6, 2); got.R != 255 {
		t.Errorf("pixel (6, 2) is %v, want red", got)
	}
	if got := r.Picture().NRGBAAt(5, 2); got.R != 0 {
		t.Errorf("pixel (5, 2) is %v, want black", got)
	}
}
