// Package gfx wraps an engine.Canvas so that a frame can be lit: a Painter multiplies the tint
// of every image by one light color and counts the calls it forwards. A game with a day and a
// night draws its world through a Painter whose tint follows the clock, and draws the interface
// through the same Painter with the light off. The guide is docs/lifesim.md.
package gfx

import (
	"image"
	"image/color"

	"github.com/krapht-foundation/goje/engine"
)

var white = color.NRGBA{R: 255, G: 255, B: 255, A: 255}

// Painter is an engine.Canvas that draws on Canvas with every image multiplied by Tint, and
// counts the calls that draw. Set Tint to the color of the light, and opaque white leaves
// images as they are. Rect and Line are not tinted, because a game draws shapes, such as a
// wash over the night, in the color it means. Push, Pop, Layer, and Alpha are Canvas's own.
// Text drawn with a font.Face is made of images, so the tint reaches it too, and Lit draws a
// part of the frame without the tint.
//
// Call Begin at the start of each frame before any drawing. A Painter holds the canvas only
// for that frame, as the Canvas contract requires of a scene.
type Painter struct {
	engine.Canvas
	Tint  color.NRGBA // Multiplies every image. A zero Tint hides images: Begin sets opaque white.
	Calls int         // The draw calls made since Begin: Clear, Rect, Line, Image, and ImageTinted.
}

// Begin starts a frame on c, with no tint and no calls counted.
func (p *Painter) Begin(c engine.Canvas) { p.Canvas, p.Tint, p.Calls = c, white, 0 }

// Clear forwards to the canvas.
func (p *Painter) Clear(c color.NRGBA) { p.Calls++; p.Canvas.Clear(c) }

// Rect forwards to the canvas, unlit.
func (p *Painter) Rect(x, y, w, h float32, tint color.NRGBA) {
	p.Calls++
	p.Canvas.Rect(x, y, w, h, tint)
}

// Line forwards to the canvas, unlit.
func (p *Painter) Line(x1, y1, x2, y2, w float32, tint color.NRGBA) {
	p.Calls++
	p.Canvas.Line(x1, y1, x2, y2, w, tint)
}

// Image draws a region of the launch image multiplied by Tint.
func (p *Painter) Image(src image.Rectangle, x, y, w, h float32) {
	p.Calls++
	if p.Tint == white {
		p.Canvas.Image(src, x, y, w, h)
		return
	}
	p.Canvas.ImageTinted(src, x, y, w, h, p.Tint)
}

// ImageTinted draws a region of the launch image multiplied by tint and then by Tint, channel
// by channel, so an image that is tinted red in a dim light is a dim red.
func (p *Painter) ImageTinted(src image.Rectangle, x, y, w, h float32, tint color.NRGBA) {
	p.Calls++
	if p.Tint != white {
		tint = multiply(tint, p.Tint)
	}
	p.Canvas.ImageTinted(src, x, y, w, h, tint)
}

// Lit calls draw with the tint off, for what glows, such as a window at night or a flame, and
// for the interface, and then puts the tint back.
func (p *Painter) Lit(draw func()) {
	t := p.Tint
	p.Tint = white
	draw()
	p.Tint = t
}

// multiply is the product of two colors, channel by channel, with 255 as 1, rounded to the
// nearest integer. Opaque white is the identity.
func multiply(a, b color.NRGBA) color.NRGBA {
	m := func(x, y uint8) uint8 { return uint8((int(x)*int(y) + 127) / 255) } // #nosec G115 -- At most 255.
	return color.NRGBA{R: m(a.R, b.R), G: m(a.G, b.G), B: m(a.B, b.B), A: m(a.A, b.A)}
}

var _ engine.Canvas = (*Painter)(nil)
