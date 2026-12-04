package tile

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"io"
)

const (
	// SetColumns is the number of columns in the tile set grid of 16 tiles.
	SetColumns = 4
	// SetRows is the number of rows in the tile set grid.
	SetRows = 4
	// SetWidth is the tile set PNG width in pixels.
	SetWidth = SetColumns * Width
	// SetHeight is the tile set PNG height in pixels.
	SetHeight = SetRows * Height
)

// Set is 16 ground tiles, one for each mask of ground neighbors.
type Set struct{ pixels image.Image }

// DecodeSet reads a 128 × 64 PNG of at most 64 KiB. It preserves the source
// color model and alpha and returns no partial set on failure.
func DecodeSet(r io.Reader) (Set, error) {
	pixels, err := decodeSized(r, SetWidth, SetHeight, "tile set PNG")
	if err != nil {
		return Set{}, err
	}
	return Set{pixels}, nil
}

// EncodeSet returns a new tile set PNG without source metadata.
func EncodeSet(pixels *image.NRGBA) ([]byte, error) {
	if err := checkSize(
		pixels.Bounds().Dx(),
		pixels.Bounds().Dy(),
		SetWidth,
		SetHeight,
		"tile set PNG",
	); err != nil {
		return nil, err
	}
	var output bytes.Buffer
	if err := png.Encode(&output, pixels); err != nil {
		return nil, fmt.Errorf("encode tile set PNG: %w", err)
	}
	return output.Bytes(), nil
}

// Image returns the set's pixels. The caller must not modify them.
func (s Set) Image() image.Image { return s.pixels }

// Variant returns the rectangle of the tile for a mask of 0 to 15 in Image,
// and the zero rectangle for another value.
func (s Set) Variant(mask uint8) image.Rectangle {
	if mask > 15 || s.pixels == nil {
		return image.Rectangle{}
	}
	origin := s.pixels.Bounds().Min.Add(
		image.Pt(Width*int(mask%SetColumns), Height*int(mask/SetColumns)),
	)
	return image.Rectangle{Min: origin, Max: origin.Add(image.Pt(Width, Height))}
}

// Mask returns the mask of the cell at (x, y): 1 for ground to the north
// (y - 1), 2 east (x + 1), 4 south (y + 1), and 8 west (x - 1). It calls
// ground for the four neighbors only, including cells outside the level.
func Mask(ground func(x, y int) bool, x, y int) uint8 {
	var mask uint8
	if ground(x, y-1) {
		mask |= 1
	}
	if ground(x+1, y) {
		mask |= 2
	}
	if ground(x, y+1) {
		mask |= 4
	}
	if ground(x-1, y) {
		mask |= 8
	}
	return mask
}
