package engine

import (
	"image"
	"image/color"

	"github.com/krapht-foundation/goje/engine/gmath"
)

// Canvas records drawing in logical pixels from the upper-left corner. Draw
// calls are painted in order within a layer, and layers are painted from the
// lowest to the highest. Clear sets the frame background and is not painted.
// A scene must not retain the canvas after its Draw callback returns.
type Canvas interface {
	Clear(color.NRGBA)
	Rect(x, y, width, height float32, tint color.NRGBA)
	// Line draws a centered stroke with flat ends. Zero-length lines are ignored.
	Line(x1, y1, x2, y2, width float32, tint color.NRGBA)
	// Image draws a region of the launch image with nearest-neighbor scaling.
	// Source coordinates are relative to the upper-left texel, with exclusive
	// maximum edges. Missing images and empty or out-of-bounds regions do not draw.
	// A quad shows no texel from beside its region, at any scale, so a transparent
	// glyph cell stays clear next to an opaque one without padding in the image.
	Image(source image.Rectangle, x, y, width, height float32)
	// ImageTinted is Image with every texel multiplied by the tint, so one white
	// glyph sheet can be drawn in any color. Opaque white draws the texels unchanged.
	ImageTinted(source image.Rectangle, x, y, width, height float32, tint color.NRGBA)

	// Push starts a group whose drawing is moved, turned, or scaled by m, until the matching
	// Pop. Coordinates in the group are in the group's own space, and m maps that space to the
	// space outside the group, so a Push inside a Push composes: the inner transform applies
	// first. To turn a sprite about its pivot, Push a Translate to the pivot's position and
	// a Rotate, then draw the sprite with its pivot at the origin. A negative scale flips. The
	// transform moves Rect, Line, Image, and ImageTinted alike, and Line widths follow it. A
	// matrix with a NaN or an infinity is ignored, but its Pop still counts. Groups nest to a
	// depth of 64, and a deeper Push is ignored in the same way.
	Push(m gmath.Affine)
	// Pop ends the latest group that Push started and restores the transform outside it.
	// A Pop with no Push is ignored. A frame ends with every group closed.
	Pop()
	// Layer sets the layer of the drawing that follows, from 0 to 31, and values outside that
	// range are limited to it. Higher layers paint over lower ones whatever the order of the
	// calls, and calls on one layer paint in call order. Every frame starts on layer 0.
	Layer(layer int)
	// Alpha is how far to draw between the state before the latest Update and the state
	// after it: 0 is the earlier state and 1 is the latest. A host that draws more often than it
	// updates reports the fraction of a tick that has passed, so a scene that keeps its
	// previous positions can draw smooth motion at any display rate. A canvas with no clock,
	// such as a test's, reports 1, which draws the latest state. See gmath.Lerp.
	Alpha() float64
}

// CanvasDefaults is for a Canvas that does not transform, layer, or interpolate, such as a test's
// recorder. Embed it to supply Push, Pop, and Layer as no-ops and Alpha as 1.
type CanvasDefaults struct{}

// Push does nothing.
func (CanvasDefaults) Push(gmath.Affine) {}

// Pop does nothing.
func (CanvasDefaults) Pop() {}

// Layer does nothing.
func (CanvasDefaults) Layer(int) {}

// Alpha returns 1, which draws the latest state.
func (CanvasDefaults) Alpha() float64 { return 1 }
