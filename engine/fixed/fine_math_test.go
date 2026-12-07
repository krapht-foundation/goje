package fixed

import (
	"hash/fnv"
	"math"
	"math/big"
	"testing"
)

// refSqrtRound returns the integer square root of n rounded to the nearest integer.
func refSqrtRound(n *big.Int) *big.Int {
	r := new(big.Int).Sqrt(n)
	rem := new(big.Int).Sub(n, new(big.Int).Mul(r, r))
	if rem.Cmp(r) > 0 { // (r+½)² = r²+r+¼.
		r.Add(r, big.NewInt(1))
	}
	return r
}

func TestFineSqrtIsTheRoundedIntegerRoot(t *testing.T) {
	t.Parallel()
	for _, f := range fineSamples() {
		want := Fine(0)
		if f > 0 {
			want = Fine(refSqrtRound(new(big.Int).Lsh(big.NewInt(int64(f)), FineFrac)).Int64())
		}
		if got := f.Sqrt(); got != want {
			t.Errorf("Fine(%d).Sqrt() = %d, want %d", f, got, want)
		}
	}
	// Every square of a small root, and its neighbours, which straddle the rounding boundary.
	for r := int64(1); r < 3000; r++ {
		square := Fine(r * r) // Raw units: the root of r²×2³² is r×2¹⁶.
		for _, f := range []Fine{square - 1, square, square + 1} {
			want := Fine(refSqrtRound(new(big.Int).Lsh(big.NewInt(int64(f)), FineFrac)).Int64())
			if got := f.Sqrt(); got != want {
				t.Fatalf("Fine(%d).Sqrt() = %d, want %d", f, got, want)
			}
		}
	}
	// Radicands of every size, because the large ones start from a float estimate.
	state := uint64(99)
	for range 100000 {
		state = state*6364136223846793005 + 1442695040888963407
		f := Fine(state >> 1 >> (state >> 58))
		want := Fine(refSqrtRound(new(big.Int).Lsh(big.NewInt(int64(f)), FineFrac)).Int64())
		if f > 0 && f.Sqrt() != want {
			t.Fatalf("Fine(%d).Sqrt() = %d, want %d", f, f.Sqrt(), want)
		}
	}
	if got := FineFromInt(4).Sqrt(); got != FineFromInt(2) {
		t.Errorf("sqrt 4 = %v", got.Float64())
	}
	if got := FineOne.Sqrt(); got != FineOne {
		t.Errorf("sqrt 1 = %v", got.Float64())
	}
	if got := Fine(math.MinInt64).Sqrt(); got != 0 {
		t.Errorf("sqrt of the minimum = %d, want 0", got)
	}
	// The root of the largest Fine is √2³¹ units, about 46341.
	if got := Fine(math.MaxInt64).Sqrt().Float64(); math.Abs(got-math.Sqrt(1<<31)) > 1e-9 {
		t.Errorf("sqrt of the maximum = %v", got)
	}
}

func TestFineFromRatioRoundsAndSaturates(t *testing.T) {
	t.Parallel()
	values := []int64{
		0, 1, -1, 2, 3, 7, -7, 10, 98, 100, 981, 1 << 31, 1 << 32, -(1 << 32), 1<<62 + 12345,
		math.MaxInt64, math.MinInt64, math.MinInt64 + 1,
	}
	for _, num := range values {
		for _, den := range values {
			if den == 0 {
				continue
			}
			want := refRound(new(big.Int).Lsh(big.NewInt(num), FineFrac), big.NewInt(den))
			if got := FineFromRatio(num, den); int64(got) != want {
				t.Errorf("FineFromRatio(%d, %d) = %d, want %d", num, den, got, want)
			}
		}
	}
	if got := FineFromRatio(98, 10).Float64(); math.Abs(got-9.8) > 0.5/(1<<FineFrac) {
		t.Errorf("98/10 = %v", got)
	}
	// A zero denominator saturates toward the sign of the numerator, and 0÷0 is 0.
	for _, c := range []struct {
		num  int64
		want Fine
	}{{5, math.MaxInt64}, {-5, math.MinInt64}, {0, 0}} {
		if got := FineFromRatio(c.num, 0); got != c.want {
			t.Errorf("FineFromRatio(%d, 0) = %d, want %d", c.num, got, c.want)
		}
	}
	// Ties go away from zero: 1/2 of a unit is 2⁻³³, which is half of the smallest ratio step.
	if got := FineFromRatio(1, 1<<33); got != 1 {
		t.Errorf("FineFromRatio(1, 2^33) = %d, want 1", got)
	}
	if got := FineFromRatio(-1, 1<<33); got != -1 {
		t.Errorf("FineFromRatio(-1, 2^33) = %d, want -1", got)
	}
}

