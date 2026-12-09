//go:build !wasm

package main

import (
	"bytes"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// root is the module root, where the scratch game of testdata can be built without the network.
const root = "../.."

func TestShotPlaysTheKeysAndWritesThePicture(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a game")
	}
	out := filepath.Join(t.TempDir(), "a.png")
	var stdout, stderr bytes.Buffer
	args := []string{
		"-C",
		root,
		"-keys",
		"right:3",
		"-ticks",
		"5",
		"-scale",
		"2",
		"-out",
		out,
		"./cmd/shot/testdata/game",
	}
	if code := run(args, &stdout, &stderr); code != 0 {
		t.Fatalf("run = %d\n%s", code, stderr.String())
	}
	f, err := os.Open(out)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	// 16x8 at scale 2, and the square moved to x = 6 in logical pixels: 12 in physical ones.
	if b := img.Bounds(); b.Dx() != 32 || b.Dy() != 16 {
		t.Fatalf("size %v, want 32x16", b)
	}
	if r, g, _, _ := img.At(13, 5).RGBA(); r>>8 != 255 || g != 0 {
		t.Errorf("pixel (13, 5) = %v %v, want the red square", r, g)
	}
	if r, g, _, _ := img.At(1, 1).RGBA(); r != 0 || g>>8 != 255 {
		t.Errorf("pixel (1, 1) = %v %v, want the green launch image", r, g)
	}
	if r, _, _, _ := img.At(11, 5).RGBA(); r != 0 {
		t.Errorf("pixel (11, 5) is red: the square started too far right")
	}
}

func TestShotTicks(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a game")
	}
	// The square moves 2 logical pixels for each tick of the key: the red starts at x = 2 × ticks.
	for name, c := range map[string]struct {
		args []string
		x    int
	}{
		"the script's length by default": {[]string{"-keys", "right:3"}, 6},
		"-ticks cuts the script":         {[]string{"-keys", "right:5", "-ticks", "2"}, 4},
		"-ticks past the script idles":   {[]string{"-keys", "right:2", "-ticks", "9"}, 4},
	} {
		out := filepath.Join(t.TempDir(), "a.png")
		var stdout, stderr bytes.Buffer
		args := append([]string{"-C", root, "-out", out}, c.args...)
		if code := run(append(args, "./cmd/shot/testdata/game"), &stdout, &stderr); code != 0 {
			t.Fatalf("%s: run = %d\n%s", name, code, stderr.String())
		}
		f, err := os.Open(out)
		if err != nil {
			t.Fatal(err)
		}
		img, err := png.Decode(f)
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
		if r, _, _, _ := img.At(c.x, 3).RGBA(); r>>8 != 255 {
			t.Errorf("%s: pixel (%d, 3) is not the red square", name, c.x)
		}
		if r, _, _, _ := img.At(c.x-1, 3).RGBA(); c.x > 2 && r != 0 {
			t.Errorf("%s: the square starts left of %d", name, c.x)
		}
	}
}

func TestShotRefusesBadInput(t *testing.T) {
	var stdout, stderr bytes.Buffer
	for _, args := range [][]string{
		{"-keys", "nope"}, {"-ticks", "-1"}, {"-scale", "0"}, {"-bogus"},
	} {
		stderr.Reset()
		if code := run(
			args,
			&stdout,
			&stderr,
		); code != 2 ||
			!strings.Contains(stderr.String(), "usage") {
			t.Errorf("%v: run = %d, %q", args, code, stderr.String())
		}
	}
}

func TestShotReportsAGameThatNeverCallsRun(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a game")
	}
	dir := t.TempDir()
	// A stale picture at the target must not pass for the game's.
	out := filepath.Join(dir, "a.png")
	if err := os.WriteFile(out, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(
		filepath.Join(dir, "go.mod"),
		[]byte("module scratch\n\ngo 1.27\n"),
		0o600,
	); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(
		filepath.Join(dir, "main.go"),
		[]byte("package main\n\nfunc main() {}\n"),
		0o600,
	); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if code := run([]string{"-C", dir, "-out", out}, &stdout, &stderr); code != 1 ||
		!strings.Contains(stderr.String(), "without calling platform.Run") {
		t.Fatalf("run = %d, %q", code, stderr.String())
	}
	if data, _ := os.ReadFile(out); string(data) != "old" {
		t.Errorf("the target was changed: %q", data)
	}
}
