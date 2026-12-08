package enginetest

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"math"
	"os"
	"slices"

	"github.com/krapht-foundation/goje/engine/gmath"
)

const (
	maxLayer = 31
	maxDepth = 64
)

// Raster is an engine.Canvas that draws into an image in software, so a test or a tool can
// look at a scene, or compare a frame with a golden picture, without a window, a GPU, or a
// browser. Draw the scene on it, then call Picture or WritePNG. Call Reset before each frame,
// as for a Counter: a Raster keeps every call since the last Reset.
//
// It draws the calls of engine.Canvas by the rules that a host follows:
//
//   - A quad covers a physical pixel when the pixel's center is inside it, the left and top
//     edges included. An image shows the texel that contains the pixel's center, which is
//     nearest-neighbor sampling, and so a negative size or scale mirrors it and a transparent
//     texel next to an opaque one stays clear at any scale.
//   - A tint multiplies the texel, channel by channel, and the result is blended over what is
//     there as source over, rounded once per channel.
//   - Push composes as the contract says, ignores a matrix with a NaN or an infinity, and
//     counts its Pop, and groups nest to a depth of 64.
//   - Layers paint from the lowest to the highest, and the calls of one layer in call order,
//     whatever the order of the calls. Clear sets the background and is not painted in order.
//   - A Line is a flat-ended stroke centered on its segment, and it follows a transform
//     as a quad does. A zero-length line is ignored.
//
// The fill rule, the sampling, and the blend are those of the reference renderer that the
// pixel smoke of the hosts (internal/platform/pixelsmoke) compares the GPU hosts against, and
// that smoke accepts a host's picture when it agrees with the reference except in a channel by
// one step and on a few edge pixels. So a Raster is a reference of what a host should draw,
// and not a copy of one: it does not promise the pixels of a GPU, which differ at the edge of
// a quad and by a step of a channel. Lines and layers are drawn by the contract and are not
// among what the pixel smoke compares, and a rotated Image is drawn by the nearest texel to
// the pixel's center, so its edges may differ from a GPU's more than an unrotated one's do. A
// frame is as deterministic as its arithmetic, which is 64-bit floating point and is the same on
// the supported targets, but a golden PNG of a Raster is a convenience and the Counter's
// hash remains the tool for exact checks.
//
// The zero Raster is not ready; create one with NewRaster. A Raster reports Alpha 1, which is the
// latest state. It is not safe for concurrent use.
type Raster struct {
	atlas  *image.NRGBA
	scale  int
	bounds image.Rectangle
	bg     color.NRGBA
	m      gmath.Affine
	stack  []gmath.Affine
	deep   int // Pushes ignored for depth, whose Pops are ignored too.
	layer  int
	ops    []rasterOp
	out    *image.NRGBA
	dirty  bool
}

type rasterOp struct {
	m          gmath.Affine
	x, y, w, h float64
	src        image.Rectangle
	textured   bool
	tint       color.NRGBA
	layer      int
}

// NewRaster returns a Raster of width by height logical pixels, drawn at scale physical pixels
// to each. The picture is width×scale by height×scale. The atlas is the game's launch image,
// which platform.Pack returns, and may be nil for a scene that draws no images; a call that
// draws an image with no atlas, or from a region outside it, draws nothing, as the contract
// says. A scale below 1 is 1.
func NewRaster(atlas *image.NRGBA, width, height, scale int) *Raster {
	r := &Raster{atlas: atlas, scale: max(scale, 1)}
	r.bounds = image.Rect(0, 0, max(width, 0)*r.scale, max(height, 0)*r.scale)
	r.Reset()
	return r
}

// Reset starts a frame: it forgets every call, the layer, and the groups, and sets the background
// to transparent black.
func (r *Raster) Reset() {
	r.bg, r.m, r.layer, r.deep = color.NRGBA{}, gmath.Identity, 0, 0
	r.stack, r.ops, r.dirty = r.stack[:0], r.ops[:0], true
}

