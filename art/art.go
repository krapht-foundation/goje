// Package art draws pixel art in code: the small canvas, the colors, the noise, and the sheet
// files that a game's art generator needs, so that a game writes its sprites and not its
// plumbing.
//
// A [Pic] is an image with the primitives of a pixel artist: [Pic.FillRect], [Pic.FillDisc],
// [Pic.Line], [Pic.Outline], [Pic.Blit], and [FromRows] for a picture typed as rows of
// characters. [RGB], [Hex], [Shade], [Mix], and [Hash] cover colors and deterministic noise.
// [Pack] places the frames of named clips into one sheet and writes the clip JSON that package
// sprite and the command spritecheck accept, and [Autotile47] calls a function once for each
// of the 47 variants of package engine/autotile and lays the sheet out the way package tile and
// the command tilecheck -layout square47 expect.
//
// Everything is integer arithmetic over a pixel grid and the standard library's PNG encoder.
// No function reads a clock, a random number, or a float, so a generator that uses only this
// package makes the same pixels, and the same bytes for the same Go release, on every target. A
// generator is an authoring tool that a person runs when the art changes: the PNG and JSON it
// writes are the game's assets, and the game does not import this package. See the guide,
// docs/pixel-art.md, and the specification, specs/art-v1.md.
package art

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
)

// Clear is the transparent pixel.
var Clear = color.NRGBA{}

// Pic is a pixel picture. It embeds the *image.NRGBA that holds its pixels, so it is an
// image.Image and a Sheet source, and the methods of Pic clip to the picture instead of
// panicking. A Pic is a view of its pixels: copying the value shares them. Make one with
// [NewPic] or [FromRows]; the zero value has no pixels and every method of it panics.
type Pic struct{ *image.NRGBA }

// NewPic returns a transparent picture whose upper left corner is (0, 0). A negative size is
// treated as 0.
func NewPic(w, h int) Pic { return Pic{image.NewNRGBA(image.Rect(0, 0, max(w, 0), max(h, 0)))} }

// RGB returns the opaque color of the three channels.
func RGB(r, g, b uint8) color.NRGBA { return color.NRGBA{R: r, G: g, B: b, A: 255} }

// Hex returns the opaque color of 0xRRGGBB; the bits above the lowest 24 are ignored.
//
//nolint:gosec // G115: each conversion keeps one byte.
func Hex(v uint32) color.NRGBA {
	return RGB(uint8(v>>16), uint8(v>>8), uint8(v))
}

// Shade adds d to each of the red, green, and blue channels and clamps each to 0 to 255, so a
// negative d darkens and a positive one lightens. The alpha is kept.
func Shade(c color.NRGBA, d int) color.NRGBA {
	f := func(v uint8) uint8 { return uint8(max(0, min(255, int(v)+d))) }
	return color.NRGBA{R: f(c.R), G: f(c.G), B: f(c.B), A: c.A}
}

// Mix blends a toward b in 256 steps: t of 0 gives a, 256 gives b, and a t outside that range
// is clamped. Each channel, alpha included, is (a×(256−t) + b×t + 128) / 256, rounded down. The
// steps are integers so that the result does not depend on how a machine fuses a float
// multiply and add.
//
//nolint:gosec // G115: a mean of two bytes.
func Mix(a, b color.NRGBA, t int) color.NRGBA {
	t = max(0, min(256, t))
	f := func(x, y uint8) uint8 { return uint8((int(x)*(256-t) + int(y)*t + 128) >> 8) }
	return color.NRGBA{R: f(a.R, b.R), G: f(a.G, b.G), B: f(a.B, b.B), A: f(a.A, b.A)}
}

// Hash is a small deterministic noise from 0 to 255 of two coordinates and a salt. The same
// arguments give the same value on every target, and a different salt gives an unrelated
// pattern, so one picture can use several. Use it for flecks, speckles, and dither, and
// compare it against a threshold: Hash(x, y, 1) < 28 marks about one pixel in nine.
//
//nolint:gosec // G115: the hash is defined over wrapping uint32.
func Hash(x, y, salt int) int {
	h := uint32(x)*374761393 + uint32(y)*668265263 + uint32(salt)*2246822519
	h = (h ^ h>>13) * 1274126177
	return int((h ^ h>>16) & 255)
}

// FromRows draws a picture from rows of characters. The picture is as wide as the longest row
// and as high as there are rows. Each character is looked up in pal; a space, and a character
// that pal maps to [Clear], leave the pixel transparent, and a row that is shorter than the
// widest leaves the rest transparent. It panics if a character is neither a space nor a key
// of pal, because a typo in a drawing is an error of the generator and not of its input.
func FromRows(rows []string, pal map[byte]color.NRGBA) Pic {
	w := 0
	for _, r := range rows {
		w = max(w, len(r))
	}
	p := NewPic(w, len(rows))
	for y, row := range rows {
		for x := range len(row) {
			c, ok := pal[row[x]]
			if !ok && row[x] != ' ' {
				panic( //nolint:forbidigo // A typo in a drawing is an error of the generator.
					"art: row " + row + " has the character " + string(
						row[x],
					) + ", which the palette does not define",
				)
			}
			p.SetNRGBA(x, y, c)
		}
	}
	return p
}

