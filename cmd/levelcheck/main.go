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
	"strings"

	"github.com/krapht-foundation/goje/examples/courtyard"
	"github.com/krapht-foundation/goje/level"
	"github.com/krapht-foundation/goje/project"
)

const usage = `usage: levelcheck LEVEL.json
       levelcheck [-placements KIND,...] [-zones KIND,...] LEVEL.json
       levelcheck -project PROJECT_DIR [LEVEL.json]
Without flags a level is checked against the reference courtyard's rules (one scout and one lookout).
-placements and -zones check a level against a game's own kinds. -project checks LEVEL.json, or every
level of the project when there is none, against the kinds that its goje.json declares.`

func main() {
	flags := flag.NewFlagSet("levelcheck", flag.ContinueOnError)
	placements := flags.String("placements", "", "comma-separated placement kinds the game uses")
	zones := flags.String("zones", "", "comma-separated zone kinds the game uses")
	dir := flags.String("project", "", "project directory whose goje.json declares the kinds")
	flags.Usage = func() { fmt.Fprintln(os.Stderr, usage) }
	if err := flags.Parse(os.Args[1:]); err != nil {
		os.Exit(2)
	}
	own := *placements != "" || *zones != ""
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
		err = checkKinds(flags.Arg(0), split(*placements), split(*zones), os.Stdout)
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

func checkKinds(path string, placements, zones []string, out io.Writer) error {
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
	board, err := decode(path, level.Decode)
	if err != nil {
		return err
	}
	if err := board.CheckKinds(loaded.PlacementKinds, loaded.ZoneKinds); err != nil {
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
