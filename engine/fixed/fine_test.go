package fixed

import (
	"math"
	"math/big"
	"testing"
)

func fineSamples() []Fine {
	out := append(make([]Fine, 0, 322), []Fine{
		0, 1, -1, 2, -2, 1 << 31, -(1 << 31), 1<<31 - 1, 1<<31 + 1, FineOne, -FineOne,
		FineOne + 1, FineOne / 3, -FineOne / 3, 1 << 40, -(1 << 40), 1 << 62, -(1 << 62),
		math.MaxInt64, math.MinInt64, math.MaxInt64 - 1, math.MinInt64 + 1,
	}...)
	state := uint64(0xd1b54a32d192ed03)
	for range 150 {
		state = state*6364136223846793005 + 1442695040888963407
		v := int64(state) // #nosec G115 -- any bit pattern is a Fine.
		out = append(out, Fine(v), Fine(v>>(state>>58)))
	}
	return out
}

// refRound rounds the exact rational num/den to the nearest integer with ties away from
// zero and saturates it to the int64 range.
func refRound(num, den *big.Int) int64 {
	n, d := new(big.Int).Set(num), new(big.Int).Set(den)
	negative := (n.Sign() < 0) != (d.Sign() < 0)
	n.Abs(n)
	d.Abs(d)
	q, r := new(big.Int).QuoRem(n, d, new(big.Int))
	if r.Lsh(r, 1).Cmp(d) >= 0 {
		q.Add(q, big.NewInt(1))
	}
	if negative {
		q.Neg(q)
	}
	switch {
	case q.Cmp(big.NewInt(math.MaxInt64)) > 0:
		return math.MaxInt64
	case q.Cmp(big.NewInt(math.MinInt64)) < 0:
		return math.MinInt64
	}
	return q.Int64()
}

func TestFineMulDivAddSubMatchTheExactResult(t *testing.T) {
	t.Parallel()
	one := big.NewInt(int64(FineOne))
	ss := fineSamples()
	for i, f := range ss {
		for _, g := range []Fine{ss[(i*7+1)%len(ss)], ss[(i*3+5)%len(ss)], 0, FineOne, -FineOne} {
			bf, bg := big.NewInt(int64(f)), big.NewInt(int64(g))
			if got, want := f.Mul(g), Fine(refRound(new(big.Int).Mul(bf, bg), one)); got != want {
				t.Fatalf("%d.Mul(%d) = %d, want %d", f, g, got, want)
			}
			if g != 0 {
				if got, want := f.Div(g), Fine(refRound(new(big.Int).Lsh(bf, FineFrac), bg)); got != want {
					t.Fatalf("%d.Div(%d) = %d, want %d", f, g, got, want)
				}
			}
			if got, want := f.Add(
				g,
			), Fine(
				refRound(new(big.Int).Add(bf, bg), big.NewInt(1)),
			); got != want {
				t.Fatalf("%d.Add(%d) = %d, want %d", f, g, got, want)
			}
			if got, want := f.Sub(
				g,
			), Fine(
				refRound(new(big.Int).Sub(bf, bg), big.NewInt(1)),
			); got != want {
				t.Fatalf("%d.Sub(%d) = %d, want %d", f, g, got, want)
			}
		}
	}
	for _, c := range []struct{ f, want Fine }{{1, math.MaxInt64}, {-1, math.MinInt64}, {0, 0}} {
		if got := c.f.Div(0); got != c.want {
			t.Errorf("%d.Div(0) = %d, want %d", c.f, got, c.want)
		}
	}
}

func TestFineConvertsToAndFromNum(t *testing.T) {
	t.Parallel()
	for _, n := range samples() {
		if got := n.Fine().Num(); got != n {
			t.Fatalf("%d round-trips to %d", n, got)
		}
	}
	for _, f := range fineSamples() {
		want := saturate(refRound(big.NewInt(int64(f)), big.NewInt(1<<(FineFrac-Frac))))
		if got := f.Num(); got != want {
			t.Fatalf("%d.Num() = %d, want %d", f, got, want)
		}
	}
	if got, ok := FineFromFloat(0.95); !ok || math.Abs(got.Float64()-0.95) > 1e-9 {
		t.Errorf("FineFromFloat(0.95) = %v, %t", got.Float64(), ok)
	}
	if _, ok := FineFromFloat(math.Inf(1)); ok {
		t.Error("FineFromFloat accepted infinity")
	}
	if _, ok := FineFromFloat(1e10); ok {
		t.Error("FineFromFloat accepted a value beyond the range")
	}
	if FineFromInt(3) != 3*FineOne || FineFromInt(math.MaxInt32+1) != math.MaxInt64 {
		t.Error("FineFromInt is wrong")
	}
}

// A speed damped each tick must keep shrinking until it is zero. With a Num it stalls.
func TestFineDampingReachesRestWhereNumStalls(t *testing.T) {
	t.Parallel()
	numSpeed, damping := Num(24), Num(243) // 24/256 tile per tick and 0.95.
	fine := numSpeed.Fine()
	fineDamping, _ := FineFromFloat(0.95)
	for range 600 {
		numSpeed = numSpeed.Mul(damping)
		fine = fine.Mul(fineDamping)
	}
	if numSpeed == 0 {
		t.Fatal("expected the Num speed to stall above zero")
	}
	if got := fine.Num(); got != 0 {
		t.Errorf("the Fine speed is still %d units after 600 ticks", got)
	}
}

