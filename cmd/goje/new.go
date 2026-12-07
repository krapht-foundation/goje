package main

import (
	"embed"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"strings"
	"text/template"
)

const gojeModule = "github.com/krapht-foundation/goje"

// minGo is the go directive of a new game's module: Goje's own minimum Go version, not the
// toolchain's. A test keeps it equal to the go line of go.mod.
const minGo = "1.27.4"

// gojeVersion returns the version a new game requires; a test replaces it.
var gojeVersion = goje

// scaffold is the starting game, written out as it is. A file with a .txt suffix is a text
// template that fills in the game's name, and is written without the suffix: main.go.txt
// keeps the toolchain from compiling it as part of this command, and .gitignore.txt keeps
// git from reading it as this repository's own rules. The all: prefix embeds dot files.
//
//go:embed all:template
var scaffold embed.FS

// A module path is lowercase elements separated by slashes; the first has a dot or not.
var modulePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]*(/[a-z0-9][a-z0-9._-]*)*$`)

// newGame implements `goje new [-module PATH] [-replace DIR] NAME`.
func newGame(args []string, log io.Writer) error {
	set := flag.NewFlagSet("goje new", flag.ContinueOnError)
	set.SetOutput(io.Discard)
	module := set.String("module", "", "Go module path; defaults to example.com/NAME")
	replace := set.String("replace", "", "Goje checkout to use instead of a released version")
	if err := set.Parse(args); err != nil {
		return fmt.Errorf("%w: %w", errUsage, err)
	}
	if set.NArg() != 1 {
		return fmt.Errorf("%w: new needs one game name", errUsage)
	}
	name := set.Arg(0)
	if !namePattern.MatchString(name) {
		return fmt.Errorf(
			"%w: name %q must match [a-z][a-z0-9-]* and have at most 32 bytes",
			errUsage,
			name,
		)
	}
	if *module == "" {
		*module = "example.com/" + name
	}
	if !modulePattern.MatchString(*module) {
		return fmt.Errorf("%w: -module %q must be lowercase path elements separated by slashes",
			errUsage, *module)
	}
	gomod, dir, err := goMod(*module, *replace)
	if err != nil {
		return err
	}
	if writeErr := writeScaffold(name, gomod); writeErr != nil {
		return writeErr
	}
	if _, printErr := fmt.Fprintf(log, "Created %s. Next:\n\tcd %s\n\tgo mod tidy\n\tgo run .\n"+
		"Build it for the web and your desktop with:\n\tgo run %s/cmd/goje build\n",
		name, name, gojeModule); printErr != nil {
		return fmt.Errorf("print the next steps: %w", printErr)
	}
	if dir == "" {
		return nil
	}
	if _, printErr := fmt.Fprintf(log, "This game builds against %s through the replace line of its "+
		"go.mod, which requires the placeholder version v0.0.0.\nTo depend on a release instead, "+
		"install the tool with `go install %s/cmd/goje@VERSION` and run `goje new` without -replace.\n",
		dir, gojeModule); printErr != nil {
		return fmt.Errorf("print the replace note: %w", printErr)
	}
	return nil
}

// goje returns the version of Goje this command was built from. A command built from a
// checkout has none, so the module requires v0.0.0 and the caller supplies a replace.
func goje() string {
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Path == gojeModule &&
		info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return "v0.0.0"
}

// goMod returns the new module's go.mod and, with a replace, the checkout that it names. A replace
// is the point of -replace, so it requires v0.0.0: the version of the checkout the tool was built
// from does not exist upstream, and v0.0.0 cannot be mistaken for a release.
func goMod(module, replace string) (gomod []byte, dir string, err error) {
	version := "v0.0.0"
	if replace == "" {
		version = gojeVersion()
	}
	if replace == "" && version == "v0.0.0" {
		return nil, "", fmt.Errorf(
			"%w: this goje has no release version, so a game needs -replace DIR, "+
				"where DIR is a Goje checkout", errUsage)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "module %s\n\ngo %s\n\nrequire %s %s\n", module, minGo, gojeModule, version)
	if replace != "" {
		dir, err = filepath.Abs(replace)
		if err != nil {
			return nil, "", fmt.Errorf("-replace %q: %w", replace, err)
		}
		if _, err = os.Stat(filepath.Join(dir, "go.mod")); err != nil {
			return nil, "", fmt.Errorf("-replace %q is not a Goje checkout: %w", replace, err)
		}
		fmt.Fprintf(&b, "\nreplace %s => %s\n", gojeModule, filepath.ToSlash(dir))
	}
	return []byte(b.String()), dir, nil
}

// writeScaffold creates the game's directory. It refuses a directory that has anything in
// it, and removes what it wrote if it fails partway.
//
//nolint:gosec // A new project's files and directories are meant to be shared, so they are not private.
func writeScaffold(name string, gomod []byte) (err error) {
	entries, readErr := os.ReadDir(name)
	if readErr == nil && len(entries) > 0 {
		return fmt.Errorf("%s already exists and is not empty", name)
	}
	if readErr != nil && !errors.Is(readErr, fs.ErrNotExist) {
		return fmt.Errorf("read %s: %w", name, readErr)
	}
	if mkErr := os.MkdirAll(name, 0o755); mkErr != nil {
		return fmt.Errorf("create %s: %w", name, mkErr)
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, os.RemoveAll(name))
		}
	}()
	if writeErr := os.WriteFile(filepath.Join(name, "go.mod"), gomod, 0o644); writeErr != nil {
		return fmt.Errorf("write go.mod: %w", writeErr)
	}
	err = fs.WalkDir(scaffold, "template", func(file string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil || file == "template" {
			return walkErr
		}
		dest := filepath.Join(name, filepath.FromSlash(strings.TrimPrefix(file, "template/")))
		if entry.IsDir() {
			return os.MkdirAll(dest, 0o755)
		}
		data, readErr := scaffold.ReadFile(file)
		if readErr != nil {
			return fmt.Errorf("read the template's %s: %w", file, readErr)
		}
		if strings.HasSuffix(file, ".txt") {
			var out strings.Builder
			parsed := template.Must(template.New(path.Base(file)).Parse(string(data)))
			if execErr := parsed.Execute(&out, struct{ Name string }{name}); execErr != nil {
				return fmt.Errorf("fill in %s: %w", strings.TrimSuffix(path.Base(file), ".txt"), execErr)
			}
			data, dest = []byte(out.String()), strings.TrimSuffix(dest, ".txt")
		}
		return os.WriteFile(dest, data, 0o644)
	})
	if err != nil {
		return fmt.Errorf("write the game: %w", err)
	}
	return nil
}
