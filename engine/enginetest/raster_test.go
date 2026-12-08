package enginetest_test

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"testing"

	"github.com/krapht-foundation/goje/engine"
	"github.com/krapht-foundation/goje/engine/enginetest"
	"github.com/krapht-foundation/goje/engine/gmath"
	"github.com/krapht-foundation/goje/font"
)

var (
	red   = color.NRGBA{R: 255, A: 255}
	green = color.NRGBA{G: 255, A: 255}
	blue  = color.NRGBA{B: 255, A: 255}
	white = color.NRGBA{R: 255, G: 255, B: 255, A: 255}
	black = color.NRGBA{A: 255}
)

var _ engine.Canvas = (*enginetest.Raster)(nil)

func at(r *enginetest.Raster, x, y int) color.NRGBA { return r.Picture().NRGBAAt(x, y) }

// atlas is a 2 by 2 image: red and green on the top row, blue and transparent below.
func atlas() *image.NRGBA {
	a := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	a.SetNRGBA(0, 0, red)
	a.SetNRGBA(1, 0, green)
	a.SetNRGBA(0, 1, blue)
	return a
}

func TestRasterRectCoversPixelsByTheirCenters(t *testing.T) {
	r := enginetest.NewRaster(nil, 4, 4, 1)
	r.Clear(black)
	r.Rect(1, 1, 2, 2, red)
	r.Rect(0, 3.4, 1, 1, green) // Pixel (0, 3) has its center at 3.5, inside.
	r.Rect(3, 0.6, 1, 1, blue)  // Pixel (3, 0) has its center at 0.5, outside.
	for y := range 4 {
		for x := range 4 {
			want := black
			switch {
			case x >= 1 && x <= 2 && y >= 1 && y <= 2:
				want = red
			case x == 0 && y == 3:
				want = green
			case x == 3 && y == 1:
				want = blue
			}
			if got := at(r, x, y); got != want {
				t.Errorf("pixel (%d, %d) is %v, want %v", x, y, got, want)
			}
		}
	}
}

func TestRasterIncludesLeftAndTopEdgesAndNotRightOrBottom(t *testing.T) {
	r := enginetest.NewRaster(nil, 4, 4, 1)
	r.Rect(0.5, 0.5, 2, 2, red) // Edges on the centers of pixels 0 and 2.
	for y := range 4 {
		for x := range 4 {
			if lit := at(r, x, y) == red; lit != (x < 2 && y < 2) {
				t.Errorf("pixel (%d, %d) lit: %v", x, y, lit)
			}
		}
	}
}

func TestRasterImageIsNearestNeighbourMirroredAndTinted(t *testing.T) {
	r := enginetest.NewRaster(atlas(), 8, 4, 1)
	r.Clear(black)
	r.Image(image.Rect(0, 0, 2, 2), 0, 0, 4, 4) // Each texel becomes 2 by 2 pixels.
	r.Push(gmath.Scale(-1, 1).Then(gmath.Translate(8, 0)))
	r.Image(image.Rect(0, 0, 2, 2), 0, 0, 4, 4) // Mirrored: its left side is on the right.
	r.Pop()
	want := map[[2]int]color.NRGBA{
		{0, 0}: red, {1, 1}: red, {2, 0}: green, {3, 1}: green, {0, 2}: blue, {1, 3}: blue,
		{2, 2}: black, {3, 3}: black, // The transparent texel shows the background.
		{5, 0}: green, {4, 3}: black, {6, 0}: red, {7, 1}: red, {7, 2}: blue,
	}
	for p, c := range want {
		if got := at(r, p[0], p[1]); got != c {
			t.Errorf("pixel %v is %v, want %v", p, got, c)
		}
	}
	r.Reset()
	r.Clear(white)
	r.ImageTinted(image.Rect(0, 0, 1, 1), 0, 0, 1, 1, color.NRGBA{R: 128, G: 255, B: 255, A: 255})
	if got := at(r, 0, 0); got != (color.NRGBA{R: 128, A: 255}) {
		t.Errorf("tinted red over white is %v", got)
	}
}

func TestRasterBlendsTranslucentColorOverTheBackground(t *testing.T) {
	r := enginetest.NewRaster(nil, 1, 1, 1)
	r.Clear(black)
	r.Rect(0, 0, 1, 1, color.NRGBA{R: 200, A: 128})
	if got := at(r, 0, 0); got != (color.NRGBA{R: 100, A: 255}) {
		t.Errorf("got %v, want half of 200 red over black", got)
	}
	r.Reset() // With no Clear the background is transparent, and a quad shows through it as it is.
	r.Rect(0, 0, 1, 1, color.NRGBA{R: 200, A: 128})
	if got := at(r, 0, 0); got != (color.NRGBA{R: 200, A: 128}) {
		t.Errorf("over nothing: got %v", got)
	}
}

