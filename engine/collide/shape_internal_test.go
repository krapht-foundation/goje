package collide

import (
	"math/big"
	"math/bits"
	"math/rand/v2"
	"testing"
)

func TestIsqrtCeilIsTheSmallestRootThatCoversTheValue(t *testing.T) {
	t.Parallel()

	rng := rand.New(rand.NewPCG(3, 4))
	check := func(hi, lo uint64) {
		t.Helper()
		n := new(big.Int).Lsh(new(big.Int).SetUint64(hi), 64)
		n.Add(n, new(big.Int).SetUint64(lo))
		got := new(big.Int).SetUint64(isqrtCeil(hi, lo))
		want := new(big.Int).Sqrt(n)
		if new(big.Int).Mul(want, want).Cmp(n) < 0 {
			want.Add(want, big.NewInt(1))
		}
		if got.Cmp(want) != 0 {
			t.Fatalf("isqrtCeil(%d, %d) = %v, want %v", hi, lo, got, want)
		}
	}
	for _, n := range []uint64{0, 1, 2, 3, 4, 15, 16, 17, 1<<32 - 1, 1 << 32, 1<<63 + 1} {
		check(0, n)
	}
	for range 20000 {
		check(rng.Uint64N(1<<10), rng.Uint64())
		check(0, rng.Uint64()>>uint(rng.IntN(64)))
	}
	// Perfect squares and their neighbours, up to the largest the casts produce.
	for range 2000 {
		s := rng.Uint64N(1 << 37)
		hi, lo := mul(s, s)
		check(hi, lo)
		check(hi, lo+1)
		if lo > 0 {
			check(hi, lo-1)
		}
	}
}

func mul(a, b uint64) (hi, lo uint64) {
	return bits.Mul64(a, b)
}
