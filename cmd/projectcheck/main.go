//go:build !wasm

// Command projectcheck validates a Goje project without applying any game's rules.
package main

import (
	"errors"
	"fmt"
	"image"
	"io"
	"io/fs"
	"os"

	"github.com/krapht-foundation/goje/project"
	"github.com/krapht-foundation/goje/tile"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: projectcheck PROJECT_DIR")
		os.Exit(2)
	}
	if err := check(os.Args[1], os.Stdout); err != nil {
		fmt.Fprintf(os.Stderr, "projectcheck: %v\n", err)
		os.Exit(1)
	}
}

func check(directory string, out io.Writer) (err error) {
	root, err := os.OpenRoot(directory)
	if err != nil {
		return fmt.Errorf("open project root: %w", err)
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	// goje build treats a package without goje.json as a game with no project and builds it, so a
	// missing manifest is not a failure here either.
	if _, statErr := root.Lstat("goje.json"); errors.Is(statErr, fs.ErrNotExist) {
		if _, err = fmt.Fprintf(
			out,
			"%s: no goje.json, so there is no project to check\n",
			directory,
		); err != nil {
			return fmt.Errorf("write validation result: %w", err)
		}
		return nil
	}
	loaded, err := project.Load(root.FS())
	if err != nil {
		return fmt.Errorf("%s: %w", directory, err)
	}
	width, height := loaded.Level.Size()
	bounds := loaded.Ground.Bounds()
	autotile := "no autotile set"
	if loaded.Autotile != nil {
		autotile = "autotile set"
	}
	if loaded.AutotileSquare != nil {
		autotile = "square autotile set of 47 variants"
	}
	ground := "ground %d × %d pixels"
	if loaded.GroundSize != image.Pt(tile.Width, tile.Height) {
		ground += " (declared by groundSize)"
	}
	surfaces := 0
	for range loaded.Level.Surfaces() {
		surfaces++
	}
	if _, err := fmt.Fprintf(
		out,
		"%s: valid project (level version %d, %d × %d cells, %d surfaces, %d layers, "+ground+", %s)\n",
		directory,
		loaded.Level.Version(),
		width,
		height,
		surfaces,
		len(loaded.Level.Layers()),
		bounds.Dx(),
		bounds.Dy(),
		autotile,
	); err != nil {
		return fmt.Errorf("write validation result: %w", err)
	}
	return nil
}