func TestRasterLayersPaintLowestFirstAndCallsInOrder(t *testing.T) {
	r := enginetest.NewRaster(nil, 1, 1, 1)
	r.Layer(5)
	r.Rect(0, 0, 1, 1, red)
	r.Layer(2)
	r.Rect(0, 0, 1, 1, green)
	r.Rect(0, 0, 1, 1, blue) // Same layer, later call: over the green.
	if got := at(r, 0, 0); got != red {
		t.Fatalf("layer 5 drawn first is %v, want it on top", got)
	}
	r.Reset()
	r.Layer(99) // Limited to 31.
	r.Rect(0, 0, 1, 1, green)
	r.Layer(31)
	r.Rect(0, 0, 1, 1, blue)
	r.Layer(-4) // Limited to 0.
	r.Rect(0, 0, 1, 1, red)
	if got := at(r, 0, 0); got != blue {
		t.Fatalf("got %v, want the later call of layer 31", got)
	}
}

func TestRasterTransformsComposeAndBadOnesAreIgnored(t *testing.T) {
	r := enginetest.NewRaster(nil, 8, 8, 1)
	r.Push(gmath.Translate(4, 0))
	r.Push(gmath.Scale(2, 2)) // The inner transform applies first.
	r.Rect(0, 0, 1, 1, red)   // Covers x 4..5, y 0..1.
	r.Pop()
	r.Push(gmath.Affine{XX: math.NaN(), YY: 1}) // Ignored, and its Pop still counts.
	r.Rect(0, 4, 1, 1, green)                   // Moved only by the translation: x 4, y 4.
	r.Pop()
	r.Rect(0, 6, 1, 1, blue) // The translation is still there: x 4, y 6.
	r.Pop()
	r.Pop() // With no group open, ignored.
	r.Rect(0, 7, 1, 1, blue)
	for p, c := range map[[2]int]color.NRGBA{
		{4, 0}: red, {5, 1}: red, {6, 0}: {}, {4, 4}: green, {4, 6}: blue, {0, 7}: blue, {4, 7}: {},
	} {
		if got := at(r, p[0], p[1]); got != c {
			t.Errorf("pixel %v is %v, want %v", p, got, c)
		}
	}
	// A deeper Push than 64 is ignored and its Pop is too, so the Pops pair up: after 65 pushes
	// and one pop the transform is that of 64 pushes.
	r = enginetest.NewRaster(nil, 40, 1, 1)
	for range 65 {
		r.Push(gmath.Translate(0.5, 0))
	}
	r.Pop()
	r.Rect(
		0,
		0,
		1,
		1,
		red,
	) // At x = 32 through 33: pixel 32, and not pixel 31, whose center is on 31.5.
	if at(r, 32, 0) != red || at(r, 31, 0) == red {
		t.Error("a Push beyond the depth limit was counted by its Pop")
	}
	r.Reset()
	for range 70 {
		r.Push(gmath.Translate(1, 0))
	}
	for range 70 {
		r.Pop()
	}
	r.Rect(0, 0, 1, 1, red)
	if got := at(r, 0, 0); got != red {
		t.Errorf("after 70 pushes and pops the transform is not the identity: pixel is %v", got)
	}
}

func TestRasterLineIsAFlatEndedStrokeThatFollowsTheTransform(t *testing.T) {
	r := enginetest.NewRaster(nil, 8, 8, 1)
	r.Line(1, 4, 7, 4, 2, red) // Rows 3 and 4, columns 1 through 6.
	r.Line(3, 3, 3, 3, 4, green)
	lit := 0
	for y := range 8 {
		for x := range 8 {
			if (at(r, x, y) != color.NRGBA{}) {
				lit++
				if x < 1 || x > 6 || y < 3 || y > 4 || at(r, x, y) != red {
					t.Errorf("pixel (%d, %d) is %v", x, y, at(r, x, y))
				}
			}
		}
	}
	if lit != 12 {
		t.Errorf("%d pixels lit, want 12 (and the zero-length line draws nothing)", lit)
	}
	r.Reset()
	r.Push(gmath.Scale(2, 2)) // A width follows the transform.
	r.Line(0, 1, 3, 1, 1, red)
	if at(r, 5, 1) != red || at(r, 5, 2) != red || at(r, 5, 3) != (color.NRGBA{}) {
		t.Error("a scaled line is not 2 pixels wide")
	}
	r.Reset() // A diagonal covers its midpoint and not a far corner.
	r.Line(0, 0, 8, 8, 2, red)
	if at(r, 4, 4) != red || at(r, 7, 0) != (color.NRGBA{}) {
		t.Error("a diagonal line is not along its segment")
	}
}

