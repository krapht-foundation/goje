// Package tile reads and writes the fixed-size ground PNG used by the Goje
// Tile Maker and reference playground. Callers own file access and rendering.
package tile

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"io"
)

const (
	// Width is the ground tile width in pixels.
	Width = 32
	// Height is the ground tile height in pixels.
	Height = 16
	// MaxPNGBytes limits the encoded file, including ancillary chunks.
	MaxPNGBytes = 64 << 10
)

// Decode reads a single 32 × 16 PNG of at most 64 KiB. It preserves the
// source color model and alpha and does not infer a diamond mask.
func Decode(r io.Reader) (image.Image, error) {
	return DecodeSized(r, Width, Height)
}

// DecodeSized is Decode for a PNG of exactly width × height pixels, which a
// project may declare as its ground size. It applies the same 64 KiB limit and
// checks, and reports the expected size in a size error.
func DecodeSized(r io.Reader, width, height int) (image.Image, error) {
	return decodeSized(r, width, height, "tile PNG")
}

// decodeSized reads a PNG of exactly the given size and at most MaxPNGBytes.
func decodeSized(r io.Reader, width, height int, what string) (image.Image, error) {
	data, err := io.ReadAll(io.LimitReader(r, MaxPNGBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", what, err)
	}
	if len(data) > MaxPNGBytes {
		return nil, fmt.Errorf("%s exceeds 64 KiB", what)
	}
	// Check the header before allocating pixels, and decode the exact same
	// bounded bytes so the dimensions cannot change between the two passes.
	source := bytes.NewReader(data)
	cfg, err := png.DecodeConfig(source)
	if err != nil {
		return nil, fmt.Errorf("read %s header: %w", what, err)
	}
	if sizeErr := checkSize(cfg.Width, cfg.Height, width, height, what); sizeErr != nil {
		return nil, sizeErr
	}
	source.Reset(data)
	pixels, err := png.Decode(source)
	if err != nil {
		return nil, fmt.Errorf("decode %s: %w", what, err)
	}
	if source.Len() != 0 {
		return nil, fmt.Errorf("unexpected data after %s", what)
	}
	return pixels, nil
}

// EncodePNG returns a new PNG without source metadata. Equivalent pixels
// in the same encoder build produce the same bytes.
func EncodePNG(pixels *image.NRGBA) ([]byte, error) {
	if err := checkSize(
		pixels.Bounds().Dx(),
		pixels.Bounds().Dy(),
		Width,
		Height,
		"tile PNG",
	); err != nil {
		return nil, err
	}
	var output bytes.Buffer
	if err := png.Encode(&output, pixels); err != nil {
		return nil, fmt.Errorf("encode tile PNG: %w", err)
	}
	return output.Bytes(), nil
}

func checkSize(got, gotHeight, width, height int, what string) error {
	if got != width || gotHeight != height {
		return fmt.Errorf("%s must be %d × %d pixels, got %d × %d", what, width, height, got, gotHeight)
	}
	return nil
}
