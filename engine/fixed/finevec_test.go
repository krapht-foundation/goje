package fixed

import (
	"hash/fnv"
	"math"
	"math/big"
	"testing"
)

func bigMul(
	a, b Fine,
) *big.Int {
	return new(big.Int).Mul(big.NewInt(int64(a)), big.NewInt(int64(b)))
}

func TestFineVec2DotAndCrossAreTheRoundedExactProducts(t *testing.T) {
	t.Parallel()
	scale := big.NewInt(int64(FineOne))
	ss := fineSamples()
	for i, x := range ss {
		for _, y := range ss[i%5 : min(len(ss), i%5+30)] {
			v, w := FineVec2{x, y}, FineVec2{y, ss[(i*7+3)%len(ss)]}
			dot := new(big.Int).Add(bigMul(v.X, w.X), bigMul(v.Y, w.Y))
			cross := new(big.Int).Sub(bigMul(v.X, w.Y), bigMul(v.Y, w.X))
			if got, want := v.Dot(w), Fine(refRound(dot, scale)); got != want {
				t.Fatalf("%v.Dot(%v) = %d, want %d", v, w, got, want)
			}
			if got, want := v.Cross(w), Fine(refRound(cross, scale)); got != want {
				t.Fatalf("%v.Cross(%v) = %d, want %d", v, w, got, want)
			}
			if v.Dot(v) != v.LengthSq() {
				t.Fatalf("LengthSq(%v) is not the dot product with itself", v)
			}
		}
	}
	// Whole units, the sign rules, and saturation at both ends.
	a, b := FineVec2{FineFromInt(3), FineFromInt(4)}, FineVec2{FineFromInt(-4), FineFromInt(3)}
	if a.Dot(b) != 0 || a.Cross(b) != FineFromInt(25) || b.Cross(a) != FineFromInt(-25) ||
		a.Dot(a) != FineFromInt(25) {
		t.Errorf("3-4-5: dot %v cross %v", a.Dot(b), a.Cross(b))
	}
	big1, big2 := FineVec2{math.MaxInt64, math.MaxInt64}, FineVec2{math.MinInt64, math.MaxInt64}
	if lows := (FineVec2{math.MinInt64, math.MinInt64}); big1.Dot(big1) != math.MaxInt64 ||
		big1.Dot(lows) != math.MinInt64 {
		t.Errorf("dot does not saturate: %v %v", big1.Dot(big1), big1.Dot(lows))
	}
	if big1.Cross(big2) != math.MaxInt64 || big2.Cross(big1) != math.MinInt64 {
		t.Errorf("cross does not saturate: %v %v", big1.Cross(big2), big2.Cross(big1))
	}
	if (FineVec2{FineFromInt(46340), 0}).LengthSq() == math.MaxInt64 ||
		(FineVec2{FineFromInt(46342), 0}).LengthSq() != math.MaxInt64 {
		t.Error("LengthSq saturates at the wrong length")
	}
}

func TestFineVec2LengthIsTheHypotenuse(t *testing.T) {
	t.Parallel()
	if got := (FineVec2{FineFromInt(-3), FineFromInt(4)}).Length(); got != FineFromInt(5) {
		t.Errorf("length of (−3, 4) = %v", got.Float64())
	}
	if got := (FineVec2{math.MaxInt64, math.MinInt64}).Length(); got != math.MaxInt64 {
		t.Errorf("length of the extremes = %d", got)
	}
}

func TestFineVec2NormalizeIsWithinAUnitOfExact(t *testing.T) {
	t.Parallel()
	one := new(big.Float).SetPrec(300).SetInt64(int64(FineOne))
	var worst float64
	check := func(v FineVec2) {
		t.Helper()
		n := v.Normalize()
		if v == (FineVec2{}) {
			if n != (FineVec2{}) {
				t.Fatalf("zero normalizes to %v", n)
			}
			return
		}
		sq := new(big.Float).SetPrec(300).SetInt(new(big.Int).Add(bigMul(v.X, v.X), bigMul(v.Y, v.Y)))
		root := new(big.Float).SetPrec(300).Sqrt(sq)
		for i, c := range [2][2]Fine{{v.X, n.X}, {v.Y, n.Y}} {
			exact, _ := new(
				big.Float,
			).SetPrec(300).
				Quo(new(big.Float).SetPrec(300).Mul(new(big.Float).SetPrec(300).SetInt64(int64(c[0])), one), root).
				Float64()
			d := math.Abs(float64(c[1]) - exact)
			worst = max(worst, d)
			if d > 1 {
				t.Fatalf("Normalize(%v) component %d = %d, exact %.3f", v, i, c[1], exact)
			}
		}
		if neg := v.Neg().Normalize(); v.X != math.MinInt64 && v.Y != math.MinInt64 && neg != n.Neg() {
			t.Fatalf("Normalize(−%v) = %v, not the negation of %v", v, neg, n)
		}
	}
	ss := fineSamples()
	for i, x := range ss {
		for _, y := range ss[i%9 : min(len(ss), i%9+20)] {
			check(FineVec2{x, y})
		}
	}
	for _, v := range []FineVec2{{1, 0}, {0, -1}, {1, 1}, {-1, 1}, {3, 4}, {math.MinInt64, 0}, {math.MinInt64, math.MinInt64}, {math.MaxInt64, math.MaxInt64}} {
		check(v)
	}
	if worst > 0.51 {
		t.Errorf("worst component error %.3f units", worst)
	}
	if got := (FineVec2{1, 1}).Normalize(); got.Length() < FineOne-2 || got.Length() > FineOne+2 {
		t.Errorf("a vector of two raw units has length %d", got.Length())
	}
}

