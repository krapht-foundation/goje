package pixelproject

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"image"
	"image/png"

	"github.com/krapht-foundation/goje/internal/spriteformat"
)

// Sheet is an exported sprite sheet: the PNG and the version 1 clips JSON that describes it.
type Sheet struct {
	PNG, JSON []byte
}

// pngOutput stops buffering as soon as the result cannot be opened as v1 art.
type pngOutput []byte

func (out *pngOutput) Write(p []byte) (int, error) {
	if len(p) > spriteformat.MaxPNGBytes-len(*out) {
		return 0, fmt.Errorf("PNG exceeds %d bytes", spriteformat.MaxPNGBytes)
	}
	*out = append(*out, p...)
	return len(p), nil
}

// ExportSheet flattens every frame and lays them out as a sprite sheet with the clips that
// describe it, as specs/pixel-art-project-v1.md defines. It fails as a whole, leaves the project
// as it was, and does not mark it saved. Finish or cancel a stroke first.
func (p *Project) ExportSheet() (Sheet, error) {
	if p.active {
		return Sheet{}, ErrBusy
	}
	var distinct [][]byte
	byHash := map[[32]byte][]int{}
	cells := make([][]int, len(p.clips)) // The distinct frame of each frame, by clip.
	for ci, c := range p.clips {
		for fi := range c.frames {
			flat, err := p.Composite(ci, fi)
			if err != nil {
				return Sheet{}, err
			}
			sum := sha256.Sum256(flat)
			found := -1
			for _, i := range byHash[sum] {
				if bytes.Equal(distinct[i], flat) {
					found = i
					break
				}
			}
			if found < 0 {
				found = len(distinct)
				distinct = append(distinct, flat)
				byHash[sum] = append(byHash[sum], found)
			}
			cells[ci] = append(cells[ci], found)
		}
	}
	columns := min(len(distinct), MaxAxis/p.size.X)
	rows := (len(distinct) + columns - 1) / columns
	sheetSize := image.Pt(columns*p.size.X, rows*p.size.Y)
	if sheetSize.Y > MaxAxis {
		return Sheet{}, fmt.Errorf(
			"the sheet would be %d pixels high; a sprite sheet is at most %d, so split the clips",
			sheetSize.Y,
			MaxAxis,
		)
	}
	img := image.NewNRGBA(image.Rectangle{Max: sheetSize})
	rect := func(i int) image.Rectangle {
		x, y := (i%columns)*p.size.X, (i/columns)*p.size.Y
		return image.Rect(x, y, x+p.size.X, y+p.size.Y)
	}
	for i, flat := range distinct {
		r := rect(i)
		for row := range p.size.Y {
			copy(img.Pix[img.PixOffset(r.Min.X, r.Min.Y+row):], flat[row*p.size.X*4:(row+1)*p.size.X*4])
		}
	}
	var out pngOutput
	if err := png.Encode(&out, img); err != nil {
		return Sheet{}, fmt.Errorf("encode sheet PNG: %w", err)
	}
	clips := make([]spriteformat.Clip, len(p.clips))
	for ci, c := range p.clips {
		clips[ci].Name = c.name
		for fi, f := range c.frames {
			clips[ci].Frames = append(clips[ci].Frames, spriteformat.Frame{
				Source: rect(cells[ci][fi]), Pivot: p.pivot, Ticks: f.ticks,
			})
		}
	}
	data, err := spriteformat.Encode(sheetSize, clips)
	if err != nil {
		return Sheet{}, errors.Join(errors.New("the clips do not describe the sheet"), err)
	}
	return Sheet{PNG: out, JSON: data}, nil
}
