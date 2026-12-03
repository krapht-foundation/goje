package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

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
