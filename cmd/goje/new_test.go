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
		!strings.Contains(
			string(readme),
			"`make check`",
		) || !strings.Contains(string(readme), "`make build`") ||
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
	makefile, err := os.ReadFile("my-game/Makefile")
	if err != nil || !strings.Contains(string(makefile), "NAME    := my-game\n") ||
		!strings.Contains(string(makefile), "test-wasm:") ||
		!strings.Contains(string(makefile), "/verify -wasm -amd64 ./...") ||
		!strings.Contains(string(makefile), "\ncheck: vet test test-wasm ##") || // No docker in check.
		strings.Contains(string(makefile), "{{") {
		t.Errorf("Makefile = %.200s, %v", makefile, err)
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

// TestNewReplaceWritesRelativePathsAndAWorkspace covers a checkout beside the game, and one far
// from it, whose absolute path is kept.
func TestNewReplaceWritesRelativePathsAndAWorkspace(t *testing.T) {
	parent := t.TempDir()
	beside := filepath.Join(parent, "goje-copy")
	if err := os.Mkdir(beside, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(beside, "go.mod"), []byte("module x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	far := checkout(t)
	for _, test := range []struct{ name, checkout, want string }{
		{"beside", beside, "../goje-copy"},
		{"far", far, filepath.ToSlash(far)},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Chdir(t.TempDir())
			if test.name == "beside" {
				t.Chdir(parent)
			}
			var log bytes.Buffer
			game := "game-" + test.name
			if err := newGame([]string{"-replace", test.checkout, game}, &log); err != nil {
				t.Fatal(err)
			}
			gomod, _ := os.ReadFile(filepath.Join(game, "go.mod"))
			gowork, err := os.ReadFile(filepath.Join(game, "go.work"))
			if err != nil {
				t.Fatal(err)
			}
			if want := " => " + test.want + "\n"; !strings.Contains(string(gomod), want) {
				t.Errorf("go.mod lacks %q:\n%s", want, gomod)
			}
			if want := "use (\n\t.\n\t" + test.want + "\n)\n"; !strings.Contains(string(gowork), want) {
				t.Errorf("go.work lacks %q:\n%s", want, gowork)
			}
			if strings.Contains(log.String(), "go mod tidy\n") {
				t.Errorf(
					"next steps ask for go mod tidy, which the go.work makes needless:\n%s",
					log.String(),
				)
			}
		})
	}
}

func TestRelativeToKeepsTheAbsolutePathUnlessTheCheckoutIsInsideOrBesideTheGame(t *testing.T) {
	// A temporary directory is absolute on every system. On Windows a path with no drive letter
	// would be completed with the current drive by filepath.Abs, and then it would not match dir.
	base := t.TempDir()
	dir := filepath.Join(base, "goje")
	abs := filepath.ToSlash(dir)
	for _, test := range []struct{ game, dir, want string }{
		{filepath.Join(base, "game"), filepath.Join(base, "game", "goje"), "./goje"},
		{filepath.Join(base, "game"), dir, "../goje"},
		{filepath.Join(base, "a", "game"), dir, abs},
		{filepath.Join(base, "goje", "game"), dir, abs},
		{dir, dir, abs},
	} {
		if got := relativeTo(test.game, test.dir); got != test.want {
			t.Errorf("relativeTo(%q, %q) = %q, want %q", test.game, test.dir, got, test.want)
		}
	}
}

func TestNewAcceptsFlagsAfterTheName(t *testing.T) {
	root := checkout(t)
	t.Chdir(t.TempDir())
	if err := newGame(
		[]string{"depths", "-replace", root, "-module", "example.org/depths"},
		&bytes.Buffer{},
	); err != nil {
		t.Fatal(err)
	}
	gomod, err := os.ReadFile("depths/go.mod")
	if err != nil || !strings.HasPrefix(string(gomod), "module example.org/depths\n") {
		t.Errorf("go.mod = %q, %v", gomod, err)
	}
	err = newGame([]string{"one", "two"}, &bytes.Buffer{})
	if !errors.Is(err, errUsage) || !strings.Contains(err.Error(), `"two" is another argument`) {
		t.Errorf("two names: %v, want an error that names the extra argument", err)
	}
	if err = newGame(
		[]string{"-module", "example.org/x"},
		&bytes.Buffer{},
	); !errors.Is(
		err,
		errUsage,
	) ||
		!strings.Contains(err.Error(), "needs a game name") {
		t.Errorf("no name: %v", err)
	}
}

func TestNewEmptyWritesNoSampleAssets(t *testing.T) {
	root := checkout(t)
	t.Chdir(t.TempDir())
	if err := newGame([]string{"-empty", "-replace", root, "blank"}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat("blank/assets"); err == nil {
		t.Error("-empty wrote an assets directory")
	}
	source, err := os.ReadFile("blank/main.go")
	if err != nil || !strings.Contains(string(source), "Command blank is a Goje game") ||
		strings.Contains(string(source), "tomato") || strings.Contains(string(source), "{{") {
		t.Errorf("main.go = %.200s, %v", source, err)
	}
	for _, file := range []string{"README.md", ".gitignore", "go.mod", "Makefile", "smoke.txt"} {
		if _, err = os.Stat(filepath.Join("blank", file)); err != nil {
			t.Error(err)
		}
	}
	if testing.Short() {
		return
	}
	// The scene must compile for the desktop and the web, as the default scaffold does. The
	// go.work that -replace writes supplies the dependencies without the network.
	for _, env := range [][]string{nil, {"GOOS=js", "GOARCH=wasm"}} {
		cmd := exec.CommandContext(t.Context(), "go", "vet", ".")
		cmd.Dir = "blank"
		cmd.Env = append(os.Environ(), env...)
		if out, runErr := cmd.CombinedOutput(); runErr != nil {
			t.Fatalf("go vet %v: %v\n%s", env, runErr, out)
		}
	}
}

// TestNewTopdownWritesAGameThatTestsItself writes the top-down template, whose name has a hyphen
// that the saved settings cannot hold, and runs the game's own vet and tests on the desktop and
// compiles them for WebAssembly, so the template cannot fall behind the packages it uses and its
// pinned hash stays true. The go.work that -replace writes supplies the dependencies.
func TestNewTopdownWritesAGameThatTestsItself(t *testing.T) {
	root := checkout(t)
	t.Chdir(t.TempDir())
	if err := newGame(
		[]string{"my-game", "-template", "topdown", "-replace", root}, &bytes.Buffer{},
	); err != nil {
		t.Fatal(err)
	}
	for file, wants := range map[string][]string{
		"settings.go": {`const gameName = "my_game"`},
		"slots.go":    {"func slotKey", "Delete asks"},
		"main.go":     {"Command my-game is a top-down Goje game", "my-game · Arrows"},
		"README.md":   {"# my-game\n", "GOOS=js GOARCH=wasm go test", "make check"},
		"Makefile":    {"NAME    := my-game\n", "test-wasm:", "go_js_wasm_exec", "verify-native-wasm:", "smoke:", "shot:", "serve: build", "package:", "clean:"},
		"smoke.txt":   {"expect-hash-changed", "screenshot game.png"},
		".gitignore":  {"/my-game.exe\n"},
		"go.mod":      {"module example.com/my-game\n"},
		"game_test.go": {
			"TestGoldenRun", "rt.StateHash()",
		},
	} {
		data, err := os.ReadFile(filepath.Join("my-game", file))
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range wants {
			if !strings.Contains(string(data), want) {
				t.Errorf("%s lacks %q", file, want)
			}
		}
		if strings.Contains(string(data), "{{") {
			t.Errorf("%s has an unfilled template action", file)
		}
	}
	if _, err := os.Stat("my-game/assets"); err == nil {
		t.Error("the top-down template wrote an assets directory, which it does not use")
	}
	if testing.Short() {
		t.Skip("builds a module, which takes a few seconds")
	}
	for _, step := range []struct {
		env  []string
		args []string
	}{
		{nil, []string{"vet", "./..."}},
		{nil, []string{"test", "-count=1", "./..."}},
		{[]string{"GOOS=js", "GOARCH=wasm"}, []string{"vet", "./..."}},
		{[]string{"GOOS=js", "GOARCH=wasm"}, []string{"test", "-c", "-o", os.DevNull, "."}},
	} {
		cmd := exec.CommandContext(t.Context(), "go", step.args...)
		cmd.Dir = "my-game"
		cmd.Env = append(os.Environ(), step.env...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v go %s: %v\n%s", step.env, strings.Join(step.args, " "), err, out)
		}
	}
}

func TestNewTemplateRejectsWhatItCannotWrite(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, test := range []struct {
		args []string
		want string
	}{
		{[]string{"-template", "nope", "game"}, `-template "nope" must be one of: topdown`},
		{[]string{"-empty", "-template", "topdown", "game"}, "-empty and -template cannot be combined"},
	} {
		err := newGame(test.args, &bytes.Buffer{})
		if !errors.Is(err, errUsage) || !strings.Contains(err.Error(), test.want) {
			t.Errorf("newGame(%q) = %v, want a usage error with %q", test.args, err, test.want)
		}
		if entries, _ := os.ReadDir("."); len(entries) > 0 {
			t.Fatalf("newGame(%q) left %v behind", test.args, entries)
		}
	}
}
