// Command tilecheck validates a ground tile PNG, or with -layout square47 a 47-variant square
// tile sheet, for the reference playground or a game with its own tile size.
package main

import (
	"errors"
	"flag"
	"fmt"
	"image/png"
	"os"
	"strconv"
	"strings"

	"github.com/krapht-foundation/goje/engine/autotile"
	"github.com/krapht-foundation/goje/tile"
)

// layoutSquare47 is the value of -layout that the autotileLayout field of goje.json also uses.
const layoutSquare47 = "square47"

func main() {
	flags := flag.NewFlagSet("tilecheck", flag.ContinueOnError)
	size := flags.String(
		"size",
		"32x16",
		"expected size in pixels, WIDTHxHEIGHT, as the groundSize of goje.json declares it; "+
			"with -layout square47 the tile size, which is read from the sheet when -size is absent",
	)
	layout := flags.String(
		"layout",
		"",
		`"square47" checks a sheet of 47 square-autotile variants of the -size tile size; the default checks one tile`,
	)
	flags.Usage = func() {
		fmt.Fprintln(os.Stderr, `usage: tilecheck [-size WIDTHxHEIGHT] [-layout square47] TILE.png
A single tile must have the -size, 32x16 when it is absent. With -layout square47 the file is a sheet
of 8 columns by 6 rows of tiles; without -size the tile size is the sheet's width divided by 8 and
its height divided by 6, and with -size the sheet must have that tile size.`)
	}
	if err := flags.Parse(os.Args[1:]); err != nil || flags.NArg() != 1 {
		flags.Usage()
		os.Exit(2)
	}
	width, height, err := parseSize(*size)
	if err != nil {
		fmt.Fprintf(os.Stderr, "tilecheck: %v\n", err)
		os.Exit(2)
	}
	if *layout != "" && *layout != layoutSquare47 {
		fmt.Fprintf(os.Stderr, "tilecheck: layout must be %q or omitted\n", layoutSquare47)
		os.Exit(2)
	}
	check := check
	if *layout == layoutSquare47 {
		check = checkSquare
		if !sizeGiven(flags) {
			if width, height, err = squareTileSize(flags.Arg(0)); err != nil {
				fmt.Fprintf(os.Stderr, "tilecheck: %v\n", err)
				os.Exit(1)
			}
		}
	}
	if err := check(flags.Arg(0), width, height); err != nil {
		fmt.Fprintf(os.Stderr, "tilecheck: %v\n", err)
		os.Exit(1)
	}
}

func sizeGiven(flags *flag.FlagSet) bool {
	given := false
	flags.Visit(func(f *flag.Flag) { given = given || f.Name == "size" })
	return given
}

// squareTileSize reads the tile size of a square47 sheet from the PNG header: the sheet is
// autotile.Columns tiles wide and tile.SquareRows high. The header is all it reads, so a hostile
// file allocates no pixels here, and tile.DecodeSquareSet still checks the whole sheet afterward.
func squareTileSize(path string) (width, height int, err error) {
	file, err := os.Open(path) // #nosec G304 G703 -- User-selected file.
	if err != nil {
		return 0, 0, fmt.Errorf("open tile set: %w", err)
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	config, err := png.DecodeConfig(file)
	if err != nil {
		return 0, 0, fmt.Errorf("%s: read PNG header: %w", path, err)
	}
	width, height = config.Width/autotile.Columns, config.Height/tile.SquareRows
	if config.Width%autotile.Columns != 0 || config.Height%tile.SquareRows != 0 ||
		width < 1 || width > 256 || height < 1 || height > 256 {
		return 0, 0, fmt.Errorf(
			"%s: cannot infer the tile size of a %d × %d sheet: a sheet is %d columns by %d rows of "+
				"tiles of 1 to 256 pixels a side; pass -size",
			path, config.Width, config.Height, autotile.Columns, tile.SquareRows,
		)
	}
	return width, height, nil
}

// parseSize reads WIDTHxHEIGHT with each side from 1 to 256, the range of groundSize.
func parseSize(text string) (width, height int, err error) {
	w, h, ok := strings.Cut(text, "x")
	width, werr := strconv.Atoi(w)
	height, herr := strconv.Atoi(h)
	if !ok || werr != nil || herr != nil || width < 1 || width > 256 || height < 1 || height > 256 {
		return 0, 0, fmt.Errorf("size %q must be WIDTHxHEIGHT with each side from 1 to 256", text)
	}
	return width, height, nil
}

func check(path string, width, height int) (err error) {
	file, err := os.Open(path) // #nosec G304 G703 -- User-selected file.
	if err != nil {
		return fmt.Errorf("open tile: %w", err)
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	pixels, err := tile.DecodeSized(file, width, height)
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	bounds := pixels.Bounds()
	_, err = fmt.Printf("%s: valid ground tile (%d × %d pixels)\n", path, bounds.Dx(), bounds.Dy())
	if err != nil {
		return fmt.Errorf("write validation result: %w", err)
	}
	return nil
}

// checkSquare checks a square47 sheet, which is made of tiles of width × height pixels.
func checkSquare(path string, width, height int) (err error) {
	file, err := os.Open(path) // #nosec G304 G703 -- User-selected file.
	if err != nil {
		return fmt.Errorf("open tile set: %w", err)
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	set, err := tile.DecodeSquareSet(file, width, height)
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	bounds := set.Image().Bounds()
	_, err = fmt.Printf(
		"%s: valid square tile set (47 variants of %d × %d pixels, sheet %d × %d pixels)\n",
		path, width, height, bounds.Dx(), bounds.Dy(),
	)
	if err != nil {
		return fmt.Errorf("write validation result: %w", err)
	}
	return nil
}
