package statefields_test

import (
	"encoding/binary"
	"errors"
	"hash/fnv"
	"slices"
	"strings"
	"testing"

	"github.com/krapht-foundation/goje/engine/rng"
	"github.com/krapht-foundation/goje/engine/statefields"
)

const current = 2

type plot struct {
	Crop uint8
	Days int16
	Wet  bool
}

type farm struct {
	Gold  int32
	Rand  uint64
	Plots []plot
	Late  uint16 // Added in version 2.
	Mixed int8
}

const maxPlots = 64

func (f *farm) Fields(v *statefields.Visitor) {
	statefields.Int(v, "gold", &f.Gold)
	statefields.Int(v, "rng", &f.Rand)
	n := statefields.Len(v, "plots", len(f.Plots), maxPlots)
	if len(f.Plots) != n {
		f.Plots = make([]plot, n)
	}
	for i := range f.Plots {
		p := &f.Plots[i]
		v.Enter("plot", i)
		statefields.Int(v, "crop", &p.Crop)
		statefields.Int(v, "days", &p.Days)
		statefields.Bool(v, "wet", &p.Wet)
		v.Leave()
	}
	if v.Since(2) {
		statefields.Int(v, "late", &f.Late)
	}
	statefields.Int(v, "mixed", &f.Mixed)
}

func sample() *farm {
	return &farm{
		Gold: -1234, Rand: 1<<64 - 1, Late: 9, Mixed: -5,
		Plots: []plot{{0, 0, false}, {3, -7, true}, {255, 32767, true}},
	}
}

func restore(t *testing.T, data []byte) (*farm, error) {
	t.Helper()
	f := &farm{Late: 42}
	return f, statefields.Restore(f, data, current)
}

func TestRoundTripKeepsHashAndBytes(t *testing.T) {
	a := sample()
	data, err := statefields.Snapshot(a, current)
	if err != nil {
		t.Fatal(err)
	}
	b, err := restore(t, data)
	if err != nil {
		t.Fatal(err)
	}
	if statefields.Hash(a) != statefields.Hash(b) {
		t.Fatalf("hash changed: %+v", b)
	}
	again, _ := statefields.Snapshot(b, current)
	if !slices.Equal(data, again) {
		t.Fatal("restore and snapshot did not reproduce the bytes")
	}
	b.Plots[1].Days++
	if statefields.Hash(a) == statefields.Hash(b) {
		t.Fatal("the hash ignores a field")
	}
}

// The hash is FNV-1a over the little-endian bytes of each value as a 64-bit
// two's complement integer, so a hand-written Hasher agrees with it.
func TestHashEqualsHandWritten(t *testing.T) {
	a := sample()
	h := fnv.New64a()
	put := func(x int64) { _ = binary.Write(h, binary.LittleEndian, x) }
	put(int64(a.Gold))
	put(-1) // 1<<64-1 as a signed value.
	put(int64(len(a.Plots)))
	for _, p := range a.Plots {
		put(int64(p.Crop))
		put(int64(p.Days))
		if p.Wet {
			put(1)
		} else {
			put(0)
		}
	}
	put(int64(a.Late))
	put(int64(a.Mixed))
	if got, want := statefields.Hash(a), h.Sum64(); got != want {
		t.Fatalf("hash %x, hand-written %x", got, want)
	}
}

func TestDescribeListsEveryFieldOnce(t *testing.T) {
	var paths []string
	var values []uint64
	statefields.Describe(
		sample(),
		func(p string, v uint64) { paths, values = append(paths, p), append(values, v) },
	)
	want := "gold rng plots plot[0].crop plot[0].days plot[0].wet plot[1].crop plot[1].days plot[1].wet " +
		"plot[2].crop plot[2].days plot[2].wet late mixed"
	if got := strings.Join(paths, " "); got != want {
		t.Fatalf("paths = %s", got)
	}
	if values[0] != uint64(1<<64-1234) || values[1] != 1<<64-1 || values[2] != 3 ||
		values[len(values)-1] != uint64(1<<64-5) {
		t.Fatalf("values = %v", values)
	}
}

