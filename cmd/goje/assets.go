package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/krapht-foundation/goje/assets"
)

// lockless hides the lock, so that goje assets can rewrite a lock that no longer matches.
type lockless struct{ fs.FS }

func (l lockless) Open(name string) (fs.File, error) {
	if name == assets.LockName {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
	}
	return l.FS.Open(name) //nolint:wrapcheck // The loader names the file.
}

// assetsCommand implements goje assets, which validates a directory's assets and writes its lock,
// or with -check only compares it. specs/assets-m47.md states the rules.
func assetsCommand(args []string, log io.Writer) error {
	set := flag.NewFlagSet("goje assets", flag.ContinueOnError)
	set.SetOutput(io.Discard)
	check := set.Bool("check", false, "fail if the lock is missing or differs; write nothing")
	if err := set.Parse(args); err != nil {
		return fmt.Errorf("%w: %w", errUsage, err)
	}
	dir := "."
	switch set.NArg() {
	case 0:
	case 1:
		dir = set.Arg(0)
	default:
		return fmt.Errorf("%w: expected at most one directory, got %d", errUsage, set.NArg())
	}
	return syncAssets(dir, *check, log)
}

// syncAssets loads the assets in dir and writes assets.lock.json, or, if check is set, verifies it.
func syncAssets(dir string, check bool, log io.Writer) (err error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return fmt.Errorf("open assets directory: %w", err)
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	var bundle *assets.Bundle
	if check {
		bundle, err = assets.Load(root.FS())
		if _, statErr := fs.Stat(root.FS(), assets.LockName); err == nil && statErr != nil {
			err = fmt.Errorf("%s is missing; run goje assets", assets.LockName)
		}
	} else {
		bundle, err = assets.Load(lockless{root.FS()})
	}
	if err != nil {
		return fmt.Errorf("%s: %w", filepath.Clean(dir), err)
	}
	if !check {
		lock, lockErr := bundle.Lock()
		if lockErr != nil {
			return lockErr
		}
		// #nosec G306 -- The lock is source text that the developer commits.
		if err = root.WriteFile(assets.LockName, lock, 0o644); err != nil {
			return fmt.Errorf("write %s: %w", assets.LockName, err)
		}
	}
	for _, entry := range bundle.Entries() {
		line := fmt.Sprintf("%s %s %s", entry.Name, entry.Kind, entry.Path)
		if at, ok := bundle.At(entry.Name); ok {
			line += fmt.Sprintf(" at %d,%d", at.X, at.Y)
		}
		if _, err = fmt.Fprintln(log, line); err != nil {
			return fmt.Errorf("write report: %w", err)
		}
	}
	size := bundle.Image().Bounds().Size()
	if _, err = fmt.Fprintf(log, "atlas %d x %d\n", size.X, size.Y); err != nil {
		return fmt.Errorf("write report: %w", err)
	}
	return reportUncovered(root.FS(), dir, bundle, log)
}

// maxListedUncovered is the number of uncovered files that the report names before it counts the
// rest.
const maxListedUncovered = 20

// reportUncovered tells the author which files of a project without an assets.json the derived
// bundle leaves out. The derivation names only the levels, the ground, and the autotile sheet of
// goje.json (specs/assets-m47.md); a convention would turn every stray file into an asset and move
// the lock of every existing project, so the author lists the rest in an assets.json instead.
// Dot files, goje.json, and the lock are not reported. A directory with an assets.json has no
// derived bundle and reports nothing.
func reportUncovered(root fs.FS, dir string, bundle *assets.Bundle, log io.Writer) error {
	if _, err := fs.Stat(root, assets.ManifestName); err == nil {
		return nil
	}
	covered := map[string]bool{"goje.json": true, assets.LockName: true}
	for _, entry := range bundle.Entries() {
		covered[entry.Path] = true // A derived entry has one file, at its path.
	}
	var left []string
	err := fs.WalkDir(root, ".", func(path string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case path != "." && strings.HasPrefix(d.Name(), "."):
			if d.IsDir() {
				return fs.SkipDir
			}
		case !d.IsDir() && !covered[path]:
			left = append(left, path)
		}
		return nil
	})
	if err != nil || len(left) == 0 {
		return wrapReport(err)
	}
	_, err = fmt.Fprintf(
		log,
		"note: %d files under %s are not part of this bundle, because it holds "+
			"only the levels, the ground, and the autotile sheet of goje.json; write an %s to cover "+
			"sheets, sounds, scores, strings, and other images:\n",
		len(left),
		filepath.Clean(dir),
		assets.ManifestName,
	)
	for i := 0; err == nil && i < min(len(left), maxListedUncovered); i++ {
		_, err = fmt.Fprintf(log, "  %s\n", left[i])
	}
	if err == nil && len(left) > maxListedUncovered {
		_, err = fmt.Fprintf(log, "  and %d more\n", len(left)-maxListedUncovered)
	}
	return wrapReport(err)
}

func wrapReport(err error) error {
	if err != nil {
		return fmt.Errorf("report files outside the bundle: %w", err)
	}
	return nil
}

// checkAssets is the check of goje build: a package with an assets.json must have valid assets
// and a current lock. A package without one has nothing to check.
func checkAssets(dir string) error {
	// #nosec G703 -- The package directory comes from the go command.
	if _, err := os.Lstat(filepath.Join(dir, assets.ManifestName)); errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return syncAssets(dir, true, io.Discard)
}
