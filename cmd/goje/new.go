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
// template-empty is the same for `goje new -empty`: one empty scene and no assets.
//
// template-topdown is `goje new -template topdown`: a title, a pause menu, a settings screen, and
// a top-down scene with a test and a Makefile. Its text templates also fill in Key, the name with
// hyphens made underscores, which the store and saved data require.
//
//go:embed all:template all:template-empty all:template-topdown
var scaffold embed.FS

// templates maps the value of -template to its tree of the scaffold. More genres are added here.
var templates = map[string]string{"topdown": "template-topdown"}

// A module path is lowercase elements separated by slashes; the first has a dot or not.
var modulePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]*(/[a-z0-9][a-z0-9._-]*)*$`)

// newGame implements `goje new [-module PATH] [-replace DIR] [-empty | -template NAME] NAME`.
// Flags may also follow the name, as in `goje new NAME -module PATH`: Go's flag package stops at
// the first
// argument that is not a flag, so the arguments after the name are parsed again. A game name
// starts with a letter, so no name can be mistaken for a flag.
func newGame(args []string, log io.Writer) error {
	set := flag.NewFlagSet("goje new", flag.ContinueOnError)
	set.SetOutput(io.Discard)
	module := set.String("module", "", "Go module path; defaults to example.com/NAME")
	replace := set.String("replace", "", "Goje checkout to use instead of a released version")
	empty := set.Bool(
		"empty",
		false,
		"write a scene with no sample assets instead of the tomato demo",
	)
	genre := set.String("template", "", "genre template to write: topdown")
	if err := set.Parse(args); err != nil {
		return fmt.Errorf("%w: %w", errUsage, err)
	}
	if set.NArg() == 0 {
		return fmt.Errorf("%w: new needs a game name", errUsage)
	}
	name := set.Arg(0)
	if err := set.Parse(set.Args()[1:]); err != nil {
		return fmt.Errorf("%w: %w", errUsage, err)
	}
	if set.NArg() != 0 {
		return fmt.Errorf("%w: new takes one game name, and %q is another argument; "+
			"flags may come before or after the name", errUsage, set.Arg(0))
	}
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
	tree := "template"
	switch {
	case *empty && *genre != "":
		return fmt.Errorf("%w: -empty and -template cannot be combined", errUsage)
	case *empty:
		tree = "template-empty"
	case *genre != "":
		var ok bool
		if tree, ok = templates[*genre]; !ok {
			return fmt.Errorf("%w: -template %q must be one of: topdown", errUsage, *genre)
		}
	}
	gomod, gowork, dir, err := goMod(*module, *replace, name)
	if err != nil {
		return err
	}
	if writeErr := writeScaffold(name, tree, gomod, gowork); writeErr != nil {
		return writeErr
	}
	// A game made with -replace has a go.work that supplies Goje's dependencies, so it builds
	// without `go mod tidy`; a game on a release needs it to write go.sum.
	tidy := "\tgo mod tidy\n"
	if dir != "" {
		tidy = ""
	}
	if _, printErr := fmt.Fprintf(log, "Created %s. Next:\n\tcd %s\n%s\tgo run .\n"+
		"Build it for the web and your desktop with:\n\tgo run %s/cmd/goje build\n",
		name, name, tidy, gojeModule); printErr != nil {
		return fmt.Errorf("print the next steps: %w", printErr)
	}
	if dir == "" {
		return nil
	}
	if _, printErr := fmt.Fprintf(log, "This game builds against %s through the replace line of its "+
		"go.mod, which requires the placeholder version v0.0.0, and through its go.work, which uses "+
		"the checkout so that no network is needed. Delete go.work to build against the replace line "+
		"alone, which needs `go mod tidy`.\nTo depend on a release instead, "+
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

// goMod returns the new module's go.mod and, with a replace, the go.work that uses the checkout
// and the checkout's absolute path. A replace is the point of -replace, so it requires v0.0.0:
// the version of the checkout the tool was built from does not exist upstream, and v0.0.0
// cannot be mistaken for a release.
//
// Without go.work, a game that requires v0.0.0 cannot build until `go mod tidy` writes go.sum,
// and go build's own advice to run `go get` does not work for a replaced module. A workspace
// takes the checksums of Goje's dependencies from the checkout, so the game builds at once.
func goMod(module, replace, game string) (gomod, gowork []byte, dir string, err error) {
	version := "v0.0.0"
	if replace == "" {
		version = gojeVersion()
	}
	if replace == "" && version == "v0.0.0" {
		return nil, nil, "", fmt.Errorf(
			"%w: this goje has no release version, so a game needs -replace DIR, "+
				"where DIR is a Goje checkout", errUsage)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "module %s\n\ngo %s\n\nrequire %s %s\n", module, minGo, gojeModule, version)
	if replace == "" {
		return []byte(b.String()), nil, "", nil
	}
	dir, err = filepath.Abs(replace)
	if err != nil {
		return nil, nil, "", fmt.Errorf("-replace %q: %w", replace, err)
	}
	if _, err = os.Stat(filepath.Join(dir, "go.mod")); err != nil {
		return nil, nil, "", fmt.Errorf("-replace %q is not a Goje checkout: %w", replace, err)
	}
	target := relativeTo(game, dir)
	fmt.Fprintf(&b, "\nreplace %s => %s\n", gojeModule, target)
	work := fmt.Sprintf("go %s\n\nuse (\n\t.\n\t%s\n)\n", minGo, target)
	return []byte(b.String()), []byte(work), dir, nil
}

// relativeTo returns dir as a slash path that is relative to the game's directory when dir is
// inside the game or beside it, which keeps the game and its checkout movable together, and
// otherwise as the absolute path. A relative path that Go reads as a path needs ./ or ../ first.
func relativeTo(game, dir string) string {
	gameDir, err := filepath.Abs(game)
	if err != nil {
		return filepath.ToSlash(dir)
	}
	rel, err := filepath.Rel(gameDir, dir)
	if err != nil {
		return filepath.ToSlash(dir)
	}
	rel = filepath.ToSlash(rel)
	switch {
	case rel == "." || rel == ".." || strings.HasPrefix(rel, "../.."):
		return filepath.ToSlash(dir)
	case strings.HasPrefix(rel, "../"):
		return rel
	}
	return "./" + rel
}

// writeScaffold creates the game's directory from the embedded tree root. It refuses a directory
// that has anything in
// it, and removes what it wrote if it fails partway.
//
//nolint:gosec // A new project's files and directories are meant to be shared, so they are not private.
func writeScaffold(name, root string, gomod, gowork []byte) (err error) {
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
	if gowork != nil {
		if writeErr := os.WriteFile(filepath.Join(name, "go.work"), gowork, 0o644); writeErr != nil {
			return fmt.Errorf("write go.work: %w", writeErr)
		}
	}
	err = fs.WalkDir(scaffold, root, func(file string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil || file == root {
			return walkErr
		}
		dest := filepath.Join(name, filepath.FromSlash(strings.TrimPrefix(file, root+"/")))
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
			if execErr := parsed.Execute(
				&out,
				struct{ Name, Key string }{name, strings.ReplaceAll(name, "-", "_")},
			); execErr != nil {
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
