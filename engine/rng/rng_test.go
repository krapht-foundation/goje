package rng

import (
	"math"
	"math/rand/v2"
	"testing"

	"github.com/krapht-foundation/goje/engine/fixed"
)

func TestSeedsGiveRepeatableAndDistinctStreams(t *testing.T) {
	t.Parallel()
	a, b, c := New(42), New(42), New(43)
	same, differ := true, false
	for range 1000 {
		x, y, z := a.Uint32(), b.Uint32(), c.Uint32()
		same = same && x == y
		differ = differ || x != z
	}
	if !same {
		t.Error("two generators with one seed drew different numbers")
	}
	if !differ {
		t.Error("seeds 42 and 43 drew the same stream")
	}
	// A seed that is one apart must not give a stream that is the other shifted by a draw.
	d, e := New(1), New(2)
	d.Uint32()
	if d.State() == e.State() {
		t.Error("seed 2 is seed 1 after one draw")
	}
}

func TestStateResumesTheStreamExactly(t *testing.T) {
	t.Parallel()
	full := New(7)
	var want [100]uint64
	for i := range want {
		want[i] = full.Uint64()
	}
	r := New(7)
	for range 37 {
		r.Uint64()
	}
	resumed := FromState(r.State())
	for i := 37; i < len(want); i++ {
		if got := resumed.Uint64(); got != want[i] {
			t.Fatalf("draw %d after restoring the state = %#x, want %#x", i, got, want[i])
		}
	}
}

// toy runs a tiny simulation that spends random numbers on every tick, and returns a hash of
// its state and of the generator. It stands for a game that records only its seed and inputs.
func toy(seed uint64, inputs []int) uint64 {
	r := New(seed)
	pos, h := 0, uint64(14695981039346656037)
	for _, in := range inputs {
		pos += in + r.Range(-3, 4)
		if r.Chance(1, 4) {
			pos -= r.IntN(10)
		}
		h = (h ^ uint64(pos+1<<20)) * 1099511628211 // #nosec G115 -- only the bits matter.
		h = (h ^ r.State()) * 1099511628211
	}
	return h
}

func TestAReplayThatSpendsRandomNumbersReplaysExactly(t *testing.T) {
	t.Parallel()
	inputs := make([]int, 500)
	for i := range inputs {
		inputs[i] = i%5 - 2
	}
	first := toy(99, inputs)
	if again := toy(99, inputs); again != first {
		t.Errorf("the same seed and inputs gave %#x and then %#x", first, again)
	}
	if other := toy(100, inputs); other == first {
		t.Error("a different seed gave the same hash")
	}
	// Dropping a single draw anywhere must show up in the hash of the state.
	short := toy(99, inputs[:499])
	if short == first {
		t.Error("a shorter run gave the same hash")
	}
}

func TestIntNStaysInRangeAndIsUniform(t *testing.T) {
	t.Parallel()
	r := New(1)
	const n, draws = 6, 600000
	var counts [n]int
	for range draws {
		counts[r.IntN(n)]++
	}
	for face, c := range counts {
		if math.Abs(float64(c)/draws-1.0/n) > 0.005 {
			t.Errorf("face %d came up %d times of %d", face, c, draws)
		}
	}
	if got := r.IntN(1); got != 0 {
		t.Errorf("IntN(1) = %d", got)
	}
	for _, big := range []int{1 << 40, math.MaxInt64, math.MaxInt64/2 + 1, 1<<32 + 1} {
		for range 1000 {
			if got := r.IntN(big); got < 0 || got >= big {
				t.Fatalf("IntN(%d) = %d", big, got)
			}
		}
	}
}

// A modulo reduction would make the first 2³⁰ of 3×2³⁰ results twice as likely. The
// multiply-and-reject method must not.
func TestIntNHasNoModuloBias(t *testing.T) {
	t.Parallel()
	r := New(5)
	const n, draws = 3 << 30, 300000
	low := 0
	for range draws {
		if r.IntN(n) < n/3 {
			low++
		}
	}
	if share := float64(low) / draws; math.Abs(share-1.0/3) > 0.006 {
		t.Errorf("the first third of the range got %.4f of the draws, want 1/3", share)
	}
}

func TestRangeNumAndAngle(t *testing.T) {
	t.Parallel()
	r := New(2)
	seen := map[int]bool{}
	for range 1000 {
		v := r.Range(-3, 4)
		if v < -3 || v >= 4 {
			t.Fatalf("Range(-3, 4) = %d", v)
		}
		seen[v] = true
	}
	if len(seen) != 7 {
		t.Errorf("Range(-3, 4) produced %d of 7 values", len(seen))
	}
	// The span of this range does not fit in an int.
	for range 100 {
		if v := r.Range(math.MinInt64, math.MaxInt64); v == math.MaxInt64 {
			t.Fatal("Range returned its excluded end")
		}
	}
	low, high := fixed.FromInt(-2), fixed.FromInt(3)
	lowest, highest := high, low
	for range 20000 {
		v := r.Num(low, high)
		if v < low || v >= high {
			t.Fatalf("Num = %d outside [%d, %d)", v, low, high)
		}
		lowest, highest = min(lowest, v), max(highest, v)
	}
	if lowest > low+4 || highest < high-5 {
		t.Errorf("Num covered only [%d, %d] of [%d, %d)", lowest, highest, low, high)
	}
	if got := r.Num(5, 5); got != 5 {
		t.Errorf("Num of an empty range = %d", got)
	}
	if got := r.Num(fixed.Min, fixed.Max); got == fixed.Max {
		t.Error("Num returned its excluded end")
	}
	var quadrants [4]int
	for range 40000 {
		quadrants[r.Angle()>>30]++
	}
	for q, c := range quadrants {
		if math.Abs(float64(c)/40000-0.25) > 0.01 {
			t.Errorf("quadrant %d got %d of 40000 angles", q, c)
		}
	}
}