func TestFineVec2RotateTurnsByTheAngle(t *testing.T) {
	t.Parallel()
	v := FineVec2{FineFromInt(3), FineFromInt(-2)}
	if v.Rotate(0) != v {
		t.Errorf("a zero turn changes %v to %v", v, v.Rotate(0))
	}
	if got, want := (FineVec2{FineOne, 0}).Rotate(QuarterTurn), (FineVec2{0, FineOne}); got != want {
		t.Errorf("a quarter turn of +x is %v", got)
	}
	if got := v.Rotate(HalfTurn); got != v.Neg() {
		t.Errorf("a half turn of %v is %v", v, got)
	}
	state := uint64(11)
	for range 5000 {
		state = state*6364136223846793005 + 1442695040888963407
		a := Angle(state >> 32)
		x := Fine(
			int64(state)>>(state>>58),
		) % (1000 * FineOne) // #nosec G115 -- any bit pattern is a Fine.
		state = state*6364136223846793005 + 1442695040888963407
		y := Fine(
			int64(state)>>(state>>58),
		) % (1000 * FineOne) // #nosec G115 -- any bit pattern is a Fine.
		got := FineVec2{x, y}.Rotate(a)
		sin, cos := math.Sincos(a.Radians())
		wantX := x.Float64()*cos - y.Float64()*sin
		wantY := x.Float64()*sin + y.Float64()*cos
		// One unit of the sine and cosine times the size of the vector, plus the rounding.
		tol := (math.Abs(x.Float64())+math.Abs(y.Float64()))*2/float64(FineOne) + 2/float64(FineOne)
		if math.Abs(got.X.Float64()-wantX) > tol || math.Abs(got.Y.Float64()-wantY) > tol {
			t.Fatalf("Rotate(%v, %d) = %v, want (%g, %g)", FineVec2{x, y}, a, got, wantX, wantY)
		}
	}
}

func TestFineVec2MethodsDoNotAllocate(t *testing.T) {
	// Not parallel: AllocsPerRun measures the whole process.
	v, w := FineVec2{123456789012, -987654321}, FineVec2{5, 77777777777}
	for name, f := range map[string]func(){
		"Dot":       func() { _ = v.Dot(w) },
		"Cross":     func() { _ = v.Cross(w) },
		"LengthSq":  func() { _ = v.LengthSq() },
		"Length":    func() { _ = v.Length() },
		"Normalize": func() { _ = v.Normalize() },
		"Rotate":    func() { _ = v.Rotate(123456789) },
	} {
		if n := testing.AllocsPerRun(100, f); n != 0 {
			t.Errorf("%s allocates %v times", name, n)
		}
	}
}

// vecGoldenHash is the FNV-1a hash of every result of the FineVec2 methods over a seeded
// sweep. The methods use only integer arithmetic, so it must hold on every target.
const vecGoldenHash uint64 = 0x78e44e1b769f69a6

func TestFineVec2GoldenHash(t *testing.T) {
	t.Parallel()
	h := fnv.New64a()
	put := func(vs ...int64) {
		var b [8]byte
		for _, v := range vs {
			for i := range b {
				b[i] = byte(uint64(v) >> (8 * i)) // #nosec G115 -- the bits are wanted.
			}
			_, _ = h.Write(b[:])
		}
	}
	state := uint64(0x9e3779b97f4a7c15)
	next := func() int64 {
		state += 0x9e3779b97f4a7c15
		z := state
		z = (z ^ z>>30) * 0xbf58476d1ce4e5b9
		z = (z ^ z>>27) * 0x94d049bb133111eb
		return int64(z ^ z>>31) // #nosec G115 -- any bit pattern is a value.
	}
	edge := []Fine{0, 1, -1, FineOne, -FineOne, math.MaxInt64, math.MinInt64}
	vs := make([]FineVec2, 0, len(edge)*len(edge)+4000)
	for _, x := range edge {
		for _, y := range edge {
			vs = append(vs, FineVec2{x, y})
		}
	}
	for range 4000 {
		vs = append(
			vs,
			FineVec2{Fine(next()) >> (uint(next()&63) % 63), Fine(next()) >> (uint(next()&63) % 63)},
		)
	}
	for i, v := range vs {
		w := vs[(i*31+7)%len(vs)]
		n, r := v.Normalize(), v.Rotate(Angle(next()))
		put(int64(v.Dot(w)), int64(v.Cross(w)), int64(v.LengthSq()), int64(v.Length()),
			int64(n.X), int64(n.Y), int64(r.X), int64(r.Y))
	}
	got := h.Sum64()
	if vecGoldenHash == 0 {
		t.Fatalf("golden hash is unset; the sweep gives %#x", got)
	}
	if got != vecGoldenHash {
		t.Errorf("sweep hash = %#x, want %#x", got, vecGoldenHash)
	}
}

func BenchmarkFineVec2(b *testing.B) {
	v, w := FineVec2{123456789012, -987654321}, FineVec2{5, 77777777777}
	var sink Fine
	b.Run("Dot", func(b *testing.B) {
		for range b.N {
			sink += v.Dot(w)
		}
	})
	b.Run("Cross", func(b *testing.B) {
		for range b.N {
			sink += v.Cross(w)
		}
	})
	b.Run("Length", func(b *testing.B) {
		for range b.N {
			sink += v.Length()
		}
	})
	b.Run("Normalize", func(b *testing.B) {
		for range b.N {
			sink += v.Normalize().X
		}
	})
	b.Run("Rotate", func(b *testing.B) {
		for range b.N {
			sink += v.Rotate(Angle(b.N)).X
		}
	})
	_ = sink
}