func TestFineHelpers(t *testing.T) {
	t.Parallel()
	if FineOne.Sign() != 1 || Fine(0).Sign() != 0 || (-FineOne).Sign() != -1 {
		t.Error("Sign is wrong")
	}
	if Fine(math.MinInt64).Neg() != math.MaxInt64 || Fine(math.MinInt64).Abs() != math.MaxInt64 {
		t.Error("Neg or Abs does not saturate the minimum")
	}
	if got := FineFromInt(2).Clamp(0, FineOne); got != FineOne {
		t.Errorf("Clamp = %d", got)
	}
	if got := FineFromInt(2).Lerp(FineFromInt(10), FineOne/2); got != FineFromInt(6) {
		t.Errorf("Lerp = %d", got)
	}
	if FineOne.Min(2*FineOne) != FineOne || FineOne.Max(2*FineOne) != 2*FineOne {
		t.Error("Min or Max is wrong")
	}
	v := Vec2{FromInt(3), FromInt(-4)}
	if got := v.Fine().
		Scale(FineOne / 2).
		Add(v.Fine()).
		Sub(v.Fine()).
		Neg().
		Neg().
		Vec2(); got != (Vec2{384, -512}) {
		t.Errorf("FineVec2 = %v", got)
	}
}

func TestInverseLerpRemapAndWrap(t *testing.T) {
	t.Parallel()
	if got := Num(150).InverseLerp(100, 300); got != One/4 {
		t.Errorf("InverseLerp = %d, want a quarter", got)
	}
	if got := Num(0).InverseLerp(100, 300); got != -One/2 {
		t.Errorf("InverseLerp below = %d, want -half", got)
	}
	if got := Num(5).InverseLerp(7, 7); got != 0 {
		t.Errorf("InverseLerp of an empty range = %d", got)
	}
	if got := FromInt(5).Remap(0, FromInt(10), FromInt(100), FromInt(200)); got != FromInt(150) {
		t.Errorf("Remap = %d", got)
	}
	if got := FromInt(5).Remap(0, FromInt(10), FromInt(200), FromInt(100)); got != FromInt(150) {
		t.Errorf("Remap to a reversed range = %d", got)
	}
	if got := FromInt(15).Remap(0, FromInt(10), 0, FromInt(100)); got != FromInt(150) {
		t.Errorf("Remap extrapolation = %d", got)
	}
	if got := Num(3).Remap(7, 7, 99, 100); got != 99 {
		t.Errorf("Remap of an empty range = %d", got)
	}
	// Lerp undoes InverseLerp within a unit of rounding.
	a, b := FromInt(-3), FromInt(40)
	for n := a; n <= b; n += 37 {
		if got := a.Lerp(b, n.InverseLerp(a, b)); got < n-FromInt(1)/2 || got > n+FromInt(1)/2 {
			t.Fatalf("Lerp(InverseLerp(%d)) = %d", n, got)
		}
	}
	for _, c := range []struct{ n, low, high, want Num }{
		{5, 0, 10, 5},
		{10, 0, 10, 0},
		{-1, 0, 10, 9},
		{23, 0, 10, 3},
		{-23, 0, 10, 7},
		{-5, -10, -2, -5},
		{-2, -10, -2, -10},
		{0, -10, -2, -8},
		{4, 3, 3, 3},
		{4, 5, 3, 5},
		{Max, Min, Max, Min},
		{Min, Min, Max, Min},
	} {
		if got := c.n.Wrap(c.low, c.high); got != c.want {
			t.Errorf("%d.Wrap(%d, %d) = %d, want %d", c.n, c.low, c.high, got, c.want)
		}
	}
	// Remap rounds once, even for ranges wider than a fraction of 1/256 can express.
	ss := samples()
	for i, n := range ss {
		a, b, c, d := ss[(i+1)%len(ss)], ss[(i*3+2)%len(ss)], ss[(i*5+3)%len(ss)], ss[(i*7+4)%len(ss)]
		if a == b {
			continue
		}
		want := saturate(int64(c) + refRound(
			new(big.Int).Mul(big.NewInt(int64(n)-int64(a)), big.NewInt(int64(d)-int64(c))),
			big.NewInt(int64(b)-int64(a))))
		if got := n.Remap(a, b, c, d); got != want {
			t.Fatalf("%d.Remap(%d, %d, %d, %d) = %d, want %d", n, a, b, c, d, got, want)
		}
	}
}

func TestFineFloorAndCeil(t *testing.T) {
	t.Parallel()
	cases := []struct {
		f           Fine
		floor, ceil int
	}{
		{0, 0, 0},
		{1, 0, 1},
		{FineOne - 1, 0, 1},
		{FineOne, 1, 1},
		{FineOne + 1, 1, 2},
		{-1, -1, 0},
		{-FineOne / 2, -1, 0},
		{-FineOne, -1, -1},
		{-FineOne - 1, -2, -1},
		{Fine(math.MaxInt64), math.MaxInt32, math.MaxInt32 + 1},
		{Fine(math.MinInt64), math.MinInt32, math.MinInt32},
	}
	for _, c := range cases {
		if got := c.f.Floor(); got != c.floor {
			t.Errorf("Fine(%d).Floor() = %d, want %d", int64(c.f), got, c.floor)
		}
		if got := c.f.Ceil(); got != c.ceil {
			t.Errorf("Fine(%d).Ceil() = %d, want %d", int64(c.f), got, c.ceil)
		}
	}
}