func TestBoolAndChance(t *testing.T) {
	t.Parallel()
	r := New(3)
	heads, hits, never, always := 0, 0, 0, 0
	for range 100000 {
		if r.Bool() {
			heads++
		}
		if r.Chance(1, 4) {
			hits++
		}
		if r.Chance(0, 4) {
			never++
		}
		if r.Chance(4, 4) {
			always++
		}
	}
	if math.Abs(float64(heads)/100000-0.5) > 0.01 || math.Abs(float64(hits)/100000-0.25) > 0.01 {
		t.Errorf("Bool gave %d heads and Chance(1, 4) gave %d hits of 100000", heads, hits)
	}
	if never != 0 || always != 100000 {
		t.Errorf("Chance(0, 4) hit %d times and Chance(4, 4) hit %d times", never, always)
	}
}

func TestShuffleIsAPermutationAndUniform(t *testing.T) {
	t.Parallel()
	r := New(4)
	counts := map[[3]int]int{}
	const trials = 120000
	for range trials {
		items := [3]int{0, 1, 2}
		r.Shuffle(len(items), func(i, j int) { items[i], items[j] = items[j], items[i] })
		counts[items]++
	}
	if len(counts) != 6 {
		t.Fatalf("Shuffle produced %d of 6 orders", len(counts))
	}
	for order, c := range counts {
		if math.Abs(float64(c)/trials-1.0/6) > 0.006 {
			t.Errorf("order %v came up %d times of %d", order, c, trials)
		}
	}
	items := make([]int, 100)
	for i := range items {
		items[i] = i
	}
	r.Shuffle(len(items), func(i, j int) { items[i], items[j] = items[j], items[i] })
	seen := make([]bool, len(items))
	for _, v := range items {
		seen[v] = true
	}
	for v, ok := range seen {
		if !ok {
			t.Fatalf("item %d vanished", v)
		}
	}
	r.Shuffle(0, func(int, int) { t.Fatal("swapped with no items") })
	r.Shuffle(1, func(int, int) { t.Fatal("swapped one item") })
}

func TestPickAndSplit(t *testing.T) {
	t.Parallel()
	r := New(6)
	words := []string{"a", "b", "c"}
	seen := map[string]bool{}
	for range 200 {
		seen[Pick(&r, words)] = true
	}
	if len(seen) != 3 {
		t.Errorf("Pick chose %d of 3 items", len(seen))
	}
	// A split stream does not move when the parent draws more.
	parent := New(8)
	child := parent.Split()
	first := child.Uint64()
	parent.Uint64()
	parent.Uint64()
	again := New(8)
	child2 := again.Split()
	if child2.Uint64() != first {
		t.Error("the split stream depends on later draws of the parent")
	}
	if parent.State() == again.State() {
		t.Error("the parent drew nothing after the split")
	}
}

func TestInvalidArgumentsGiveDefinedResultsWithoutDrawing(t *testing.T) {
	t.Parallel()
	r := New(1)
	before := r.State()
	if r.IntN(0) != 0 || r.IntN(-5) != 0 {
		t.Error("IntN of a size that is not positive is not 0")
	}
	if r.Range(3, 3) != 3 || r.Range(5, 2) != 5 {
		t.Error("Range of an empty range is not low")
	}
	if r.Chance(1, 0) || r.Chance(1, -2) {
		t.Error("Chance with no denominator is true")
	}
	if got := Pick(&r, []string(nil)); got != "" {
		t.Errorf("Pick of nothing = %q", got)
	}
	if r.State() != before {
		t.Error("a call with an invalid argument drew a number")
	}
}

// A hash over many draws is the same on every target. It is checked natively and as WebAssembly.
func TestGoldenStream(t *testing.T) {
	t.Parallel()
	r := New(42)
	var got [4]uint32
	for i := range got {
		got[i] = r.Uint32()
	}
	if want := [4]uint32{0xc2f57bd6, 0x6b07c4a9, 0x72b7b29b, 0x44215383}; got != want {
		t.Errorf("the first draws of seed 42 are %#x, want %#x", got, want)
	}
	h := uint64(14695981039346656037)
	mix := func(v uint64) { h = (h ^ v) * 1099511628211 }
	r = New(42)
	for range 20000 {
		mix(r.Uint64())
		mix(uint64(r.IntN(1000)))
		mix(uint64(r.Range(-50, 50) + 50)) // #nosec G115 -- the value is not negative.
		mix(uint64(r.Num(fixed.FromInt(-4), fixed.FromInt(4))))
		mix(uint64(r.Angle()))
		mix(uint64(r.IntN(1 << 40)))
	}
	if h != goldenHash {
		t.Errorf("golden hash = %#x, want %#x", h, uint64(goldenHash))
	}
}

const goldenHash = 0x353cd2b33b7b76e0

var sinkU32 uint32

func BenchmarkUint32(b *testing.B) {
	r := New(1)
	for range b.N {
		sinkU32 += r.Uint32()
	}
}

func BenchmarkIntN(b *testing.B) {
	r := New(1)
	for i := range b.N {
		sinkU32 += uint32(r.IntN(1000 + i&7)) // #nosec G115 -- the value is below 1008.
	}
}

// The standard library's PCG is the reference for speed.
func BenchmarkStdPCGUint32(b *testing.B) {
	r := rand.New(rand.NewPCG(1, 2))
	for range b.N {
		sinkU32 += r.Uint32()
	}
}
