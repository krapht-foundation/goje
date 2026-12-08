package tile_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"image"
	"image/color"
	"strings"
	"testing"

	"github.com/krapht-foundation/goje/engine/autotile"
	"github.com/krapht-foundation/goje/tile"
)

// variantColor identifies variant v: no two of the 47 variants share a color.
func variantColor(v int) color.NRGBA {
	return color.NRGBA{R: uint8(v * 5), G: uint8(255 - v*3), B: uint8(v), A: 255}
}

// squareSheet draws every variant of a sheet of width × height tiles in its own color, in the
// place that the specification gives it, and leaves the 48th place transparent.
func squareSheet(width, height int) *image.NRGBA {
	sheet := image.NewNRGBA(image.Rect(0, 0, autotile.Columns*width, tile.SquareRows*height))
	for v := range autotile.Count {
		col, row := v%autotile.Columns, v/autotile.Columns
		for y := range height {
			for x := range width {
				sheet.SetNRGBA(col*width+x, row*height+y, variantColor(v))
			}
		}
	}
	return sheet
}

func TestSquareSetVariantFollowsAutotile(t *testing.T) {
	for _, size := range []image.Point{{16, 16}, {24, 20}, {1, 1}} {
		set, err := tile.DecodeSquareSet(
			bytes.NewReader(encodePNG(t, squareSheet(size.X, size.Y))), size.X, size.Y,
		)
		if err != nil {
			t.Fatal(err)
		}
		// Every raw mask reaches the tile that was drawn for its reduced mask.
		for mask := range 256 {
			v := autotile.Variant(uint8(mask))
			rect := set.Variant(v)
			if rect.Size() != size {
				t.Fatalf("size %v: variant %d rect %v", size, v, rect)
			}
			got := color.NRGBAModel.Convert(set.Image().At(rect.Min.X, rect.Min.Y))
			if got != variantColor(v) {
				t.Fatalf("size %v: mask %d: pixel %v, want the color of variant %d", size, mask, got, v)
			}
		}
	}
}

func TestSquareSetVariantBounds(t *testing.T) {
	set, err := tile.DecodeSquareSet(bytes.NewReader(encodePNG(t, squareSheet(16, 16))), 16, 16)
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range []int{-1, autotile.Count, 1 << 30} {
		if rect := set.Variant(v); !rect.Empty() {
			t.Fatalf("Variant(%d) = %v, want the zero rectangle", v, rect)
		}
	}
	if rect := (tile.SquareSet{}).Variant(0); !rect.Empty() {
		t.Fatalf("zero set Variant(0) = %v", rect)
	}
	if got, want := set.Variant(46), image.Rect(96, 80, 112, 96); got != want {
		t.Fatalf("Variant(46) = %v, want %v", got, want)
	}
}

// TestSquareSetGolden pins the pixels of a decoded sheet. The hash covers the pixel buffer and
// not the PNG bytes, which only one encoder build promises.
func TestSquareSetGolden(t *testing.T) {
	set, err := tile.DecodeSquareSet(bytes.NewReader(encodePNG(t, squareSheet(16, 16))), 16, 16)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(toNRGBA(set.Image()).Pix)
	const want = "6fef85688c22da4e9cfe8459cc44235f799cd73c6b1226276918c26c74d82bbc"
	if got := hex.EncodeToString(sum[:]); got != want {
		t.Fatalf("decoded sheet hash = %s, want %s", got, want)
	}
}

func TestDecodeSquareSetRejects(t *testing.T) {
	valid := encodePNG(t, squareSheet(16, 16))
	for _, test := range []struct {
		name string
		data []byte
		want string
	}{
		{"malformed", []byte("not a PNG"), "PNG header"},
		{"single tile", encodePNG(t, image.NewNRGBA(image.Rect(0, 0, 16, 16))), "128 × 96"},
		{"isometric set", encodePNG(t, image.NewNRGBA(image.Rect(0, 0, 128, 64))), "128 × 96"},
		{"transposed", encodePNG(t, image.NewNRGBA(image.Rect(0, 0, 96, 128))), "128 × 96"},
		{"one row short", encodePNG(t, image.NewNRGBA(image.Rect(0, 0, 128, 80))), "128 × 96"},
		{"one column wide", encodePNG(t, image.NewNRGBA(image.Rect(0, 0, 144, 96))), "128 × 96"},
		// A 64 KiB file of zeros can claim far more pixels than a project needs.
		{"huge claim", encodePNG(t, image.NewGray(image.Rect(0, 0, 2048, 1536))), "128 × 96"},
		{"truncated", valid[:len(valid)-1], "decode square tile set PNG"},
		{"trailing data", append(bytes.Clone(valid), 0), "unexpected data after square tile set PNG"},
		{"over byte limit", append(bytes.Clone(valid), make([]byte, tile.MaxPNGBytes)...), "square tile set PNG exceeds 64 KiB"},
	} {
		t.Run(test.name, func(t *testing.T) {
			set, err := tile.DecodeSquareSet(bytes.NewReader(test.data), 16, 16)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("DecodeSquareSet error = %v, want %q", err, test.want)
			}
			if set.Image() != nil {
				t.Fatal("DecodeSquareSet returned a partial set")
			}
		})
	}
}