// Clear sets the background of the frame. It is not an ordered call: the background is under
// everything that is drawn.
func (r *Raster) Clear(c color.NRGBA) { r.bg, r.dirty = c, true }

// Rect draws a solid quad.
func (r *Raster) Rect(x, y, width, height float32, tint color.NRGBA) {
	r.add(float64(x), float64(y), float64(width), float64(height), nil, tint, r.m)
}

// Line draws a centered stroke with flat ends.
func (r *Raster) Line(x1, y1, x2, y2, width float32, tint color.NRGBA) {
	dx, dy := float64(x2)-float64(x1), float64(y2)-float64(y1)
	n := math.Hypot(dx, dy)
	if n == 0 || math.IsNaN(n) || math.IsInf(n, 0) {
		return
	}
	// The stroke is a quad along +x in a frame that starts at (x1, y1) and turns toward (x2, y2).
	frame := gmath.Affine{
		XX: dx / n,
		XY: -dy / n,
		X0: float64(x1),
		YX: dy / n,
		YY: dx / n,
		Y0: float64(y1),
	}
	w := float64(width)
	r.add(0, -w/2, n, w, nil, tint, frame.Then(r.m))
}

// Image draws a region of the atlas.
func (r *Raster) Image(source image.Rectangle, x, y, width, height float32) {
	r.ImageTinted(source, x, y, width, height, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
}

// ImageTinted draws a region of the atlas multiplied by the tint.
func (r *Raster) ImageTinted(
	source image.Rectangle,
	x, y, width, height float32,
	tint color.NRGBA,
) {
	if source.Empty() || r.atlas == nil || !source.In(r.atlas.Rect) {
		return
	}
	r.add(float64(x), float64(y), float64(width), float64(height), &source, tint, r.m)
}

// Push starts a group, as engine.Canvas says.
func (r *Raster) Push(m gmath.Affine) {
	if len(r.stack) >= maxDepth {
		r.deep++
		return
	}
	r.stack = append(r.stack, r.m)
	if finite(m.XX, m.XY, m.X0, m.YX, m.YY, m.Y0) {
		r.m = m.Then(r.m)
	}
}

// Pop ends the latest group. A Pop with no Push is ignored.
func (r *Raster) Pop() {
	switch {
	case r.deep > 0:
		r.deep--
	case len(r.stack) > 0:
		r.m, r.stack = r.stack[len(r.stack)-1], r.stack[:len(r.stack)-1]
	}
}

// Layer sets the layer of the calls that follow, limited to 0 through 31.
func (r *Raster) Layer(layer int) { r.layer = min(max(layer, 0), maxLayer) }

// Alpha returns 1.
func (r *Raster) Alpha() float64 { return 1 }

func finite(vs ...float64) bool {
	for _, v := range vs {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return false
		}
	}
	return true
}

func (r *Raster) add(x, y, w, h float64, src *image.Rectangle, tint color.NRGBA, m gmath.Affine) {
	if w == 0 || h == 0 || !finite(x, y, w, h, x+w, y+h) {
		return
	}
	op := rasterOp{m: m, x: x, y: y, w: w, h: h, tint: tint, layer: r.layer}
	if src != nil {
		op.src, op.textured = *src, true
	}
	r.ops, r.dirty = append(r.ops, op), true
}

// Picture paints the frame and returns it. The image belongs to the Raster and is overwritten by
// the next call to Picture after a change, so copy it to keep it.
func (r *Raster) Picture() *image.NRGBA {
	if r.out != nil && !r.dirty {
		return r.out
	}
	r.out = image.NewNRGBA(r.bounds)
	for i := 0; i < len(r.out.Pix); i += 4 {
		r.out.Pix[i], r.out.Pix[i+1], r.out.Pix[i+2], r.out.Pix[i+3] = r.bg.R, r.bg.G, r.bg.B, r.bg.A
	}
	ordered := slices.Clone(r.ops)
	slices.SortStableFunc(ordered, func(a, b rasterOp) int { return a.layer - b.layer })
	for i := range ordered {
		r.paint(&ordered[i])
	}
	r.dirty = false
	return r.out
}

