package fixed

import (
	"math/big"
	"testing"
)

// samples returns deterministic Nums that include the ends of the range and values around
// zero, so rounding and saturation both occur.
func samples() []Num {
	out := append(make([]Num, 0, 424), []Num{
		0, 1, -1, 2, -2, 127, 128, 129, 255, 256, 257, -255, -256, -257, 1000, -1000,
		1 << 20, -(1 << 20), 1 << 30, -(1 << 30), Max, Min, Max - 1, Min + 1,
	}...)
	state := uint64(0x9e3779b97f4a7c15)
	for range 200 {
		state = state*6364136223846793005 + 1442695040888963407
		v := int32(state >> 32) // #nosec G115 -- any bit pattern is a Num.
		out = append(out, Num(v), Num(v>>(state&15)))
	}
	return out
}

// reference rounds the exact rational num/den to the nearest integer with ties away from
// zero, then saturates it to a Num. It is the specification the integer code must match.
func reference(num, den *big.Int) Num {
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
	case q.Cmp(big.NewInt(int64(Max))) > 0:
		return Max
	case q.Cmp(big.NewInt(int64(Min))) < 0:
		return Min
	}
	return Num(q.Int64())
}

func TestSqrtIsTheRoundedExactRoot(t *testing.T) {
	t.Parallel()
	for _, n := range append(samples(), 3, 5, 6, 7, 8, 9, 15, 16, 17) {
		got := n.Sqrt()
		if n <= 0 {
			if got != 0 {
				t.Errorf("Sqrt(%d) = %d, want 0", n, got)
			}
			continue
		}
		// √(n/256)×256 = √(n×256). Its rounded value r satisfies (r−½)² ≤ n×256 < (r+½)².
		v := int64(n) << Frac
		r := int64(got)
		if lo := (2*r - 1) * (2*r - 1); lo > 4*v {
			t.Errorf("Sqrt(%d) = %d is too large", n, got)
		}
		if hi := (2*r + 1) * (2*r + 1); hi <= 4*v {
			t.Errorf("Sqrt(%d) = %d is too small", n, got)
		}
	}
	if got := FromInt(4).Sqrt(); got != FromInt(2) {
		t.Errorf("Sqrt(4) = %v, want 2", got.Float64())
	}
}

func TestClampMinMaxSign(t *testing.T) {
	t.Parallel()
	if got := Num(5).Clamp(1, 3); got != 3 {
		t.Errorf("Clamp above = %d", got)
	}
	if got := Num(-5).Clamp(1, 3); got != 1 {
		t.Errorf("Clamp below = %d", got)
	}
	if got := Num(2).Clamp(1, 3); got != 2 {
		t.Errorf("Clamp inside = %d", got)
	}
	if got := Num(2).Clamp(3, 1); got != 3 {
		t.Errorf("Clamp with low > high = %d, want low", got)
	}
	if Num(3).Min(4) != 3 || Num(3).Max(4) != 4 {
		t.Error("Min or Max is wrong")
	}
	if Num(-9).Sign() != -1 || Num(0).Sign() != 0 || Num(9).Sign() != 1 {
		t.Error("Sign is wrong")
	}
}

func TestModWrapsToTheSignOfTheDivisor(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ n, m, want Num }{
		{7, 5, 2},
		{-7, 5, 3},
		{7, -5, -3},
		{-7, -5, -2},
		{5, 5, 0},
		{0, 5, 0},
		{4, 0, 0},
		{Min, Max, Max - 1},
		{Max, Min, -1},
	} {
		if got := c.n.Mod(c.m); got != c.want {
			t.Errorf("%d mod %d = %d, want %d", c.n, c.m, got, c.want)
		}
	}
}

func TestLerpHitsItsEndsAndMidpoint(t *testing.T) {
	t.Parallel()
	a, b := FromInt(2), FromInt(10)
	if a.Lerp(b, 0) != a || a.Lerp(b, One) != b {
		t.Error("Lerp misses an end")
	}
	if got := a.Lerp(b, One/2); got != FromInt(6) {
		t.Errorf("midpoint = %v, want 6", got.Float64())
	}
	if got := a.Lerp(b, 2*One); got != FromInt(18) {
		t.Errorf("extrapolation = %v, want 18", got.Float64())
	}
	if got := Min.Lerp(Max, One); got != Max {
		t.Errorf("full-range Lerp = %d, want Max", got)
	}
}

