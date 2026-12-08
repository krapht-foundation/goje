package rng_test

import (
	"slices"
	"testing"

	"github.com/krapht-foundation/goje/engine/rng"
)

func TestPermIsPinnedOnEveryTarget(t *testing.T) {
	r := rng.New(42)
	want := []int{6, 0, 4, 9, 2, 5, 1, 8, 3, 7}
	if got := r.Perm(10); !slices.Equal(got, want) {
		t.Fatalf("Perm(10) of seed 42 is %v, want %v", got, want)
	}
	if r.State() != 3901939040940220763 {
		t.Fatalf("Perm drew to state %d", r.State())
	}
}

func TestPermIsTheFisherYatesOfShuffle(t *testing.T) {
	a, b := rng.New(7), rng.New(7)
	want := []int{0, 1, 2, 3, 4, 5, 6, 7}
	a.Shuffle(len(want), func(i, j int) { want[i], want[j] = want[j], want[i] })
	if got := b.Perm(8); !slices.Equal(got, want) || a.State() != b.State() {
		t.Fatalf("Perm %v, Shuffle of the identity %v", got, want)
	}
}

func TestPermIntoReusesTheSliceAndHandlesNothing(t *testing.T) {
	r := rng.New(1)
	p := make([]int, 50)
	for range 20 {
		r.PermInto(p)
		sorted := slices.Clone(p)
		slices.Sort(sorted)
		for i, v := range sorted {
			if v != i {
				t.Fatalf("%v is not a permutation", p)
			}
		}
	}
	if n := testing.AllocsPerRun(50, func() { r.PermInto(p) }); n > 1 {
		t.Fatalf("PermInto allocates %v times", n)
	}
	before := r.State()
	if len(r.Perm(0)) != 0 || len(r.Perm(-3)) != 0 || len(r.Perm(1)) != 1 || r.State() != before {
		t.Fatal("Perm of fewer than two items must be empty or {0} and draw nothing")
	}
}
