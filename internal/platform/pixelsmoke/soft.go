package main

import (
	"image"
	"image/color"
	"log"
	"math"

	"github.com/krapht-foundation/goje/engine"
	"github.com/krapht-foundation/goje/engine/gmath"
)

// soft is the reference renderer: a software model of what a host draws, at s physical pixels per
// logical pixel. It follows the engine.Canvas contract and nothing more. A physical pixel is
// covered by a quad when its center is inside, the left and top edges included. An image samples
// the texel that contains the center, which is the nearest-neighbor rule, and the tint multiplies
// the texel. The result is blended over what is there as source alpha over, with the destination's
// alpha ignored because the smoke always clears to an opaque color first.
//
// It models only what the scenes draw. Line and Layer panic, so that a scene cannot silently
// compare against a drawing the model skipped.
type soft struct {
	img   *image.NRGBA
	atlas *image.NRGBA
	s     int
	m     gmath.Affine
	stack []gmath.Affine
	// margin is the least distance, in physical pixels, between the center of a pixel that
	// a quad touches and a place where the picture changes by a rule: the quad's edge or a texel
	// boundary. A picture with a small margin depends on how a host rounds a tie. Only a picture
	// with no turn has a meaningful margin, because the distances are measured along the axes.
	margin float64
}

func newSoft(atlas *image.NRGBA, s int) *soft {
	return &soft{
		img: image.NewNRGBA(
			image.Rect(0, 0, width*s, height*s),
		),
		atlas:  atlas,
		s:      s,
		m:      gmath.Affine{XX: 1, YY: 1},
		margin: math.Inf(1),
	}
}

func (c *soft) Clear(tint color.NRGBA) {
	for i := 0; i < len(c.img.Pix); i += 4 {
		c.img.Pix[i], c.img.Pix[i+1], c.img.Pix[i+2], c.img.Pix[i+3] = tint.R, tint.G, tint.B, tint.A
	}
}

func (c *soft) Rect(x, y, w, h float32, tint color.NRGBA) { c.fill(x, y, w, h, nil, tint) }

func (c *soft) Image(src image.Rectangle, x, y, w, h float32) {
	c.fill(x, y, w, h, &src, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
}

func (c *soft) ImageTinted(src image.Rectangle, x, y, w, h float32, tint color.NRGBA) {
	c.fill(x, y, w, h, &src, tint)
}

func (c *soft) Line(
	_, _, _, _, _ float32,
	_ color.NRGBA,
) {
	log.Fatal("pixelsmoke: lines are not modeled")
}

func (c *soft) Layer(int)      { log.Fatal("pixelsmoke: layers are not modeled") }
func (c *soft) Alpha() float64 { return 1 }

func (c *soft) Push(m gmath.Affine) {
	c.stack = append(c.stack, c.m)
	c.m = m.Then(c.m)
}

func (c *soft) Pop() {
	c.m, c.stack = c.stack[len(c.stack)-1], c.stack[:len(c.stack)-1]
}

// fill paints the quad (x, y, w, h) in the current group's space. src is nil for a solid color.
func (c *soft) fill(x, y, w, h float32, src *image.Rectangle, tint color.NRGBA) {
	inv, ok := c.m.Inverse()
	if !ok {
		return
	}
	var lo, hi gmath.Vec2
	for i, corner := range [4]gmath.Vec2{
		{X: float64(x), Y: float64(y)},
		{X: float64(x + w), Y: float64(y)},
		{X: float64(x), Y: float64(y + h)},
		{X: float64(x + w), Y: float64(y + h)},
	} {
		p := c.m.Apply(corner)
		if i == 0 {
			lo, hi = p, p
		}
		lo, hi = gmath.Vec2{X: math.Min(lo.X, p.X), Y: math.Min(lo.Y, p.Y)},
			gmath.Vec2{X: math.Max(hi.X, p.X), Y: math.Max(hi.Y, p.Y)}
	}
	scale := float64(c.s)
	bounds := image.Rect(int(math.Floor(lo.X*scale)), int(math.Floor(lo.Y*scale)),
		int(math.Ceil(hi.X*scale))+1, int(math.Ceil(hi.Y*scale))+1).Intersect(c.img.Rect)
	for py := bounds.Min.Y; py < bounds.Max.Y; py++ {
		for px := bounds.Min.X; px < bounds.Max.X; px++ {
			p := inv.Apply(gmath.Vec2{X: (float64(px) + 0.5) / scale, Y: (float64(py) + 0.5) / scale})
			u, v := (p.X-float64(x))/float64(w), (p.Y-float64(y))/float64(h)
			// Physical pixels per unit of u and of v.
			du, dv := math.Abs(
				float64(w),
			)*scale*math.Hypot(
				c.m.XX,
				c.m.YX,
			), math.Abs(
				float64(h),
			)*scale*math.Hypot(
				c.m.XY,
				c.m.YY,
			)
			if u > -0.5 && u < 1.5 && v > -0.5 && v < 1.5 {
				c.margin = min(
					c.margin,
					math.Min(math.Abs(u)*du, math.Abs(u-1)*du),
					math.Min(math.Abs(v)*dv, math.Abs(v-1)*dv),
				)
			}
			if u < 0 || u >= 1 || v < 0 || v >= 1 {
				continue
			}
			texel := color.NRGBA{R: 255, G: 255, B: 255, A: 255}
			if src != nil {
				tx := src.Min.X + min(int(u*float64(src.Dx())), src.Dx()-1)
				ty := src.Min.Y + min(int(v*float64(src.Dy())), src.Dy()-1)
				texel = c.atlas.NRGBAAt(tx, ty)
				tu, tv := u*float64(src.Dx()), v*float64(src.Dy())
				c.margin = min(
					c.margin,
					math.Abs(tu-math.Round(tu))*du/float64(src.Dx()),
					math.Abs(tv-math.Round(tv))*dv/float64(src.Dy()),
				)
			}
			c.blend(px, py, texel, tint)
		}
	}
}

func (c *soft) blend(px, py int, texel, tint color.NRGBA) {
	mul := func(a, b uint8) float64 { return float64(a) * float64(b) / 255 }
	alpha := mul(texel.A, tint.A) / 255
	at := c.img.PixOffset(px, py)
	dst := c.img.Pix[at : at+4 : at+4]
	for i, s := range [3]float64{mul(texel.R, tint.R), mul(texel.G, tint.G), mul(texel.B, tint.B)} {
		dst[i] = uint8(math.Round(s*alpha + float64(dst[i])*(1-alpha)))
	}
	dst[3] = 255
}

// latest draws the latest state: a host that draws faster than the game ticks reports an Alpha
// below 1, which would move interpolated effects by an amount no reference can know.
type latest struct{ engine.Canvas }

func (latest) Alpha() float64 { return 1 }