func TestMulRatioMatchesTheExactQuotient(t *testing.T) {
	t.Parallel()
	ratios := [][2]int32{
		{1, 2},
		{3, 4},
		{-3, 4},
		{3, -4},
		{7, 3},
		{1 << 30, 3},
		{-(1 << 30), 7},
		{5, 0},
		{-5, 0},
		{0, 0},
		{int32(Max), 1},
	}
	for _, n := range samples() {
		for _, r := range ratios {
			got := n.MulRatio(r[0], r[1])
			var want Num
			if r[1] == 0 {
				switch p := int64(n) * int64(r[0]); {
				case p > 0:
					want = Max
				case p < 0:
					want = Min
				}
			} else {
				want = reference(
					new(big.Int).Mul(big.NewInt(int64(n)), big.NewInt(int64(r[0]))),
					big.NewInt(int64(r[1])),
				)
			}
			if got != want {
				t.Fatalf("%d.MulRatio(%d, %d) = %d, want %d", n, r[0], r[1], got, want)
			}
		}
	}
}

func TestVec2DotAndCrossAreRoundedExactSums(t *testing.T) {
	t.Parallel()
	ss := samples()
	for i := range ss {
		a := Vec2{ss[i], ss[(i*7+1)%len(ss)]}
		b := Vec2{ss[(i*3+2)%len(ss)], ss[(i*5+3)%len(ss)]}
		big2 := func(x, y, p, q int64) *big.Int {
			s := new(big.Int).Mul(big.NewInt(x), big.NewInt(p))
			return s.Add(s, new(big.Int).Mul(big.NewInt(y), big.NewInt(q)))
		}
		unit := big.NewInt(int64(One))
		if got, want := a.Dot(
			b,
		), reference(
			big2(int64(a.X), int64(a.Y), int64(b.X), int64(b.Y)),
			unit,
		); got != want {
			t.Fatalf("%v.Dot(%v) = %d, want %d", a, b, got, want)
		}
		if got, want := a.Cross(
			b,
		), reference(
			big2(int64(a.X), -int64(a.Y), int64(b.Y), int64(b.X)),
			unit,
		); got != want {
			t.Fatalf("%v.Cross(%v) = %d, want %d", a, b, got, want)
		}
	}
}

func TestVec2LengthIsExact(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		v    Vec2
		want Num
	}{
		{Vec2{FromInt(3), FromInt(4)}, FromInt(5)},
		{Vec2{}, 0},
		{Vec2{FromInt(-3), FromInt(4)}, FromInt(5)},
		{Vec2{1, 0}, 1},
		{Vec2{1, 1}, 1},       // √2 = 1.41 rounds to 1.
		{Vec2{2, 2}, 3},       // √8 = 2.83 rounds to 3.
		{Vec2{Max, Max}, Max}, // √2 × 2^31 is beyond the range of a Num.
	} {
		got := c.v.Length()
		if got != c.want {
			t.Errorf("Length(%v) = %d, want %d", c.v, got, c.want)
		}
	}
}

func TestVec2Helpers(t *testing.T) {
	t.Parallel()
	v := Vec2{FromInt(3), FromInt(4)}
	if got := v.Perp(); got != (Vec2{FromInt(-4), FromInt(3)}) || v.Dot(got) != 0 {
		t.Errorf("Perp = %v", got)
	}
	if got := v.Neg(); got != (Vec2{FromInt(-3), FromInt(-4)}) {
		t.Errorf("Neg = %v", got)
	}
	if got := v.Scale(FromInt(2)); got != (Vec2{FromInt(6), FromInt(8)}) {
		t.Errorf("Scale = %v", got)
	}
	if got := (Vec2{FromInt(1), FromInt(1)}).Distance(
		Vec2{FromInt(4), FromInt(5)},
	); got != FromInt(
		5,
	) {
		t.Errorf("Distance = %d", got)
	}
	if got := v.Normalize(); got.Length() < One-1 || got.Length() > One+1 {
		t.Errorf("Normalize has length %d", got.Length())
	}
	if got := (Vec2{}).Normalize(); got != (Vec2{}) {
		t.Errorf("Normalize of zero = %v", got)
	}
	if got := v.LengthSq(); got != FromInt(25) {
		t.Errorf("LengthSq = %d", got)
	}
	a, b := Vec2{FromInt(2), FromInt(0)}, Vec2{FromInt(10), FromInt(8)}
	if got := a.Lerp(b, One/2); got != (Vec2{FromInt(6), FromInt(4)}) {
		t.Errorf("Lerp = %v", got)
	}
	// Cross is positive when w is a quarter turn from v toward +y.
	if got := (Vec2{One, 0}).Cross(Vec2{0, One}); got != One {
		t.Errorf("Cross = %d, want One", got)
	}
}

