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
	for _, want := range []string{"module example.org/studio/my-game\n", "\ngo " + minGo + "\n", "require " + gojeModule + " "} {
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
	readme, err := os.ReadFile("my-game/README.md")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(readme), "# my-game\n") ||
		!strings.Contains(string(readme), "-name my-game") ||
		strings.Contains(string(readme), "{{") {
		t.Errorf("README.md did not take the game's name:\n%.300s", readme)
	}
	ignore, err := os.ReadFile("my-game/.gitignore")
	if err != nil {
		t.Fatal(err)
	}
	if string(ignore) != "# What go build and goje build write.\n/dist/\n/my-game\n/my-game.exe\n" {
		t.Errorf(".gitignore = %q", ignore)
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

// TestNewReplaceRequiresThePlaceholderVersion covers a tool built from a checkout, whose build
// information carries a pseudo-version that does not exist upstream.
func TestNewReplaceRequiresThePlaceholderVersion(t *testing.T) {
	old := gojeVersion
	gojeVersion = func() string { return "v0.1.3-0.20261206134141-b77d3ecd1d38+dirty" }
	t.Cleanup(func() { gojeVersion = old })
	root := checkout(t)
	t.Chdir(t.TempDir())
	var log bytes.Buffer
	if err := newGame([]string{"-replace", root, "game"}, &log); err != nil {
		t.Fatal(err)
	}
	gomod, err := os.ReadFile("game/go.mod")
	if err != nil {
		t.Fatal(err)
	}
	if want := "require " + gojeModule + " v0.0.0\n"; !strings.Contains(string(gomod), want) {
		t.Errorf("go.mod lacks %q:\n%s", want, gomod)
	}
	if strings.Contains(string(gomod), "b77d3ecd1d38") {
		t.Errorf("go.mod names the checkout's pseudo-version:\n%s", gomod)
	}
	for _, want := range []string{root, "replace line", "go install " + gojeModule + "/cmd/goje@VERSION", "without -replace"} {
		if !strings.Contains(log.String(), want) {
			t.Errorf("next steps lack %q:\n%s", want, log.String())
		}
	}
}

func TestNewWithoutReplaceSaysNothingOfIt(t *testing.T) {
	old := gojeVersion
	gojeVersion = func() string { return "v0.1.0" }
	t.Cleanup(func() { gojeVersion = old })
	t.Chdir(t.TempDir())
	var log bytes.Buffer
	if err := newGame([]string{"game"}, &log); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(log.String(), "replace") {
		t.Errorf("next steps mention a replace:\n%s", log.String())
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

// TestNewWithABuiltVersionRequiresIt covers a goje installed at a release: no replace, that
// version, and Goje's minimum Go version as the go directive.
func TestNewWithABuiltVersionRequiresIt(t *testing.T) {
	old := gojeVersion
	gojeVersion = func() string { return "v0.1.0" }
	t.Cleanup(func() { gojeVersion = old })
	t.Chdir(t.TempDir())
	if err := newGame([]string{"game"}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	gomod, err := os.ReadFile("game/go.mod")
	if err != nil {
		t.Fatal(err)
	}
	want := "module example.com/game\n\ngo " + minGo + "\n\nrequire " + gojeModule + " v0.1.0\n"
	if string(gomod) != want {
		t.Errorf("go.mod = %q, want %q", gomod, want)
	}
}

// TestMinGoMatchesGoMod keeps the go directive of new games equal to Goje's minimum.
func TestMinGoMatchesGoMod(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(checkout(t), "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	for line := range strings.Lines(string(data)) {
		if v, ok := strings.CutPrefix(line, "go "); ok {
			if got := strings.TrimSpace(v); got != minGo {
				t.Errorf("minGo = %q, go.mod says %q", minGo, got)
			}
			return
		}
	}
	t.Error("go.mod has no go line")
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
