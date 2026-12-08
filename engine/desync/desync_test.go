package desync_test

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/krapht-foundation/goje/engine"
	"github.com/krapht-foundation/goje/engine/desync"
	"github.com/krapht-foundation/goje/engine/replay"
)

var meta = replay.Meta{Game: "test_game", Content: 0x0123456789abcdef}

// game is a small deterministic scene. From tick fault on, when fault is not 0,
// it loses one point of health on every tick, as part of its own state.
type game struct {
	tick, x, health, fault uint64
}

func (*game) Enter() error { return nil }
func (g *game) Update(engine.Tick) (engine.Transition, error) {
	g.tick++
	g.x = g.x*31 + g.tick
	if g.fault != 0 && g.tick >= g.fault {
		g.health--
	}
	return engine.Transition{}, nil
}
func (*game) Draw(engine.Canvas) {}
func (*game) Exit()              {}
func (g *game) StateHash() uint64 {
	return g.tick*1000003 ^ g.x*7919 ^ g.health*104729
}

func (g *game) StateFields(visit func(string, uint64)) {
	visit("tick", g.tick)
	visit("x", g.x)
	visit("unit[0].health", g.health)
}

func factory(fault uint64) engine.SceneFactory {
	return func() engine.Scene { return &game{health: 100, fault: fault} }
}

func record(t *testing.T, ticks int) *replay.Recording {
	t.Helper()
	rec, err := replay.NewRecorder(meta, nil, ticks)
	if err != nil {
		t.Fatal(err)
	}
	rt, err := engine.Start(replay.Record(factory(0), rec))
	if err != nil {
		t.Fatal(err)
	}
	for range ticks {
		if err := rt.Step(engine.Input{}); err != nil {
			t.Fatal(err)
		}
	}
	if err := rt.Stop(); err != nil {
		t.Fatal(err)
	}
	return rec.Finish()
}

func hashes(states []desync.TickState) []uint64 {
	out := make([]uint64, 0, len(states))
	for _, s := range states {
		out = append(out, s.Hash)
	}
	return out
}

func TestDiff(t *testing.T) {
	a := desync.Dump{Paths: []string{"a", "b", "c"}, Values: []uint64{1, 2, 3}}
	tests := []struct {
		name  string
		b     desync.Dump
		limit int
		want  []desync.FieldDiff
		more  bool
	}{
		{"equal", a, 10, nil, false},
		{
			"one value",
			desync.Dump{Paths: []string{"a", "b", "c"}, Values: []uint64{1, 9, 3}},
			10,
			[]desync.FieldDiff{{Path: "b", A: 2, B: 9}},
			false,
		},
		{
			"only a has c, only b has d",
			desync.Dump{Paths: []string{"a", "b", "d"}, Values: []uint64{1, 2, 4}},
			10,
			[]desync.FieldDiff{
				{Path: "c", A: 3, Missing: desync.SideB},
				{Path: "d", B: 4, Missing: desync.SideA},
			},
			false,
		},
		{
			"same values in another order",
			desync.Dump{Paths: []string{"c", "b", "a"}, Values: []uint64{3, 2, 1}},
			10, nil, false,
		},
		{
			"shorter",
			desync.Dump{Paths: []string{"a"}, Values: []uint64{1}},
			10,
			[]desync.FieldDiff{
				{Path: "b", A: 2, Missing: desync.SideB}, {Path: "c", A: 3, Missing: desync.SideB},
			},
			false,
		},
		{
			"limit",
			desync.Dump{Paths: []string{"a", "b", "c"}, Values: []uint64{4, 5, 6}},
			2,
			[]desync.FieldDiff{{Path: "a", A: 1, B: 4}, {Path: "b", A: 2, B: 5}},
			true,
		},
		{
			"exactly at the limit",
			desync.Dump{Paths: []string{"a", "b", "c"}, Values: []uint64{4, 5, 3}},
			2,
			[]desync.FieldDiff{{Path: "a", A: 1, B: 4}, {Path: "b", A: 2, B: 5}},
			false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, more := desync.Diff(a, tt.b, tt.limit)
			if !slices.Equal(got, tt.want) || more != tt.more {
				t.Fatalf("Diff = %v, %v; want %v, %v", got, more, tt.want, tt.more)
			}
		})
	}
}

