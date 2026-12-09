// Package project pairs a Goje level and ground tile without owning a host or game rules.
package project

import (
	"errors"
	"fmt"
	"image"
	"io"
	"io/fs"

	"github.com/krapht-foundation/goje/level"
	"github.com/krapht-foundation/goje/tile"
)

const manifestName = "goje.json"

// LoadedLevel is a level of a project with the path that the manifest gives it.
type LoadedLevel struct {
	Path  string // Relative to the manifest directory, as the manifest writes it.
	Board level.Board
}

// Project holds the decoded levels, ground tile and its size, and optional autotile set.
// The caller owns the result.
type Project struct {
	// Level is the first level, which is the manifest's "level", or the first entry of its "levels".
	Level level.Board
	// Levels holds every level in manifest order: one entry for a manifest with "level", and
	// the entries of "levels" for a version 3 manifest that has it.
	Levels []LoadedLevel
	// PlacementKinds and ZoneKinds are the kinds the manifest declares, and nil when it declares
	// none. Load has already checked every level against them.
	PlacementKinds, ZoneKinds []string
	// TileLayers maps each tile layer that a version 3 manifest declares to the largest value its
	// cells may hold, and is nil when the manifest declares none. Load has already checked every
	// level against it. The caller owns the map.
	TileLayers map[string]int
	// PlacementProps maps a placement kind to the prop keys that a version 3 manifest declares for
	// it, each with the type "int", "string", or "bool", and is nil when the manifest declares
	// none. LevelProps does the same for the level's own props. Load has already checked every
	// level against them. The caller owns the maps.
	PlacementProps map[string]map[string]string
	LevelProps     map[string]string
	Ground         image.Image
	// GroundSize is the size of Ground in pixels: the manifest's groundSize,
	// or 32 × 16 when it has none.
	GroundSize image.Point
	// Autotile is nil when the manifest has no autotile field, and when its autotileLayout is
	// "square47", which is AutotileSquare instead.
	Autotile *tile.Set
	// AutotileSquare is the 47-variant sheet of the manifest's autotile field when the manifest
	// declares "autotileLayout": "square47", and nil otherwise. Its tiles are GroundSize.
	AutotileSquare *tile.SquareSet
}

// Load reads a v1, v2, or v3 project from a filesystem rooted at the directory containing
// goje.json. The filesystem must enforce its own root boundary. Load closes
// every file it opens and returns a zero Project if any file fails validation.
func Load(root fs.FS) (Project, error) {
	manifest, err := readRegular(root, manifestName, decodeManifest)
	if err != nil {
		return Project{}, err
	}
	levels := make([]LoadedLevel, len(manifest.levels))
	for i, path := range manifest.levels {
		// A manifest with one "level" keeps the error text that it had before "levels" existed.
		prefix := "level"
		if manifest.level == "" {
			prefix = fmt.Sprintf("levels[%d]", i)
		}
		board, levelErr := readRegular(root, path, level.Decode)
		if levelErr != nil {
			return Project{}, fmt.Errorf("%s: %w", prefix, levelErr)
		}
		if kindErr := board.CheckKinds(manifest.placementKinds, manifest.zoneKinds); kindErr != nil {
			return Project{}, fmt.Errorf("%s: %q: %w", prefix, path, kindErr)
		}
		if layerErr := board.CheckTileLayers(manifest.tileLayers); layerErr != nil {
			return Project{}, fmt.Errorf("%s: %q: %w", prefix, path, layerErr)
		}
		if propsErr := board.CheckPlacementProps(manifest.placementProps); propsErr != nil {
			return Project{}, fmt.Errorf("%s: %q: %w", prefix, path, propsErr)
		}
		if propsErr := board.CheckLevelProps(manifest.levelProps); propsErr != nil {
			return Project{}, fmt.Errorf("%s: %q: %w", prefix, path, propsErr)
		}
		levels[i] = LoadedLevel{Path: path, Board: board}
	}
	ground, err := readRegular(root, manifest.ground, func(r io.Reader) (image.Image, error) {
		return tile.DecodeSized(r, manifest.groundSize.X, manifest.groundSize.Y)
	})
	if err != nil {
		return Project{}, fmt.Errorf("ground: %w", err)
	}
	loaded := Project{
		Level: levels[0].Board, Levels: levels, Ground: ground, GroundSize: manifest.groundSize,
		PlacementKinds: manifest.placementKinds, ZoneKinds: manifest.zoneKinds,
		TileLayers: manifest.tileLayers, PlacementProps: manifest.placementProps,
		LevelProps: manifest.levelProps,
	}
	if manifest.autotile != "" && manifest.autotileLayout != "" {
		set, err := readRegular(root, manifest.autotile, func(r io.Reader) (tile.SquareSet, error) {
			return tile.DecodeSquareSet(r, manifest.groundSize.X, manifest.groundSize.Y)
		})
		if err != nil {
			return Project{}, fmt.Errorf("autotile: %w", err)
		}
		loaded.AutotileSquare = &set
	} else if manifest.autotile != "" {
		set, err := readRegular(root, manifest.autotile, tile.DecodeSet)
		if err != nil {
			return Project{}, fmt.Errorf("autotile: %w", err)
		}
		loaded.Autotile = &set
	}
	return loaded, nil
}

func readRegular[T any](
	root fs.FS,
	name string,
	decode func(io.Reader) (T, error),
) (value T, err error) {
	// The native rooted filesystem can reject a stable FIFO or device before
	// Open, which may block or have side effects for those files. Immutable
	// filesystems such as embed.FS can check the opened file directly.
	if statFS, ok := root.(fs.StatFS); ok {
		info, statErr := statFS.Stat(name)
		if statErr != nil {
			return value, fmt.Errorf("stat %q: %w", name, statErr)
		}
		if !info.Mode().IsRegular() {
			return value, fmt.Errorf("%q is not a regular file", name)
		}
	}
	file, err := root.Open(name)
	if err != nil {
		return value, fmt.Errorf("open %q: %w", name, err)
	}
	defer func() {
		if closeErr := file.Close(); closeErr != nil {
			err = errors.Join(err, fmt.Errorf("close %q: %w", name, closeErr))
		}
	}()
	info, err := file.Stat()
	if err != nil {
		return value, fmt.Errorf("stat opened %q: %w", name, err)
	}
	if !info.Mode().IsRegular() {
		return value, fmt.Errorf("%q is not a regular file", name)
	}
	value, err = decode(file)
	if err != nil {
		return value, fmt.Errorf("decode %q: %w", name, err)
	}
	return value, nil
}