// WritePNG paints the frame and writes it as a PNG.
func (r *Raster) WritePNG(w io.Writer) error {
	if err := png.Encode(w, r.Picture()); err != nil {
		return fmt.Errorf("write png: %w", err)
	}
	return nil
}

// SavePNG paints the frame and writes it to the file at path, which it creates or replaces.
func (r *Raster) SavePNG(path string) (err error) {
	f, err := os.Create(path) // #nosec G304 -- the caller names its own output file.
	if err != nil {
		return fmt.Errorf("save png: %w", err)
	}
	defer func() {
		if cerr := f.Close(); err == nil {
			err = cerr
		}
	}()
	return r.WritePNG(f)
}

func (r *Raster) paint(op *rasterOp) {
	inv, ok := op.m.Inverse()
	if !ok {
		return
	}
	var lo, hi gmath.Vec2
	for i, corner := range [4]gmath.Vec2{
		{X: op.x, Y: op.y}, {X: op.x + op.w, Y: op.y}, {X: op.x, Y: op.y + op.h}, {X: op.x + op.w, Y: op.y + op.h},
	} {
		p := op.m.Apply(corner)
		if i == 0 {
			lo, hi = p, p
		}
		lo = gmath.Vec2{X: math.Min(lo.X, p.X), Y: math.Min(lo.Y, p.Y)}
		hi = gmath.Vec2{X: math.Max(hi.X, p.X), Y: math.Max(hi.Y, p.Y)}
	}
	scale := float64(r.scale)
	if !finite(lo.X, lo.Y, hi.X, hi.Y) || hi.X*scale > 1<<30 || hi.Y*scale > 1<<30 ||
		lo.X*scale < -(1<<30) || lo.Y*scale < -(1<<30) {
		return
	}
	area := image.Rect(
		int(math.Floor(lo.X*scale)), int(math.Floor(lo.Y*scale)),
		int(math.Ceil(hi.X*scale))+1, int(math.Ceil(hi.Y*scale))+1,
	).Intersect(r.bounds)
	for py := area.Min.Y; py < area.Max.Y; py++ {
		for px := area.Min.X; px < area.Max.X; px++ {
			p := inv.Apply(gmath.Vec2{X: (float64(px) + 0.5) / scale, Y: (float64(py) + 0.5) / scale})
			u, v := (p.X-op.x)/op.w, (p.Y-op.y)/op.h
			if u < 0 || u >= 1 || v < 0 || v >= 1 {
				continue
			}
			texel := color.NRGBA{R: 255, G: 255, B: 255, A: 255}
			if op.textured {
				tx := op.src.Min.X + min(int(u*float64(op.src.Dx())), op.src.Dx()-1)
				ty := op.src.Min.Y + min(int(v*float64(op.src.Dy())), op.src.Dy()-1)
				texel = r.atlas.NRGBAAt(tx, ty)
			}
			r.blend(px, py, texel, op.tint)
		}
	}
}

// blend puts texel×tint over the pixel as source over. For an opaque pixel, which is every
// pixel after a Clear to an opaque color, this is the reference renderer's formula.
func (r *Raster) blend(px, py int, texel, tint color.NRGBA) {
	mul := func(a, b uint8) float64 { return float64(a) * float64(b) / 255 }
	sa := mul(texel.A, tint.A) / 255
	at := r.out.PixOffset(px, py)
	dst := r.out.Pix[at : at+4 : at+4]
	da := float64(dst[3]) / 255
	oa := sa + da*(1-sa)
	if oa == 0 {
		return
	}
	for i, s := range [3]float64{mul(texel.R, tint.R), mul(texel.G, tint.G), mul(texel.B, tint.B)} {
		dst[i] = uint8(math.Round((s*sa + float64(dst[i])*da*(1-sa)) / oa))
	}
	dst[3] = uint8(math.Round(oa * 255))
}