// fake has an independent hash and one field.
type fake struct {
	walker
	hash, field uint64
}

func (f *fake) StateHash() uint64                      { return f.hash }
func (f *fake) StateFields(visit func(string, uint64)) { visit("a", f.field) }

type walker func(visit func(string, uint64))

func (walker) Enter() error                                  { return nil }
func (walker) Update(engine.Tick) (engine.Transition, error) { return engine.Transition{}, nil }
func (walker) Draw(engine.Canvas)                            {}
func (walker) Exit()                                         {}
func (w walker) StateFields(visit func(string, uint64))      { w(visit) }

func TestCapture(t *testing.T) {
	if _, ok, err := desync.Capture(&struct{ engine.Scene }{}); ok || err != nil {
		t.Fatalf("Capture of a plain scene = %v, %v", ok, err)
	}
	dump, ok, err := desync.Capture(&game{health: 5})
	if !ok || err != nil || dump.Len() != 3 || dump.Paths[2] != "unit[0].health" ||
		dump.Values[2] != 5 {
		t.Fatalf("Capture = %v, %v, %v", dump, ok, err)
	}
	many := walker(func(visit func(string, uint64)) {
		for i := range desync.MaxFields + 1 {
			visit(fmt.Sprintf("f%d", i), 0)
		}
	})
	if _, _, err := desync.Capture(many); err == nil {
		t.Fatal("Capture accepted more than the field limit")
	}
	exact := walker(func(visit func(string, uint64)) {
		for i := range desync.MaxFields {
			visit(fmt.Sprintf("f%d", i), 0)
		}
	})
	if d, _, err := desync.Capture(exact); err != nil || d.Len() != desync.MaxFields {
		t.Fatalf("Capture at the limit = %d fields, %v", d.Len(), err)
	}
	for _, path := range []string{"", "Upper", "a b", strings.Repeat("a", 65)} {
		bad := walker(func(visit func(string, uint64)) { visit(path, 0) })
		if _, _, err := desync.Capture(bad); err == nil {
			t.Errorf("Capture accepted path %q", path)
		}
	}
	twice := walker(func(visit func(string, uint64)) { visit("a", 0); visit("a", 1) })
	if _, _, err := desync.Capture(twice); err == nil {
		t.Error("Capture accepted a repeated path")
	}
}

type recorderTB struct {
	testing.TB
	failed string
}

func (r *recorderTB) Helper() {}
func (r *recorderTB) Fatalf(format string, args ...any) {
	r.failed = fmt.Sprintf(format, args...)
}

func TestCheckDescriber(t *testing.T) {
	run := func(mod func(*game)) string {
		g := &game{health: 100}
		mod(g)
		tb := &recorderTB{TB: t}
		desync.CheckDescriber(tb, 10, func(int) engine.Scene {
			_, _ = g.Update(engine.Tick{})
			return g
		})
		return tb.failed
	}
	if msg := run(func(*game) {}); msg != "" {
		t.Fatalf("consistent walker failed: %s", msg)
	}
	n := uint64(0)
	tb := &recorderTB{TB: t}
	desync.CheckDescriber(tb, 5, func(int) engine.Scene {
		n++
		return &fake{hash: n, field: 1}
	})
	if !strings.Contains(tb.failed, "omits") {
		t.Fatalf("walker that omits a hashed field: %q", tb.failed)
	}
	n = 0
	tb = &recorderTB{TB: t}
	desync.CheckDescriber(tb, 5, func(int) engine.Scene {
		n++
		return &fake{hash: 1, field: n}
	})
	if !strings.Contains(tb.failed, "different dumps") {
		t.Fatalf("walker with an unhashed field: %q", tb.failed)
	}
}

