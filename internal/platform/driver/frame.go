package driver

import (
	"encoding/binary"
	"image"
	"image/color"
	"math"

	"github.com/krapht-foundation/goje/engine/gmath"
)

const (
	// maxLayer is the highest layer of a frame. Layer 0 is the lowest.
	maxLayer = 31
	// maxDepth is how many groups can be open at once.
	maxDepth = 64
)

// VertexStride is the size in bytes of a packed position, UV, and RGBA vertex.
const VertexStride = 20

// Frame holds one painter-ordered batch for either graphics API. Vertices use
// packed little-endian floats and normalized color bytes, so the browser can
// upload the same byte stream the native host uses.
type Frame struct {
	Background color.RGBA
	// Vertices holds the whole painter-ordered batch once finish has run, which Session does
	// after the scene draws. While the scene draws, it holds layer 0.
	Vertices  []byte
	imageSize image.Point
	// atlas is the size of the uploaded texture when it is larger than the game's image, because
	// the development overlay's font follows the image. Zero means the texture is the image. Texture
	// coordinates divide by it, and imageSize alone limits what the game can draw.
	atlas image.Point

	// ctm maps the current group's space to the frame, and is the identity when transformed is
	// false, which is the zero value, so an untransformed frame pays nothing.
	ctm         gmath.Affine
	transformed bool
	stack       []state
	// overflow counts Pushes that were ignored, so that their Pops are too.
	overflow int
	layer    int
	// upper holds the vertices of layers 1 and above, in layer order, until finish appends them.
	upper [maxLayer + 1][]byte
	// behind is 1 − Alpha, so that the zero value of a Frame draws the latest state.
	behind float64
	// pixelScale is how many framebuffer pixels one logical pixel covers, as the host last
	// reported it, and 0 until then.
	pixelScale float64
}

// state is what Push saves for Pop.
type state struct {
	ctm         gmath.Affine
	transformed bool
}

func (f *Frame) reset() {
	f.Background = color.RGBA{A: 255}
	f.Vertices = f.Vertices[:0]
	for i := range f.upper {
		f.upper[i] = f.upper[i][:0]
	}
	f.stack, f.overflow, f.layer = f.stack[:0], 0, 0
	f.ctm, f.transformed = gmath.Affine{}, false
}

// setAlpha sets how far the frame draws between the previous state and the latest, limited to [0,
// 1].
func (f *Frame) setAlpha(alpha float64) { f.behind = 1 - min(max(alpha, 0), 1) }

// Alpha reports how far to draw between the state before the latest update and the state after it.
func (f *Frame) Alpha() float64 { return 1 - f.behind }

// finish appends the higher layers to the batch, in order, so that they paint over layer 0.
func (f *Frame) finish() {
	for i := 1; i < len(f.upper); i++ {
		f.Vertices = append(f.Vertices, f.upper[i]...)
		f.upper[i] = f.upper[i][:0]
	}
}

// Push starts a group transformed by m. See engine.Canvas.
func (f *Frame) Push(m gmath.Affine) {
	if len(f.stack) >= maxDepth || !finite(m) {
		f.overflow++
		return
	}
	f.stack = append(f.stack, state{f.ctm, f.transformed})
	if f.transformed {
		f.ctm = m.Then(f.ctm)
	} else {
		f.ctm = m
	}
	f.transformed = true
}

// Pop ends the latest group. See engine.Canvas.
func (f *Frame) Pop() {
	switch {
	case f.overflow > 0:
		f.overflow--
	case len(f.stack) > 0:
		last := f.stack[len(f.stack)-1]
		f.stack = f.stack[:len(f.stack)-1]
		f.ctm, f.transformed = last.ctm, last.transformed
	}
}

// Layer sets the layer of the drawing that follows. See engine.Canvas.
func (f *Frame) Layer(layer int) { f.layer = min(max(layer, 0), maxLayer) }

func finite(m gmath.Affine) bool {
	for _, v := range [...]float64{m.XX, m.XY, m.X0, m.YX, m.YY, m.Y0} {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return false
		}
	}
	return true
}

func (f *Frame) Clear(tint color.NRGBA) { f.Background = color.RGBA(tint) }

func (f *Frame) Rect(x, y, w, h float32, tint color.NRGBA) {
	if w > 0 && h > 0 {
		f.quad(point{x, y}, point{x + w, y}, point{x + w, y + h}, point{x, y + h}, tint, solidUV)
	}
}

func (f *Frame) Line(x1, y1, x2, y2, width float32, tint color.NRGBA) {
	dx, dy := x2-x1, y2-y1
	if width <= 0 || dx == 0 && dy == 0 {
		return
	}
	scale := width / (2 * float32(math.Hypot(float64(dx), float64(dy))))
	x, y := -dy*scale, dx*scale
	f.quad(point{x1 + x, y1 + y}, point{x2 + x, y2 + y},
		point{x2 - x, y2 - y}, point{x1 - x, y1 - y}, tint, solidUV)
}