func TestFineHypotIsTheRoundedRootOfTheExactSumOfSquares(t *testing.T) {
	t.Parallel()
	check := func(x, y Fine) {
		t.Helper()
		bx, by := big.NewInt(int64(x)), big.NewInt(int64(y))
		sum := new(big.Int).Add(bx.Mul(bx, bx), by.Mul(by, by))
		root := refSqrtRound(sum)
		want := Fine(math.MaxInt64)
		if root.IsInt64() {
			want = Fine(root.Int64())
		}
		if got := FineHypot(x, y); got != want {
			t.Errorf("FineHypot(%d, %d) = %d, want %d", x, y, got, want)
		}
	}
	samples := fineSamples()
	for i, x := range samples {
		for _, y := range samples[i%7 : min(len(samples), i%7+40)] {
			check(x, y)
		}
	}
	for _, x := range []Fine{0, 1, 2, FineOne, 3 * FineOne, 1<<62 - 1, 1 << 62, math.MaxInt64, math.MinInt64} {
		for _, y := range []Fine{0, 1, -1, FineOne, 4 * FineOne, 1 << 62, math.MaxInt64, math.MinInt64} {
			check(x, y)
		}
	}
	state := uint64(7)
	for range 100000 {
		state = state*6364136223846793005 + 1442695040888963407
		x := Fine(int64(state) >> (state >> 58)) // #nosec G115 -- any bit pattern is a Fine.
		state = state*6364136223846793005 + 1442695040888963407
		check(x, Fine(int64(state)>>(state>>58))) // #nosec G115 -- any bit pattern is a Fine.
	}
	// Tiny values keep their length: a Fine square of 3 raw units is 0, but the root of 3²+4² is 5.
	if got := FineHypot(3, -4); got != 5 {
		t.Errorf("FineHypot(3, −4) = %d raw units, want 5", got)
	}
	if got := FineHypot(30000, 40000); got != 50000 {
		t.Errorf("FineHypot(30000, 40000) = %d raw units, want 50000", got)
	}
	if got := FineHypot(FineFromInt(3), FineFromInt(-4)); got != FineFromInt(5) {
		t.Errorf("hypot 3, 4 = %v", got.Float64())
	}
	// The saturation boundary: √2 times the largest Fine does not fit.
	if got := FineHypot(math.MaxInt64, math.MaxInt64); got != math.MaxInt64 {
		t.Errorf("hypot of two maxima = %d", got)
	}
}

func TestFineWrapMatchesTheExactModulo(t *testing.T) {
	t.Parallel()
	bounds := []Fine{
		0, 1, -1, FineOne, -FineOne, FinePi, -FinePi, 3 * FineOne, 1 << 40, -(1 << 40),
		math.MaxInt64, math.MinInt64, math.MaxInt64 - 1, math.MinInt64 + 1,
	}
	for _, f := range fineSamples() {
		for _, low := range bounds {
			for _, high := range bounds {
				got := f.Wrap(low, high)
				if high <= low {
					if got != low {
						t.Fatalf("Wrap(%d, %d, %d) = %d, want low", f, low, high, got)
					}
					continue
				}
				span := new(big.Int).Sub(big.NewInt(int64(high)), big.NewInt(int64(low)))
				off := new(big.Int).Sub(big.NewInt(int64(f)), big.NewInt(int64(low)))
				want := new(big.Int).Add(big.NewInt(int64(low)), off.Mod(off, span)) // Mod is Euclidean.
				if big.NewInt(int64(got)).Cmp(want) != 0 {
					t.Fatalf("Wrap(%d, %d, %d) = %d, want %v", f, low, high, got, want)
				}
			}
		}
	}
}