func TestTraceFindsFaultTick(t *testing.T) {
	const ticks, fault = 20, 7
	rec := record(t, ticks)
	clean, err := desync.Trace(factory(0), rec, meta, 1, ticks)
	if err != nil || len(clean) != ticks {
		t.Fatalf("clean trace = %d states, %v", len(clean), err)
	}
	for _, c := range rec.Checkpoints {
		if got := clean[c.Tick-1]; got.Hash != c.Hash || got.Tick != c.Tick {
			t.Fatalf("trace tick %d hash %x, checkpoint %x", got.Tick, got.Hash, c.Hash)
		}
	}
	// The recording's last checkpoint is at tick 20, so a trace that stops before
	// it does not detect the faulty run.
	faulty, err := desync.Trace(factory(fault), rec, meta, 1, ticks-1)
	if err != nil {
		t.Fatal(err)
	}
	i := desync.FirstDifference(hashes(clean), hashes(faulty))
	if i != fault-1 || clean[i].Tick != fault {
		t.Fatalf("first difference at index %d, want the tick %d", i, fault)
	}
	diffs, _ := desync.Diff(clean[i].Dump, faulty[i].Dump, 5)
	if len(diffs) != 1 || diffs[0].Path != "unit[0].health" {
		t.Fatalf("diffs = %v", diffs)
	}
	part, err := desync.Trace(factory(0), rec, meta, 5, 8)
	if err != nil || len(part) != 4 || part[0].Tick != 5 || part[0].Hash != clean[4].Hash {
		t.Fatalf("partial trace = %v, %v", part, err)
	}
	// Playback stops at the first divergence and returns what it has.
	got, err := desync.Trace(factory(fault), rec, meta, 1, ticks)
	var div *replay.DivergenceError
	if !errors.As(err, &div) || len(got) != ticks-1 {
		t.Fatalf("trace through a checkpoint = %d states, %v", len(got), err)
	}
	for _, bad := range [][2]int{{0, 3}, {4, 3}, {1, ticks + 1}} {
		if _, err := desync.Trace(factory(0), rec, meta, bad[0], bad[1]); err == nil {
			t.Errorf("Trace accepted the range %v", bad)
		}
	}
	if _, err := desync.Trace(
		factory(0),
		rec,
		replay.Meta{Game: "other", Content: 1},
		1,
		2,
	); err == nil {
		t.Error("Trace accepted another game")
	}
}

func TestFirstDifference(t *testing.T) {
	tests := []struct {
		a, b []uint64
		want int
	}{
		{nil, nil, -1},
		{[]uint64{1, 2}, []uint64{1, 2}, -1},
		{[]uint64{1, 2}, []uint64{1, 3}, 1},
		{[]uint64{1}, []uint64{1, 2}, 1},
	}
	for _, tt := range tests {
		if got := desync.FirstDifference(tt.a, tt.b); got != tt.want {
			t.Errorf("FirstDifference(%v, %v) = %d, want %d", tt.a, tt.b, got, tt.want)
		}
	}
}

func TestWindowStopsAtError(t *testing.T) {
	boom := errors.New("boom")
	got, err := desync.Window(3, 6, func(tick int) (uint64, desync.Dump, error) {
		if tick == 5 {
			return 0, desync.Dump{}, boom
		}
		return uint64(tick), desync.Dump{}, nil
	})
	if !errors.Is(err, boom) || len(got) != 2 || got[1].Tick != 4 {
		t.Fatalf("Window = %v, %v", got, err)
	}
}

// states runs a game from tick 1 to to and returns the states of ticks from..to.
func states(fault uint64, from, to int) []desync.TickState {
	g := &game{health: 100, fault: fault}
	out, _ := desync.Window(1, to, func(int) (uint64, desync.Dump, error) {
		_, _ = g.Update(engine.Tick{})
		d, _, _ := desync.Capture(g)
		return g.StateHash(), d, nil
	})
	return out[from-1:]
}

