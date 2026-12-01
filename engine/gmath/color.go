package gmath

import (
	"image/color"
	"math"
)

// LerpColor returns the color t of the way from a to b, with t limited to [0, 1]. It blends in
// premultiplied alpha, so a transparent color contributes none of its color and the blend has
// no dark fringe. It blends the sRGB values, which is what an editor's gradient does, and not
// the light they stand for.
func LerpColor(a, b color.NRGBA, t float64) color.NRGBA {
	t = Clamp(t, 0, 1)
	pa, pb := premultiply(a), premultiply(b)
	alpha := Lerp(pa[3], pb[3], t)
	if alpha <= 0 {
		return color.NRGBA{}
	}
	var out [3]float64
	for i := range out {
		out[i] = Lerp(pa[i], pb[i], t) / alpha * 255
	}
	return color.NRGBA{R: to8(out[0]), G: to8(out[1]), B: to8(out[2]), A: to8(alpha * 255)}
}

// premultiply returns the channels as fractions in [0, 1], with the color already multiplied
// by alpha, and alpha last.
func premultiply(c color.NRGBA) [4]float64 {
	a := float64(c.A) / 255
	return [4]float64{float64(c.R) / 255 * a, float64(c.G) / 255 * a, float64(c.B) / 255 * a, a}
}

func to8(
	v float64,
) uint8 {
	return uint8(math.Round(Clamp(v, 0, 255)))
} // #nosec G115 -- clamped to a byte.

// ToHSV returns the hue in degrees in [0, 360), and the saturation and value in [0, 1]. A gray
// has a hue of 0.
func ToHSV(c color.NRGBA) (h, s, v float64) {
	r, g, b := float64(c.R)/255, float64(c.G)/255, float64(c.B)/255
	hi, lo := math.Max(r, math.Max(g, b)), math.Min(r, math.Min(g, b))
	v, delta := hi, hi-lo
	if hi > 0 {
		s = delta / hi
	}
	switch {
	case delta == 0:
		return 0, s, v
	case hi == r:
		h = math.Mod((g-b)/delta, 6)
	case hi == g:
		h = (b-r)/delta + 2
	default:
		h = (r-g)/delta + 4
	}
	return Wrap(h*60, 0, 360), s, v
}

// FromHSV returns the color with a hue in degrees, which wraps around the circle, a saturation
// and a value in [0, 1], which are clamped, and an alpha.
func FromHSV(h, s, v float64, alpha uint8) color.NRGBA {
	h = Wrap(h, 0, 360) / 60
	s, v = Clamp(s, 0, 1), Clamp(v, 0, 1)
	chroma := v * s
	x := chroma * (1 - math.Abs(math.Mod(h, 2)-1))
	var r, g, b float64
	switch int(h) {
	case 0:
		r, g, b = chroma, x, 0
	case 1:
		r, g, b = x, chroma, 0
	case 2:
		r, g, b = 0, chroma, x
	case 3:
		r, g, b = 0, x, chroma
	case 4:
		r, g, b = x, 0, chroma
	default:
		r, g, b = chroma, 0, x
	}
	m := v - chroma
	return color.NRGBA{R: to8((r + m) * 255), G: to8((g + m) * 255), B: to8((b + m) * 255), A: alpha}
}
