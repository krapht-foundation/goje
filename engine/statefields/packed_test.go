package statefields_test

import (
	"encoding/binary"
	"errors"
	"hash/fnv"
	"slices"
	"testing"

	"github.com/krapht-foundation/goje/engine/statefields"
)

const maxRun = 100

type grid struct {
	Cells  []byte
	Tiles  []uint16
	Deltas []int32
	After  int8
}

func (g *grid) Fields(v *statefields.Visitor) {
	statefields.Bytes(v, "cells", &g.Cells, maxRun)
	statefields.Uint16s(v, "tiles", &g.Tiles, maxRun)
	statefields.Int32s(v, "deltas", &g.Deltas, maxRun)
	statefields.Int(v, "after", &g.After)
}

func sampleGrid() *grid {
	return &grid{
		Cells:  []byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 255},
		Tiles:  []uint16{1, 0xffff, 3, 4, 5},
		Deltas: []int32{-1, 2, -2147483648},
		After:  -3,
	}
}

func word(vals ...uint64) []byte {
	out := make([]byte, 0, 8*len(vals))
	for _, x := range vals {
		out = binary.LittleEndian.AppendUint64(out, x)
	}
	return out
}

func TestPackedHashFoldsLengthThenWords(t *testing.T) {
	g := sampleGrid()
	h := fnv.New64a()
	in := make([]byte, 0, 8*12)
	in = append(in, word(10, 0x0807060504030201, 0xff09)...)
	in = append(in, word(5, 0x0004_0003_ffff_0001, 5)...)
	in = append(in, word(3, 0x0000_0002_ffff_ffff, 0x0000_0000_8000_0000)...)
	in = append(in, word(^uint64(2))...) // after: -3, sign-extended.
	h.Write(in)
	if got, want := statefields.Hash(g), h.Sum64(); got != want {
		t.Fatalf("hash %016x, hand-written %016x", got, want)
	}
}

func TestPackedDescribeNamesWordsAndMatchesHash(t *testing.T) {
	var paths []string
	var vals []uint64
	statefields.Describe(sampleGrid(), func(p string, v uint64) {
		paths = append(paths, p)
		vals = append(vals, v)
	})
	want := []string{
		"cells.len", "cells.w1[0]", "cells.w1[1]",
		"tiles.len", "tiles.w2[0]", "tiles.w2[1]",
		"deltas.len", "deltas.w4[0]", "deltas.w4[1]", "after",
	}
	if !slices.Equal(paths, want) {
		t.Fatalf("paths %q, want %q", paths, want)
	}
	if vals[1] != 0x0807060504030201 || vals[2] != 0xff09 || vals[5] != 5 ||
		vals[7] != 0x00000002ffffffff {
		t.Fatalf("values %x", vals)
	}
}

func TestPackedRoundTripKeepsHashAndBytes(t *testing.T) {
	g := sampleGrid()
	data, err := statefields.Snapshot(g, 1)
	if err != nil {
		t.Fatal(err)
	}
	// Version, then 10 + 5 + 3 elements of raw bytes with their lengths and the field.
	if want := 1 + (1 + 10) + (1 + 10) + (1 + 12) + 1; len(data) != want {
		t.Fatalf("snapshot is %d bytes, want %d", len(data), want)
	}
	var back grid
	if err := statefields.Restore(&back, data, 1); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(back.Cells, g.Cells) || !slices.Equal(back.Tiles, g.Tiles) ||
		!slices.Equal(back.Deltas, g.Deltas) || back.After != g.After {
		t.Fatalf("restored %+v, want %+v", back, *g)
	}
	if statefields.Hash(&back) != statefields.Hash(g) {
		t.Fatal("the hash changed in the round trip")
	}
	again, _ := statefields.Snapshot(&back, 1)
	if !slices.Equal(again, data) {
		t.Fatal("a restored state saved to other bytes")
	}
}

func TestPackedEmptyAndNilAgree(t *testing.T) {
	if statefields.Hash(&grid{}) != statefields.Hash(&grid{Cells: []byte{}}) {
		t.Fatal("nil and empty slices hash differently")
	}
	data, _ := statefields.Snapshot(&grid{}, 1)
	back := grid{Cells: []byte{9}}
	if err := statefields.Restore(&back, data, 1); err != nil || len(back.Cells) != 0 {
		t.Fatalf("restore: %v, cells %v", err, back.Cells)
	}
}

func TestPackedLastWordPaddingIsPartOfTheHash(t *testing.T) {
	a := &grid{Cells: []byte{1, 2, 3, 4, 5, 6, 7, 8, 9}}
	b := &grid{Cells: []byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 0}}
	if statefields.Hash(a) == statefields.Hash(b) {
		t.Fatal("a slice and the same slice with a zero appended have one hash")
	}
}

func TestPackedHostileInput(t *testing.T) {
	good, _ := statefields.Snapshot(sampleGrid(), 1)
	for cut := range good {
		if cut == 0 {
			continue
		}
		var g grid
		if err := statefields.Restore(&g, good[:cut], 1); err == nil {
			t.Fatalf("a snapshot cut to %d bytes loaded", cut)
		}
	}
	over := binary.AppendVarint([]byte{1}, maxRun+1)
	var g grid
	if err := statefields.Restore(&g, over, 1); !errors.Is(err, statefields.ErrLength) {
		t.Fatalf("a length over the limit: %v", err)
	}
	huge := binary.AppendVarint([]byte{1}, maxRun) // Claims 100 bytes and has none.
	if err := statefields.Restore(&g, huge, 1); !errors.Is(err, statefields.ErrTruncated) ||
		g.Cells != nil {
		t.Fatalf("a length without data: %v, cells %v", err, g.Cells)
	}
}

func TestPackedHashAllocatesNothing(t *testing.T) {
	g := sampleGrid()
	if n := testing.AllocsPerRun(100, func() { statefields.Hash(g) }); n != 0 {
		t.Fatalf("hash allocates %v times", n)
	}
}

func TestPackedFitsWhereOneFieldPerCellDoesNot(t *testing.T) {
	g := &grid{Cells: make([]byte, 8*2016)}
	n := 0
	statefields.Describe(&bigGrid{g.Cells}, func(string, uint64) { n++ })
	if n != 1+8*2016/8 {
		t.Fatalf("%d fields for %d bytes", n, len(g.Cells))
	}
}

type bigGrid struct{ cells []byte }

func (b *bigGrid) Fields(v *statefields.Visitor) {
	statefields.Bytes(v, "cells", &b.cells, 1<<20)
}

func FuzzRestorePacked(f *testing.F) {
	seed, _ := statefields.Snapshot(sampleGrid(), 1)
	f.Add(seed)
	f.Fuzz(func(t *testing.T, data []byte) {
		var g grid
		if statefields.Restore(&g, data, 1) != nil {
			return
		}
		again, err := statefields.Snapshot(&g, 1)
		if err != nil || !slices.Equal(again, data) {
			t.Fatalf("a snapshot that loads saved to other bytes")
		}
	})
}
