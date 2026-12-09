//go:build !wasm

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/krapht-foundation/goje/engine/desync"
)

func write(t *testing.T, name string, slot int, health uint64) string {
	t.Helper()
	dump := func(h uint64) desync.Dump {
		return desync.Dump{Paths: []string{"tick", "unit[3].health"}, Values: []uint64{1, h}}
	}
	names, window, err := desync.NewWindow([]desync.TickState{
		{Tick: 59, Hash: 1, Dump: dump(100)}, {Tick: 60, Hash: health, Dump: dump(health)},
	})
	if err != nil {
		t.Fatal(err)
	}
	r := desync.Report{
		Version: 1, Game: "game", Slot: slot, Platform: "linux/amd64",
		Reason:     desync.Reason{Tick: 60, Local: 1, Remote: 2, Player: 1 - slot},
		Reproduced: true, Names: names, Window: window,
	}
	var b bytes.Buffer
	if err := desync.EncodeReport(&b, r); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, b.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestRun(t *testing.T) {
	a, b := write(t, "a.json", 0, 100), write(t, "b.json", 1, 99)
	var out, errs bytes.Buffer
	if code := run([]string{a, b}, &out, &errs); code != 0 ||
		!strings.Contains(
			out.String(),
			"tick 60",
		) || !strings.Contains(out.String(), "unit[3].health") {
		t.Fatalf("run = %d\n%s%s", code, out.String(), errs.String())
	}
	out.Reset()
	if code := run(
		[]string{a, a},
		&out,
		&errs,
	); code != 1 ||
		!strings.Contains(out.String(), "No tick") {
		t.Fatalf("equal reports: run = %d\n%s", code, out.String())
	}
	bad := filepath.Join(t.TempDir(), "bad.json")
	if err := os.WriteFile(bad, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, args := range map[string][]string{
		"no files": nil, "one file": {a}, "bad limit": {"-limit", "0", a, b}, "unreadable": {a, bad},
		"missing": {a, filepath.Join(t.TempDir(), "none.json")},
	} {
		errs.Reset()
		if code := run(args, &out, &errs); code != 2 || errs.Len() == 0 {
			t.Errorf("%s: run = %d, stderr %q", name, code, errs.String())
		}
	}
}

func TestRunTrace(t *testing.T) {
	dir := t.TempDir()
	write := func(name, text string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	const head = "# goje trace 1\n"
	a := write("a.txt", head+"tick=1 state=01 draw=aa\ntick=2 state=02 draw=bb\n")
	b := write("b.txt", head+"tick=1 state=01 draw=aa\ntick=2 state=02 draw=cc\n")
	short := write("short.txt", head+"tick=1 state=01 draw=aa\n")
	var out, errs bytes.Buffer
	if code := run(
		[]string{"-trace", a, b},
		&out,
		&errs,
	); code != 0 ||
		out.String() != "tick 2, field draw: bb, then cc\n" {
		t.Fatalf("differing: run = %d\n%s%s", code, out.String(), errs.String())
	}
	out.Reset()
	if code := run([]string{"-trace", a, short}, &out, &errs); code != 0 ||
		out.String() != "tick 2, field tick: 2, then (end)\n" {
		t.Fatalf("shorter: run = %d\n%s", code, out.String())
	}
	out.Reset()
	if code := run(
		[]string{"-trace", a, a},
		&out,
		&errs,
	); code != 1 ||
		!strings.Contains(out.String(), "equal: 2 ticks") {
		t.Fatalf("equal: run = %d\n%s", code, out.String())
	}
	out.Reset()
	if code := run([]string{"-trace", "-skip", "calls,draw", a, b}, &out, &errs); code != 1 {
		t.Fatalf("skipping draw: run = %d\n%s", code, out.String())
	}
	out.Reset()
	if code := run([]string{"-trace", "-check", a, a}, &out, &errs); code != 0 || out.Len() == 0 {
		t.Fatalf("check, equal: run = %d\n%s", code, out.String())
	}
	out.Reset()
	if code := run([]string{"-trace", "-check", a, b}, &out, &errs); code != 1 ||
		out.String() != "tick 2, field draw: bb, then cc\n" {
		t.Fatalf("check, differing: run = %d\n%s", code, out.String())
	}
	sparse := write(
		"sparse.txt",
		"# goje trace 1 changes\ntick=1 state=01 draw=aa\ntick=2 state=02 draw=bb\n",
	)
	if code := run([]string{"-trace", "-check", a, sparse}, &out, &errs); code != 0 {
		t.Fatalf("both kinds: run = %d", code)
	}
	bad := write("bad.txt", "state=01\n")
	for name, args := range map[string][]string{
		"not a trace": {"-trace", a, bad}, "missing": {"-trace", a, filepath.Join(dir, "none.txt")}, "one file": {"-trace", a},
		"check without trace": {"-check", a, a},
	} {
		errs.Reset()
		if code := run(args, &out, &errs); code != 2 || errs.Len() == 0 {
			t.Errorf("%s: run = %d, stderr %q", name, code, errs.String())
		}
	}
}