// Put sets the pixel (x, y) to c. A pixel outside the picture is ignored.
func (p Pic) Put(x, y int, c color.NRGBA) {
	if image.Pt(x, y).In(p.Rect) {
		p.SetNRGBA(x, y, c)
	}
}

// Pixel returns the pixel (x, y), or [Clear] for one outside the picture.
func (p Pic) Pixel(x, y int) color.NRGBA {
	if !image.Pt(x, y).In(p.Rect) {
		return Clear
	}
	return p.NRGBAAt(x, y)
}

// FillRect sets the pixels of the box that starts at (x, y) and is w wide and h high.
func (p Pic) FillRect(x, y, w, h int, c color.NRGBA) {
	r := image.Rect(x, y, x+max(w, 0), y+max(h, 0)).Intersect(p.Rect)
	for yy := r.Min.Y; yy < r.Max.Y; yy++ {
		for xx := r.Min.X; xx < r.Max.X; xx++ {
			p.SetNRGBA(xx, yy, c)
		}
	}
}

// FillDisc sets the pixels whose centers lie inside the ellipse inscribed in the box that
// starts at (x, y) and is w wide and h high, so equal sides make a circle. The test is exact
// integer arithmetic, which holds for boxes up to 32767 pixels on a side.
func (p Pic) FillDisc(x, y, w, h int, c color.NRGBA) {
	r := image.Rect(x, y, x+max(w, 0), y+max(h, 0)).Intersect(p.Rect)
	for yy := r.Min.Y; yy < r.Max.Y; yy++ {
		for xx := r.Min.X; xx < r.Max.X; xx++ {
			// The offset of the pixel center from the box center, in half pixels.
			dx, dy := 2*(xx-x)+1-w, 2*(yy-y)+1-h
			if dx*dx*h*h+dy*dy*w*w <= w*w*h*h {
				p.SetNRGBA(xx, yy, c)
			}
		}
	}
}

// Line sets the pixels of a one pixel wide line from (x0, y0) to (x1, y1), both included.
func (p Pic) Line(x0, y0, x1, y1 int, c color.NRGBA) {
	dx, dy := abs(x1-x0), -abs(y1-y0)
	sx, sy := sign(x1-x0), sign(y1-y0)
	e := dx + dy
	for {
		p.Put(x0, y0, c)
		if x0 == x1 && y0 == y1 {
			return
		}
		e2 := 2 * e
		if e2 >= dy {
			e += dy
			x0 += sx
		}
		if e2 <= dx {
			e += dx
			y0 += sy
		}
	}
}

// Outline sets every transparent pixel that touches an opaque one on a side, not on a corner,
// to c, so a sprite gets a one pixel border around its shape. The border is judged on the
// picture as it was before the call, so it is one pixel thick however often a pixel qualifies.
func (p Pic) Outline(c color.NRGBA) {
	src := image.NewNRGBA(p.Rect)
	copy(src.Pix, p.Pix)
	for y := p.Rect.Min.Y; y < p.Rect.Max.Y; y++ {
		for x := p.Rect.Min.X; x < p.Rect.Max.X; x++ {
			if src.NRGBAAt(x, y).A != 0 {
				continue
			}
			for _, d := range [...]image.Point{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
				if q := image.Pt(x+d.X, y+d.Y); q.In(p.Rect) && src.NRGBAAt(q.X, q.Y).A != 0 {
					p.SetNRGBA(x, y, c)
					break
				}
			}
		}
	}
}

// Blit copies the pixels of src that are not fully transparent onto p with src's upper left
// corner at (x, y). It does not blend: a source pixel replaces the one below it.
func (p Pic) Blit(src Pic, x, y int) {
	b := src.Rect
	for yy := range b.Dy() {
		for xx := range b.Dx() {
			if c := src.NRGBAAt(b.Min.X+xx, b.Min.Y+yy); c.A != 0 {
				p.Put(x+xx, y+yy, c)
			}
		}
	}
}

// PNG returns the picture as PNG bytes at the best compression. The bytes depend on the
// pixels and on the Go release's compress/flate, and on nothing else.
func (p Pic) PNG() ([]byte, error) {
	var b bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestCompression}
	if err := enc.Encode(&b, p.NRGBA); err != nil {
		return nil, fmt.Errorf("art: encode PNG: %w", err)
	}
	return b.Bytes(), nil
}

// WritePNG writes the picture to path as [Pic.PNG] makes it, and creates the directory of the
// path when it is missing.
func (p Pic) WritePNG(path string) error {
	data, err := p.PNG()
	if err != nil {
		return err
	}
	return writeFile(path, data)
}

//nolint:gosec // G306: an asset that the game ships.
func writeFile(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return fmt.Errorf("art: %w", err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return fmt.Errorf("art: %w", err)
	}
	return nil
}

func abs(a int) int {
	if a < 0 {
		return -a
	}
	return a
}

func sign(a int) int {
	switch {
	case a < 0:
		return -1
	case a > 0:
		return 1
	}
	return 0
}
