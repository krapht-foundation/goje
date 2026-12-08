// Package autotile picks the tile variant of a cell on a square grid from the cells around it:
// the 47-variant "blob" set that draws shorelines, paths, walls, and hedges with edges and
// inner corners.
//
// A cell has eight neighbors, and a bit of its mask is set when that neighbor belongs to the
// same terrain. Of the 256 masks only 47 look different, because a diagonal neighbor changes
// the tile only when both edges beside it are set. [Reduce] drops the diagonals that cannot
// show, and [Variant] numbers what is left, so that a sheet of 47 tiles in the order of
// [Count] and [Columns] serves any map.
//
// The package is integer arithmetic over a bit mask: it reads no float and no clock, and it
// calls nothing but the predicate that the caller passes. Compute the variants of a map once
// when it loads, with [Variants], and again for the cells around a cell that changes. The
// four-neighbor, 16-variant version for isometric diamonds is [tile.Mask]; use this package
// when the sheet has square tiles or needs inner corners. See the tile maps guide,
// docs/tilemaps.md, and the specification, specs/autotile-v1.md.
//
// [tile.Mask]: https://pkg.go.dev/github.com/krapht-foundation/goje/tile#Mask
package autotile

import (
	"errors"
	"image"
)

// Neighbor bits of a mask, clockwise from north. North is the cell with y-1, and east is the
// cell with x+1.
const (
	N uint8 = 1 << iota
	NE
	E
	SE
	S
	SW
	W
	NW
)

const (
	// Count is the number of distinct variants after [Reduce].
	Count = 47
	// Columns is the width of the sheet that [Rect] assumes, in tiles. The 47 tiles fill six rows of
	// eight, and the last tile of the sixth row stays empty.
	Columns = 8
)

// ErrSize reports a flat grid whose size does not fit its width, or a destination of another
// length than the grid.
var ErrSize = errors.New("autotile: grid size does not match its width")

// canon lists the reduced masks in ascending order, and index maps each of the 256 masks to
// the position of its reduced mask in canon. The bit weights are those of the cr31 blob
// tileset, so the masks are its tile indexes, and ascending order is the 8-column order that
// the specification compares with other published sheets; a sheet in another order needs a table.
var canon, index = build()

func build() (canon [Count]uint8, index [256]uint8) {
	var rank [256]uint8
	n := 0
	for m := range 256 {
		if Reduce(uint8(m)) == uint8(m) {
			canon[n], rank[m] = uint8(m), uint8(n)
			n++
		}
	}
	for m := range 256 {
		index[m] = rank[Reduce(uint8(m))]
	}
	return canon, index
}

// offsets lists the neighbors in the order of the bits of a mask.
var offsets = [8]image.Point{{0, -1}, {1, -1}, {1, 0}, {1, 1}, {0, 1}, {-1, 1}, {-1, 0}, {-1, -1}}

// Mask returns the raw mask of the cell (x, y): a bit is set when same reports true for that
// neighbor. It calls same for the eight neighbors only, in the order N, NE, E, SE, S, SW, W,
// NW, and also for cells outside the map, so same decides what lies beyond the edge. The cell
// itself is not asked.
func Mask(same func(x, y int) bool, x, y int) uint8 {
	var m uint8
	for i, d := range offsets {
		if same(x+d.X, y+d.Y) {
			m |= 1 << i
		}
	}
	return m
}

// GridMask is [Mask] over a flat grid that is cols cells wide and holds its cells row by row,
// so the cell (x, y) is cells[y*cols+x]. A true cell is the terrain. A neighbor outside the
// grid counts as edge: pass true when the terrain runs on beyond the map, as a lake or a
// hedge does, so that its border is not drawn at the map's edge, and false when the map's
// edge is where the terrain ends. The cell (x, y) may itself lie outside the grid. A cols
// below 1 makes every neighbor an edge.
func GridMask(cells []bool, cols, x, y int, edge bool) uint8 {
	var m uint8
	for i, d := range offsets {
		if inGrid(cells, cols, x+d.X, y+d.Y, edge) {
			m |= 1 << i
		}
	}
	return m
}

func inGrid(cells []bool, cols, x, y int, edge bool) bool {
	if cols < 1 || x < 0 || x >= cols || y < 0 || y >= len(cells)/cols {
		return edge
	}
	return cells[y*cols+x]
}

// Variants writes the variant of every cell of the flat grid, row by row, into dst, which must
// have as many entries as cells, and cells must hold whole rows of cols cells. Each entry is
// [Variant] of the cell's [GridMask], so a variant is meaningful only for a true cell. It
// returns [ErrSize] and writes nothing when the lengths do not fit. It allocates nothing.
func Variants(dst []uint8, cells []bool, cols int, edge bool) error {
	if cols < 1 || len(cells)%cols != 0 || len(dst) != len(cells) {
		return ErrSize
	}
	for i := range cells {
		dst[i] = index[GridMask(cells, cols, i%cols, i/cols, edge)]
	}
	return nil
}

// Reduce clears every corner bit whose two neighboring edge bits are not both set, because
// such a corner cannot change how the tile looks.
func Reduce(m uint8) uint8 {
	for _, c := range [4][3]uint8{{NE, N, E}, {SE, S, E}, {SW, S, W}, {NW, N, W}} {
		if m&c[1] == 0 || m&c[2] == 0 {
			m &^= c[0]
		}
	}
	return m
}

// Variant maps a raw mask to its variant number, from 0 to Count-1. Variants are numbered in
// the ascending order of their reduced masks, so 0 is the isolated cell, 46 is a cell in the
// middle of the terrain, and 1 has only its north neighbor.
func Variant(m uint8) int { return int(index[m]) }

// Canonical returns the reduced mask that variant i draws, for a tool that generates art. The
// result is false for an i outside 0 to Count-1.
func Canonical(i int) (uint8, bool) {
	if uint(i) >= Count {
		return 0, false
	}
	return canon[i], true
}

// Rect returns the rectangle of variant v in a sheet of square tiles of the given side that
// starts at the origin and has [Columns] tiles in a row. A variant outside 0 to Count-1, or a
// size below 1, gives the zero rectangle. Add the sheet's own offset in a launch image with
// image.Rectangle.Add.
func Rect(v, size int) image.Rectangle {
	if uint(v) >= Count || size < 1 {
		return image.Rectangle{}
	}
	x, y := v%Columns*size, v/Columns*size
	return image.Rect(x, y, x+size, y+size)
}