func report(t *testing.T, slot int, platform string, fault uint64, reproduced bool) desync.Report {
	t.Helper()
	r := desync.Report{
		Version: 1, Game: "test_game", Content: 0xf3a2, Slot: slot, Platform: platform,
		Reason:      desync.Reason{Tick: 60, Local: 1, Remote: 2, Player: 1 - slot},
		Checkpoints: []desync.Checkpoint{{Tick: 30, Hash: 5}, {Tick: 60, Hash: uint64(slot) + 10}},
		Reproduced:  reproduced,
	}
	if reproduced {
		var err error
		r.Names, r.Window, err = desync.NewWindow(states(fault, 1, 12))
		if err != nil {
			t.Fatal(err)
		}
	}
	return r
}

func TestCompareLocatesFault(t *testing.T) {
	a, b := report(t, 0, "darwin/arm64", 0, true), report(t, 1, "js/wasm", 9, true)
	// Pass them in the other order: the lower slot is still A.
	f, err := desync.Compare(b, a, 5)
	if err != nil {
		t.Fatal(err)
	}
	if f.Tick != 9 || !f.Located() || f.SlotA != 0 || f.PlatformA != "darwin/arm64" ||
		f.PlatformB != "js/wasm" {
		t.Fatalf("finding = %+v", f)
	}
	if len(f.Diffs) != 1 || f.Diffs[0].Path != "unit[0].health" || f.Diffs[0].A != 100 ||
		f.Diffs[0].B != 99 {
		t.Fatalf("diffs = %+v", f.Diffs)
	}
	if f.Checkpoint != 60 || f.CheckpointA != 10 || f.CheckpointB != 11 {
		t.Fatalf("checkpoint = %+v", f)
	}
	text := f.String()
	for _, want := range []string{"tick 9", "unit[0].health", "js/wasm", "tick 60"} {
		if !strings.Contains(text, want) {
			t.Errorf("text lacks %q:\n%s", want, text)
		}
	}
}

func TestCompareNotLocated(t *testing.T) {
	good := report(t, 0, "darwin/arm64", 0, true)
	same := report(t, 1, "darwin/arm64", 0, true)
	same.Checkpoints = good.Checkpoints
	f, err := desync.Compare(good, same, 5)
	if err != nil || f.Located() || !strings.Contains(f.Reason, "agrees") || f.Checkpoint != 0 {
		t.Fatalf("equal reports: %+v, %v", f, err)
	}
	lost := report(t, 1, "js/wasm", 0, false)
	f, err = desync.Compare(good, lost, 5)
	if err != nil || f.Located() || !strings.Contains(f.Reason, "re-simulation") ||
		f.Checkpoint != 60 {
		t.Fatalf("not reproduced: %+v, %v", f, err)
	}
	empty := report(t, 1, "js/wasm", 0, true)
	empty.Window, empty.Names = nil, nil
	if f, err = desync.Compare(good, empty, 5); err != nil || f.Located() ||
		!strings.Contains(f.Reason, "empty window") {
		t.Fatalf("empty window: %+v, %v", f, err)
	}
}

func TestCompareRefuses(t *testing.T) {
	a := report(t, 0, "darwin/arm64", 0, false)
	for name, mod := range map[string]func(*desync.Report){
		"version": func(r *desync.Report) { r.Version = 2 },
		"game":    func(r *desync.Report) { r.Game = "other_game" },
		"content": func(r *desync.Report) { r.Content++ },
	} {
		b := report(t, 1, "js/wasm", 0, false)
		mod(&b)
		_, err := desync.Compare(a, b, 5)
		if err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("%s: error = %v", name, err)
		}
	}
}

