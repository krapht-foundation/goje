package tile_test

import (
	"bytes"
	"image"
	"image/color"
	"strings"
	"testing"

	"github.com/krapht-foundation/goje/tile"
)

func TestDecodeSet(t *testing.T) {
	pixels := image.NewNRGBA(image.Rect(0, 0, 128, 64))
	want := color.NRGBA{R: 9, G: 80, B: 200, A: 77}
	pixels.SetNRGBA(33, 17, want)
	valid, err := tile.EncodeSet(pixels)
	if err != nil {
		t.Fatal(err)
	}
	t.Run("round trip", func(t *testing.T) {
		set, err := tile.DecodeSet(bytes.NewReader(valid))
		if err != nil {
			t.Fatal(err)
		}
		if got := color.NRGBAModel.Convert(set.Image().At(33, 17)); got != want {
			t.Fatalf("pixel = %v, want %v", got, want)
		}
		again, err := tile.EncodeSet(toNRGBA(set.Image()))
		if err != nil || !bytes.Equal(again, valid) {
			t.Fatalf("re-encoded bytes differ, err = %v", err)
		}
	})
	for _, test := range []struct {
		name string
		data []byte
		want string
	}{
		{"malformed", []byte("not a PNG"), "PNG header"},
		{"single tile", encodePNG(t, image.NewNRGBA(image.Rect(0, 0, 32, 16))), "128 × 64"},
		{"transposed", encodePNG(t, image.NewNRGBA(image.Rect(0, 0, 64, 128))), "128 × 64"},
		{"wide", encodePNG(t, image.NewNRGBA(image.Rect(0, 0, 129, 64))), "128 × 64"},
		{"tall", encodePNG(t, image.NewNRGBA(image.Rect(0, 0, 128, 63))), "128 × 64"},
		{"truncated", valid[:len(valid)-1], "decode tile set PNG"},
		{"trailing data", append(bytes.Clone(valid), 0), "unexpected data"},
		{"over byte limit", append(bytes.Clone(valid), make([]byte, tile.MaxPNGBytes)...), "exceeds 64 KiB"},
	} {
		t.Run(test.name, func(t *testing.T) {
			set, err := tile.DecodeSet(bytes.NewReader(test.data))
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("DecodeSet error = %v, want %q", err, test.want)
			}
			if set.Image() != nil {
				t.Fatal("DecodeSet returned a partial set")
			}
		})
	}
	if _, err := tile.EncodeSet(image.NewNRGBA(image.Rect(0, 0, 32, 16))); err == nil {
		t.Fatal("EncodeSet accepted a single tile")
	}
}

func TestVariant(t *testing.T) {
	var set tile.Set
	if got := set.Variant(0); !got.Empty() {
		t.Fatalf("zero set variant = %v", got)
	}
	data, err := tile.EncodeSet(image.NewNRGBA(image.Rect(0, 0, 128, 64)))
	if err != nil {
		t.Fatal(err)
	}
	set, err = tile.DecodeSet(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	for mask, want := range map[uint8]image.Rectangle{
		0:  image.Rect(0, 0, 32, 16),
		3:  image.Rect(96, 0, 128, 16),
		6:  image.Rect(64, 16, 96, 32),
		15: image.Rect(96, 48, 128, 64),
	} {
		if got := set.Variant(mask); got != want {
			t.Errorf("Variant(%d) = %v, want %v", mask, got, want)
		}
	}
	if got := set.Variant(16); got != (image.Rectangle{}) {
		t.Errorf("Variant(16) = %v, want zero", got)
	}
}

func TestMask(t *testing.T) {
	board := []string{
		"##..#",
		"##...",
		"..#..",
		".....",
		"#.###",
	}
	ground := func(x, y int) bool {
		return y >= 0 && y < len(board) && x >= 0 && x < len(board[y]) && board[y][x] == '#'
	}
	called := 0
	for _, test := range []struct {
		name string
		x, y int
		want uint8
	}{
		{"corner top left", 0, 0, 2 | 4},
		{"edge", 1, 0, 4 | 8},
		{"corner bottom right", 1, 1, 1 | 8},
		{"pillar", 2, 2, 0},
		{"island top right", 4, 0, 0},
		{"island bottom left", 0, 4, 0},
		{"row end", 4, 4, 8},
		{"row middle", 3, 4, 2 | 8},
		{"open ground", 3, 3, 4},
	} {
		got := tile.Mask(func(x, y int) bool { called++; return ground(x, y) }, test.x, test.y)
		if got != test.want {
			t.Errorf("%s: Mask = %d, want %d", test.name, got, test.want)
		}
	}
	if called != 4*9 {
		t.Fatalf("ground called %d times, want 4 per cell", called)
	}
	if got := tile.Mask(func(x, y int) bool { return true }, 0, 0); got != 15 {
		t.Fatalf("interior mask = %d, want 15", got)
	}
}

func TestMaskEveryValue(t *testing.T) {
	// Each mask gets a 3 × 3 block with a one-cell gap, so no block touches another.
	ground := func(x, y int) bool {
		block, bx, by := x/4, x%4-1, y-1
		if x < 0 || block > 15 || y < 0 || bx < 0 || by < 0 || bx > 2 || by > 2 {
			return false
		}
		switch [2]int{bx, by} {
		case [2]int{1, 0}:
			return block&1 != 0
		case [2]int{2, 1}:
			return block&2 != 0
		case [2]int{1, 2}:
			return block&4 != 0
		case [2]int{0, 1}:
			return block&8 != 0
		}
		return false
	}
	for m := range 16 {
		if got := tile.Mask(ground, 4*m+2, 2); int(got) != m {
			t.Errorf("Mask for block %d = %d", m, got)
		}
	}
}

func toNRGBA(source image.Image) *image.NRGBA {
	out := image.NewNRGBA(source.Bounds())
	for y := range out.Rect.Dy() {
		for x := range out.Rect.Dx() {
			out.Set(x, y, source.At(x, y))
		}
	}
	return out
}
