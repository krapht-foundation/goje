package ode_test

import (
	"math"
	"testing"

	"github.com/krapht-foundation/goje/engine/fixed"
	"github.com/krapht-foundation/goje/engine/ode"
)

func TestSolveFindsKnownSolutions(t *testing.T) {
	t.Parallel()
	// 2x + y − z = 8, −3x − y + 2z = −11, −2x + y + 2z = −3 has the solution (2, 3, −1) and
	// needs a row swap, because the first pivot is not the largest.
	a := []fixed.Fine{
		fine(2), fine(1), fine(-1),
		fine(-3), fine(-1), fine(2),
		fine(-2), fine(1), fine(2),
	}
	b := []fixed.Fine{fine(8), fine(-11), fine(-3)}
	if !ode.Solve(a, b, 3) {
		t.Fatal("Solve reported a singular matrix")
	}
	for i, want := range []float64{2, 3, -1} {
		if got := b[i].Float64(); math.Abs(got-want) > 1e-8 {
			t.Errorf("x[%d] = %v, want %v", i, got, want)
		}
	}
	// A zero on the diagonal needs the pivot to come from a lower row.
	a, b = []fixed.Fine{0, fine(1), fine(1), 0}, []fixed.Fine{fine(3), fine(5)}
	if !ode.Solve(a, b, 2) || b[0] != fine(5) || b[1] != fine(3) {
		t.Errorf("the swap system gave %v", b)
	}
	// One equation, and none.
	a, b = []fixed.Fine{fine(4)}, []fixed.Fine{fine(2)}
	if !ode.Solve(a, b, 1) || b[0] != fine(0.5) {
		t.Errorf("1×1 gave %v", b)
	}
	if !ode.Solve(nil, nil, 0) {
		t.Error("the empty system is not solvable")
	}
}

func TestSolveReportsASingularMatrix(t *testing.T) {
	t.Parallel()
	for name, a := range map[string][]fixed.Fine{
		"zero":        {0, 0, 0, 0},
		"dependent":   {fine(1), fine(2), fine(2), fine(4)},
		"zero column": {fine(1), 0, fine(3), 0},
		"zero last":   {fine(1), fine(2), 0, 0},
	} {
		if ode.Solve(a, []fixed.Fine{fine(1), fine(1)}, 2) {
			t.Errorf("%s: Solve solved a singular matrix", name)
		}
	}
}

func TestSolveSaturatesForAHugeRightSide(t *testing.T) {
	t.Parallel()
	a := []fixed.Fine{fine(0.5), fine(0.25), fine(0.25), fine(0.5)}
	b := []fixed.Fine{math.MaxInt64, math.MinInt64}
	if !ode.Solve(a, b, 2) { // No panic, and a defined answer.
		t.Fatal("Solve failed")
	}
	if b[0] != math.MaxInt64 || b[1] != math.MinInt64 {
		t.Errorf("a huge right side gave %v, want the limits", b)
	}
	// A tiny pivot makes the quotient saturate instead of wrapping.
	a, b = []fixed.Fine{1, 0, 0, 1}, []fixed.Fine{fine(1e6), fine(-1e6)}
	if !ode.Solve(a, b, 2) || b[0] != math.MaxInt64 || b[1] != math.MinInt64 {
		t.Errorf("a tiny pivot gave %v", b)
	}
}

func TestSolveErrorOnRandomAndIllConditionedMatrices(t *testing.T) {
	t.Parallel()
	state := uint64(2024)
	uniform := func() float64 {
		state = state*6364136223846793005 + 1442695040888963407
		return float64(state>>11)/(1<<53)*2 - 1
	}
	for _, n := range []int{2, 3, 4, 6, 8} {
		worst := 0.0
		for range 300 {
			a := make([]fixed.Fine, n*n)
			af := make([]float64, n*n)
			xs := make([]float64, n)
			for i := range xs {
				xs[i] = uniform() * 4
				for j := range n {
					v := uniform()
					if i == j {
						v += math.Copysign(float64(n)/2, v) // A dominant diagonal.
					}
					a[i*n+j], af[i*n+j] = fine(v), fine(v).Float64()
				}
			}
			b := make([]fixed.Fine, n)
			for i := range b {
				rhs := 0.0
				for j := range n {
					rhs += af[i*n+j] * xs[j]
				}
				b[i] = fine(rhs)
			}
			if !ode.Solve(a, b, n) {
				t.Fatal("Solve failed on a dominant matrix")
			}
			for i := range b {
				worst = max(worst, math.Abs(b[i].Float64()-xs[i]))
			}
		}
		t.Logf("n = %d: worst error %.3g", n, worst)
		if worst > 3e-8 {
			t.Errorf("n = %d: error %.3g, want at most 3e-8", n, worst)
		}
	}
	// The Hilbert matrix has a condition number of 1.6×10⁴ at order 4, 4.8×10⁵ at order 5, and
	// 1.5×10⁷ at order 6. The right side is the product with (1, …, 1) of the rounded matrix,
	// so the exact answer is all ones.
	for _, c := range []struct {
		n     int
		limit float64
	}{{4, 1e-5}, {5, 2e-4}, {6, 5e-3}} {
		n := c.n
		a := make([]fixed.Fine, n*n)
		b := make([]fixed.Fine, n)
		for i := range n {
			var sum fixed.Fine
			for j := range n {
				v := fine(1 / float64(i+j+1))
				a[i*n+j] = v
				sum = sum.Add(v)
			}
			b[i] = sum
		}
		if !ode.Solve(a, b, n) {
			t.Fatalf("Hilbert %d: Solve failed", n)
		}
		worst := 0.0
		for i := range b {
			worst = max(worst, math.Abs(b[i].Float64()-1))
		}
		t.Logf("Hilbert %d: worst error %.3g", n, worst)
		if worst > c.limit {
			t.Errorf("Hilbert %d: error %.3g, want at most %.3g", n, worst, c.limit)
		}
	}
}
