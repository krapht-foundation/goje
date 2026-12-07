// Package ode integrates ordinary differential equations and solves small linear systems in
// fixed.Fine, for a simulation of a mechanical system such as a pendulum, a spring, or a
// vehicle that must give the same bits on every desktop and browser target. It uses only
// integer arithmetic, so one history of inputs gives one state, and it allocates nothing
// after NewRK4. See specs/ode-v1.md for the rules and docs/simulation.md for a guide.
//
// A system is a state y of Fine values and a Derivative that fills dy with the rate of
// change of each. RK4.Step advances the state by a time step h, and a game calls it a few
// times a tick, with h the tick's duration divided by the number of substeps. A pendulum of
// length L, with angle θ from the downward vertical, has the state [θ, ω] and the
// derivative [ω, −(g/L) sin θ]:
//
//	g := fixed.FineFromRatio(981, 100) // Metres per second squared.
//	f := func(dy, y []fixed.Fine) {
//		sin, _ := fixed.FineSinCos(y[0])
//		dy[0] = y[1]
//		dy[1] = g.Mul(sin).Neg()
//	}
//	y := []fixed.Fine{fixed.FineHalfPi, 0}
//	rk := ode.NewRK4(len(y))
//	h := fixed.FineFromRatio(1, 240) // Four substeps of a tick at 60 Hz.
//	for range 240 {
//		rk.Step(f, y, h)
//	}
//
// When the accelerations depend on each other, as in a double pendulum, f assembles the mass
// matrix and the forces and calls Solve for the accelerations.
//
// The package has one integrator, the classic fourth-order Runge-Kutta, and one solver, for
// a dense system with partial pivoting. It has no other integrator such as RK2 or Verlet, no
// adaptive step, no fixed-size generic version of RK4, and no matrix type. The state is a
// slice, and a system with more structure keeps its own.
package ode