func TestRasterScalesThePicture(t *testing.T) {
	r := enginetest.NewRaster(atlas(), 2, 2, 3)
	r.Image(image.Rect(0, 0, 2, 2), 0, 0, 2, 2)
	p := r.Picture()
	if p.Bounds() != image.Rect(0, 0, 6, 6) {
		t.Fatalf("picture is %v", p.Bounds())
	}
	if p.NRGBAAt(2, 2) != red || p.NRGBAAt(3, 2) != green || p.NRGBAAt(2, 3) != blue {
		t.Error("a logical pixel is not a block of 3 by 3")
	}
}

func TestRasterDrawsNothingFromAMissingImage(t *testing.T) {
	for name, r := range map[string]*enginetest.Raster{
		"no atlas": enginetest.NewRaster(nil, 2, 2, 1),
		"outside":  enginetest.NewRaster(atlas(), 2, 2, 1),
	} {
		r.Image(image.Rect(0, 0, 3, 3), 0, 0, 2, 2)
		r.Image(image.Rect(1, 1, 1, 1), 0, 0, 2, 2)
		r.Image(image.Rect(0, 0, 1, 1), 0, 0, 0, 2)
		if (r.Picture().NRGBAAt(0, 0) != color.NRGBA{}) {
			t.Errorf("%s: something was drawn", name)
		}
	}
}

func TestRasterDrawsTextThroughTheFont(t *testing.T) {
	face := font.Builtin()
	sheet := image.NewNRGBA(face.Image().Bounds()) // The face starts at the atlas origin.
	draw.Draw(sheet, sheet.Rect, face.Image(), face.Image().Bounds().Min, draw.Src)
	width, height := face.Measure("Goje", 2)
	r := enginetest.NewRaster(sheet, width+8, height+8, 1)
	r.Clear(black)
	face.Draw(r, "Goje", 4, 4, 2, white)
	lit, outside := 0, 0
	b := r.Picture().Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if at(r, x, y) == white {
				lit++
				if x < 4 || x >= 4+width || y < 4 || y >= 4+height {
					outside++
				}
			} else if at(r, x, y) != black {
				t.Fatalf("pixel (%d, %d) is %v: a glyph of one color gave another", x, y, at(r, x, y))
			}
		}
	}
	if lit < 20 || outside != 0 {
		t.Errorf("%d pixels lit, %d outside the measured text box", lit, outside)
	}
}

func TestRasterWritesAPNGThatDecodesToThePicture(t *testing.T) {
	r := enginetest.NewRaster(atlas(), 2, 2, 2)
	r.Clear(white)
	r.Image(image.Rect(0, 0, 2, 2), 0, 0, 2, 2)
	var buf bytes.Buffer
	if err := r.WritePNG(&buf); err != nil {
		t.Fatal(err)
	}
	got, err := png.Decode(&buf)
	if err != nil {
		t.Fatal(err)
	}
	want := r.Picture()
	for y := range 4 {
		for x := range 4 {
			if color.NRGBAModel.Convert(got.At(x, y)) != want.At(x, y) {
				t.Fatalf("pixel (%d, %d): %v, want %v", x, y, got.At(x, y), want.At(x, y))
			}
		}
	}
}

func TestRasterRendersASceneFromARuntime(t *testing.T) {
	r := enginetest.NewRaster(nil, 2, 1, 1)
	rt, err := engine.Start(func() engine.Scene { return &drawScene{} })
	if err != nil {
		t.Fatal(err)
	}
	if err := rt.Draw(r); err != nil {
		t.Fatal(err)
	}
	if at(r, 0, 0) != green || at(r, 1, 0) != red {
		t.Errorf("scene drawn as %v %v", at(r, 0, 0), at(r, 1, 0))
	}
}

type drawScene struct{}

func (*drawScene) Enter() error                                  { return nil }
func (*drawScene) Exit()                                         {}
func (*drawScene) Update(engine.Tick) (engine.Transition, error) { return engine.Transition{}, nil }
func (*drawScene) Draw(c engine.Canvas) {
	c.Clear(green)
	c.Rect(1, 0, 1, 1, red)
}
