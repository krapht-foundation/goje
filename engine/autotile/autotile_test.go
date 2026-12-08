package autotile

import (
	"errors"
	"hash/fnv"
	"image"
	"testing"
)

// blobOrder is the ascending list of reduced masks of the 47-tile blob sheet.
var blobOrder = [Count]uint8{
	0,
	1,
	4,
	5,
	7,
	16,
	17,
	20,
	21,
	23,
	28,
	29,
	31,
	64,
	65,
	68,
	69,
	71,
	80,
	81,
	84,
	85,
	87,
	92,
	93,
	95,
	112,
	113,
	116,
	117,
	119,
	124,
	125,
	127,
	193,
	197,
	199,
	209,
	213,
	215,
	221,
	223,
	241,
	245,
	247,
	253,
	255,
}

func TestAll256MasksCollapseTo47InSheetOrder(t *testing.T) {
	seen := map[int]bool{}
	for m := range 256 {
		v := Variant(uint8(m))
		if v < 0 || v >= Count {
			t.Fatalf("mask %08b: variant %d is out of range", m, v)
		}
		c, ok := Canonical(v)
		if !ok || c != Reduce(uint8(m)) {
			t.Fatalf("mask %08b: variant %d draws %08b, want %08b", m, v, c, Reduce(uint8(m)))
		}
		if Reduce(Reduce(uint8(m))) != Reduce(uint8(m)) {
			t.Fatalf("mask %08b: Reduce is not idempotent", m)
		}
		seen[v] = true
	}
	if len(seen) != Count {
		t.Fatalf("got %d variants, want %d", len(seen), Count)
	}
	for i, want := range blobOrder {
		if got, _ := Canonical(i); got != want {
			t.Errorf("variant %d draws mask %d, want %d", i, got, want)
		}
	}
	if Variant(0) != 0 || Variant(255) != Count-1 {
		t.Errorf("isolated is %d and surrounded is %d", Variant(0), Variant(255))
	}
	for _, i := range []int{-1, Count, 1 << 40} {
		if _, ok := Canonical(i); ok {
			t.Errorf("Canonical(%d) reported ok", i)
		}
	}
}

func TestReduceDropsOnlyHiddenCorners(t *testing.T) {
	for _, test := range []struct{ in, want uint8 }{
		{N | NE, N},
		{N | E | NE, N | E | NE},
		{N | E, N | E},
		{NE | SE | SW | NW, 0},
		{255, 255},
		{S | W | SW, S | W | SW},
		{S | SW, S},
	} {
		if got := Reduce(test.in); got != test.want {
			t.Errorf("Reduce(%08b) = %08b, want %08b", test.in, got, test.want)
		}
	}
}

func TestMaskAsksTheEightNeighborsInBitOrder(t *testing.T) {
	var asked []image.Point
	Mask(func(x, y int) bool { asked = append(asked, image.Pt(x, y)); return false }, 5, 5)
	want := []image.Point{{5, 4}, {6, 4}, {6, 5}, {6, 6}, {5, 6}, {4, 6}, {4, 5}, {4, 4}}
	if len(asked) != 8 {
		t.Fatalf("asked %d neighbors, want 8", len(asked))
	}
	for i := range want {
		if asked[i] != want[i] {
			t.Errorf("neighbor %d is %v, want %v", i, asked[i], want[i])
		}
	}
	// An inner corner: both edges set and the diagonal missing keeps its notch.
	notch := Mask(func(x, y int) bool { return x != 1 || y != -1 }, 0, 0)
	if notch&NE != 0 || notch&N == 0 || notch&E == 0 {
		t.Errorf("notch mask %08b", notch)
	}
	// Each bit is set by exactly its own neighbor.
	for i := range 8 {
		d := offsets[i]
		if got := Mask(func(x, y int) bool { return x == d.X && y == d.Y }, 0, 0); got != 1<<i {
			t.Errorf("neighbor %d gives mask %08b", i, got)
		}
	}
}

func TestGridMaskMatchesMaskAndTreatsOutsideAsEdge(t *testing.T) {
	const cols, rows = 5, 4
	cells := make([]bool, cols*rows)
	for i := range cells {
		cells[i] = i*7%3 != 0
	}
	for _, edge := range []bool{false, true} {
		same := func(x, y int) bool {
			if x < 0 || y < 0 || x >= cols || y >= rows {
				return edge
			}
			return cells[y*cols+x]
		}
		for y := -2; y < rows+2; y++ {
			for x := -2; x < cols+2; x++ {
				if got, want := GridMask(cells, cols, x, y, edge), Mask(same, x, y); got != want {
					t.Fatalf("edge %v cell (%d, %d): GridMask %08b, Mask %08b", edge, x, y, got, want)
				}
			}
		}
	}
	// A corner cell of all terrain: the map edge decides which sides are open.
	all := []bool{true, true, true, true}
	if got := GridMask(all, 2, 0, 0, true); got != 255 {
		t.Errorf("edge true: mask %08b, want all set", got)
	}
	if got := GridMask(all, 2, 0, 0, false); got != E|SE|S {
		t.Errorf("edge false: mask %08b, want %08b", got, E|SE|S)
	}
	for _, cols := range []int{0, -3} {
		if got := GridMask(all, cols, 0, 0, false); got != 0 {
			t.Errorf("cols %d: mask %08b, want 0", cols, got)
		}
	}
	if got := GridMask(nil, 3, 0, 0, true); got != 255 {
		t.Errorf("empty grid: mask %08b, want edge on every side", got)
	}
	const big = int(^uint(0) >> 1)
	if got := GridMask(all, 2, big, big, false); got != 0 {
		t.Errorf("a cell at the largest int gives %08b", got)
	}
}

