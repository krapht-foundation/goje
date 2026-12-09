package enginetest_test

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"os"
	"path/filepath"
	"strconv"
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

// sprite draws one 2x2 image from the region src of the atlas.
type sprite struct{ src image.Rectangle }

func (s *sprite) Enter() error                                  { return nil }
func (s *sprite) Exit()                                         {}
func (s *sprite) Update(engine.Tick) (engine.Transition, error) { return engine.Transition{}, nil }
func (s *sprite) Draw(c engine.Canvas)                          { c.Image(s.src, 1, 1, 2, 2) }

// sheet returns an atlas with a red 2x2 sprite at x and the rectangle of the sprite.
func sheet(x int) (*image.NRGBA, image.Rectangle) {
	atlas := image.NewNRGBA(image.Rect(0, 0, 8, 4))
	r := image.Rect(x, 0, x+2, 2)
	draw.Draw(atlas, r, image.NewUniform(color.NRGBA{R: 255, A: 255}), image.Point{}, draw.Src)
	return atlas, r
}

func TestPixelHashIgnoresAtlasRepacksAndSeesPixels(t *testing.T) {
	run := func(x int, tint uint8) *enginetest.Trace {
		atlas, src := sheet(x)
		atlas.SetNRGBA(src.Min.X, 0, color.NRGBA{R: tint, A: 255})
		rt, err := engine.Start(func() engine.Scene { return &sprite{src: src} })
		if err != nil {
			t.Fatal(err)
		}
		defer rt.Stop()
		tr := &enginetest.Trace{Raster: enginetest.NewRaster(atlas, 4, 4, 1), RasterEvery: 2}
		if err := tr.Run(rt, make([]engine.Input, 4)); err != nil {
			t.Fatal(err)
		}
		return tr
	}
	a, repacked, recolored := run(0, 255), run(4, 255), run(0, 9)
	if d, differs := enginetest.Diff(a, repacked); !differs || d.Field != "draw" {
		t.Fatalf("a repack moves the draw hash first: %v %v", d, differs)
	}
	if d, differs := enginetest.DiffSkip(a, repacked, "draw"); differs {
		t.Fatalf("a repack changed the pixels: %v", d)
	}
	if d, differs := enginetest.DiffSkip(
		a,
		recolored,
		"draw",
	); !differs || d.Field != "px" ||
		d.Tick != 2 {
		t.Fatalf("a changed texel is seen on the first sampled tick: %v %v", d, differs)
	}
	var text bytes.Buffer
	_ = a.Write(&text)
	if lines := strings.Split(
		text.String(),
		"\n",
	); !strings.Contains(lines[1], "px=-") ||
		strings.Contains(lines[2], "px=-") {
		t.Fatalf("only every second tick is sampled:\n%s", text.String())
	}
}

func TestDiffSkipIgnoresNamedFields(t *testing.T) {
	a, b := record(t, 1, "right:2", nil), record(t, 1, "right:2", nil)
	if _, differs := enginetest.DiffSkip(a, b, "calls"); differs {
		t.Fatal("equal traces differ")
	}
	c := record(t, 2, "right:2", nil)
	if d, _ := enginetest.DiffSkip(a, c, "state"); d.Field != "draw" {
		t.Fatalf("skipping state leaves the next field: %v", d)
	}
	if _, differs := enginetest.DiffSkip(a, c, "state", "draw"); differs {
		t.Fatal("state and draw were skipped, and the rest is equal")
	}
}

func recordChanges(t *testing.T, speed int, script string) *enginetest.Trace {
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
	tr := &enginetest.Trace{Changes: true}
	if err := tr.Run(rt, inputs); err != nil {
		t.Fatal(err)
	}
	return tr
}