// refSinCos returns sin and cos of r radians for r a count of Fine units, reducing the
// argument in 400-bit arithmetic first, so that a huge argument costs no accuracy.
func refSinCos(r Fine) (sin, cos float64) {
	two := new(big.Float).SetPrec(400).Mul(refPi(), big.NewFloat(2))
	x := new(big.Float).SetPrec(400).SetInt64(int64(r))
	x.Quo(x, new(big.Float).SetPrec(400).SetInt64(1<<FineFrac))
	k := new(big.Float).SetPrec(400).Quo(x, two)
	// Round k to the nearest integer.
	k.Add(k, big.NewFloat(0.5))
	ki, _ := k.Int(nil)
	if k.Sign() < 0 && !k.IsInt() {
		ki.Sub(ki, big.NewInt(1))
	}
	x.Sub(x, new(big.Float).SetPrec(400).Mul(new(big.Float).SetPrec(400).SetInt(ki), two))
	red, _ := x.Float64()
	return math.Sin(red), math.Cos(red)
}

func refPi() *big.Float {
	const digits = "3.14159265358979323846264338327950288419716939937510582097494459230781640628620899862803482534211706798214808651"
	pi, _, err := big.ParseFloat(digits, 10, 400, big.ToNearestEven)
	if err != nil {
		panic(err)
	}
	return pi
}

func TestCircleConstantsAreRoundedToNearest(t *testing.T) {
	t.Parallel()
	scale := new(big.Float).SetPrec(400).SetInt64(1 << FineFrac)
	round := func(v *big.Float) Fine {
		v.Mul(v, scale)
		v.Add(v, big.NewFloat(0.5))
		i, _ := v.Int(nil)
		return Fine(i.Int64())
	}
	pi := refPi()
	if got, want := FinePi, round(new(big.Float).SetPrec(400).Set(pi)); got != want {
		t.Errorf("FinePi = %d, want %d", got, want)
	}
	if got, want := FineTwoPi, round(
		new(big.Float).SetPrec(400).Mul(pi, big.NewFloat(2)),
	); got != want {
		t.Errorf("FineTwoPi = %d, want %d", got, want)
	}
	if got, want := FineHalfPi, round(
		new(big.Float).SetPrec(400).Quo(pi, big.NewFloat(2)),
	); got != want {
		t.Errorf("FineHalfPi = %d, want %d", got, want)
	}
	// The documented one-unit gap between the nearest 2π and twice the nearest π.
	if FineTwoPi != 2*FinePi-1 {
		t.Errorf("FineTwoPi = %d, 2×FinePi = %d", FineTwoPi, 2*FinePi)
	}
	// 2¹²⁸÷2π and 2π×2⁶¹.
	inv := new(big.Int).Lsh(big.NewInt(1), 128)
	invF := new(big.Float).SetPrec(400).SetInt(inv)
	invF.Quo(invF, new(big.Float).SetPrec(400).Mul(pi, big.NewFloat(2)))
	invI, _ := invF.Int(nil)
	words := new(
		big.Int,
	).Or(new(big.Int).Lsh(new(big.Int).SetUint64(invTwoPiHi), 64), new(big.Int).SetUint64(invTwoPiLo))
	if invI.Cmp(words) != 0 {
		t.Errorf("invTwoPi words = %x, want %x", words, invI)
	}
	tp := new(big.Float).SetPrec(400).Mul(pi, big.NewFloat(2))
	tp.Mul(tp, new(big.Float).SetPrec(400).SetInt64(1<<61))
	tp.Add(tp, big.NewFloat(0.5))
	tpI, _ := tp.Int(nil)
	if tpI.Cmp(new(big.Int).SetUint64(twoPi61)) != 0 {
		t.Errorf("twoPi61 = %d, want %v", twoPi61, tpI)
	}
}

