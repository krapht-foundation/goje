package driver

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"math"
	"testing"
)

func TestFrameImageRegion(t *testing.T) {
	source := image.Rect(4, 2, 12, 6)
	var frame Frame
	frame.Image(source, 7, 9, 16, 12)
	if len(frame.Vertices) != 0 {
		t.Fatal("recorded textured vertices without a launch image")
	}

	frame.imageSize = image.Pt(16, 8)
	for _, invalid := range []image.Rectangle{
		image.Rect(-1, 0, 1, 1), image.Rect(0, 0, 17, 8), image.Rect(0, 0, 16, 9),
		image.Rect(0, 2, 2, 2),
	} {
		frame.Image(invalid, 7, 9, 16, 12)
	}
	if len(frame.Vertices) != 0 {
		t.Fatal("recorded textured vertices for an invalid source region")
	}

	frame.Image(source, 7, 9, 16, 12)
	// A source texel spans 2 logical pixels across and 3 down, so an inset of an eighth of a pixel
	// is 1/16 and 1/24 of a texel. The sheet is 16 by 8 texels.
	const du, dv = 1.0 / 16 / 16, 1.0 / 24 / 8
	want := [][4]float32{
		{7, 9, 0.25 + du, 0.25 + dv},
		{23, 9, 0.75 - du, 0.25 + dv},
		{23, 21, 0.75 - du, 0.75 - dv},
		{7, 9, 0.25 + du, 0.25 + dv},
		{23, 21, 0.75 - du, 0.75 - dv},
		{7, 21, 0.25 + du, 0.75 - dv},
	}
	if len(frame.Vertices) != len(want)*VertexStride {
		t.Fatalf("got %d vertex bytes, want %d", len(frame.Vertices), len(want)*VertexStride)
	}
	for i, expected := range want {
		var got [4]float32
		for j := range got {
			got[j] = math.Float32frombits(binary.LittleEndian.Uint32(frame.Vertices[i*VertexStride+j*4:]))
		}
		for j := range got {
			if math.Abs(float64(got[j]-expected[j])) > 1e-6 {
				t.Errorf("vertex %d = %v, want %v", i, got, expected)
				break
			}
		}
	}
}

// texel is the texel of a one-dimensional sheet that nearest-neighbor sampling reads at u.
func texel(u float32, size int) int { return int(math.Floor(float64(u) * float64(size))) }

// A quad must sample inside its source even where the rasterizer extrapolates it, and must keep
// every pixel of a whole scale on the texel it sampled before the inset.
func TestInsetKeepsSamplesInsideTheSourceAndWholeScalesUnchanged(t *testing.T) {
	const sheet, srcMin, srcSize = 96, 8, 8
	source := image.Rect(srcMin, 0, srcMin+srcSize, 1)
	// extrapolation is how far outside its snapped edge a rasterizer was seen to give a pixel
	// a coordinate, in pixels.
	const extrapolation = 1.0 / 16
	for _, view := range []float64{0.5, 1, 1.25, 2.5, 5.4, 12} {
		for _, logical := range []float32{0.5, 1, 2, 2.5, 7} {
			frame := Frame{imageSize: image.Pt(sheet, 1)}
			frame.SetPixelScale(view)
			size := srcSize * logical
			frame.Image(source, 0, 0, size, 1)
			left := math.Float32frombits(binary.LittleEndian.Uint32(frame.Vertices[8:]))
			right := math.Float32frombits(binary.LittleEndian.Uint32(frame.Vertices[VertexStride+8:]))
			pixels := float64(size) * view
			at := func(pixel float64) float32 { return left + (right-left)*float32(pixel/pixels) }
			if got := texel(at(-extrapolation), sheet); got < srcMin {
				t.Errorf(
					"view %v, scale %v: a pixel %v outside the left edge reads texel %d, left of the source",
					view,
					logical,
					extrapolation,
					got,
				)
			}
			if got := texel(at(pixels+extrapolation), sheet); got >= srcMin+srcSize {
				t.Errorf(
					"view %v, scale %v: a pixel %v outside the right edge reads texel %d, right of the source",
					view,
					logical,
					extrapolation,
					got,
				)
			}
			if pixels != math.Trunc(pixels) {
				continue
			}
			// A quad that covers a whole number of pixels per texel has its pixel centers at least
			// half a pixel from every texel edge. Shrinking leaves centers on edges, where the
			// texel a rasterizer reads was never defined.
			if per := pixels / srcSize; per != math.Trunc(per) || per < 1 {
				continue
			}
			for k := 0.0; k < pixels; k++ {
				want := srcMin + int(math.Floor((k+0.5)/pixels*srcSize))
				if got := texel(at(k+0.5), sheet); got != want {
					t.Errorf(
						"view %v, scale %v: pixel %v reads texel %d, want %d",
						view,
						logical,
						k,
						got,
						want,
					)
				}
			}
		}
	}
}

func TestPixelScaleThatIsNotPositiveCountsAsOne(t *testing.T) {
	var base Frame
	base.imageSize = image.Pt(16, 8)
	base.SetPixelScale(1)
	base.Image(image.Rect(4, 2, 12, 6), 7, 9, 16, 12)
	for _, scale := range []float64{0, -3, math.NaN()} {
		frame := Frame{imageSize: image.Pt(16, 8)}
		frame.SetPixelScale(scale)
		frame.Image(image.Rect(4, 2, 12, 6), 7, 9, 16, 12)
		if !bytes.Equal(frame.Vertices, base.Vertices) {
			t.Errorf("scale %v changed the vertices of scale 1", scale)
		}
	}
}

func TestFrameImageTinted(t *testing.T) {
	frame := Frame{imageSize: image.Pt(16, 8)}
	source := image.Rect(4, 2, 12, 6)
	tint := color.NRGBA{R: 200, G: 100, B: 50, A: 128}
	frame.ImageTinted(source, 7, 9, 16, 12, tint)
	tinted := bytes.Clone(frame.Vertices)
	frame.Vertices = frame.Vertices[:0]
	frame.Image(source, 7, 9, 16, 12)
	if len(tinted) != 6*VertexStride || len(frame.Vertices) != len(tinted) {
		t.Fatalf(
			"got %d tinted and %d plain vertex bytes, want %d",
			len(tinted),
			len(frame.Vertices),
			6*VertexStride,
		)
	}
	for i := range 6 {
		vertex := i * VertexStride
		// Positions and UVs match Image; only the color bytes carry the tint.
		if !bytes.Equal(tinted[vertex:vertex+16], frame.Vertices[vertex:vertex+16]) {
			t.Errorf("vertex %d geometry differs from Image", i)
		}
		if got := [4]byte(tinted[vertex+16 : vertex+20]); got != [4]byte{200, 100, 50, 128} {
			t.Errorf("vertex %d color = %v, want the straight-alpha tint", i, got)
		}
		if got := [4]byte(frame.Vertices[vertex+16 : vertex+20]); got != [4]byte{255, 255, 255, 255} {
			t.Errorf("vertex %d color = %v, want opaque white for Image", i, got)
		}
	}
}
