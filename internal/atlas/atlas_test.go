package atlas

import (
	"image"
	"testing"
)

func TestPackLeavesGapBetweenImages(t *testing.T) {
	a, b := image.NewNRGBA(image.Rect(0, 0, 3, 2)), image.NewNRGBA(image.Rect(5, 5, 7, 8))
	atlas, at := Pack(a, b)
	if want := image.Pt(3, 2+gap+3); atlas.Bounds().Size() != want {
		t.Fatalf("size = %v, want %v", atlas.Bounds().Size(), want)
	}
	if at[0] != image.Pt(0, 0) || at[1] != image.Pt(0, 2+gap) {
		t.Fatalf("offsets = %v", at)
	}
}
