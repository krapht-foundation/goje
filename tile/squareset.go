package tile

import (
	"image"
	"io"

	"github.com/krapht-foundation/goje/engine/autotile"
)

// SquareRows is the number of rows of a square tile set: the 47 variants of
// [autotile.Count] in rows of [autotile.Columns].
const SquareRows = 6

// SquareSet is the sheet of 47 square tiles that [autotile.Variant] numbers, for a project
// whose manifest declares the layout "square47". Its tiles have the project's ground size.
type SquareSet struct {
	pixels image.Image
	size   image.Point
}

// DecodeSquareSet reads a PNG of at most 64 KiB that is [autotile.Columns] tiles wide and
// [SquareRows] tiles high, each tile width × height pixels, so 8 × width by 6 × height. It
// checks the header before it allocates pixels, preserves the source color model and alpha,
// and returns no partial set on failure. The largest ground size, 256 × 256, allows a sheet of
// 2048 × 1536 pixels, which decodes to at most 12 MiB of pixels from 64 KiB of PNG.
func DecodeSquareSet(r io.Reader, width, height int) (SquareSet, error) {
	pixels, err := decodeSized(r, autotile.Columns*width, SquareRows*height, "square tile set PNG")
	if err != nil {
		return SquareSet{}, err
	}
	return SquareSet{pixels, image.Pt(width, height)}, nil
}

// Image returns the set's pixels. The caller must not modify them.
func (s SquareSet) Image() image.Image { return s.pixels }

// Variant returns the rectangle of the tile of variant v, a number from 0 to
// [autotile.Count]-1 as [autotile.Variant] gives it, in Image. It returns the zero
// rectangle for another number, and for the zero SquareSet.
func (s SquareSet) Variant(v int) image.Rectangle {
	if s.pixels == nil {
		return image.Rectangle{}
	}
	// Rect of unit tiles holds the column and row, which scale to tiles that need not be square.
	rect := autotile.Rect(v, 1)
	if rect.Empty() {
		return rect
	}
	return image.Rect(
		rect.Min.X*s.size.X, rect.Min.Y*s.size.Y, rect.Max.X*s.size.X, rect.Max.Y*s.size.Y,
	).Add(s.pixels.Bounds().Min)
}
