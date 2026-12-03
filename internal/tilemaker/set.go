package tilemaker

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io"
	"math"

	"github.com/krapht-foundation/goje/internal/pixelstroke"
	"github.com/krapht-foundation/goje/tile"
)

const (
	// PreviewCells is the side of the square preview map in cells.
	PreviewCells = 8
	// PreviewWidth and PreviewHeight are the preview's pixel size. The map is
	// drawn as an isometric diamond: +x goes down and to the right.
	PreviewWidth  = PreviewCells * tile.Width
	PreviewHeight = PreviewCells * tile.Height
)

// The diamond's corners; each side's line runs between two of them.
var (
	top, right = image.Pt(16, 0), image.Pt(31, 8)
	bottom     = image.Pt(16, 15)
	left       = image.Pt(0, 8)
	// sides are the lines for masks 1, 2, 4, and 8: north, east, south, west.
	sides = [4][2]image.Point{{top, right}, {right, bottom}, {bottom, left}, {left, top}}
)

// Set holds the 16 tiles of an autotile set, each with its own history, and
// the preview map. A set belongs to one editor and must not be copied.
type Set struct {
	tiles  [tile.SetColumns * tile.SetRows]Document
	active int
	ground [PreviewCells][PreviewCells]bool
}

// OpenSet validates a set PNG, or a plain tile that becomes 16 copies, without
// touching the active set.
func OpenSet(source io.Reader) (*Set, error) {
	data, err := io.ReadAll(io.LimitReader(source, tile.MaxPNGBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read PNG: %w", err)
	}
	if len(data) > tile.MaxPNGBytes {
		return nil, errors.New("PNG exceeds 64 KiB")
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("read PNG header: %w", err)
	}
	set := new(Set)
	switch {
	case cfg.Width == tile.SetWidth && cfg.Height == tile.SetHeight:
		decoded, err := tile.DecodeSet(bytes.NewReader(data))
		if err != nil {
			return nil, err
		}
		for m := range set.tiles {
			set.tiles[m].load(decoded.Image(), decoded.Variant(uint8(m)).Min) // #nosec G115 -- m < 16.
		}
	case cfg.Width == tile.Width && cfg.Height == tile.Height:
		decoded, err := tile.Decode(bytes.NewReader(data))
		if err != nil {
			return nil, err
		}
		for m := range set.tiles {
			set.tiles[m].load(decoded, decoded.Bounds().Min)
		}
	default:
		return nil, fmt.Errorf("PNG must be %d × %d (tile set) or %d × %d (tile), got %d × %d",
			tile.SetWidth, tile.SetHeight, tile.Width, tile.Height, cfg.Width, cfg.Height)
	}
	return set, nil
}

// Active returns the document of the tile being edited.
func (s *Set) Active() *Document { return &s.tiles[s.active] }

// Index returns the active tile's mask.
func (s *Set) Index() int { return s.active }

// Select makes tile m active. It is refused while a stroke is active.
func (s *Set) Select(m int) bool {
	if m < 0 || m >= len(s.tiles) || s.Active().active {
		return false
	}
	s.active = m
	return true
}

// Dirty reports whether any tile differs from its last saved image.
func (s *Set) Dirty() bool {
	for i := range s.tiles {
		if s.tiles[i].Dirty() {
			return true
		}
	}
	return false
}

// ExportPNG encodes the last committed state of every tile as a 128 × 64 PNG.
func (s *Set) ExportPNG() ([]byte, error) {
	sheet := image.NewNRGBA(image.Rect(0, 0, tile.SetWidth, tile.SetHeight))
	for m := range s.tiles {
		pixels := s.tiles[m].committed()
		at := image.Pt(tile.Width*(m%tile.SetColumns), tile.Height*(m/tile.SetColumns))
		draw.Draw(sheet, bounds.Add(at), pixelImage(&pixels), image.Point{}, draw.Src)
	}
	return tile.EncodeSet(sheet)
}

// MarkExported records the committed pixels of every tile after a download.
func (s *Set) MarkExported() {
	for i := range s.tiles {
		s.tiles[i].MarkExported()
	}
}

// GenerateEdges sets tiles 0 to 14 to copies of tile 15 with an edge line of
// the color along each diamond side whose neighbor the mask lacks. Only pixels
// that are not transparent in tile 15 change. Each changed tile is one
// transaction. It reports whether it ran, which it does not during a stroke.
func (s *Set) GenerateEdges(edge color.NRGBA) bool {
	if s.Active().active {
		return false
	}
	edge.A = 255
	interior := s.tiles[len(s.tiles)-1].pixels
	for m := range s.tiles[:len(s.tiles)-1] {
		next := interior
		for side, line := range sides {
			if m&(1<<side) != 0 {
				continue
			}
			paint := func(p image.Point) {
				if i := 4 * (p.Y*tile.Width + p.X); interior[i+3] != 0 {
					next[i], next[i+1], next[i+2], next[i+3] = edge.R, edge.G, edge.B, edge.A
				}
			}
			paint(line[0])
			pixelstroke.Line(line[0], line[1], paint)
		}
		s.tiles[m].replace(next)
	}
	return true
}

// Ground reports whether the preview cell is ground. Cells outside are not.
func (s *Set) Ground(x, y int) bool {
	return x >= 0 && y >= 0 && x < PreviewCells && y < PreviewCells && s.ground[y][x]
}

// Toggle flips a preview cell between ground and not ground.
func (s *Set) Toggle(x, y int) bool {
	if x < 0 || y < 0 || x >= PreviewCells || y >= PreviewCells {
		return false
	}
	s.ground[y][x] = !s.ground[y][x]
	return true
}

// PreviewCell returns the cell under a pixel of the preview.
func PreviewCell(px, py int) (x, y int, ok bool) {
	// Cell (x, y) is centered at (16 (x - y + 8), 8 (x + y + 1)), so the
	// diamond coordinates a = x - y and b = x + y + 1 are linear in the pixel.
	a := (float64(px)+0.5)/16 - PreviewCells
	b := (float64(py)+0.5)/8 - 1
	x, y = int(math.Floor((a+b)/2+0.5)), int(math.Floor((b-a)/2+0.5))
	return x, y, x >= 0 && y >= 0 && x < PreviewCells && y < PreviewCells
}

// RenderPreview draws every ground cell with the tile for its mask, from the
// current pixels of the tiles, into straight-alpha RGBA of PreviewWidth ×
// PreviewHeight. Cells are drawn back to front.
func (s *Set) RenderPreview(dst []byte) {
	clear(dst)
	target := &image.NRGBA{
		Pix:    dst,
		Stride: 4 * PreviewWidth,
		Rect:   image.Rect(0, 0, PreviewWidth, PreviewHeight),
	}
	for y := range PreviewCells {
		for x := range PreviewCells {
			if !s.ground[y][x] {
				continue
			}
			at := image.Pt(tile.Width*(x-y+PreviewCells-1)/2, tile.Height*(x+y)/2)
			draw.Draw(
				target,
				bounds.Add(at),
				pixelImage(&s.tiles[tile.Mask(s.Ground, x, y)].pixels),
				image.Point{},
				draw.Over,
			)
		}
	}
}
