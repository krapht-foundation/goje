//go:build !wasm

// Command levelcheck validates a Goje level. Without flags it applies the reference courtyard's
// rules: one scout and one lookout, and no other placement. With -placements, -zones, or -project
// it applies a game's own kinds instead.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/krapht-foundation/goje/examples/courtyard"
	"github.com/krapht-foundation/goje/level"
	"github.com/krapht-foundation/goje/project"
)

const usage = `usage: levelcheck LEVEL.json
       levelcheck [-placements KIND,...] [-zones KIND,...] [-tiles NAME=MAX,...] LEVEL.json
       levelcheck -project PROJECT_DIR [LEVEL.json]
Without flags a level is checked against the reference courtyard's rules (one scout and one lookout).
-placements and -zones check a level against a game's own kinds. -tiles declares the tile layers of
a game and the largest value, from 0 to 61, that a cell of each may hold; a level with another layer,
or a larger value, is refused. -project checks LEVEL.json, or every level of the project when there
is none, against the kinds and tile layers that its goje.json declares. A relative LEVEL.json is
read from PROJECT_DIR, or, when PROJECT_DIR has no such file, from the working directory.`

func main() {
	flags := flag.NewFlagSet("levelcheck", flag.ContinueOnError)
	placements := flags.String("placements", "", "comma-separated placement kinds the game uses")
	zones := flags.String("zones", "", "comma-separated zone kinds the game uses")
	tiles := flags.String("tiles", "", "comma-separated NAME=MAX tile layers the game uses")
	dir := flags.String("project", "", "project directory whose goje.json declares the kinds")
	flags.Usage = func() { fmt.Fprintln(os.Stderr, usage) }
	if err := flags.Parse(os.Args[1:]); err != nil {
		os.Exit(2)
	}
	own := *placements != "" || *zones != "" || *tiles != ""
	if (*dir != "" && own) || flags.NArg() > 1 || (flags.NArg() == 0 && *dir == "") ||
		(own && flags.NArg() != 1) {
		flags.Usage()
		os.Exit(2)
	}
	var err error
	switch {
	case *dir != "":
		err = checkProject(*dir, flags.Arg(0), os.Stdout)
	case own:
		var maxima map[string]int
		if maxima, err = parseTileLayers(*tiles); err == nil {
			err = checkKinds(flags.Arg(0), split(*placements), split(*zones), maxima, os.Stdout)
		}
	default:
		err = check(flags.Arg(0), os.Stdout)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "levelcheck: %v\n", err)
		os.Exit(1)
	}
}

func split(list string) []string {
	if list == "" {
		return nil
	}
	return strings.Split(list, ",")
}

// parseTileLayers reads NAME=MAX,... as the tileLayers field of goje.json declares it.
func parseTileLayers(list string) (map[string]int, error) {
	if list == "" {
		return nil, nil
	}
	maxima := map[string]int{}
	for item := range strings.SplitSeq(list, ",") {
		name, value, ok := strings.Cut(item, "=")
		limit, err := strconv.Atoi(value)
		if !ok || !level.ValidKind(name) || err != nil || limit < 0 || limit > level.MaxTile {
			return nil, fmt.Errorf("tile layer %q must be NAME=MAX with a MAX from 0 to %d",
				item, level.MaxTile)
		}
		if _, dup := maxima[name]; dup {
			return nil, fmt.Errorf("tile layer %q is listed twice", name)
		}
		maxima[name] = limit
	}
	if len(maxima) > level.MaxTileLayers {
		return nil, fmt.Errorf("at most %d tile layers are allowed", level.MaxTileLayers)
	}
	return maxima, nil
}

// levelPath returns where the project's level file is: a relative path is read from the project
// directory, and from the working directory when the project directory has no such file, which is
// how a path written for the working directory, such as one a shell completed, keeps working.
func levelPath(directory, path string) string {
	if filepath.IsAbs(path) {
		return path
	}
	inProject := filepath.Join(directory, path)
	if _, err := os.Stat(inProject); err == nil {
		return inProject
	}
	if _, err := os.Stat(path); err == nil {
		return path
	}
	return inProject
}

func decode(path string, read func(io.Reader) (level.Board, error)) (board level.Board, err error) {
	// The caller explicitly chooses the one file to validate.
	file, err := os.Open(path) // #nosec G304 G703 -- User-selected file.
	if err != nil {
		return level.Board{}, fmt.Errorf("open level: %w", err)
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	board, err = read(file)
	if err != nil {
		return level.Board{}, fmt.Errorf("%s: %w", path, err)
	}
	return board, nil
}

func check(path string, out io.Writer) error {
	board, err := decode(path, func(r io.Reader) (level.Board, error) {
		layout, err := courtyard.Decode(r)
		return layout.Board, err
	})
	if err != nil {
		return err
	}
	return describe(out, path, board)
}

func checkKinds(
	path string, placements, zones []string, tiles map[string]int, out io.Writer,
) error {
	for _, kinds := range [][]string{placements, zones} {
		for _, kind := range kinds {
			if !level.ValidKind(kind) {
				return fmt.Errorf("kind %q is not a kind identifier", kind)
			}
		}
	}
	board, err := decode(path, level.Decode)
	if err != nil {
		return err
	}
	if err := board.CheckKinds(placements, zones); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	if err := board.CheckTileLayers(tiles); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return describe(out, path, board)
}

func checkProject(directory, path string, out io.Writer) (err error) {
	root, err := os.OpenRoot(directory)
	if err != nil {
		return fmt.Errorf("open project root: %w", err)
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	// Load checks every listed level against the declared kinds, so a level that Load accepts
	// needs no second check here.
	loaded, err := project.Load(root.FS())
	if err != nil {
		return fmt.Errorf("%s: %w", directory, err)
	}
	if path == "" {
		for _, l := range loaded.Levels {
			if descErr := describe(out, directory+"/"+l.Path, l.Board); descErr != nil {
				return descErr
			}
		}
		return nil
	}
	path = levelPath(directory, path)
	board, err := decode(path, level.Decode)
	if err != nil {
		return err
	}
	if err := board.CheckKinds(loaded.PlacementKinds, loaded.ZoneKinds); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	if err := board.CheckTileLayers(loaded.TileLayers); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return describe(out, path, board)
}

func describe(out io.Writer, path string, board level.Board) error {
	w, h := board.Size()
	placements, zones, surfaces := 0, 0, 0
	for range board.Placements() {
		placements++
	}
	for range board.Zones() {
		zones++
	}
	for range board.Surfaces() {
		surfaces++
	}
	tiles := ""
	if n := len(board.TileLayers()); n != 0 {
		tiles = fmt.Sprintf(", %d tile layers", n)
	}
	_, err := fmt.Fprintf(
		out,
		"%s: valid level (version %d, %d × %d cells, %d placements, %d zones, %d surfaces, %d layers%s)\n",
		path,
		board.Version(),
		w,
		h,
		placements,
		zones,
		surfaces,
		len(board.Layers()),
		tiles,
	)
	if err != nil {
		return fmt.Errorf("write validation result: %w", err)
	}
	return nil
}
