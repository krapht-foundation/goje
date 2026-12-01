package main

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// checkout returns this Goje checkout, which a test game requires with a replace line.
func checkout(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func TestNewWritesAGameThatNamesItself(t *testing.T) {
	root := checkout(t)
	t.Chdir(t.TempDir())
	var out bytes.Buffer
	if err := newGame(
		[]string{"-replace", root, "-module", "example.org/studio/my-game", "my-game"},
		&out,
	); err != nil {
		t.Fatal(err)
	}
	gomod, err := os.ReadFile("my-game/go.mod")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"module example.org/studio/my-game\n", "require " + gojeModule + " "} {
		if !strings.Contains(string(gomod), want) {
			t.Errorf("go.mod lacks %q:\n%s", want, gomod)
		}
	}
	source, err := os.ReadFile("my-game/main.go")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(source), "Command my-game is a Goje game") ||
		strings.Contains(string(source), "{{") {
		t.Errorf("main.go did not take the game's name:\n%.200s", source)
	}
	for _, file := range []string{"goje.json", "arena.json", "floor.png", "tomato.png", "tomato.json", "pop.wav"} {
		if _, err = os.Stat(filepath.Join("my-game", "assets", file)); err != nil {
			t.Error(err)
		}
	}
	if !strings.Contains(out.String(), "cd my-game") {
		t.Errorf("next steps missing:\n%s", out.String())
	}
}

func TestNewRejectsBadArgumentsAndNeverOverwrites(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, args := range [][]string{
		nil,
		{"a", "b"},
		{"Bad"},
		{"-bad"},
		{"1game"},
		{"-module", "Example.com/x", "game"},
		{"-module", "example.com//x", "game"},
		{"-module", "../x", "game"},
		{"-replace", "/nonexistent-goje-checkout", "game"},
		{"game"}, // A command built from a checkout has no version to require.
	} {
		if err := newGame(args, &bytes.Buffer{}); err == nil {
			t.Errorf("newGame(%q) succeeded", args)
		}
		if entries, _ := os.ReadDir("."); len(entries) > 0 {
			t.Fatalf("newGame(%q) left %v behind", args, entries)
		}
	}
	if err := os.MkdirAll("taken", 0o755); err != nil {
		t.Fatal(err)
	}
	keep := filepath.Join("taken", "mine.txt")
	if err := os.WriteFile(keep, []byte("mine"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := newGame([]string{"taken"}, &bytes.Buffer{}); err == nil {
		t.Error("newGame wrote into a directory that has files")
	}
	if data, err := os.ReadFile(keep); err != nil || string(data) != "mine" {
		t.Errorf("existing file changed: %q, %v", data, err)
	}
	if entries, _ := os.ReadDir("taken"); len(entries) != 1 {
		t.Errorf("taken has %d entries, want only the one that was there", len(entries))
	}
}

func TestNewReplaceNamesTheCheckout(t *testing.T) {
	root := checkout(t)
	t.Chdir(t.TempDir())
	if err := newGame([]string{"-replace", root, "game"}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	gomod, err := os.ReadFile("game/go.mod")
	if err != nil {
		t.Fatal(err)
	}
	if want := "replace " + gojeModule + " => " + filepath.ToSlash(
		root,
	); !strings.Contains(
		string(gomod),
		want,
	) {
		t.Errorf("go.mod lacks %q:\n%s", want, gomod)
	}
}

// TestNewGameBuildsOnEveryTarget builds a fresh scaffold against this checkout, so the
// template cannot fall behind the packages it uses.
func TestNewGameBuildsOnEveryTarget(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a module, which takes a few seconds")
	}
	root := checkout(t)
	t.Chdir(t.TempDir())
	if err := newGame([]string{"-replace", root, "game"}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	// Tidy needs the module cache and no network. A fresh runner's cache holds only what the build
	// needs, and tidy also looks at the tests of dependencies, whose modules it does not have. -e
	// keeps going past those, and the vet and build steps below prove that nothing the game needs is
	// missing.
	env := append(os.Environ(), "GOWORK=off", "GOFLAGS=-mod=mod", "GOPROXY=off")
	for _, step := range []struct {
		goos, goarch string
		args         []string
	}{
		{"", "", []string{"mod", "tidy", "-e"}},
		{"", "", []string{"vet", "./..."}},
		{"js", "wasm", []string{"build", "-o", os.DevNull, "."}},
	} {
		cmd := exec.CommandContext(t.Context(), "go", step.args...)
		cmd.Dir = "game"
		cmd.Env = env
		if step.goos != "" {
			cmd.Env = append(cmd.Env, "GOOS="+step.goos, "GOARCH="+step.goarch)
		}
		if out, runErr := cmd.CombinedOutput(); runErr != nil {
			t.Fatalf("go %s: %v\n%s", strings.Join(step.args, " "), errors.Join(runErr), out)
		}
	}
}
