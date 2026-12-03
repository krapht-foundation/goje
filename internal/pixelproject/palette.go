package pixelproject

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io"
	"slices"

	"github.com/krapht-foundation/goje/internal/spriteformat"
)

func opaque(c color.NRGBA) color.NRGBA { return color.NRGBA{R: c.R, G: c.G, B: c.B, A: 255} }

// AddSwatch appends a color to the palette. A color that is already a swatch is refused.
func (p *Project) AddSwatch(c color.NRGBA) error {
	c = opaque(c)
	switch {
	case slices.Contains(p.palette, c):
		return errors.New("that color is already a swatch")
	case len(p.palette) == MaxSwatches:
		return fmt.Errorf("a palette has at most %d swatches", MaxSwatches)
	}
	n := len(p.palette)
	return p.do(func() { p.palette = append(p.palette, c) }, func() { p.palette = p.palette[:n] }, 0)
}

// RemoveSwatch removes a swatch. No pixel changes.
func (p *Project) RemoveSwatch(i int) error {
	if i < 0 || i >= len(p.palette) {
		return errors.New("no such swatch")
	}
	gone := p.palette[i]
	return p.do(func() { p.palette = slices.Delete(p.palette, i, i+1) },
		func() { p.palette = slices.Insert(p.palette, i, gone) }, 0)
}

// SetSwatch changes a swatch to a new color and recolors every pixel of every cel that had the
// old color, keeping its alpha. A color that is already another swatch is refused.
func (p *Project) SetSwatch(i int, c color.NRGBA) error {
	if i < 0 || i >= len(p.palette) {
		return errors.New("no such swatch")
	}
	c = opaque(c)
	old := p.palette[i]
	if c == old {
		return nil
	}
	if slices.Contains(p.palette, c) {
		return errors.New("that color is already a swatch")
	}
	// The pixels that change are listed, so that undo is exact even if a pixel already had the
	// new color.
	type recolored struct {
		clip, frame, layer int
		offsets            []uint32
	}
	var list []recolored
	retained := 0
	for ci := range p.clips {
		for fi := range p.clips[ci].frames {
			for li, cel := range p.clips[ci].frames[fi].cels {
				var offsets []uint32
				for off := 0; off+4 <= len(cel); off += 4 {
					if cel[off+3] != 0 && cel[off] == old.R && cel[off+1] == old.G && cel[off+2] == old.B {
						offsets = append(offsets, uint32(off)) // #nosec G115 -- below 1 MiB.
					}
				}
				if offsets != nil {
					list = append(list, recolored{ci, fi, li, offsets})
					retained += cap(offsets) * 4
				}
			}
		}
	}
	paint := func(to color.NRGBA) {
		for _, r := range list {
			cel := p.cel(r.clip, r.frame, r.layer)
			for _, off := range r.offsets {
				cel[off], cel[off+1], cel[off+2] = to.R, to.G, to.B
			}
		}
	}
	return p.do(
		func() { paint(c); p.palette[i] = c },
		func() { paint(old); p.palette[i] = old },
		retained,
	)
}

// FillPaletteFromArtwork replaces the palette with the unique opaque colors of the visible layers
// of every frame, in order of first appearance, at most 256.
func (p *Project) FillPaletteFromArtwork() error {
	var found []color.NRGBA
	seen := map[color.NRGBA]bool{}
	take := func(cel []byte) {
		for off := 0; off+4 <= len(cel) && len(found) < MaxSwatches; off += 4 {
			if cel[off+3] == 0 {
				continue
			}
			c := color.NRGBA{R: cel[off], G: cel[off+1], B: cel[off+2], A: 255}
			if !seen[c] {
				seen[c] = true
				found = append(found, c)
			}
		}
	}
	for _, c := range p.clips {
		for _, f := range c.frames {
			for l, cel := range f.cels {
				if p.layers[l].visible {
					take(cel)
				}
			}
		}
	}
	return p.setPalette(found)
}

// SetPalette replaces the palette with the given opaque colors, dropping repeats, at most 256.
func (p *Project) SetPalette(colors []color.NRGBA) error {
	var list []color.NRGBA
	for _, c := range colors {
		if c = opaque(c); !slices.Contains(list, c) && len(list) < MaxSwatches {
			list = append(list, c)
		}
	}
	return p.setPalette(list)
}

func (p *Project) setPalette(list []color.NRGBA) error {
	if slices.Equal(list, p.palette) {
		return nil
	}
	old := slices.Clone(p.palette)
	return p.do(
		func() { p.palette = slices.Clone(list) },
		func() { p.palette = slices.Clone(old) },
		0,
	)
}

// ReadPalettePNG lists the unique colors of a PNG in order of first appearance, left to right
// and top to bottom, ignoring fully transparent pixels, at most 256. The PNG follows the limits
// of a sprite sheet. Pass the result to SetPalette.
func ReadPalettePNG(r io.Reader) ([]color.NRGBA, error) {
	checked, err := spriteformat.ReadPNG(r)
	if err != nil {
		return nil, err
	}
	decoded, err := checked.Decode()
	if err != nil {
		return nil, err
	}
	pixels := image.NewNRGBA(image.Rectangle{Max: checked.Size()})
	draw.Draw(pixels, pixels.Bounds(), decoded, decoded.Bounds().Min, draw.Src)
	var found []color.NRGBA
	seen := map[color.NRGBA]bool{}
	for y := range pixels.Rect.Dy() {
		for x := range pixels.Rect.Dx() {
			if len(found) == MaxSwatches {
				break
			}
			c := pixels.NRGBAAt(x, y)
			if c.A == 0 {
				continue
			}
			if c = opaque(c); !seen[c] {
				seen[c] = true
				found = append(found, c)
			}
		}
	}
	if len(found) == 0 {
		return nil, errors.New("the PNG has no opaque colors")
	}
	return found, nil
}

// ExportPalettePNG encodes the palette as a PNG of one row with one pixel for each swatch.
func (p *Project) ExportPalettePNG() ([]byte, error) {
	if len(p.palette) == 0 {
		return nil, errors.New("the palette is empty")
	}
	img := image.NewNRGBA(image.Rect(0, 0, len(p.palette), 1))
	for i, c := range p.palette {
		img.SetNRGBA(i, 0, c)
	}
	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		return nil, fmt.Errorf("encode palette PNG: %w", err)
	}
	return out.Bytes(), nil
}
