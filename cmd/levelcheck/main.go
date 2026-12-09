//go:build !wasm

// Command levelcheck validates Goje levels. Without flags it checks the level format only. With
// -placements, -zones, -tiles, or -project it also applies a game's own kinds, and with
// -courtyard it applies the reference courtyard's rules: one scout and one lookout, and no other
// placement.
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

const usage = `usage: levelcheck FILE...
       levelcheck [-placements KIND,...] [-zones KIND,...] [-tiles NAME=MAX,...] FILE...
       levelcheck -courtyard FILE...
       levelcheck -project PROJECT_DIR [FILE...]
Without flags every FILE is checked against the level format only. -placements and -zones check
levels against a game's own kinds. -tiles declares the tile layers of a game and the largest value,
from 0 to 61, that a cell of each may hold; a level with another layer, or a larger value, is
refused. -project checks each FILE, or every level of the project when there is none, against the
kinds, tile layers, and props that its goje.json declares. A relative FILE is read from
PROJECT_DIR, or, when PROJECT_DIR has no such file, from the working directory. -courtyard checks
against the reference courtyard's rules (one scout and one lookout). Every file is checked, and
the exit status is 1 when any fails.`

func main() {
	flags := flag.NewFlagSet("levelcheck", flag.ContinueOnError)
	placements := flags.String("placements", "", "comma-separated placement kinds the game uses")
	zones := flags.String("zones", "", "comma-separated zone kinds the game uses")
	tiles := flags.String("tiles", "", "comma-separated NAME=MAX tile layers the game uses")
	dir := flags.String("project", "", "project directory whose goje.json declares the kinds")
	courtyardRules := flags.Bool("courtyard", false, "apply the reference courtyard's rules")
	flags.Usage = func() { fmt.Fprintln(os.Stderr, usage) }
	if err := flags.Parse(os.Args[1:]); err != nil {
		os.Exit(2)
	}
	own := *placements != "" || *zones != "" || *tiles != ""
	if (*dir != "" && (own || *courtyardRules)) || (own && *courtyardRules) ||
		(flags.NArg() == 0 && *dir == "") {
		flags.Usage()
		os.Exit(2)
	}
	maxima, err := parseTileLayers(*tiles)
	if err != nil {
		fmt.Fprintf(os.Stderr, "levelcheck: %v\n", err)
		os.Exit(1)
	}
	failed := false
	report := func(err error) {
		if err != nil {
			failed = true
			fmt.Fprintf(os.Stderr, "levelcheck: %v\n", err)
		}
	}
	switch {
	case *dir != "":
		report(checkProject(*dir, flags.Args(), os.Stdout, report))
	case *courtyardRules:
		for _, path := range flags.Args() {
			report(check(path, os.Stdout))
		}
	default:
		for _, path := range flags.Args() {
			report(checkKinds(path, split(*placements), split(*zones), maxima, os.Stdout))
		}
	}
	if failed {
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

// checkProject checks each of paths, or every level of the project when there are none, and
// passes the failure of each file to report. It returns the failure of the project itself.
func checkProject(directory string, paths []string, out io.Writer, report func(error)) (err error) {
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
	if len(paths) == 0 {
		for _, l := range loaded.Levels {
			if descErr := describe(out, directory+"/"+l.Path, l.Board); descErr != nil {
				return descErr
			}
		}
		return nil
	}
	for _, path := range paths {
		report(checkOne(directory, path, loaded, out))
	}
	return nil
}

func checkOne(directory, path string, loaded project.Project, out io.Writer) error {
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
	if err := board.CheckPlacementProps(loaded.PlacementProps); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	if err := board.CheckLevelProps(loaded.LevelProps); err != nil {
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
