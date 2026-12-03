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
