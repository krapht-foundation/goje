package ode

import "github.com/krapht-foundation/goje/engine/fixed"

// Derivative fills dy with the derivative of the state y with respect to time, element by
// element: dy[i] is the rate of change of y[i]. It must write every element of dy, must not
// change y, and must not keep either slice, because both are scratch space of the integrator
// and have the length it was made for.
//
// The system is autonomous: the derivative is a function of y alone. A system that depends
// on time, such as a force that follows a schedule, carries the time as one more element of
// the state, with derivative FineOne.
type Derivative func(dy, y []fixed.Fine)

// RK4 integrates a system of a fixed number of variables with the classic fourth-order
// Runge-Kutta method. It owns its scratch space, so Step allocates nothing. Make one with
// NewRK4; a value is not safe for concurrent use, and it holds no state between steps, so a
// game may share one among systems of the same size and copy nothing into a save.
type RK4 struct {
	n                   int
	k1, k2, k3, k4, tmp []fixed.Fine
}

// NewRK4 returns an integrator for states of n variables.
func NewRK4(n int) *RK4 {
	buf := make([]fixed.Fine, 5*n)
	return &RK4{
		n,
		buf[:n:n],
		buf[n : 2*n : 2*n],
		buf[2*n : 3*n : 3*n],
		buf[3*n : 4*n : 4*n],
		buf[4*n:],
	}
}

// Step advances y by h in place, with
//
//	y ← y + h×(k1 + 2×k2 + 2×k3 + k4)÷6
//
// where k1 is the derivative at y, k2 and k3 are the derivatives at the midpoint reached
// with k1 and then with k2, and k4 is the derivative at the end reached with k3. The local
// error is of order h⁵ and the error over a fixed time of order h⁴: halving h divides the
// error of a smooth system by about 16, until it reaches the rounding floor of about 2⁻³²
// per operation. Every product rounds to the nearest unit and saturates, so a state that
// leaves the Fine range sticks at its limit, the same on every target.
//
// The half steps are the product of a derivative and h, halved with ties away from zero, and
// not a product with a rounded h÷2, so an odd h in raw units keeps both half steps exact to
// within a unit and unbiased. A negative h integrates backward.
//
// Step panics if the length of y is not the n that NewRK4 was given, which is a programming
// error that no input of a game can cause.
func (r *RK4) Step(f Derivative, y []fixed.Fine, h fixed.Fine) {
	if len(y) != r.n {
		panic("ode: wrong state length") //nolint:forbidigo // A programming error.
	}
	f(r.k1, y)
	r.stage(f, r.k2, y, r.k1, h)
	r.stage(f, r.k3, y, r.k2, h)
	r.advance(y, r.k3, h, false)
	f(r.k4, r.tmp)
	six := fixed.FineFromInt(6)
	for i := range y {
		// The product with h comes before the division by six, so the division's rounding
		// is a sixth of a unit of the weighted sum and not a unit.
		sum := r.k1[i].Add(r.k2[i]).Add(r.k2[i]).Add(r.k3[i]).Add(r.k3[i]).Add(r.k4[i])
		y[i] = y[i].Add(sum.Mul(h).Div(six))
	}
}

// stage evaluates f at the midpoint y + h×k÷2 into out.
func (r *RK4) stage(f Derivative, out, y, k []fixed.Fine, h fixed.Fine) {
	r.advance(y, k, h, true)
	f(out, r.tmp)
}

// advance sets tmp = y + h×k, or y + h×k÷2 when half is set.
func (r *RK4) advance(y, k []fixed.Fine, h fixed.Fine, half bool) {
	for i := range y {
		d := k[i].Mul(h)
		if half {
			d = halve(d)
		}
		r.tmp[i] = y[i].Add(d)
	}
}

// halve returns f÷2 rounded to the nearest unit with ties away from zero, so that the
// midpoint stages carry no bias toward either sign.
func halve(f fixed.Fine) fixed.Fine {
	if f < 0 {
		m := -uint64(f)                // #nosec G115 -- the two's complement negation is the magnitude.
		return -fixed.Fine(m>>1 + m&1) // #nosec G115 -- the half is at most 2^62.
	}
	return f>>1 + f&1
}