func TestOlderVersionLoadsAndKeepsDefaults(t *testing.T) {
	old := &farm{Gold: 7, Plots: []plot{{1, 2, true}}, Mixed: 2}
	data, err := statefields.Snapshot(old, 1)
	if err != nil {
		t.Fatal(err)
	}
	cur, err := restore(t, data)
	if err != nil || cur.Gold != 7 || cur.Late != 42 || cur.Mixed != 2 ||
		cur.Plots[0] != (plot{1, 2, true}) {
		t.Fatalf("v1 snapshot: err=%v %+v", err, cur)
	}
	if data[0] != 1 || len(data) >= len(mustSnapshot(t, old, 2)) {
		t.Fatal("a version 1 snapshot must leave out the version 2 field")
	}
}

func mustSnapshot(t *testing.T, f statefields.Fielder, version int) []byte {
	t.Helper()
	data, err := statefields.Snapshot(f, version)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestEveryTruncationIsRefused(t *testing.T) {
	data := mustSnapshot(t, sample(), current)
	for n := range len(data) {
		if _, err := restore(t, data[:n]); err == nil {
			t.Fatalf("accepted %d of %d bytes", n, len(data))
		}
	}
	if _, err := restore(t, append(slices.Clone(data), 9)); !errors.Is(err, statefields.ErrTrailing) {
		t.Fatalf("trailing byte: %v", err)
	}
}

func TestEverySingleByteChangeIsSafe(t *testing.T) {
	data := mustSnapshot(t, sample(), current)
	for i := range data {
		for _, b := range []byte{0, 1, 0x7f, 0x80, 0xff} {
			bad := slices.Clone(data)
			bad[i] = b
			_, _ = restore(t, bad) // Must return, with or without an error.
		}
	}
}

func TestHostileInput(t *testing.T) {
	uv := func(xs ...uint64) []byte {
		var b []byte
		for _, x := range xs {
			b = binary.AppendUvarint(b, x)
		}
		return b
	}
	zig := func(x int64) uint64 { return uint64(x<<1) ^ uint64(x>>63) }
	cases := []struct {
		name string
		data []byte
		want error
	}{
		{"empty", nil, statefields.ErrVersion},
		{"version zero", uv(0), statefields.ErrVersion},
		{"version from the future", uv(current + 1), statefields.ErrVersion},
		{"huge version", uv(1 << 63), statefields.ErrVersion},
		{"overlong version", []byte{0x82, 0x00}, statefields.ErrMalformed},
		{"unterminated version", []byte{0xff, 0xff}, statefields.ErrVersion},
		{
			"overflowing varint",
			append(uv(current), slices.Repeat([]byte{0xff}, 11)...),
			statefields.ErrMalformed,
		},
		{"overlong value", append(uv(current), 0x80, 0x00), statefields.ErrMalformed},
		{"gold out of int32", uv(current, zig(1<<31)), statefields.ErrRange},
		{"negative length", uv(current, 0, 0, zig(-1)), statefields.ErrLength},
		{"oversized length", uv(current, 0, 0, zig(maxPlots+1)), statefields.ErrLength},
		{"enormous length", uv(current, 0, 0, zig(1<<62)), statefields.ErrLength},
		{"negative crop", uv(current, 0, 0, zig(1), zig(-1)), statefields.ErrRange},
		{"bool of two", uv(current, 0, 0, zig(1), 0, 0, zig(2)), statefields.ErrRange},
	}
	for _, c := range cases {
		if _, err := restore(t, c.data); !errors.Is(err, c.want) {
			t.Errorf("%s: err = %v, want %v", c.name, err, c.want)
		}
	}
	if _, err := statefields.Snapshot(sample(), 0); !errors.Is(err, statefields.ErrVersion) {
		t.Fatalf("writing version 0: %v", err)
	}
}

func TestErrorNamesTheField(t *testing.T) {
	data := mustSnapshot(t, sample(), current)
	_, err := restore(t, data[:len(data)-3])
	if err == nil ||
		!strings.Contains(err.Error(), "plot[2].") && !strings.Contains(err.Error(), "late") {
		t.Fatalf("error does not name a field: %v", err)
	}
}

type deep struct{ n int }

func (d *deep) Fields(v *statefields.Visitor) {
	for range d.n {
		v.Enter("g", -1)
	}
	x := 1
	statefields.Int(v, "x", &x)
	for range d.n + 3 { // Extra Leave calls are harmless.
		v.Leave()
	}
}

func TestNestingIsBounded(t *testing.T) {
	if _, err := statefields.Snapshot(&deep{statefields.MaxDepth}, 1); err != nil {
		t.Fatalf("MaxDepth refused: %v", err)
	}
	if _, err := statefields.Snapshot(
		&deep{statefields.MaxDepth + 1},
		1,
	); !errors.Is(
		err,
		statefields.ErrDepth,
	) {
		t.Fatalf("one level too deep: %v", err)
	}
	var path string
	statefields.Describe(&deep{3}, func(p string, _ uint64) { path = p })
	if path != "g.g.g.x" {
		t.Fatalf("path = %q", path)
	}
}

func TestAReaderStopsAtTheFirstError(t *testing.T) {
	r, _ := statefields.Reader([]byte{current}, current)
	f := sample()
	f.Fields(r)
	if r.Err() == nil || !errors.Is(r.Err(), statefields.ErrTruncated) {
		t.Fatalf("err = %v", r.Err())
	}
	if f.Gold != -1234 || f.Rand != 1<<64-1 {
		t.Fatal("a failed read changed fields it had not read")
	}
}

// A seeded sweep of random states is pinned natively, on linux/amd64, and under WebAssembly.
func TestGoldenSweep(t *testing.T) {
	r := rng.New(2024)
	h := statefields.Hasher()
	for range 200 {
		f := &farm{
			Gold:  int32(r.Uint32()),
			Rand:  r.Uint64(),
			Late:  uint16(r.Uint32()),
			Mixed: int8(r.Uint32()),
		}
		f.Plots = make([]plot, r.IntN(maxPlots+1))
		for i := range f.Plots {
			f.Plots[i] = plot{uint8(r.Uint32()), int16(r.Uint32()), r.Bool()}
		}
		data := mustSnapshot(t, f, current)
		g, err := restore(t, data)
		if err != nil || statefields.Hash(f) != statefields.Hash(g) {
			t.Fatalf("round trip failed: %v", err)
		}
		f.Fields(h)
	}
	const want = 0x1a5b8541943536c5
	if got := h.Sum(); got != want {
		t.Fatalf("sweep hash = %#x, want %#x", got, want)
	}
}

func FuzzRestore(f *testing.F) {
	seed, _ := statefields.Snapshot(sample(), current)
	f.Add(seed)
	f.Add([]byte{})
	f.Add([]byte{current, 0xff})
	f.Fuzz(func(t *testing.T, data []byte) {
		g := &farm{}
		if err := statefields.Restore(g, data, current); err != nil {
			return
		}
		// What loads must save to the same bytes: the encoding is canonical.
		if again := mustSnapshot(t, g, int(data[0])); !slices.Equal(again, data) {
			t.Fatalf("% x restored and saved as % x", data, again)
		}
	})
}

func TestHashAllocatesNothingPerField(t *testing.T) {
	small, large := &farm{Plots: make([]plot, 1)}, &farm{Plots: make([]plot, maxPlots)}
	a := testing.AllocsPerRun(50, func() { statefields.Hash(small) })
	b := testing.AllocsPerRun(50, func() { statefields.Hash(large) })
	if a != b || a > 1 {
		t.Fatalf("allocations: %v for 1 plot, %v for %d", a, b, maxPlots)
	}
}

func BenchmarkHash(b *testing.B) {
	f := &farm{Plots: make([]plot, maxPlots)}
	b.ReportAllocs()
	for b.Loop() {
		statefields.Hash(f)
	}
}

func BenchmarkSnapshot(b *testing.B) {
	f := &farm{Plots: make([]plot, maxPlots)}
	b.ReportAllocs()
	for b.Loop() {
		_, _ = statefields.Snapshot(f, current)
	}
}

func BenchmarkRestore(b *testing.B) {
	f := &farm{Plots: make([]plot, maxPlots)}
	data, _ := statefields.Snapshot(f, current)
	g := &farm{Plots: make([]plot, maxPlots)}
	b.ReportAllocs()
	for b.Loop() {
		_ = statefields.Restore(g, data, current)
	}
}