// goldenHash is the FNV-1a hash of every result of the Fine mathematics over a seeded sweep.
// A change to any result changes it. The same value must hold on every target: the functions
// use only integer arithmetic, so it is checked natively, on linux/amd64, and in WebAssembly.
const goldenHash uint64 = 0xb2cd2bcf50f0c90d

func TestFineMathematicsGoldenHash(t *testing.T) {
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
	edge := []Fine{0, 1, -1, FineOne, -FineOne, FinePi, -FinePi, math.MaxInt64, math.MinInt64}
	for _, e := range edge {
		s, c := FineSinCos(e)
		put(
			int64(e.Sqrt()),
			int64(AngleFromRadians(e)),
			int64(s),
			int64(c),
			int64(FineAtan2(e, FineOne)),
		)
	}
	for i := range 4000 {
		x, y := Fine(next()), Fine(next())
		shift := uint(next()&63) % 63 // Every magnitude, down to a single raw unit.
		x, y = x>>shift, y>>(uint(next()&63)%63)
		s, c := FineSinCos(x)
		a := AngleFromRadians(y)
		put(
			int64(x.Sqrt()), int64(FineHypot(x, y)), int64(FineFromRatio(int64(x), int64(y))),
			int64(x.Wrap(-FinePi, FinePi)), int64(y.Wrap(math.MinInt64, math.MaxInt64)),
			int64(s), int64(c), int64(a), int64(a.FineRadians()), int64(FineAtan2(y, x)),
		)
		_ = i
	}
	got := h.Sum64()
	if goldenHash == 0 {
		t.Fatalf("golden hash is unset; the sweep gives %#x", got)
	}
	if got != goldenHash {
		t.Errorf("sweep hash = %#x, want %#x", got, goldenHash)
	}
}

func TestFineMathematicsDoesNotAllocate(t *testing.T) {
	// Not parallel: AllocsPerRun measures the whole process.
	x, y := Fine(123456789012), Fine(-987654321)
	for name, f := range map[string]func(){
		"Sqrt":             func() { _ = x.Sqrt() },
		"FineFromRatio":    func() { _ = FineFromRatio(98, 10) },
		"FineHypot":        func() { _ = FineHypot(x, y) },
		"Wrap":             func() { _ = x.Wrap(-FinePi, FinePi) },
		"AngleFromRadians": func() { _ = AngleFromRadians(x) },
		"FineRadians":      func() { _ = Angle(123456789).FineRadians() },
		"FineSinCos":       func() { _, _ = FineSinCos(x) },
		"FineAtan2":        func() { _ = FineAtan2(y, x) },
	} {
		if n := testing.AllocsPerRun(100, f); n != 0 {
			t.Errorf("%s allocates %v times", name, n)
		}
	}
}

func BenchmarkFineSqrt(b *testing.B) {
	for i := range b.N {
		sinkFine += Fine(int64(i)*2654435761 + 1).Sqrt()
	}
}

func BenchmarkFineHypot(b *testing.B) {
	for i := range b.N {
		sinkFine += FineHypot(Fine(int64(i)*2654435761), Fine(int64(i)*40503))
	}
}

func BenchmarkFineWrap(b *testing.B) {
	for i := range b.N {
		sinkFine += Fine(int64(i)*2654435761).Wrap(-FinePi, FinePi)
	}
}

func BenchmarkFineFromRatio(b *testing.B) {
	for i := range b.N {
		sinkFine += FineFromRatio(int64(i), 981)
	}
}
