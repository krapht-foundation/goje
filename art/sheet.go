package art

import (
	"errors"
	"fmt"
	"image"

	"github.com/krapht-foundation/goje/engine/autotile"
	"github.com/krapht-foundation/goje/internal/spriteformat"
	"github.com/krapht-foundation/goje/tile"
)

// MaxTile is the largest tile of [Autotile47], the largest ground size a project may declare.
const MaxTile = 256

// ErrSize reports a tile size that [Autotile47] cannot make, or frames that do not fit the
// width of [Pack].
var ErrSize = errors.New("art: size out of range")

// Clip is a named sequence of frames for [Pack].
type Clip struct {
	Name   string
	Frames []Pic
	// Pivot is the anchor of every frame of the clip, from the frame's upper left corner. It
	// must lie inside the frame or on its far edge.
	Pivot image.Point
	// Ticks is how long each frame shows, from 1 to 3600 ticks.
	Ticks int
}

// Sheet is a packed sprite sheet: its pixels and the clip JSON for them.
type Sheet struct {
	Image Pic
	// JSON is version 1 of the sprite clip format, as package sprite decodes it.
	JSON []byte
}

// Pack places the frames of the clips side by side, in the order of the clips, in rows that
// are at most width pixels wide, with one transparent pixel between neighbors so that a
// filtered draw does not bleed one frame into the next. A frame that does not fit the row
// starts a new one, below the tallest frame of the row above. The sheet is as wide as width
// and as high as the rows need.
//
// The result is checked as the loader checks it: clip names are 1 to 32 lowercase letters,
// digits, or underscores that start with a letter; there are at most 32 clips and 256 frames;
// and the sheet is at most 512 pixels on a side. A frame wider than width gives [ErrSize].
func Pack(width int, clips ...Clip) (Sheet, error) {
	var out []spriteformat.Clip
	type placed struct {
		p    Pic
		x, y int
	}
	var all []placed
	x, y, rowH := 0, 0, 0
	for _, c := range clips {
		sc := spriteformat.Clip{Name: c.Name}
		for _, f := range c.Frames {
			if f.NRGBA == nil {
				return Sheet{}, fmt.Errorf("art: clip %q has a frame without pixels", c.Name)
			}
			w, h := f.Rect.Dx(), f.Rect.Dy()
			if w > width {
				return Sheet{}, fmt.Errorf(
					"%w: clip %q has a frame %d wide in a sheet %d wide",
					ErrSize,
					c.Name,
					w,
					width,
				)
			}
			if x+w > width {
				x, y, rowH = 0, y+rowH+1, 0
			}
			sc.Frames = append(sc.Frames, spriteformat.Frame{
				Source: image.Rect(x, y, x+w, y+h), Pivot: c.Pivot, Ticks: c.Ticks,
			})
			all = append(all, placed{f, x, y})
			x += w + 1
			rowH = max(rowH, h)
		}
		out = append(out, sc)
	}
	size := image.Pt(width, y+rowH)
	if size.X > spriteformat.MaxPNGAxis || size.Y > spriteformat.MaxPNGAxis {
		return Sheet{}, fmt.Errorf("%w: the sheet is %d × %d, and a side may have %d pixels at most",
			ErrSize, size.X, size.Y, spriteformat.MaxPNGAxis)
	}
	data, err := spriteformat.Encode(size, out)
	if err != nil {
		return Sheet{}, err
	}
	img := NewPic(size.X, size.Y)
	for _, a := range all {
		img.Blit(a.p, a.x, a.y)
	}
	return Sheet{Image: img, JSON: data}, nil
}

// Write writes the sheet as base+".png" and base+".json", creating the directory of base when
// it is missing. The pair is what the sprite asset kind of assets.json names by base.
func (s Sheet) Write(base string) error {
	if err := s.Image.WritePNG(base + ".png"); err != nil {
		return err
	}
	return writeFile(base+".json", s.JSON)
}

// Autotile47 makes the sheet of the 47 square variants of package engine/autotile, tiles of
// size × size pixels, laid out as [autotile.Rect] places them: eight to a row, six rows, in
// the order of [autotile.Variant]. It calls draw once for each variant, from 0 to 46, with a
// transparent tile and the canonical mask of the variant, whose bits are the autotile.N to
// autotile.NW constants that are set when that neighbor is the same terrain. The tile p is
// valid only during the call, and draw fills it with every pixel of the variant, as the
// sheet does not blend. The unused 48th place stays transparent. A size below 1 or above
// [MaxTile] gives [ErrSize].
//
// The PNG of the result passes tilecheck -layout square47, and is what a project names in
// its autotile field with the autotileLayout "square47". The decoder of package tile accepts
// at most 64 KiB of PNG, so a large sheet needs flat colors.
func Autotile47(size int, draw func(p Pic, mask uint8)) (Pic, error) {
	if size < 1 || size > MaxTile {
		return Pic{}, fmt.Errorf(
			"%w: a tile has %d pixels, from 1 to %d are allowed",
			ErrSize,
			size,
			MaxTile,
		)
	}
	sheet := NewPic(autotile.Columns*size, tile.SquareRows*size)
	t := NewPic(size, size)
	for v := range autotile.Count {
		mask, _ := autotile.Canonical(v)
		clear(t.Pix)
		draw(t, mask)
		r := autotile.Rect(v, size)
		for row := range size {
			copy(sheet.Pix[sheet.PixOffset(r.Min.X, r.Min.Y+row):][:4*size], t.Pix[t.PixOffset(0, row):])
		}
	}
	return sheet, nil
}
