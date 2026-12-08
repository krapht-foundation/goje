package collidebench_test

import (
	"testing"

	"github.com/krapht-foundation/goje/internal/collidebench"
)

func TestSceneIsDeterministicAndKeepsBodiesOutOfSolids(t *testing.T) {
	t.Parallel()

	run := func() uint64 {
		scene, err := collidebench.New()
		if err != nil {
			t.Fatal(err)
		}
		// Step reports an error if any body ever overlaps a solid.
		for range 200 {
			if _, _, err := scene.Step(); err != nil {
				t.Fatal(err)
			}
		}
		return scene.Hash()
	}
	if first, second := run(), run(); first != second {
		t.Errorf("hashes differ between identical runs: %#x and %#x", first, second)
	}
}

func TestStepDoesNotAllocateOnceWarm(t *testing.T) {
	scene, err := collidebench.New()
	if err != nil {
		t.Fatal(err)
	}
	for range 20 {
		if _, _, err := scene.Step(); err != nil {
			t.Fatal(err)
		}
	}
	if allocs := testing.AllocsPerRun(20, func() {
		if _, _, err := scene.Step(); err != nil {
			t.Fatal(err)
		}
	}); allocs != 0 {
		t.Errorf("Step allocated %v times per tick, want 0", allocs)
	}
}

func TestCastsAreDeterministicAndDoNotAllocate(t *testing.T) {
	run := func() uint64 {
		scene, err := collidebench.New()
		if err != nil {
			t.Fatal(err)
		}
		for range 100 {
			if _, _, err := scene.Step(); err != nil {
				t.Fatal(err)
			}
			if _, err := scene.Cast(); err != nil {
				t.Fatal(err)
			}
		}
		if allocs := testing.AllocsPerRun(10, func() {
			if _, err := scene.Cast(); err != nil {
				t.Fatal(err)
			}
		}); allocs != 0 {
			t.Errorf("Cast allocated %v times per tick, want 0", allocs)
		}
		return scene.CastHash()
	}
	if first, second := run(), run(); first != second || first == 0 {
		t.Errorf("cast hashes %#x and %#x, want equal and nonzero", first, second)
	}
}

// TestRoundScenesAreDeterministicAndPinned pins the state of the round scene and of its
// box twin after 100 ticks. The hashes hold on every target, so a change to the rules for
// round shapes shows here and not only in a benchmark that nobody compares by hand.
func TestRoundScenesAreDeterministicAndPinned(t *testing.T) {
	for _, tc := range []struct {
		name         string
		round        bool
		hash, casted uint64
	}{
		{"round", true, 7189893850249636387, 13094578293569001895},
		{"boxes", false, 10881503074226782087, 12689983604232401734},
	} {
		t.Run(tc.name, func(t *testing.T) {
			scene, err := collidebench.NewRound(tc.round)
			if err != nil {
				t.Fatal(err)
			}
			step := func() {
				if _, _, err := scene.Step(); err != nil {
					t.Fatal(err)
				}
				if _, err := scene.Cast(); err != nil {
					t.Fatal(err)
				}
			}
			for range 100 {
				step()
			}
			if scene.Hash() != tc.hash || scene.CastHash() != tc.casted {
				t.Errorf("hashes %d and %d, want %d and %d",
					scene.Hash(), scene.CastHash(), tc.hash, tc.casted)
			}
			if allocs := testing.AllocsPerRun(10, step); allocs != 0 {
				t.Errorf("a warm tick allocated %v times, want 0", allocs)
			}
		})
	}
}
