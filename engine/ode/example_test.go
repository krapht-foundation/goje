package ode_test

import (
	"fmt"

	"github.com/krapht-foundation/goje/engine/fixed"
	"github.com/krapht-foundation/goje/engine/ode"
)

// A pendulum of length 1 m released from a quarter turn, integrated for a second at four
// substeps of a 60 Hz tick.
func Example() {
	g := fixed.FineFromRatio(981, 100)
	f := func(dy, y []fixed.Fine) {
		sin, _ := fixed.FineSinCos(y[0])
		dy[0] = y[1]
		dy[1] = g.Mul(sin).Neg()
	}
	y := []fixed.Fine{fixed.FineHalfPi, 0}
	rk := ode.NewRK4(len(y))
	h := fixed.FineFromRatio(1, 240)
	for range 240 {
		rk.Step(f, y, h)
	}
	fmt.Printf("angle %.4f rad, speed %.4f rad/s\n", y[0].Float64(), y[1].Float64())
	// Output: angle -1.4050 rad, speed -1.7993 rad/s
}

// A double pendulum needs the accelerations from a linear system, which Solve finds.
func ExampleSolve() {
	a := []fixed.Fine{
		fixed.FineFromInt(2), fixed.FineFromInt(1),
		fixed.FineFromInt(1), fixed.FineFromInt(3),
	}
	b := []fixed.Fine{fixed.FineFromInt(5), fixed.FineFromInt(10)}
	if ode.Solve(a, b, 2) {
		fmt.Println(b[0].Float64(), b[1].Float64())
	}
	// Output: 1 3
}