func TestTraceOfChangesKeepsChangedTicksAndTheLast(t *testing.T) {
	tr := recordChanges(t, 1, "right:2 .:5 right")
	var text bytes.Buffer
	if err := tr.Write(&text); err != nil {
		t.Fatal(err)
	}
	var ticks []string
	for line := range strings.Lines(text.String()) {
		ticks = append(ticks, strings.Fields(line)[0])
	}
	// The input changes on tick 3, the state on tick 1 and 2, the input on 3 and 8, and tick 8 ends.
	if got := strings.Join(ticks, " "); got != "# tick=1 tick=2 tick=3 tick=8" {
		t.Fatalf("lines kept: %s", got)
	}
	if tr.Len() != 8 {
		t.Fatalf("Len = %d, want 8 ticks", tr.Len())
	}
	back, err := enginetest.ReadTrace(&text)
	if err != nil || back.Len() != 8 {
		t.Fatalf("read back: %v, %v", back, err)
	}
	if _, err := enginetest.ReadTrace(
		strings.NewReader("# goje trace 1 changes\ntick=2 a=1\ntick=2 a=1\n"),
	); err == nil {
		t.Fatal("ticks that do not increase were accepted")
	}
}

func TestDiffComparesTracesOfChangesWithFullOnes(t *testing.T) {
	const script = "right:2 .:5 right"
	full, sparse := record(t, 1, script, nil), recordChanges(t, 1, script)
	if d, differs := enginetest.Diff(full, sparse); differs {
		t.Fatalf("the same run in both kinds differs: %v", d)
	}
	if d, differs := enginetest.Diff(sparse, full); differs {
		t.Fatalf("the same run in both kinds differs: %v", d)
	}
	// Speed 2 differs in the state from tick 1; a gap tick still names the right tick.
	if d, _ := enginetest.Diff(full, recordChanges(t, 2, script)); d.Tick != 1 || d.Field != "state" {
		t.Fatalf("difference: %v", d)
	}
	// The same state and input with a longer run ends at the first tick that only one has.
	if d, _ := enginetest.Diff(
		sparse,
		record(t, 1, script+" .", nil),
	); d.Tick != 9 ||
		d.A != "(end)" {
		t.Fatalf("difference: %v", d)
	}
	// A change that only the full trace shows is a difference of its tick: a tick of the gap.
	x := record(
		t,
		1,
		"right:2 .:5 right",
		func() []enginetest.Field { return []enginetest.Field{{Name: "v", Value: "1"}} },
	)
	if d, differs := enginetest.Diff(x, sparse); !differs || d.Tick != 1 || d.Field != "v" {
		t.Fatalf("an extra field of one trace: %v %v", d, differs)
	}
}

func TestExtraSceneSeesTheSceneOfTheFactory(t *testing.T) {
	tr := &enginetest.Trace{}
	tr.ExtraScene = func(s engine.Scene) []enginetest.Field {
		return []enginetest.Field{{Name: "x", Value: strconv.Itoa(s.(*walker).x)}}
	}
	rt, err := engine.Start(tr.Factory(factory(3)))
	if err != nil {
		t.Fatal(err)
	}
	defer rt.Stop()
	inputs, _ := enginetest.ParseScript("right:2")
	if err := tr.Run(rt, inputs); err != nil {
		t.Fatal(err)
	}
	var text bytes.Buffer
	_ = tr.Write(&text)
	if !strings.Contains(text.String(), " x=3\n") || !strings.Contains(text.String(), " x=6\n") {
		t.Fatalf("the scene's x is missing:\n%s", text.String())
	}
}

func TestTraceTestWritesToTraceOutAndSkipsWithout(t *testing.T) {
	inputs, _ := enginetest.ParseScript("right:3")
	path := filepath.Join(t.TempDir(), "trace.txt")
	t.Run("set", func(t *testing.T) {
		t.Setenv("TRACE_OUT", path)
		rt, _ := engine.Start(factory(1))
		defer rt.Stop()
		enginetest.TraceTest(t, &enginetest.Trace{}, rt, inputs)
	})
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if tr, err := enginetest.ReadTrace(f); err != nil || tr.Len() != 3 {
		t.Fatalf("file: %v, %v", tr, err)
	}
	t.Run("unset", func(t *testing.T) {
		t.Setenv("TRACE_OUT", "")
		rt, _ := engine.Start(factory(1))
		defer rt.Stop()
		enginetest.TraceTest(t, &enginetest.Trace{}, rt, inputs)
		t.Fatal("the test ran")
	})
}

