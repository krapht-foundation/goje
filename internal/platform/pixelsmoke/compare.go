package main

import (
	"fmt"
	"image"
)

// The tolerance of a comparison, which exists because a GPU and the reference renderer disagree in
// two ways that are not bugs of either.
//
//   - Blending: a GPU blends in floating point and rounds the result to 8 bits, and the reference
//     rounds once per channel too, but the two may round a half differently, and a premultiplied
//     tint of 8 bits loses one more step. A channel may therefore differ by blendSlack.
//   - Coverage: a quad covers a pixel when its center is inside, and a GPU decides that in
//     fixed-point from float32 vertices and interpolates texture coordinates with limited
//     precision, so a pixel whose center is within a few hundredths of a pixel of a quad's edge or
//     of a texel boundary may go either way. Such a pixel is on an edge of the picture, and where
//
// translucent quads overlap its color may be a mix that no neighbor has. A pixel that differs is
// therefore accepted when a neighbor in its 3 by 3 block of the reference differs from it, which
//
//	is what makes it an edge pixel. At most maxEdgeFraction of the edge pixels may be accepted
//	this way, so that a picture shifted by a pixel, mirrored, or drawn with the wrong rule fails.
//	A picture whose edges sit on ties by design, such as a backdrop with a texel boundary on a
//	pixel center, would use up that allowance on a single column, so the test of the margin keeps
//	such pictures out.
const (
	blendSlack      = 1
	maxEdgeFraction = 0.05
)

// Result is what a comparison found. A pixel is Exact when every channel is within blendSlack of
// the reference, Edge when it is not but is accepted as a coverage disagreement, and Bad
// otherwise.
type Result struct {
	Exact, Edge, Bad int
	OnEdges          int // The reference's pixels with a differing neighbor.
	FirstBad         image.Point
	Worst            int // The largest channel difference among the exact pixels.
}

// Pass reports whether the picture matches the reference.
func (r Result) Pass() bool {
	return r.Bad == 0 && float64(r.Edge) <= maxEdgeFraction*float64(max(r.OnEdges, 1))
}

func (r Result) String() string {
	return fmt.Sprintf(
		"%d exact (largest channel difference %d), %d edge of %d edge pixels, %d bad, first bad at %v",
		r.Exact,
		r.Worst,
		r.Edge,
		r.OnEdges,
		r.Bad,
		r.FirstBad,
	)
}

func within(a, b []uint8) (ok bool, diff int) {
	for i := range 3 {
		d := int(a[i]) - int(b[i])
		diff = max(diff, d, -d)
	}
	return diff <= blendSlack, diff
}

// Compare checks got against want, which have the same size.
func Compare(got, want *image.NRGBA) Result {
	var r Result
	if got.Rect != want.Rect {
		return Result{Bad: 1, FirstBad: got.Rect.Max}
	}
	b := want.Rect
	px := func(img *image.NRGBA, x, y int) []uint8 { i := img.PixOffset(x, y); return img.Pix[i : i+4 : i+4] }
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			ref, have := px(want, x, y), px(got, x, y)
			onEdge := false
			for dy := -1; dy <= 1; dy++ {
				for dx := -1; dx <= 1; dx++ {
					if p := image.Pt(x+dx, y+dy); p.In(b) {
						n := px(want, p.X, p.Y)
						if same, _ := within(n, ref); !same {
							onEdge = true
						}
					}
				}
			}
			if onEdge {
				r.OnEdges++
			}
			if ok, diff := within(have, ref); ok {
				r.Exact++
				r.Worst = max(r.Worst, diff)
				continue
			}
			if onEdge {
				r.Edge++
				continue
			}
			if r.Bad == 0 {
				r.FirstBad = image.Pt(x, y)
			}
			r.Bad++
		}
	}
	return r
}

// FrameID reads the id strip that every frame carries in its top-left corner, from an image drawn
// at s physical pixels per logical pixel. ok is false when the strip's first cell is not lit,
// which is what a frame that was never drawn looks like.
func FrameID(img *image.NRGBA, s int) (id int, ok bool) {
	lit := func(cell int) bool {
		p := img.NRGBAAt((4*cell+2)*s, 2*s)
		return p.R > 200 && p.G > 200 && p.B > 200
	}
	if !lit(0) {
		return 0, false
	}
	for bit := range idBits {
		if lit(bit + 1) {
			id |= 1 << bit
		}
	}
	return id, true
}