func (f *Frame) Image(source image.Rectangle, x, y, w, h float32) {
	f.ImageTinted(source, x, y, w, h, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
}

func (f *Frame) ImageTinted(source image.Rectangle, x, y, w, h float32, tint color.NRGBA) {
	if !(w > 0 && h > 0) || source.Empty() || !source.In(image.Rectangle{Max: f.imageSize}) {
		return
	}
	iw, ih := float32(f.imageSize.X), float32(f.imageSize.Y)
	if f.atlas.X != 0 {
		iw, ih = float32(f.atlas.X), float32(f.atlas.Y)
	}
	du, dv := f.inset(source, w, h)
	uv := uvRect{
		left: (float32(source.Min.X) + du) / iw, right: (float32(source.Max.X) - du) / iw,
		top: (float32(source.Min.Y) + dv) / ih, bottom: (float32(source.Max.Y) - dv) / ih,
	}
	f.quad(point{x, y}, point{x + w, y}, point{x + w, y + h}, point{x, y + h}, tint, uv)
}

// SetPixelScale sets how many framebuffer pixels one logical pixel covers, which Image and
// ImageTinted use to keep a quad inside its source by a fixed fraction of a pixel. A scale that is
// not positive counts as 1.
func (f *Frame) SetPixelScale(scale float64) { f.pixelScale = scale }

// edgeInset is how far inside its source rectangle a textured quad starts and stops sampling,
// in framebuffer pixels. A rasterizer decides which pixels a quad covers from its corners
// snapped to a coarse subpixel grid, but interpolates the texture coordinates from the exact
// corners. A pixel center that lies a hair inside the snapped edge can therefore be given a
// coordinate a hair outside the source rectangle, and nearest-neighbor sampling then returns the
// texel of whatever lies beside the rectangle: the next glyph of a font sheet, or the next image
// of the launch image. Chromium's software rasterizer does this by up to 1/32 of a pixel. The
// inset is several times that, and far below the half pixel by which every pixel center of a
// quad at a whole scale clears a texel boundary, so those pixels sample what they always did.
const edgeInset = 0.125

// inset converts edgeInset to texels along each axis of a source rectangle drawn into a w by h
// quad, in the units of the quad's group, using the pixel scale the host last reported. It is at
// most a quarter of the source, so that a quad drawn very small still samples across its source.
func (f *Frame) inset(source image.Rectangle, w, h float32) (du, dv float32) {
	scale := f.pixelScale
	if !(scale > 0) {
		scale = 1
	}
	pixels := float32(edgeInset / scale)
	sx, sy := float32(1), float32(1)
	if f.transformed {
		sx, sy = float32(math.Hypot(f.ctm.XX, f.ctm.YX)), float32(math.Hypot(f.ctm.XY, f.ctm.YY))
	}
	sw, sh := float32(source.Dx()), float32(source.Dy())
	// A zero or huge divisor gives an infinity or zero, which min bounds.
	return min(pixels*sw/(w*sx), sw/4), min(pixels*sh/(h*sy), sh/4)
}

type point struct{ x, y float32 }

type uvRect struct{ left, right, top, bottom float32 }

// The shared shader uses negative U for untextured vertices.
var solidUV = uvRect{left: -1, right: -1}

func (f *Frame) quad(a, b, c, d point, tint color.NRGBA, uv uvRect) {
	if f.transformed {
		a, b, c, d = f.apply(a), f.apply(b), f.apply(c), f.apply(d)
	}
	dst := &f.Vertices
	if f.layer > 0 {
		dst = &f.upper[f.layer]
	}
	vertex(dst, a, uv.left, uv.top, tint)
	vertex(dst, b, uv.right, uv.top, tint)
	vertex(dst, c, uv.right, uv.bottom, tint)
	vertex(dst, a, uv.left, uv.top, tint)
	vertex(dst, c, uv.right, uv.bottom, tint)
	vertex(dst, d, uv.left, uv.bottom, tint)
}

// apply maps a point of the current group to the frame. It computes in float64 and narrows once.
func (f *Frame) apply(p point) point {
	x, y := float64(p.x), float64(p.y)
	return point{
		float32(f.ctm.XX*x + f.ctm.XY*y + f.ctm.X0),
		float32(f.ctm.YX*x + f.ctm.YY*y + f.ctm.Y0),
	}
}

func vertex(dst *[]byte, p point, u, v float32, tint color.NRGBA) {
	b := *dst
	b = binary.LittleEndian.AppendUint32(b, math.Float32bits(p.x))
	b = binary.LittleEndian.AppendUint32(b, math.Float32bits(p.y))
	b = binary.LittleEndian.AppendUint32(b, math.Float32bits(u))
	b = binary.LittleEndian.AppendUint32(b, math.Float32bits(v))
	b = append(b, tint.R, tint.G, tint.B, tint.A)
	*dst = b
}

// drawOverlay paints the development overlay over what the scene drew, on the top layer and outside
// any group the scene left open. The overlay's font lies beyond the game's image, so the limit of
// ImageTinted widens to the whole texture while it draws.
func (f *Frame) drawOverlay(o *Overlay) {
	f.stack, f.overflow, f.ctm, f.transformed = f.stack[:0], 0, gmath.Affine{}, false
	game := f.imageSize
	f.imageSize = f.atlas
	o.drawPanel(f)
	f.imageSize = game
}
