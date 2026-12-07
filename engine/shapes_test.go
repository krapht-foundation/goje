package engine_test

import (
	"image"
	"image/color"
	"math"
	"testing"

	"github.com/krapht-foundation/goje/engine"
)

type strip struct{ x, y, w, h float64 }

// stripRecorder keeps every Rect that a canvas receives.
type stripRecorder struct {
	engine.CanvasDefaults
	strips []strip
	other  int
}

func (r *stripRecorder) Clear(color.NRGBA) { r.other++ }
func (r *stripRecorder) Rect(x, y, w, h float32, _ color.NRGBA) {
	r.strips = append(r.strips, strip{float64(x), float64(y), float64(w), float64(h)})
}
func (r *stripRecorder) Line(_, _, _, _, _ float32, _ color.NRGBA)   { r.other++ }
func (r *stripRecorder) Image(_ image.Rectangle, _, _, _, _ float32) { r.other++ }
func (r *stripRecorder) ImageTinted(_ image.Rectangle, _, _, _, _ float32, _ color.NRGBA) {
	r.other++
}

func (s strip) covers(x, y float64) bool {
	return x >= s.x && x <= s.x+s.w && y >= s.y && y <= s.y+s.h
}

func record(cx, cy, r float32) *stripRecorder {
	rec := &stripRecorder{}
	engine.FillCircle(rec, cx, cy, r, color.NRGBA{R: 255, A: 255})
	return rec
}

func TestFillCircleStripsHaveNoGapAndStayWithinHalfAPixel(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ cx, cy, r float32 }{
		{50, 50, 10},
		{50.5, 50.5, 10},
		{20.25, 33.75, 3.5},
		{7, 9, 0.75},
		{100, 100, 1},
		{10.5, 10, 2},
		{-5.3, 4.1, 6.2},
		{300.125, 200.5, 48.4},
	} {
		rec := record(c.cx, c.cy, c.r)
		if len(rec.strips) == 0 || rec.other != 0 {
			t.Fatalf("%v: %d strips and %d other calls", c, len(rec.strips), rec.other)
		}
		cx, cy, r := float64(c.cx), float64(c.cy), float64(c.r)
		for i, s := range rec.strips {
			if s.h != 1 || s.y != math.Round(s.y) {
				t.Fatalf("%v: strip %d is not one pixel row: %+v", c, i, s)
			}
			if i > 0 && s.y != rec.strips[i-1].y+1 {
				t.Fatalf("%v: rows %d and %d leave a gap or overlap", c, i-1, i)
			}
			if mid := s.x + s.w/2; math.Abs(mid-cx) > 1e-4 {
				t.Fatalf("%v: strip %d is centered at %v, not %v", c, i, mid, cx)
			}
			// The farthest corners of a strip are within r+½ of the center.
			for _, corner := range [][2]float64{{s.x, s.y}, {s.x + s.w, s.y}, {s.x, s.y + 1}, {s.x + s.w, s.y + 1}} {
				if d := math.Hypot(corner[0]-cx, corner[1]-cy); d > r+0.5+1e-4 {
					t.Fatalf(
						"%v: a corner of strip %d is %.4f from the center, want at most %.4f",
						c,
						i,
						d,
						r+0.5,
					)
				}
			}
		}
		// Every point of the disc of radius r−½ is covered, and with this the disc has no hole.
		for y := cy - r; y <= cy+r; y += 0.07 {
			for x := cx - r; x <= cx+r; x += 0.07 {
				if math.Hypot(x-cx, y-cy) > r-0.5-1e-3 {
					continue
				}
				covered := false
				for _, s := range rec.strips {
					if s.covers(x, y) {
						covered = true
						break
					}
				}
				if !covered {
					t.Fatalf(
						"%v: the point (%.2f, %.2f) at %.3f from the center is not covered",
						c,
						x,
						y,
						math.Hypot(x-cx, y-cy),
					)
				}
			}
		}
		// A pixel is lit exactly when its center is inside the disc.
		for py := math.Floor(cy - r - 2); py < cy+r+2; py++ {
			for px := math.Floor(cx - r - 2); px < cx+r+2; px++ {
				d := math.Hypot(px+0.5-cx, py+0.5-cy)
				if math.Abs(d-r) < 1e-3 {
					continue
				}
				lit := false
				for _, s := range rec.strips {
					lit = lit || s.covers(px+0.5, py+0.5)
				}
				if lit != (d < r) {
					t.Fatalf("%v: pixel (%v, %v) at %.4f from the center has lit = %v", c, px, py, d, lit)
				}
			}
		}
	}
}

func TestFillCircleIsSymmetricTopToBottomForAHalfPixelCenter(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ cx, cy, r float32 }{{40, 40, 9}, {40.5, 12.5, 7.25}, {3, 8.5, 4}} {
		rec := record(c.cx, c.cy, c.r)
		n := len(rec.strips)
		for i := range n / 2 {
			top, bottom := rec.strips[i], rec.strips[n-1-i]
			if math.Abs(top.w-bottom.w) > 1e-4 || math.Abs(top.x-bottom.x) > 1e-4 ||
				math.Abs((top.y+1)-(2*float64(c.cy)-bottom.y)) > 1e-9 {
				t.Fatalf("%v: strips %d and %d are not mirrors: %+v %+v", c, i, n-1-i, top, bottom)
			}
		}
	}
}

func TestFillCircleDrawsNothingForNoDisc(t *testing.T) {
	t.Parallel()
	nan, inf := float32(math.NaN()), float32(math.Inf(1))
	for _, c := range []struct{ cx, cy, r float32 }{
		{10, 10, 0},
		{10, 10, -3},
		{10, 10, nan},
		{nan, 10, 5},
		{10, nan, 5},
		{inf, 10, 5},
		{10, -inf, 5},
		{10, 10, inf},
		{10, 10, 0.3}, // A disc under half a pixel holds no pixel center.
	} {
		if rec := record(c.cx, c.cy, c.r); len(rec.strips) != 0 {
			t.Errorf("%v drew %d strips", c, len(rec.strips))
		}
	}
}
