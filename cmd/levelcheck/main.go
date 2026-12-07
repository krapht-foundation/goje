// Command levelcheck validates a Goje level against the reference courtyard's rules: one scout
// and one lookout, and no other placement. A game's own level is checked with projectcheck.
package main

import (
	"errors"
	"fmt"
	"os"

	"github.com/krapht-foundation/goje/examples/courtyard"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(
			os.Stderr,
			"usage: levelcheck LEVEL.json (courtyard rules only; use projectcheck for a game's own level)",
		)
		os.Exit(2)
	}
	if err := check(os.Args[1]); err != nil {
		fmt.Fprintf(os.Stderr, "levelcheck: %v\n", err)
		os.Exit(1)
	}
}

func check(path string) (err error) {
	// The caller explicitly chooses the one file to validate.
	file, err := os.Open(path) // #nosec G304 G703 -- User-selected file.
	if err != nil {
		return fmt.Errorf("open level: %w", err)
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	layout, err := courtyard.Decode(file)
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	w, h := layout.Board.Size()
	zones := 0
	for range layout.Board.Zones() {
		zones++
	}
	surfaces := 0
	for range layout.Board.Surfaces() {
		surfaces++
	}
	_, err = fmt.Printf(
		"%s: valid level (version %d, %d × %d cells, 2 placements, %d zones, %d surfaces, %d layers)\n",
		path,
		layout.Board.Version(),
		w,
		h,
		zones,
		surfaces,
		len(layout.Board.Layers()),
	)
	if err != nil {
		return fmt.Errorf("write validation result: %w", err)
	}
	return nil
}
