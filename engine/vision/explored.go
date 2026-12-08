package vision

import (
	"errors"
	"fmt"
	"math/bits"
)

// Explored remembers which cells of a width × height grid a game has seen: the cells that a
// roguelike keeps drawn, dimmed, after they leave sight. It only grows until Clear. It holds one
// bit per cell in row-major order, so a 128 × 128 grid takes 2 KiB, and nothing allocates after
// NewExplored. An Explored is for one goroutine.
//
// Add the cells of every Cast with Mark, or the cells a Field sees with Merge, and test a cell
// with Has. The bytes of AppendBinary are the same on every target, so a game can store them in a
// save and fold them into a state hash.
type Explored struct {
	width, height int
	words         []uint64 // Bit y×width+x of the grid, least significant bit first.
}

// NewExplored makes an empty Explored for a grid of 1 to 128 cells on each side, the same sizes a
// Field covers.
func NewExplored(width, height int) (*Explored, error) {
	if width < 1 || height < 1 || width > maxSide || height > maxSide {
		return nil, fmt.Errorf(
			"vision: grid size %d×%d: dimensions must be 1–%d", width, height, maxSide)
	}
	return &Explored{width: width, height: height, words: make([]uint64, (width*height+63)/64)}, nil
}

// Size returns the grid's width and height in cells.
func (e *Explored) Size() (width, height int) { return e.width, e.height }

// Mark records that the cell (x, y) was seen. A cell off the grid is ignored, so Mark is a visit
// function for Cast, which may report cells outside the grid.
func (e *Explored) Mark(x, y int) {
	if e.contains(x, y) {
		i := y*e.width + x
		e.words[i/64] |= 1 << (i % 64)
	}
}

// Has reports whether the cell (x, y) was seen. A cell off the grid never was.
func (e *Explored) Has(x, y int) bool {
	if !e.contains(x, y) {
		return false
	}
	i := y*e.width + x
	return e.words[i/64]&(1<<(i%64)) != 0
}

// Merge records every cell that f sees now and returns how many of them were new. f must cover a
// grid of the same size as e.
func (e *Explored) Merge(f *Field) (added int, err error) {
	if f.width != e.width || f.height != e.height {
		return 0, fmt.Errorf("vision: field is %d×%d but the explored set is %d×%d",
			f.width, f.height, e.width, e.height)
	}
	for i, n := range f.count {
		if n > 0 && e.words[i/64]&(1<<(i%64)) == 0 {
			e.words[i/64] |= 1 << (i % 64)
			added++
		}
	}
	return added, nil
}

// Count returns how many cells were seen.
func (e *Explored) Count() int {
	n := 0
	for _, w := range e.words {
		n += bits.OnesCount64(w)
	}
	return n
}

// Clear forgets every cell, for a new level.
func (e *Explored) Clear() { clear(e.words) }

// AppendBinary appends the set to b and returns the result, as encoding.BinaryAppender does: the
// width and the height, one byte each as the count minus one, then the cells as ⌈width×height/8⌉
// bytes in row-major order, least significant bit first, with the unused bits of the last byte
// zero. Equal sets give equal bytes.
func (e *Explored) AppendBinary(b []byte) ([]byte, error) {
	b = append(b, byte(e.width-1), byte(e.height-1)) // #nosec G115 -- At most 127.
	for i := range (e.width*e.height + 7) / 8 {
		b = append(b, byte(e.words[i/8]>>(8*(i%8)))) // #nosec G115 -- Keeps the low byte.
	}
	return b, nil
}

// ExploredHeader is the size in bytes of the width and the height that start the binary form of
// an Explored. Byte offset ExploredHeader is the first byte of cells.
const ExploredHeader = 2

// CellsAt maps a byte offset in the binary form of e to the cells that byte holds, which is what a
// difference that desync.FieldDiff.Location reports in a packed run of that form needs. The
// cells are first, first+1, and so on for count cells, numbered row-major, so cell i is at
// x = i % width and y = i / width. The last byte may hold fewer than 8. An offset in the
// header, below ExploredHeader, or past the last byte holds no cells, and count is 0.
func (e *Explored) CellsAt(offset int) (first, count int) {
	cells := e.width * e.height
	first = (offset - ExploredHeader) * 8
	if offset < ExploredHeader || first >= cells {
		return 0, 0
	}
	return first, min(8, cells-first)
}

// MarshalBinary returns AppendBinary's bytes.
func (e *Explored) MarshalBinary() ([]byte, error) { return e.AppendBinary(nil) }

// UnmarshalBinary replaces the set and its size with the one in data. It rejects data that
// AppendBinary could not have written: a wrong length for the size, or an unused bit that is set.
func (e *Explored) UnmarshalBinary(data []byte) error {
	if len(data) < 2 {
		return errors.New("vision: explored set needs a width and a height")
	}
	width, height := int(data[0])+1, int(data[1])+1
	if width > maxSide || height > maxSide {
		return fmt.Errorf("vision: explored set size %d×%d: dimensions must be 1–%d",
			width, height, maxSide)
	}
	cells := width * height
	if len(data)-2 != (cells+7)/8 {
		return fmt.Errorf("vision: explored set of %d×%d is %d bytes, not %d",
			width, height, len(data)-2, (cells+7)/8)
	}
	if rest := cells % 8; rest != 0 && data[len(data)-1]>>rest != 0 {
		return errors.New("vision: explored set has a bit set past its last cell")
	}
	words := make([]uint64, (cells+63)/64)
	for i, v := range data[2:] {
		words[i/8] |= uint64(v) << (8 * (i % 8))
	}
	e.width, e.height, e.words = width, height, words
	return nil
}

func (e *Explored) contains(x, y int) bool {
	return x >= 0 && y >= 0 && x < e.width && y < e.height
}
