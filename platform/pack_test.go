package platform

import (
	"image"
	"image/color"
	"testing"
)

// gap mirrors the transparent rows internal/atlas leaves between packed images.
const gap = 2

func solid(r image.Rectangle, c color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(r)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}

func TestPackStacksImagesWithATransparentGap(t *testing.T) {
	t.Parallel()
	red, blue := color.NRGBA{R: 255, A: 255}, color.NRGBA{B: 255, A: 255}
	// The second image's bounds do not start at the origin.
	atlas, at := Pack(solid(image.Rect(0, 0, 4, 3), red), solid(image.Rect(10, 20, 17, 22), blue))
	if want := []image.Point{{0, 0}, {0, 3 + gap}}; at[0] != want[0] || at[1] != want[1] {
		t.Fatalf("offsets %v, want %v", at, want)
	}
	if got, want := atlas.Bounds(), image.Rect(0, 0, 7, 3+gap+2); got != want {
		t.Fatalf("size %v, want %v", got, want)
	}
	for y := range atlas.Bounds().Dy() {
		for x := range atlas.Bounds().Dx() {
			var want color.NRGBA
			switch {
			case x < 4 && y < 3:
				want = red
			case x < 7 && y >= at[1].Y:
				want = blue
			}
			if got := atlas.NRGBAAt(x, y); got != want {
				t.Fatalf("pixel (%d, %d) is %v, want %v", x, y, got, want)
			}
		}
	}
}

func TestPackOfNothingIsEmpty(t *testing.T) {
	t.Parallel()
	atlas, at := Pack()
	if len(at) != 0 || !atlas.Bounds().Empty() {
		t.Fatalf("got %v and %d offsets", atlas.Bounds(), len(at))
	}
}
