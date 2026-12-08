package gfx

import (
	"image"
	"image/color"
	"math/big"
	"testing"

	"github.com/krapht-foundation/goje/engine"
	"github.com/krapht-foundation/goje/engine/gmath"
)

// call is one forwarded canvas call.
type call struct {
	name string
	src  image.Rectangle
	tint color.NRGBA
}

type recorder struct {
	engine.CanvasDefaults
	calls []call
	alpha float64
}

func (r *recorder) Clear(c color.NRGBA) { r.calls = append(r.calls, call{name: "Clear", tint: c}) }

func (r *recorder) Rect(_, _, _, _ float32, c color.NRGBA) {
	r.calls = append(r.calls, call{name: "Rect", tint: c})
}

func (r *recorder) Line(_, _, _, _, _ float32, c color.NRGBA) {
	r.calls = append(r.calls, call{name: "Line", tint: c})
}

func (r *recorder) Image(s image.Rectangle, _, _, _, _ float32) {
	r.calls = append(r.calls, call{name: "Image", src: s})
}

func (r *recorder) ImageTinted(s image.Rectangle, _, _, _, _ float32, c color.NRGBA) {
	r.calls = append(r.calls, call{name: "ImageTinted", src: s, tint: c})
}
func (r *recorder) Push(gmath.Affine) { r.calls = append(r.calls, call{name: "Push"}) }
func (r *recorder) Pop()              { r.calls = append(r.calls, call{name: "Pop"}) }
func (r *recorder) Layer(int)         { r.calls = append(r.calls, call{name: "Layer"}) }
func (r *recorder) Alpha() float64    { return r.alpha }

var src = image.Rect(0, 0, 8, 8)

func TestOpaqueWhiteIsAPlainImage(t *testing.T) {
	var r recorder
	var p Painter
	p.Begin(&r)
	p.Image(src, 0, 0, 8, 8)
	odd := color.NRGBA{R: 10, G: 20, B: 30, A: 40}
	p.ImageTinted(src, 0, 0, 8, 8, odd)
	if r.calls[0].name != "Image" || r.calls[1] != (call{"ImageTinted", src, odd}) || p.Calls != 2 {
		t.Fatalf("calls = %+v, counted %d", r.calls, p.Calls)
	}
}

func TestTintMultipliesImagesAndNotShapes(t *testing.T) {
	var r recorder
	var p Painter
	p.Begin(&r)
	p.Tint = color.NRGBA{R: 128, G: 64, B: 255, A: 200}
	p.Image(src, 0, 0, 8, 8)
	p.ImageTinted(src, 0, 0, 8, 8, color.NRGBA{R: 255, G: 255, B: 100, A: 100})
	shape := color.NRGBA{R: 9, G: 9, B: 9, A: 9}
	p.Rect(0, 0, 1, 1, shape)
	p.Line(0, 0, 1, 1, 1, shape)
	p.Clear(shape)
	want := []call{
		{"ImageTinted", src, color.NRGBA{R: 128, G: 64, B: 255, A: 200}},
		{"ImageTinted", src, color.NRGBA{R: 128, G: 64, B: 100, A: 78}}, // 100*200/255 is 78.4.
		{"Rect", image.Rectangle{}, shape},
		{"Line", image.Rectangle{}, shape},
		{"Clear", image.Rectangle{}, shape},
	}
	if len(r.calls) != len(want) || p.Calls != 5 {
		t.Fatalf("calls = %+v, counted %d", r.calls, p.Calls)
	}
	for i := range want {
		if r.calls[i] != want[i] {
			t.Errorf("call %d = %+v, want %+v", i, r.calls[i], want[i])
		}
	}
}

// TestMultiplyIsTheRoundedProduct checks all 65,536 pairs of channels against a big rational.
func TestMultiplyIsTheRoundedProduct(t *testing.T) {
	for x := range 256 {
		for y := range 256 {
			got := multiply(color.NRGBA{R: uint8(x)}, color.NRGBA{R: uint8(y)}).R
			prod := big.NewRat(int64(x*y), 255)
			prod.Add(prod, big.NewRat(1, 2))
			want := new(big.Int).Div(prod.Num(), prod.Denom()).Int64()
			if int64(got) != want {
				t.Fatalf("%d*%d/255 = %d, want %d", x, y, got, want)
			}
		}
		if multiply(color.NRGBA{R: uint8(x)}, white).R != uint8(x) ||
			multiply(white, color.NRGBA{R: uint8(x)}).R != uint8(x) {
			t.Fatalf("white is not the identity for %d", x)
		}
	}
}

func TestLitDrawsWithoutTintAndRestoresIt(t *testing.T) {
	var r recorder
	var p Painter
	p.Begin(&r)
	dim := color.NRGBA{R: 100, G: 100, B: 100, A: 255}
	p.Tint = dim
	p.Lit(func() { p.Image(src, 0, 0, 1, 1) })
	p.Image(src, 0, 0, 1, 1)
	if r.calls[0].name != "Image" || r.calls[1] != (call{"ImageTinted", src, dim}) || p.Tint != dim {
		t.Fatalf("calls = %+v, tint %+v", r.calls, p.Tint)
	}
}

func TestBeginStartsAFrameAndPassesTheRestThrough(t *testing.T) {
	r := recorder{alpha: 0.25}
	var p Painter
	p.Begin(&r)
	p.Tint = color.NRGBA{R: 1}
	p.Calls = 9
	p.Begin(&r)
	if p.Tint != white || p.Calls != 0 {
		t.Fatalf("Begin left tint %+v and %d calls", p.Tint, p.Calls)
	}
	p.Push(gmath.Identity)
	p.Layer(3)
	p.Pop()
	if p.Alpha() != 0.25 || p.Calls != 0 || len(r.calls) != 3 {
		t.Fatalf("pass-through: alpha %v, %d counted, %+v", p.Alpha(), p.Calls, r.calls)
	}
}

func TestPaintingDoesNotAllocate(t *testing.T) {
	r := &recorder{}
	var p Painter
	r.calls = make([]call, 0, 1024)
	if n := testing.AllocsPerRun(100, func() {
		r.calls = r.calls[:0]
		p.Begin(r)
		p.Tint = color.NRGBA{R: 100, G: 120, B: 200, A: 255}
		p.Image(src, 0, 0, 1, 1)
		p.ImageTinted(src, 0, 0, 1, 1, color.NRGBA{R: 1})
	}); n != 0 {
		t.Fatalf("%v allocations", n)
	}
}

func BenchmarkTintedImage(b *testing.B) {
	r := &recorder{calls: make([]call, 0, 1)}
	var p Painter
	p.Begin(r)
	p.Tint = color.NRGBA{R: 100, G: 120, B: 200, A: 255}
	b.ReportAllocs()
	for range b.N {
		r.calls = r.calls[:0]
		p.ImageTinted(src, 0, 0, 1, 1, color.NRGBA{R: 200, G: 200, B: 200, A: 255})
	}
}
