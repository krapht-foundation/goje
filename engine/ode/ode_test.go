package ode_test

import (
	"hash/fnv"
	"math"
	"testing"

	"github.com/krapht-foundation/goje/engine/fixed"
	"github.com/krapht-foundation/goje/engine/ode"
)

func fine(v float64) fixed.Fine {
	f, ok := fixed.FineFromFloat(v)
	if !ok {
		panic("out of range")
	}
	return f
}

// oscillator is y” = −y as a first-order system.
func oscillator(dy, y []fixed.Fine) {
	dy[0] = y[1]
	dy[1] = y[0].Neg()
}

func TestRK4ConvergesAtFourthOrder(t *testing.T) {
	t.Parallel()
	// Over 4 time units the error at h = 1/4 is 10⁻⁴ and falls by 16 for each halving, until
	// it nears the rounding floor of 10⁻⁹ and the ratio decays.
	errorAt := func(steps int) float64 {
		y := []fixed.Fine{fixed.FineOne, 0}
		rk := ode.NewRK4(2)
		h := fixed.FineFromRatio(4, int64(steps))
		for range steps {
			rk.Step(oscillator, y, h)
		}
		return math.Hypot(y[0].Float64()-math.Cos(4), y[1].Float64()+math.Sin(4))
	}
	prev := errorAt(16)
	for _, steps := range []int{32, 64, 128} {
		next := errorAt(steps)
		ratio := prev / next
		t.Logf("steps %d: error %.3g, ratio %.2f", steps, next, ratio)
		if ratio < 14 || ratio > 18 {
			t.Errorf("halving h to 4/%d divided the error by %.2f, want 14 to 18", steps, ratio)
		}
		prev = next
	}
}

func TestRK4TrajectoryMirrorsExactlyForAnOddDerivative(t *testing.T) {
	t.Parallel()
	// The rounding of every product and half step is symmetric, so a mirrored start gives the
	// bit-for-bit mirrored path, including for a step that is odd in raw units.
	h := fixed.Fine(17894997) // Odd, about 1/240.
	a, b := []fixed.Fine{fine(0.7), fine(-0.2)}, []fixed.Fine{fine(-0.7), fine(0.2)}
	rk := ode.NewRK4(2)
	for i := range 20000 {
		rk.Step(oscillator, a, h)
		rk.Step(oscillator, b, h)
		if a[0] != -b[0] || a[1] != -b[1] {
			t.Fatalf("step %d: %v and %v are not mirrors", i, a, b)
		}
	}
}

func TestRK4SaturatesInsteadOfWrapping(t *testing.T) {
	t.Parallel()
	// y' = y² blows up in finite time, and the state must stick at the limit.
	y := []fixed.Fine{fixed.FineOne}
	rk := ode.NewRK4(1)
	for range 200 {
		rk.Step(func(dy, y []fixed.Fine) { dy[0] = y[0].Mul(y[0]) }, y, fixed.FineFromRatio(1, 8))
	}
	if y[0] != math.MaxInt64 {
		t.Errorf("a diverging state is %d, want the maximum", y[0])
	}
}

func TestRK4PanicsOnAStateOfTheWrongLength(t *testing.T) {
	t.Parallel()
	defer func() {
		if recover() == nil {
			t.Error("Step with a wrong length did not panic")
		}
	}()
	ode.NewRK4(2).Step(oscillator, make([]fixed.Fine, 3), fixed.FineOne)
}

func TestRK4AndSolveDoNotAllocate(t *testing.T) {
	// Not parallel: AllocsPerRun measures the whole process.
	y := []fixed.Fine{fine(0.3), fine(0.1)}
	rk := ode.NewRK4(2)
	h := fixed.FineFromRatio(1, 240)
	if n := testing.AllocsPerRun(100, func() { rk.Step(pendulum, y, h) }); n != 0 {
		t.Errorf("Step allocates %v times", n)
	}
	a := []fixed.Fine{fine(2), fine(1), fine(1), fine(3)}
	b := []fixed.Fine{fine(1), fine(2)}
	if n := testing.AllocsPerRun(100, func() {
		a[0], a[1], a[2], a[3] = fine(2), fine(1), fine(1), fine(3)
		_ = ode.Solve(a, b, 2)
	}); n != 0 {
		t.Errorf("Solve allocates %v times", n)
	}
}

var gravity = fixed.FineFromRatio(981, 100)

// pendulum is θ” = −g sin θ for a pendulum of length 1.
func pendulum(dy, y []fixed.Fine) {
	s, _ := fixed.FineSinCos(y[0])
	dy[0] = y[1]
	dy[1] = gravity.Mul(s).Neg()
}

// pendulumEnergy is the energy per unit mass: ½ω² + g(1 − cos θ).
func pendulumEnergy(y []fixed.Fine) float64 {
	return 0.5*y[1].Float64()*y[1].Float64() + 9.81*(1-math.Cos(y[0].Float64()))
}

