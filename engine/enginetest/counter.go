// Package enginetest holds test support for code that draws on an engine.Canvas. It is for
// tests and benchmarks, not for a shipped game: a game draws on the canvas that the host gives
// it, and these types only record what a scene would draw.
package enginetest

import (
	"image"
	"image/color"
	"math"

	"github.com/krapht-foundation/goje/engine"
	"github.com/krapht-foundation/goje/engine/gmath"
)

// Counter is an engine.Canvas that draws nothing. It counts the draw calls of a frame and
// folds every call and every argument into a hash, so a test can ask how many calls a frame
// costs and whether two frames are the same picture, and a benchmark can measure a scene
// without a GPU. The zero Counter is ready; call Reset at the start of each frame.
//
// Calls counts Clear, Rect, Line, Image, and ImageTinted, which are the calls that a host
// turns into drawing. Hash covers those and also Push, Pop, and Layer, with every argument
// bit for bit, so frames that differ only by a scale, a turn, a layer, or one channel of a tint
// have different hashes. A negative zero and a zero hash the same, because they draw the same.
// The hash is a 64-bit FNV-1a digest: equal frames always agree, and two different frames
// collide with a chance of about 2⁻⁶⁴. A Counter reports Alpha 1, the latest state.
type Counter struct {
	engine.CanvasDefaults
	// Calls is the number of draw calls since the last Reset.
	Calls int
	hash  uint64
}

// Hash returns the digest of every call since the last Reset. It is 0 before the first call.
func (c *Counter) Hash() uint64 { return c.hash }

// Reset starts a frame.
func (c *Counter) Reset() { c.Calls, c.hash = 0, 0 }

// Each call starts with a kind byte that is never 0, so a hash that starts at 0 is not stuck
// there, and a different sequence of calls cannot read as another by shifting its arguments.
const (
	kindClear byte = iota + 1
	kindRect
	kindLine
	kindImage
	kindImageTinted
	kindPush
	kindPop
	kindLayer
)

func (c *Counter) byte(b byte) { c.hash = (c.hash ^ uint64(b)) * 1099511628211 }

func (c *Counter) word(v uint32) {
	for range 4 {
		c.byte(byte(v))
		v >>= 8
	}
}

func (c *Counter) float(v float32) { c.word(math.Float32bits(v + 0)) } // The + 0 turns -0 into 0.

func (c *Counter) floats(vs ...float32) {
	for _, v := range vs {
		c.float(v)
	}
}

func (c *Counter) tint(t color.NRGBA) {
	c.word(uint32(t.R)<<24 | uint32(t.G)<<16 | uint32(t.B)<<8 | uint32(t.A))
}

func (c *Counter) rect(r image.Rectangle) {
	for _, v := range [...]int{r.Min.X, r.Min.Y, r.Max.X, r.Max.Y} {
		c.word(uint32(v)) // #nosec G115 -- The bit pattern is wanted.
	}
}

// Clear counts a call and hashes the color.
func (c *Counter) Clear(t color.NRGBA) {
	c.Calls++
	c.byte(kindClear)
	c.tint(t)
}

// Rect counts a call and hashes the rectangle and the color.
func (c *Counter) Rect(x, y, w, h float32, t color.NRGBA) {
	c.Calls++
	c.byte(kindRect)
	c.floats(x, y, w, h)
	c.tint(t)
}

// Line counts a call and hashes its ends, width, and color.
func (c *Counter) Line(x1, y1, x2, y2, w float32, t color.NRGBA) {
	c.Calls++
	c.byte(kindLine)
	c.floats(x1, y1, x2, y2, w)
	c.tint(t)
}

// Image counts a call and hashes the source and the destination.
func (c *Counter) Image(src image.Rectangle, x, y, w, h float32) {
	c.Calls++
	c.byte(kindImage)
	c.rect(src)
	c.floats(x, y, w, h)
}

// ImageTinted counts a call and hashes the source, the destination, and the tint.
func (c *Counter) ImageTinted(src image.Rectangle, x, y, w, h float32, t color.NRGBA) {
	c.Calls++
	c.byte(kindImageTinted)
	c.rect(src)
	c.floats(x, y, w, h)
	c.tint(t)
}

// Push hashes the matrix, and counts no draw call.
func (c *Counter) Push(m gmath.Affine) {
	c.byte(kindPush)
	for _, v := range [...]float64{m.XX, m.XY, m.X0, m.YX, m.YY, m.Y0} {
		bits := math.Float64bits(v + 0) // The + 0 turns -0 into 0.
		c.word(uint32(bits))            // #nosec G115 -- The low half is wanted.
		c.word(uint32(bits >> 32))      // #nosec G115 -- The high half is wanted.
	}
}

// Pop hashes the call, and counts no draw call.
func (c *Counter) Pop() { c.byte(kindPop) }

// Layer hashes the layer, and counts no draw call.
func (c *Counter) Layer(layer int) {
	c.byte(kindLayer)
	c.word(uint32(layer)) // #nosec G115 -- The bit pattern is wanted.
}

var _ engine.Canvas = (*Counter)(nil)
