package desync

import (
	"math/bits"
	"strconv"
	"strings"
)

// Location says where in a packed run a difference lies. A packed run is a slice
// that statefields.Bytes, Uint16s, or Int32s described as words of 8 bytes, so a
// state of thousands of cells needs one field per word and fits in MaxFields:
// 8,192 words are 64 KiB of bytes, 32 KiB of 16-bit values, or 32 KiB of 32-bit
// values, and a grid of 2,016 cells is 252 fields as bytes.
//
// Offset counts the bytes of the slice as the game gave them to statefields, so
// a slice that holds a binary form with a header counts the header too. The
// binary form of a vision.Explored starts with vision.ExploredHeader bytes of
// size, so byte offset 2 is its first cells; vision.Explored.CellsAt maps an
// offset to cells.
type Location struct {
	// Run is the name of the slice, such as "floor[3].cells".
	Run string
	// Chunk is the number of the word, which covers bytes 8*Chunk through 8*Chunk+7.
	Chunk int
	// Offset is the byte offset in the run of the first byte that differs. It is
	// the start of the chunk when one side lacks the word.
	Offset int
	// Width is the size of one element in bytes: 1, 2, or 4.
	Width int
	// Element is Offset/Width, the number of the first element that differs.
	Element int
}

// String returns "run: element 97 (byte offset 97, chunk 12)".
func (l Location) String() string {
	return l.Run + ": element " + strconv.Itoa(l.Element) + " (byte offset " +
		strconv.Itoa(l.Offset) + ", chunk " + strconv.Itoa(l.Chunk) + ")"
}

// Location locates d in a packed run. It reports false when the path is not a
// word of one, which is a name that ends in ".w1[N]", ".w2[N]", or ".w4[N]" as
// statefields writes it. A difference in the length of the run is a field of its
// own, named "run.len", and is not located here.
func (d FieldDiff) Location() (Location, bool) {
	open := strings.LastIndexByte(d.Path, '[')
	if open < 4 || !strings.HasSuffix(d.Path, "]") || d.Path[open-3] != '.' ||
		d.Path[open-2] != 'w' {
		return Location{}, false
	}
	width := int(d.Path[open-1] - '0')
	if width != 1 && width != 2 && width != 4 {
		return Location{}, false
	}
	chunk, err := strconv.Atoi(d.Path[open+1 : len(d.Path)-1])
	if err != nil || chunk < 0 {
		return Location{}, false
	}
	l := Location{Run: d.Path[:open-3], Chunk: chunk, Offset: chunk * 8, Width: width}
	if d.Missing == Neither && d.A != d.B {
		l.Offset += bits.TrailingZeros64(d.A^d.B) / 8
	}
	l.Element = l.Offset / width
	return l, true
}