func TestPendulumKeepsItsEnergyAndFollowsAFloatReference(t *testing.T) {
	t.Parallel()
	// A swing from 2 rad, far from the small-angle regime, for 60 s at 240 steps a second.
	y := []fixed.Fine{fine(2), 0}
	ref := [2]float64{2, 0}
	rk := ode.NewRK4(2)
	h := fixed.FineFromRatio(1, 240)
	hf := h.Float64()
	e0 := pendulumEnergy(y)
	drift, gap := 0.0, 0.0
	rhs := func(v [2]float64) [2]float64 { return [2]float64{v[1], -9.81 * math.Sin(v[0])} }
	for range 60 * 240 {
		rk.Step(pendulum, y, h)
		k1 := rhs(ref)
		k2 := rhs([2]float64{ref[0] + hf/2*k1[0], ref[1] + hf/2*k1[1]})
		k3 := rhs([2]float64{ref[0] + hf/2*k2[0], ref[1] + hf/2*k2[1]})
		k4 := rhs([2]float64{ref[0] + hf*k3[0], ref[1] + hf*k3[1]})
		for i := range ref {
			ref[i] += hf / 6 * (k1[i] + 2*k2[i] + 2*k3[i] + k4[i])
		}
		drift = max(drift, math.Abs(pendulumEnergy(y)-e0)/e0)
		gap = max(gap, math.Abs(y[0].Float64()-ref[0]))
	}
	t.Logf("energy drift %.3g, gap to float64 %.3g", drift, gap)
	if drift > 1e-7 {
		t.Errorf("relative energy drift %.3g over 60 s, want at most 1e-7", drift)
	}
	if gap > 1e-5 {
		t.Errorf("gap to the float64 reference %.3g rad over 60 s, want at most 1e-5", gap)
	}
}

func TestElasticPendulumKeepsItsEnergy(t *testing.T) {
	t.Parallel()
	// A spring pendulum on a pivot, in Cartesian coordinates: the force is k(L − L0) along
	// the spring, and the length needs a hypotenuse that does not square a small part away.
	k, l0 := fine(50), fine(1)
	f := func(dy, y []fixed.Fine) {
		r := fixed.FineHypot(y[0], y[1])
		pull := k.Mul(r.Sub(l0)).Div(r) // Force per unit of position along the spring.
		dy[0], dy[1] = y[2], y[3]
		dy[2] = pull.Mul(y[0]).Neg()
		dy[3] = gravity.Sub(pull.Mul(y[1]))
	}
	energy := func(y []fixed.Fine) float64 {
		r := math.Hypot(y[0].Float64(), y[1].Float64())
		return 0.5*(y[2].Float64()*y[2].Float64()+y[3].Float64()*y[3].Float64()) +
			0.5*50*(r-1)*(r-1) - 9.81*y[1].Float64()
	}
	y := []fixed.Fine{fine(0.3), fine(1.4), fine(0.2), 0}
	rk := ode.NewRK4(4)
	h := fixed.FineFromRatio(1, 240)
	e0, drift := energy(y), 0.0
	for range 60 * 240 {
		rk.Step(f, y, h)
		drift = max(drift, math.Abs(energy(y)-e0)/math.Abs(e0))
	}
	t.Logf("energy drift %.3g", drift)
	if drift > 1e-6 {
		t.Errorf("relative energy drift %.3g over 60 s, want at most 1e-6", drift)
	}
}

