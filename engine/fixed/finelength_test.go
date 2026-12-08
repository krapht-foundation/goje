package fixed

import (
	"math"
	"math/big"
	"testing"
)

func TestFineVec2WithLengthIsWithinOneUnitOfTheExactComponent(t *testing.T) {
	t.Parallel()
	ss := fineSamples()
	lengths := []Fine{1, FineOne, -FineOne, FineFromInt(5), FineFromInt(-300), FineOne / 3, 1 << 60}
	for i, x := range ss {
		for _, y := range ss[i%7 : min(len(ss), i%7+25)] {
			for _, n := range lengths {
				got := FineVec2{x, y}.WithLength(n)
				if x == 0 && y == 0 {
					if got != (FineVec2{}) {
						t.Fatalf("zero vector gave %v", got)
					}
					continue
				}
				// exact = c·n/√(x²+y²), with 300 bits of precision.
				sq := new(big.Float).SetPrec(300).SetInt(new(big.Int).Add(
					new(big.Int).Mul(big.NewInt(int64(x)), big.NewInt(int64(x))),
					new(big.Int).Mul(big.NewInt(int64(y)), big.NewInt(int64(y)))))
				root := new(big.Float).SetPrec(300).Sqrt(sq)
				for k, c := range []Fine{x, y} {
					exact := new(big.Float).SetPrec(300).Mul(
						new(big.Float).SetPrec(300).SetInt64(int64(c)),
						new(big.Float).SetPrec(300).SetInt64(int64(n)))
					exact.Quo(exact, root)
					diff := new(big.Float).SetPrec(300).Sub(
						new(big.Float).SetPrec(300).SetInt64([]int64{int64(got.X), int64(got.Y)}[k]), exact)
					d, _ := diff.Float64()
					if math.Abs(d) > 1 {
						t.Fatalf("%v.WithLength(%d) component %d is %d, exact %s",
							FineVec2{x, y}, n, k, []Fine{got.X, got.Y}[k], exact.Text('f', 3))
					}
				}
			}
		}
	}
}

func TestFineVec2WithLengthKnownValues(t *testing.T) {
	t.Parallel()
	v := FineVec2{FineFromInt(3), FineFromInt(4)}
	if got, want := v.WithLength(
		FineFromInt(10),
	), (FineVec2{FineFromInt(6), FineFromInt(8)}); got != want {
		t.Errorf("3-4-5 at 10: %v, want %v", got, want)
	}
	if got, want := v.WithLength(FineFromInt(-5)), v.Neg(); got != want {
		t.Errorf("3-4-5 at −5: %v, want %v", got, want)
	}
	if got := v.WithLength(0); got != (FineVec2{}) {
		t.Errorf("length 0: %v", got)
	}
	if got := (FineVec2{1, 0}).WithLength(FineFromInt(7)); got != (FineVec2{FineFromInt(7), 0}) {
		t.Errorf("one unit of the Fine along x: %v", got)
	}
	// At the largest length the components are −n/√2, saturated nowhere.
	huge := FineVec2{math.MaxInt64, math.MaxInt64}.WithLength(math.MinInt64)
	if want := Fine(-6521908912666391106); huge.X < want-2 || huge.X > want+2 || huge.Y != huge.X {
		t.Errorf("largest vector at the most negative length: %v, want %d", huge, want)
	}
}

func TestFineRoundIsNearestWithTiesAwayFromZero(t *testing.T) {
	t.Parallel()
	half := FineOne / 2
	cases := []struct {
		f    Fine
		want int
	}{
		{0, 0},
		{1, 0},
		{-1, 0},
		{half - 1, 0},
		{half, 1},
		{-half, -1},
		{-half + 1, 0},
		{FineFromInt(3) + half, 4},
		{FineFromInt(-3) - half, -4},
		{FineFromInt(-3) - half + 1, -3},
		{FineFromInt(7), 7},
		{math.MaxInt64, 1 << 31},
		{math.MinInt64, -(1 << 31)},
	}
	for _, c := range cases {
		if got := c.f.Round(); got != c.want {
			t.Errorf("Fine(%d).Round() = %d, want %d", int64(c.f), got, c.want)
		}
	}
	if (-FineOne-half+1).Round() != -1 || (-FineOne-half).Round() != -2 {
		t.Error("negative ties are not away from zero")
	}
}

// WithLength rounds once and Normalize().Scale rounds the direction first, so the two differ
// by the direction's error times the length; a game with a pinned hash must not swap them.
func TestFineVec2WithLengthDiffersFromNormalizeScaleWithinABound(t *testing.T) {
	t.Parallel()
	ss := fineSamples()
	differ := 0
	for i, x := range ss {
		for _, y := range ss[i%7 : min(len(ss), i%7+25)] {
			for _, n := range []Fine{FineOne / 3, FineFromInt(5), FineFromInt(-300), FineFromInt(40000)} {
				v := FineVec2{x, y}
				a, b := v.WithLength(n), v.Normalize().Scale(n)
				// Normalize is within 0.51 units, which Scale multiplies by |n|, and each side adds
				// at most one unit of its own rounding.
				bound := 0.51*math.Abs(float64(n)/fineScale) + 2
				for k, d := range []Fine{a.X - b.X, a.Y - b.Y} {
					if math.Abs(float64(d)) > bound {
						t.Fatalf(
							"%v.WithLength(%v) component %d differs from Normalize().Scale by %v, bound %v",
							v,
							n,
							k,
							d,
							bound,
						)
					}
					if d != 0 {
						differ++
					}
				}
			}
		}
	}
	if differ == 0 {
		t.Fatal("WithLength and Normalize().Scale never differ, so the documented caveat is stale")
	}
}