func TestVariants(t *testing.T) {
	// A 5 by 5 map with a 3 by 3 lake in the middle.
	const cols = 5
	cells := make([]bool, cols*cols)
	for y := 1; y <= 3; y++ {
		for x := 1; x <= 3; x++ {
			cells[y*cols+x] = true
		}
	}
	dst := make([]uint8, len(cells))
	if err := Variants(dst, cells, cols, false); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		x, y int
		want uint8
	}{
		{2, 2, N | NE | E | SE | S | SW | W | NW},
		{1, 1, E | SE | S},
		{3, 1, S | SW | W},
		{1, 3, N | NE | E},
		{2, 1, E | SE | S | SW | W},
	} {
		got := dst[test.y*cols+test.x]
		if want := uint8(Variant(test.want)); got != want {
			t.Errorf("cell (%d, %d): variant %d, want %d", test.x, test.y, got, want)
		}
	}
	// With the terrain running off the map, a map of all terrain is one interior tile.
	all := []bool{true, true, true, true, true, true}
	d := make([]uint8, 6)
	if err := Variants(d, all, 3, true); err != nil {
		t.Fatal(err)
	}
	for i, v := range d {
		if v != Count-1 {
			t.Errorf("cell %d: variant %d, want %d", i, v, Count-1)
		}
	}
	for _, bad := range []struct {
		dst   []uint8
		cells []bool
		cols  int
	}{
		{make([]uint8, 6), make([]bool, 6), 0},
		{make([]uint8, 6), make([]bool, 6), 4},
		{make([]uint8, 5), make([]bool, 6), 3},
		{make([]uint8, 6), make([]bool, 6), -1},
	} {
		if err := Variants(bad.dst, bad.cells, bad.cols, false); !errors.Is(err, ErrSize) {
			t.Errorf(
				"Variants(%d, %d, %d) = %v, want ErrSize",
				len(bad.dst),
				len(bad.cells),
				bad.cols,
				err,
			)
		}
	}
	if err := Variants(nil, nil, 3, false); err != nil {
		t.Errorf("an empty grid is an error: %v", err)
	}
}

func TestRect(t *testing.T) {
	if got := Rect(0, 16); got != image.Rect(0, 0, 16, 16) {
		t.Errorf("Rect(0) = %v", got)
	}
	if got := Rect(10, 16); got != image.Rect(32, 16, 48, 32) {
		t.Errorf("Rect(10) = %v", got)
	}
	if got := Rect(Count-1, 8); got != image.Rect(48, 40, 56, 48) {
		t.Errorf("Rect(46) = %v", got)
	}
	for _, r := range []image.Rectangle{Rect(-1, 16), Rect(Count, 16), Rect(3, 0), Rect(3, -2)} {
		if !r.Empty() || r != (image.Rectangle{}) {
			t.Errorf("invalid Rect = %v, want the zero rectangle", r)
		}
	}
}

// TestGoldenSweep pins the variants of a seeded 64 by 64 map, so a change to the numbering
// or to the reduction cannot pass unseen. The hash is the same on every target.
func TestGoldenSweep(t *testing.T) {
	const cols = 64
	cells := make([]bool, cols*cols)
	state := uint32(0x9e3779b9)
	for i := range cells {
		state = state*1664525 + 1013904223
		cells[i] = state>>28 < 9
	}
	dst := make([]uint8, len(cells))
	h := fnv.New64a()
	for _, edge := range []bool{false, true} {
		if err := Variants(dst, cells, cols, edge); err != nil {
			t.Fatal(err)
		}
		h.Write(dst)
	}
	if got, want := h.Sum64(), uint64(0x25fdf33a9a635a96); got != want {
		t.Fatalf("hash = %#x, want %#x", got, want)
	}
}

func TestHotPathsAllocateNothing(t *testing.T) {
	cells := make([]bool, 64*64)
	dst := make([]uint8, len(cells))
	if n := testing.AllocsPerRun(20, func() {
		_ = Variants(dst, cells, 64, true)
		_ = GridMask(cells, 64, 3, 3, false)
		_ = Variant(Reduce(0xAB))
	}); n != 0 {
		t.Errorf("allocations = %v, want 0", n)
	}
}

func BenchmarkVariants64x64(b *testing.B) {
	cells := make([]bool, 64*64)
	for i := range cells {
		cells[i] = i%3 != 0
	}
	dst := make([]uint8, len(cells))
	b.ReportAllocs()
	for b.Loop() {
		_ = Variants(dst, cells, 64, true)
	}
}

func BenchmarkMask(b *testing.B) {
	same := func(x, y int) bool { return (x+y)&1 == 0 }
	b.ReportAllocs()
	var sink uint8
	for b.Loop() {
		sink += Mask(same, 3, 4)
	}
	_ = sink
}
