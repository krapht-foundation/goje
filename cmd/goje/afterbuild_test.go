package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestAfterBuild(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the hook programs are shell scripts")
	}
	program := func(body string) string {
		path := filepath.Join(t.TempDir(), "hook.sh")
		if err := os.WriteFile(
			path,
			[]byte("#!/bin/sh\n"+body),
			0o700,
		); err != nil { // #nosec G306 -- A test program.
			t.Fatal(err)
		}
		return path
	}
	for _, test := range []struct {
		name, body, want string // want is empty for success.
	}{
		{"adds a file", `[ "$2 $3" = "linux-amd64 game" ] && echo ticket > "$1/ticket"`, ""},
		{"fails", "exit 3", "exit status 3"},
		{"removes a required file", `rm "$1/game.png"`, "game.png"},
		{"adds a symlink", `ln -s game "$1/link"`, "not a regular file"},
	} {
		dir := fakeLinux(t)
		err := afterBuild(t.Context(), program(test.body), dir, "linux-amd64", "game")
		if test.want == "" && err != nil ||
			test.want != "" && (err == nil || !strings.Contains(err.Error(), test.want)) {
			t.Errorf("%s: error = %v, want %q", test.name, err, test.want)
		}
	}
	err := afterBuild(
		t.Context(),
		filepath.Join(t.TempDir(), "missing"),
		fakeLinux(t),
		"linux-amd64",
		"game",
	)
	if err == nil {
		t.Error("a missing program succeeded")
	}
	if got := requiredFiles(
		"darwin-arm64",
		"g",
	); len(got) != 2 ||
		got[0] != "g.app/Contents/MacOS/g" {
		t.Errorf("darwin files = %q", got)
	}
}