func TestNewWindowDeltas(t *testing.T) {
	d := func(paths string, values ...uint64) desync.Dump {
		return desync.Dump{Paths: strings.Fields(paths), Values: values}
	}
	names, entries, err := desync.NewWindow([]desync.TickState{
		{Tick: 5, Hash: 1, Dump: d("a b", 1, 2)},
		{Tick: 6, Hash: 2, Dump: d("a b", 1, 3)},
		{Tick: 7, Hash: 3, Dump: d("a c", 1, 4)},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(names, []string{"a", "b", "c"}) {
		t.Fatalf("names = %v", names)
	}
	want := [][]desync.Field{
		{{Index: 0, Value: 1}, {Index: 1, Value: 2}},
		{{Index: 1, Value: 3}},
		{{Index: 2, Value: 4}, {Index: 1, Removed: true}},
	}
	for i, e := range entries {
		if !slices.Equal(e.Fields, want[i]) {
			t.Errorf("entry %d fields = %v, want %v", i, e.Fields, want[i])
		}
	}
	r := desync.Report{Names: names, Window: entries}
	dumps, err := r.Dumps()
	if err != nil || dumps[2].Len() != 2 || dumps[2].Paths[0] != "a" || dumps[2].Paths[1] != "c" ||
		dumps[1].Values[1] != 3 {
		t.Fatalf("Dumps = %v, %v", dumps, err)
	}
	if _, _, err := desync.NewWindow(make([]desync.TickState, desync.MaxWindow+1)); err == nil {
		t.Error("NewWindow accepted more than the window limit")
	}
}

func encode(t *testing.T, r desync.Report) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := desync.EncodeReport(&b, r); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestReportRoundTrip(t *testing.T) {
	r := report(t, 1, "js/wasm", 9, true)
	first := encode(t, r)
	got, err := desync.DecodeReport(bytes.NewReader(first))
	if err != nil {
		t.Fatal(err)
	}
	if second := encode(t, got); !bytes.Equal(first, second) {
		t.Fatalf("round trip changed the bytes:\n%s\n%s", first, second)
	}
	if lines := bytes.Count(first, []byte("\n")); lines != 13+len(r.Window) {
		t.Errorf("report has %d lines, want one window entry to a line", lines)
	}
	empty := encode(t, report(t, 0, "linux/amd64", 0, false))
	if _, err := desync.DecodeReport(bytes.NewReader(empty)); err != nil {
		t.Fatalf("report without a window: %v", err)
	}
}

const baseReport = `{"version":1,"game":"test_game","content":"ab","slot":0,"platform":"linux/amd64",` +
	`"reason":{"tick":60,"local":"1","remote":"2","player":1},"checkpoints":[[30,"5"],[60,"6"]],` +
	`"reproduced":true,"names":["a","b"],"window":[` +
	`{"tick":58,"hash":"1","fields":[[0,"1"],[1,"2"]]},` +
	`{"tick":59,"hash":"2","fields":[[1,"-"]]}]}`

func TestDecodeRejects(t *testing.T) {
	if _, err := desync.DecodeReport(strings.NewReader(baseReport)); err != nil {
		t.Fatalf("base report: %v", err)
	}
	rep := func(old, new string) string {
		if !strings.Contains(baseReport, old) {
			t.Fatalf("base lacks %q", old)
		}
		return strings.Replace(baseReport, old, new, 1)
	}
	tests := map[string]string{
		"bad version":       rep(`"version":1`, `"version":2`),
		"float version":     rep(`"version":1`, `"version":1.0`),
		"negative slot":     rep(`"slot":0`, `"slot":-1`),
		"slot too large":    rep(`"slot":0`, `"slot":4`),
		"player too large":  rep(`"player":1`, `"player":4`),
		"bad game":          rep(`"test_game"`, `"Test"`),
		"bad platform":      rep(`"linux/amd64"`, `"linux"`),
		"duplicate field":   rep(`"slot":0,`, `"slot":0,"slot":0,`),
		"unknown field":     rep(`"slot":0,`, `"slot":0,"extra":1,`),
		"missing field":     rep(`"slot":0,`, ``),
		"null field":        rep(`"reproduced":true`, `"reproduced":null`),
		"null inside":       rep(`"player":1`, `"player":null`),
		"uppercase hex":     rep(`"content":"ab"`, `"content":"AB"`),
		"empty hex":         rep(`"content":"ab"`, `"content":""`),
		"hex too long":      rep(`"content":"ab"`, `"content":"00000000000000001"`),
		"number for hex":    rep(`"content":"ab"`, `"content":171`),
		"zero tick":         rep(`"tick":60`, `"tick":0`),
		"checkpoint order":  rep(`[[30,"5"],[60,"6"]]`, `[[60,"5"],[30,"6"]]`),
		"checkpoint triple": rep(`[30,"5"]`, `[30,"5",1]`),
		"too many checkpoints": rep(
			`[[30,"5"],[60,"6"]]`,
			"["+strings.TrimSuffix(strings.Repeat(`[1,"1"],`, 33), ",")+"]",
		),
		"window gap":          rep(`"tick":59`, `"tick":60`),
		"window past desync":  rep(`"tick":60`, `"tick":58`),
		"repeated name":       rep(`["a","b"]`, `["a","a"]`),
		"malformed name":      rep(`["a","b"]`, `["a","B"]`),
		"unknown index":       rep(`[1,"-"]`, `[2,"-"]`),
		"repeated index":      rep(`[[1,"-"]]`, `[[1,"-"],[1,"3"]]`),
		"empty first entry":   rep(`[[0,"1"],[1,"2"]]`, `[]`),
		"not reproduced data": rep(`"reproduced":true`, `"reproduced":false`),
		"trailing data":       baseReport + `{}`,
		"not an object":       `[]`,
		"not json":            `{`,
	}
	tests["remove never existed"] = rep(
		`{"tick":59,"hash":"2","fields":[[1,"-"]]}`, `{"tick":59,"hash":"2","fields":[[1,"-"]]},`+
			`{"tick":60,"hash":"3","fields":[[1,"-"]]}`)
	for name, input := range tests {
		if _, err := desync.DecodeReport(strings.NewReader(input)); err == nil {
			t.Errorf("%s: report was accepted", name)
		}
	}
	long := rep(
		`"window":[`,
		`"window":[`+strings.Repeat(`{"tick":1,"hash":"1","fields":[[0,"1"]]},`, 121),
	)
	if _, err := desync.DecodeReport(strings.NewReader(long)); err == nil {
		t.Error("window over the limit was accepted")
	}
	names := make([]string, 0, desync.MaxNames+1)
	for i := range desync.MaxNames + 1 {
		names = append(names, fmt.Sprintf(`"n%d"`, i))
	}
	if _, err := desync.DecodeReport(strings.NewReader(
		rep(`["a","b"]`, "["+strings.Join(names, ",")+"]"))); err == nil {
		t.Error("names over the limit were accepted")
	}
	huge := baseReport[:len(baseReport)-2] + strings.Repeat(" ", desync.MaxReportBytes) + `]}`
	if _, err := desync.DecodeReport(strings.NewReader(huge)); err == nil {
		t.Error("report over the size limit was accepted")
	}
	if _, err := desync.DecodeReport(strings.NewReader("{\"game\":\"\xff\"}")); err == nil {
		t.Error("report that is not UTF-8 was accepted")
	}
}

func TestEncodeRefusesInvalid(t *testing.T) {
	r := report(t, 0, "linux/amd64", 0, true)
	r.Window[0].Fields = nil
	var b bytes.Buffer
	if err := desync.EncodeReport(&b, r); err == nil || b.Len() != 0 {
		t.Fatalf("EncodeReport = %v, wrote %d bytes", err, b.Len())
	}
	r = report(t, 0, "linux/amd64", 0, true)
	r.Names = nil
	r.Reproduced = false
	if err := desync.EncodeReport(&b, r); err == nil {
		t.Fatal("EncodeReport accepted a window on a report that was not reproduced")
	}
}

func TestEncodeRefusesLargeReport(t *testing.T) {
	var s []desync.TickState
	for tick := 1; tick <= desync.MaxWindow; tick++ {
		d := desync.Dump{}
		for i := range 8000 {
			d.Paths = append(d.Paths, fmt.Sprintf("field.number[%d]", i))
			d.Values = append(d.Values, uint64(tick)<<40|uint64(i)*0x100000001)
		}
		s = append(s, desync.TickState{Tick: tick, Hash: 1, Dump: d})
	}
	names, window, err := desync.NewWindow(s)
	if err != nil {
		t.Fatal(err)
	}
	r := report(t, 0, "linux/amd64", 0, false)
	r.Reproduced, r.Names, r.Window = true, names, window
	r.Reason.Tick = desync.MaxWindow
	var b bytes.Buffer
	if err := desync.EncodeReport(&b, r); err == nil || b.Len() != 0 {
		t.Fatalf("EncodeReport = %v, wrote %d bytes", err, b.Len())
	}
}

func TestWindowPastTheDesyncTickSaysHowToFixIt(t *testing.T) {
	r := report(t, 0, "linux/amd64", 0, true)
	r.Reason.Tick = 6
	var b bytes.Buffer
	err := desync.EncodeReport(&b, r)
	if err == nil {
		t.Fatal("EncodeReport accepted a window that ends after the desync tick")
	}
	for _, want := range []string{"window ends at tick 12", "desync tick 6", "Reason.Tick", "NewWindow"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not contain %q", err, want)
		}
	}
}

// sim is a state that is not an engine.Scene: it has no Enter, Update, Draw, or Exit.
type sim struct{ hash, field uint64 }

func (s sim) StateHash() uint64                      { return s.hash }
func (s sim) StateFields(visit func(string, uint64)) { visit("a", s.field) }

func TestCaptureDescriberAndCheckStateTakeAStateThatIsNotAScene(t *testing.T) {
	dump, err := desync.CaptureDescriber(sim{field: 7})
	if err != nil || dump.Len() != 1 || dump.Paths[0] != "a" || dump.Values[0] != 7 {
		t.Fatalf("CaptureDescriber = %v, %v", dump, err)
	}
	if _, err = desync.CaptureDescriber(
		walker(func(visit func(string, uint64)) { visit("Bad", 1) }),
	); err == nil {
		t.Fatal("CaptureDescriber accepted an invalid path")
	}
	n := uint64(0)
	tb := &recorderTB{TB: t}
	desync.CheckState(tb, 5, func(int) desync.Described {
		n++
		return sim{hash: n, field: n}
	})
	if tb.failed != "" {
		t.Fatalf("consistent state failed: %s", tb.failed)
	}
	n = 0
	tb = &recorderTB{TB: t}
	desync.CheckState(tb, 5, func(int) desync.Described {
		n++
		return sim{hash: n, field: 1}
	})
	if !strings.Contains(tb.failed, "omits") {
		t.Fatalf("walker that omits a hashed field: %q", tb.failed)
	}
}

func TestDiffLocatesAByteOfAPackedRun(t *testing.T) {
	a := desync.Dump{
		Paths:  []string{"floor[3].cells.len", "floor[3].cells.w1[12]", "floor[3].tiles.w2[1]"},
		Values: []uint64{100, 0x0000_aa00_0000_0000, 5},
	}
	b := desync.Dump{Paths: a.Paths, Values: []uint64{100, 0x0000_bb00_0000_0000, 5 | 1<<16}}
	diffs, _ := desync.Diff(a, b, 10)
	if len(diffs) != 2 {
		t.Fatalf("diffs %+v", diffs)
	}
	got, ok := diffs[0].Location()
	want := desync.Location{
		Run:     "floor[3].cells",
		Chunk:   12,
		Offset:  12*8 + 5,
		Width:   1,
		Element: 101,
	}
	if !ok || got != want {
		t.Fatalf("location %+v (%v), want %+v", got, ok, want)
	}
	if got.String() != "floor[3].cells: element 101 (byte offset 101, chunk 12)" {
		t.Fatalf("string %q", got.String())
	}
	got, ok = diffs[1].Location()
	if !ok || got.Run != "floor[3].tiles" || got.Offset != 8+2 || got.Element != 5 {
		t.Fatalf("location %+v (%v)", got, ok)
	}
	for _, p := range []string{"gold", "cells.len", "a.w3[1]", "a.w1[x]", "a.w1[-1]", "w1[1]"} {
		if _, ok := (desync.FieldDiff{Path: p}).Location(); ok {
			t.Fatalf("%q was taken for a packed word", p)
		}
	}
}