func TestParseScriptPointerSteps(t *testing.T) {
	in, err := enginetest.ParseScript("press:10,10 move:50.5,-2:2 a release . click:3,4")
	if err != nil {
		t.Fatal(err)
	}
	type tick struct {
		x, y       float64
		held       bool
		press, rel bool
	}
	want := []tick{
		{10, 10, true, true, false},    // press
		{50.5, -2, true, false, false}, // move, 2 ticks
		{50.5, -2, true, false, false},
		{50.5, -2, true, false, false},  // a: the button stays down through a key
		{50.5, -2, false, false, true},  // release
		{50.5, -2, false, false, false}, // .
		{3, 4, true, true, false},       // click: press tick
		{3, 4, false, false, true},      // click: release tick
	}
	if len(in) != len(want) {
		t.Fatalf("%d ticks, want %d", len(in), len(want))
	}
	for i, w := range want {
		g := in[i]
		got := tick{
			g.Pointer.X,
			g.Pointer.Y,
			g.PrimaryHeld,
			g.PrimaryPress.Valid,
			g.PrimaryRelease.Valid,
		}
		if got != w || !g.Pointer.Inside {
			t.Errorf("tick %d: %+v inside=%v, want %+v", i+1, got, g.Pointer.Inside, w)
		}
	}
	if in[3].Held&engine.KeyA == 0 {
		t.Error("the key step lost its key")
	}
	if p := in[0].PrimaryPress; p.X != 10 || p.Y != 10 || in[4].PrimaryRelease.X != 50.5 {
		t.Errorf("edges are at the pointer: %+v %+v", p, in[4].PrimaryRelease)
	}
	plain, _ := enginetest.ParseScript("a . right:2")
	if plain[0].Pointer.Inside || plain[2].PrimaryHeld {
		t.Error("a script with no pointer step has a pointer")
	}
	for _, bad := range []string{"release", "move", "move:1", "move:a,2", "move:1,2:0", "move:1,2:3:4", "click:1,2:2", "press:NaN,1", "release:0", "release:1:2"} {
		if _, err := enginetest.ParseScript(bad); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
}

// blinker draws a square that moves on every tick but has no state to hash and reads no input.
type blinker struct{ n int }

func (b *blinker) Enter() error { return nil }
func (b *blinker) Exit()        {}
func (b *blinker) Update(engine.Tick) (engine.Transition, error) {
	b.n++
	return engine.Transition{}, nil
}
func (b *blinker) Draw(c engine.Canvas) { c.Rect(float32(b.n), 0, 1, 1, color.NRGBA{A: 255}) }

func TestTraceOfChangesIgnoresTheDrawingAndDiffComparesItOnKeptTicksOnly(t *testing.T) {
	run := func(changes bool) *enginetest.Trace {
		rt, err := engine.Start(func() engine.Scene { return &blinker{} })
		if err != nil {
			t.Fatal(err)
		}
		defer rt.Stop()
		tr := &enginetest.Trace{Changes: changes}
		if err := tr.Run(rt, make([]engine.Input, 6)); err != nil {
			t.Fatal(err)
		}
		return tr
	}
	full, sparse := run(false), run(true)
	var text bytes.Buffer
	_ = sparse.Write(&text)
	if n := strings.Count(text.String(), "\n"); n != 3 { // The header, tick 1, and tick 6.
		t.Fatalf("a changing picture alone kept %d lines:\n%s", n, text.String())
	}
	if d, differs := enginetest.Diff(full, sparse); differs {
		t.Fatalf("gap ticks have no drawing of their own: %v", d)
	}
}