func TestVec3(t *testing.T) {
	t.Parallel()
	v := Vec3{FromInt(2), FromInt(3), FromInt(6)}
	if got := v.Length(); got != FromInt(7) {
		t.Errorf("Length = %d, want 7", got)
	}
	x, y := Vec3{X: One}, Vec3{Y: One}
	if got := x.Cross(y); got != (Vec3{Z: One}) {
		t.Errorf("x × y = %v, want z", got)
	}
	if got := x.Cross(x); got != (Vec3{}) {
		t.Errorf("x × x = %v, want 0", got)
	}
	if got := v.Dot(Vec3{One, One, One}); got != FromInt(11) {
		t.Errorf("Dot = %d", got)
	}
	if v.XY() != (Vec2{FromInt(2), FromInt(3)}) {
		t.Error("XY is wrong")
	}
	if got := v.Add(v).Sub(v); got != v {
		t.Errorf("Add and Sub = %v", got)
	}
	if got := v.Neg().Scale(FromInt(2)); got != (Vec3{FromInt(-4), FromInt(-6), FromInt(-12)}) {
		t.Errorf("Neg and Scale = %v", got)
	}
	if got := (Vec3{}).Lerp(v, One/2); got != (Vec3{FromInt(1), 384, FromInt(3)}) {
		t.Errorf("Lerp = %v", got)
	}
	// Three large components overflow a signed 64-bit sum of squares but not an unsigned one.
	if got := (Vec3{Max, Max, Max}).Length(); got != Max {
		t.Errorf("Length at the corner = %d, want Max", got)
	}
}

func TestRectHelpers(t *testing.T) {
	t.Parallel()
	r := Rect{Vec2{FromInt(1), FromInt(1)}, Vec2{FromInt(5), FromInt(4)}}
	s := Rect{Vec2{FromInt(3), FromInt(0)}, Vec2{FromInt(8), FromInt(2)}}
	if got := r.Size(); got != (Vec2{FromInt(4), FromInt(3)}) {
		t.Errorf("Size = %v", got)
	}
	if got := r.Center(); got != (Vec2{FromInt(3), 640}) {
		t.Errorf("Center = %v", got)
	}
	for _, p := range []struct {
		at   Vec2
		want bool
	}{
		{Vec2{FromInt(1), FromInt(1)}, true},
		{Vec2{FromInt(5), FromInt(2)}, false},
		{Vec2{FromInt(4), FromInt(4)}, false},
		{Vec2{FromInt(4), FromInt(3)}, true},
	} {
		if got := r.Contains(p.at); got != p.want {
			t.Errorf("Contains(%v) = %t", p.at, got)
		}
	}
	if got := r.Union(s); got != (Rect{Vec2{FromInt(1), 0}, Vec2{FromInt(8), FromInt(4)}}) {
		t.Errorf("Union = %v", got)
	}
	if got := r.Union(Rect{}); got != r {
		t.Errorf("Union with empty = %v", got)
	}
	if got := (Rect{}).Union(r); got != r {
		t.Errorf("empty Union = %v", got)
	}
	if got := r.Intersect(
		s,
	); got != (Rect{Vec2{FromInt(3), FromInt(1)}, Vec2{FromInt(5), FromInt(2)}}) {
		t.Errorf("Intersect = %v", got)
	}
	if got := r.Intersect(Rect{Vec2{FromInt(9), 0}, Vec2{FromInt(10), FromInt(1)}}); !got.Empty() {
		t.Errorf("Intersect of disjoint rectangles = %v", got)
	}
	if got := r.Expand(One); got != (Rect{Vec2{0, 0}, Vec2{FromInt(6), FromInt(5)}}) {
		t.Errorf("Expand = %v", got)
	}
	if got := r.Expand(FromInt(-2)); !got.Empty() {
		t.Errorf("a rectangle shrunk past nothing is not empty: %v", got)
	}
}