func TestDoublePendulumKeepsItsEnergyAndFollowsAFloatReference(t *testing.T) {
	t.Parallel()
	// Two unit masses on rods of length 1. The accelerations come from a 2×2 system with the
	// mass matrix [[2, c], [c, 1]], c = cos(θ1 − θ2), and Solve finds them.
	f := func(dy, y []fixed.Fine) {
		s, c := fixed.FineSinCos(y[0].Sub(y[1]))
		s1, _ := fixed.FineSinCos(y[0])
		s2, _ := fixed.FineSinCos(y[1])
		w1, w2 := y[2], y[3]
		a := [4]fixed.Fine{fixed.FineFromInt(2), c, c, fixed.FineOne}
		b := [2]fixed.Fine{
			s.Neg().Mul(w2.Mul(w2)).Sub(gravity.Mul(s1).Mul(fixed.FineFromInt(2))),
			s.Mul(w1.Mul(w1)).Sub(gravity.Mul(s2)),
		}
		ode.Solve(a[:], b[:], 2)
		dy[0], dy[1], dy[2], dy[3] = w1, w2, b[0], b[1]
	}
	energy := func(y [4]float64) float64 {
		d := y[0] - y[1]
		return 0.5*(2*y[2]*y[2]+y[3]*y[3]+2*y[2]*y[3]*math.Cos(d)) - 9.81*(2*math.Cos(y[0])+math.Cos(y[1]))
	}
	rhs := func(y [4]float64) [4]float64 {
		d := y[0] - y[1]
		c, s := math.Cos(d), math.Sin(d)
		det := 2 - c*c
		b0 := -s*y[3]*y[3] - 2*9.81*math.Sin(y[0])
		b1 := s*y[2]*y[2] - 9.81*math.Sin(y[1])
		return [4]float64{y[2], y[3], (b0 - c*b1) / det, (2*b1 - c*b0) / det}
	}
	y := []fixed.Fine{fine(1), fine(0.5), 0, 0}
	ref := [4]float64{1, 0.5, 0, 0}
	rk := ode.NewRK4(4)
	h := fixed.FineFromRatio(1, 240)
	hf := h.Float64()
	e0, drift, gap := energy(ref), 0.0, 0.0
	step := func(v, k [4]float64, scale float64) [4]float64 {
		for i := range v {
			v[i] += scale * k[i]
		}
		return v
	}
	for range 10 * 240 {
		rk.Step(f, y, h)
		k1 := rhs(ref)
		k2 := rhs(step(ref, k1, hf/2))
		k3 := rhs(step(ref, k2, hf/2))
		k4 := rhs(step(ref, k3, hf))
		for i := range ref {
			ref[i] += hf / 6 * (k1[i] + 2*k2[i] + 2*k3[i] + k4[i])
		}
		cur := [4]float64{y[0].Float64(), y[1].Float64(), y[2].Float64(), y[3].Float64()}
		drift = max(drift, math.Abs(energy(cur)-e0)/math.Abs(e0))
		gap = max(gap, math.Abs(cur[0]-ref[0]), math.Abs(cur[1]-ref[1]))
	}
	t.Logf("energy drift %.3g, gap to float64 %.3g", drift, gap)
	if drift > 1e-7 {
		t.Errorf("relative energy drift %.3g over 10 s, want at most 1e-7", drift)
	}
	if gap > 1e-6 {
		t.Errorf("gap to the float64 reference %.3g rad over 10 s, want at most 1e-6", gap)
	}
}

// goldenHash is the FNV-1a hash of the states of a pendulum, an elastic pendulum, and the
// solutions of a seeded set of systems. A change to any result changes it. It must hold on
// every target: native, linux/amd64, and WebAssembly.
const goldenHash uint64 = 0x89026412649dc20b

func TestGoldenHash(t *testing.T) {
	t.Parallel()
	h := fnv.New64a()
	put := func(vs ...fixed.Fine) {
		var b [8]byte
		for _, v := range vs {
			for i := range b {
				b[i] = byte(uint64(v) >> (8 * i)) // #nosec G115 -- the bits are wanted.
			}
			_, _ = h.Write(b[:])
		}
	}
	y := []fixed.Fine{fine(2), 0}
	rk := ode.NewRK4(2)
	for i := range 3000 {
		rk.Step(pendulum, y, fixed.FineFromRatio(1, 240))
		if i%100 == 0 {
			put(y...)
		}
	}
	state := uint64(0x9e3779b97f4a7c15)
	next := func() fixed.Fine {
		state = state*6364136223846793005 + 1442695040888963407
		return fixed.Fine(int64(state) >> (state >> 60)) // #nosec G115 -- any bit pattern is a Fine.
	}
	for range 500 {
		a, b := make([]fixed.Fine, 9), make([]fixed.Fine, 3)
		for i := range a {
			a[i] = next()
		}
		for i := range b {
			b[i] = next()
		}
		ok := ode.Solve(a, b, 3)
		if ok {
			put(b...)
		} else {
			put(0)
		}
	}
	got := h.Sum64()
	if goldenHash == 0 {
		t.Fatalf("golden hash is unset; the run gives %#x", got)
	}
	if got != goldenHash {
		t.Errorf("hash = %#x, want %#x", got, goldenHash)
	}
}

func BenchmarkRK4Oscillator(b *testing.B) {
	y := []fixed.Fine{fixed.FineOne, 0}
	rk := ode.NewRK4(2)
	h := fixed.FineFromRatio(1, 240)
	for range b.N {
		rk.Step(oscillator, y, h)
	}
}

func BenchmarkRK4Pendulum(b *testing.B) {
	y := []fixed.Fine{fine(2), 0}
	rk := ode.NewRK4(2)
	h := fixed.FineFromRatio(1, 240)
	for range b.N {
		rk.Step(pendulum, y, h)
	}
}

func BenchmarkSolve3(b *testing.B) {
	a := make([]fixed.Fine, 9)
	rhs := make([]fixed.Fine, 3)
	for range b.N {
		a[0], a[1], a[2] = fine(2), fine(0.5), fine(0.1)
		a[3], a[4], a[5] = fine(0.5), fine(3), fine(0.2)
		a[6], a[7], a[8] = fine(0.1), fine(0.2), fine(4)
		rhs[0], rhs[1], rhs[2] = fine(1), fine(2), fine(3)
		ode.Solve(a, rhs, 3)
	}
}
