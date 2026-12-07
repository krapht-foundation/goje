package ode

import "github.com/krapht-foundation/goje/engine/fixed"

// Solve solves the n×n linear system A×x = b by Gaussian elimination with partial pivoting.
// a holds A row by row, so a[i*n+j] is the entry of row i and column j, and b holds the right
// side. Both are overwritten: on success Solve returns true and the solution x is in b. When a
// pivot is exactly zero, which is when A is singular to the resolution of a Fine, it returns
// false and leaves a and b in an unspecified state. It allocates nothing.
//
// Every product and quotient rounds to the nearest 2⁻³² and saturates, so a system with a
// huge right side or a nearly singular matrix gives a clamped or large wrong answer and
// never panics or wraps; the caller decides what is too large. Because the elimination
// divides by pivots, the rounding of the factors grows as the pivots shrink, like the
// error of any solver in the condition number of the matrix, with 2⁻³² as the unit. A test
// measures it for n from 2 to 8, the largest size tried, on random matrices with entries in
// [−1, 1], a dominant diagonal, and unknowns in [−4, 4], where the worst of 300 systems of
// each size is below 2×10⁻⁹, and on the Hilbert matrix, whose condition number is 1.6×10⁴ at
// order 4, 4.8×10⁵ at order 5, and 1.5×10⁷ at order 6, where the error of the unknowns is
// 0 (exact), 4×10⁻⁵, and 10⁻³. Keep the entries and the unknowns well inside ±2³¹÷n. The
// mass matrix of a mechanical system of a few bodies is far better conditioned than these.
//
// Solve panics if a does not have n×n entries or b does not have n, which is a programming
// error that no input of a game can cause.
func Solve(a, b []fixed.Fine, n int) bool {
	if n < 0 || len(a) != n*n || len(b) != n {
		panic("ode: wrong system size") //nolint:forbidigo // A programming error.
	}
	for col := range n {
		pivot := col
		for row := col + 1; row < n; row++ {
			if a[row*n+col].Abs() > a[pivot*n+col].Abs() {
				pivot = row
			}
		}
		if a[pivot*n+col] == 0 {
			return false
		}
		if pivot != col {
			// The columns before col hold zeros that the back substitution never reads.
			for k := col; k < n; k++ {
				a[pivot*n+k], a[col*n+k] = a[col*n+k], a[pivot*n+k]
			}
			b[pivot], b[col] = b[col], b[pivot]
		}
		for row := col + 1; row < n; row++ {
			factor := a[row*n+col].Div(a[col*n+col])
			for k := col + 1; k < n; k++ {
				a[row*n+k] = a[row*n+k].Sub(factor.Mul(a[col*n+k]))
			}
			b[row] = b[row].Sub(factor.Mul(b[col]))
		}
	}
	for row := n - 1; row >= 0; row-- {
		sum := b[row]
		for k := row + 1; k < n; k++ {
			sum = sum.Sub(a[row*n+k].Mul(b[k]))
		}
		b[row] = sum.Div(a[row*n+row])
	}
	return true
}
