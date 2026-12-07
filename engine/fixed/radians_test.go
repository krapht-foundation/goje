package fixed

import (
	"math"
	"math/big"
	"testing"
)

const fineUnit = 1.0 / (1 << FineFrac)

// radianSamples returns arguments for the radian functions at every magnitude.
func radianSamples(count int) []Fine {
	out := append(make([]Fine, 0, count+40), fineSamples()...)
	out = append(out,
		FinePi, -FinePi, FinePi-1, FinePi+1, FineTwoPi, -FineTwoPi, FineHalfPi, -FineHalfPi,
		3*FineHalfPi, 100*FineOne, -100*FineOne, 1e9*FineOne, -1e9*FineOne,
	)
	state := uint64(0x2545f4914f6cdd1d)
	for len(out) < count {
		state = state*6364136223846793005 + 1442695040888963407
		v := int64(state) // #nosec G115 -- any bit pattern is a Fine.
		out = append(out, Fine(v>>(state>>57%64)))
	}
	return out
}

func TestFineSinCosIsWithinHalfAUnitAndALittle(t *testing.T) {
	t.Parallel()
	worst, worstAt := 0.0, Fine(0)
	for _, r := range radianSamples(200000) {
		s, c := FineSinCos(r)
		ws, wc := refSinCos(r)
		for _, d := range []float64{math.Abs(s.Float64() - ws), math.Abs(c.Float64() - wc)} {
			if d > worst {
				worst, worstAt = d, r
			}
		}
	}
	t.Logf("worst error: %.4f units at %d", worst/fineUnit, worstAt)
	if worst > 0.501*fineUnit {
		t.Errorf("worst error %.4f units at %d, want at most 0.501", worst/fineUnit, worstAt)
	}
}

func TestFineSinCosIsExactlyOddAndEvenAndExactAtZero(t *testing.T) {
	t.Parallel()
	for _, r := range radianSamples(20000) {
		if r == math.MinInt64 {
			continue // Its negation saturates.
		}
		s, c := FineSinCos(r)
		ns, nc := FineSinCos(-r)
		if ns != -s || nc != c {
			t.Fatalf("FineSinCos(±%d) = (%d, %d) and (%d, %d)", r, s, c, ns, nc)
		}
	}
	if s, c := FineSinCos(0); s != 0 || c != FineOne {
		t.Errorf("FineSinCos(0) = %d, %d", s, c)
	}
	s, c := FineSinCos(FineHalfPi)
	if s != FineOne || c < -1 || c > 1 { // FineHalfPi is within half a unit of π/2.
		t.Errorf("FineSinCos(FineHalfPi) = %d, %d", s, c)
	}
}

func TestFineSinCosBeatsTheNearestAngleAlone(t *testing.T) {
	t.Parallel()
	var withCorrection, without float64
	for _, r := range radianSamples(50000) {
		ws, _ := refSinCos(r)
		s, _ := FineSinCos(r)
		withCorrection = max(withCorrection, math.Abs(s.Float64()-ws))
		without = max(without, math.Abs(AngleFromRadians(r).Sin().Float64()-ws))
	}
	// The angle resolution of 1.46×10⁻⁹ rad is six units wide, so half of it is three.
	if without < 2.5*fineUnit || withCorrection > 0.501*fineUnit {
		t.Errorf(
			"without correction %.2f units, with %.2f units",
			without/fineUnit,
			withCorrection/fineUnit,
		)
	}
}

// refAngleFromRadians returns the nearest angle to r radians, and how far the exact quotient
// is from a tie, in angle units.
func refAngleFromRadians(r Fine) (angle Angle, tie float64) {
	two := new(big.Float).SetPrec(400).Mul(refPi(), big.NewFloat(2))
	q := new(big.Float).SetPrec(400).SetInt64(int64(r))
	q.Quo(q, two) // r÷2π in angle units, since both are 2⁻³².
	half := big.NewFloat(0.5)
	nearest := new(big.Float).SetPrec(400)
	if q.Sign() < 0 {
		nearest.Sub(q, half)
	} else {
		nearest.Add(q, half)
	}
	n, _ := nearest.Int(nil) // Truncation toward zero rounds half away from zero.
	frac := new(big.Float).SetPrec(400).Sub(q, new(big.Float).SetPrec(400).SetInt(n))
	f, _ := frac.Abs(frac).Float64()
	mod := new(big.Int).And(n, big.NewInt(1<<32-1)) // Two's complement for a negative n.
	return Angle(uint32(mod.Uint64())), math.Abs(f - 0.5)
}

func TestAngleFromRadiansIsTheNearestAngleForEveryMagnitude(t *testing.T) {
	t.Parallel()
	samples := append(radianSamples(60000), math.MaxInt64, math.MinInt64, math.MinInt64+1)
	for _, r := range samples {
		want, tie := refAngleFromRadians(r)
		if tie < 1e-12 {
			continue // The exact quotient sits on a rounding boundary.
		}
		if got := AngleFromRadians(r); got != want {
			t.Fatalf("AngleFromRadians(%d) = %d, want %d", r, got, want)
		}
	}
	if got := AngleFromRadians(0); got != 0 {
		t.Errorf("angle of 0 = %d", got)
	}
	if got, want := AngleFromRadians(FineTwoPi), Angle(uint32(0)); got != want {
		t.Errorf("angle of FineTwoPi = %d, want %d (one full turn, within a unit)", got, want)
	}
	if got := AngleFromRadians(FineHalfPi); got != QuarterTurn {
		t.Errorf("angle of FineHalfPi = %d, want %d", got, QuarterTurn)
	}
	if got := AngleFromRadians(FinePi); got != HalfTurn {
		t.Errorf("angle of FinePi = %d, want %d", got, HalfTurn)
	}
	for _, r := range samples {
		if r != math.MinInt64 && AngleFromRadians(-r) != -AngleFromRadians(r) {
			t.Fatalf("the angle of ±%d is not mirrored", r)
		}
	}
}

func TestFineRadiansIsTheSignedAngleInRadians(t *testing.T) {
	t.Parallel()
	check := func(a Angle) {
		t.Helper()
		got := a.FineRadians()
		want := float64(a.Signed()) * 2 * math.Pi
		// float64(a)×2π is within 10⁻⁶ units for a below 2³¹.
		if math.Abs(float64(got)-want) > 0.5+1e-6 {
			t.Fatalf("Angle(%d).FineRadians() = %d, want about %.3f", a, got, want)
		}
		if got < -FinePi || got > FinePi {
			t.Fatalf("Angle(%d).FineRadians() = %d is outside [−π, π]", a, got)
		}
		if back := AngleFromRadians(got); back != a {
			t.Fatalf("the round trip of angle %d gives %d", a, back)
		}
	}
	for a := uint64(0); a < 1<<32; a += 65537 {
		check(Angle(a)) // #nosec G115 -- a is below 2^32.
	}
	for _, a := range []Angle{0, 1, 2, QuarterTurn, HalfTurn - 1, HalfTurn, HalfTurn + 1, 1<<32 - 1} {
		check(a)
	}
	if got := HalfTurn.FineRadians(); got != -FinePi {
		t.Errorf("the half turn is %d, want −FinePi", got)
	}
	if got := Angle(1<<32 - 1).FineRadians(); got != -6 && got != -7 {
		t.Errorf("one unit below a full turn is %d, want about −6.28", got)
	}
}

func TestWrapKeepsAnAngleInTheClosedOpenRangeOfPi(t *testing.T) {
	t.Parallel()
	wrap := func(r Fine) Fine { return r.Wrap(-FinePi, FinePi) }
	for _, c := range []struct{ in, want Fine }{
		{0, 0},
		{FinePi - 1, FinePi - 1},
		{FinePi, -FinePi},
		{-FinePi, -FinePi},
		{-FinePi - 1, FinePi - 1},
		{FinePi + 1, -FinePi + 1},
		{2 * FinePi, 0},
		{-2 * FinePi, 0},
		{3 * FinePi, -FinePi},
	} {
		if got := wrap(c.in); got != c.want {
			t.Errorf("wrap(%d) = %d, want %d", c.in, got, c.want)
		}
	}
	for _, r := range radianSamples(5000) {
		w := wrap(r)
		if w < -FinePi || w >= FinePi {
			t.Fatalf("wrap(%d) = %d is outside the range", r, w)
		}
		if r < math.MaxInt64-2*FinePi && wrap(r+2*FinePi) != w {
			t.Fatalf("wrap is not periodic by 2×FinePi at %d", r)
		}
	}
	// The trigonometry of a wrapped angle differs from the original by the wrap's one-unit
	// period error at most, so wrapping does not change what the sine sees by more than that.
	s1, _ := FineSinCos(5 * FineOne)
	s2, _ := FineSinCos(wrap(5 * FineOne))
	if d := s1 - s2; d < -1 || d > 1 {
		t.Errorf("sin 5 differs by %d units after a wrap", d)
	}
}

func TestFineAtan2IsWithinAnAngleUnitForEveryMagnitude(t *testing.T) {
	t.Parallel()
	worst := 0.0
	check := func(y, x Fine) {
		t.Helper()
		if x == 0 && y == 0 {
			if got := FineAtan2(0, 0); got != 0 {
				t.Fatalf("FineAtan2(0, 0) = %d", got)
			}
			return
		}
		turns := math.Atan2(float64(y), float64(x)) / (2 * math.Pi) * (1 << 32)
		got := FineAtan2(y, x)
		// The difference modulo a turn, so that the cut at ±π does not count.
		d := math.Abs(math.Remainder(float64(got)-turns, 1<<32))
		worst = max(worst, d)
		if d > 1 {
			t.Fatalf("FineAtan2(%d, %d) = %d, want about %.3f (off by %.3f)", y, x, got, turns, d)
		}
	}
	for _, y := range radianSamples(300) {
		for _, x := range radianSamples(300)[:150] {
			check(y, x)
		}
	}
	// Tiny vectors keep their direction: one raw unit is a whole vector.
	for _, c := range [][2]Fine{{1, 1}, {1, 2}, {2, 1}, {-1, 3}, {1, -3}, {-1, -1}, {0, 1}, {1, 0}, {0, -1}, {-1, 0}} {
		check(c[0], c[1])
	}
	if got := FineAtan2(1, 1); got != Angle(1<<29) {
		t.Errorf("FineAtan2(1, 1) = %d, want an eighth of a turn", got)
	}
	if got := FineAtan2(1, 0); got != QuarterTurn {
		t.Errorf("FineAtan2(1, 0) = %d, want a quarter turn", got)
	}
	if got := FineAtan2(0, -1); got != HalfTurn {
		t.Errorf("FineAtan2(0, -1) = %d, want a half turn", got)
	}
	// Scaling both coordinates by a power of two keeps the direction, so a tiny vector and a
	// huge one in the same direction agree.
	for _, c := range [][2]Fine{{3, 5}, {-7, 2}, {1, -9}} {
		small := FineAtan2(c[0], c[1])
		for shift := 1; shift < 58; shift += 5 {
			if got := FineAtan2(c[0]<<shift, c[1]<<shift); got != small {
				t.Errorf("FineAtan2 differs at shift %d: %d against %d", shift, got, small)
			}
		}
	}
	t.Logf("worst error: %.3f angle units", worst)
	// Mirror symmetry: the extremes do not overflow.
	for _, v := range []Fine{math.MaxInt64, math.MinInt64} {
		check(v, v)
		check(v, 1)
		check(1, v)
	}
}

// Atan2 on a Num must keep every one of its results: the refactor shares its core.
func TestAtan2OnANumStillAgreesWithTheFineVersion(t *testing.T) {
	t.Parallel()
	for y := Num(-40); y <= 40; y += 3 {
		for x := Num(-40); x <= 40; x += 3 {
			if got, want := Atan2(y, x), FineAtan2(y.Fine(), x.Fine()); got != want {
				t.Fatalf("Atan2(%d, %d) = %d, FineAtan2 = %d", y, x, got, want)
			}
		}
	}
}

func TestAngleSinIsOddToWithinOneUnit(t *testing.T) {
	t.Parallel()
	state := uint64(12345)
	for range 100000 {
		state = state*6364136223846793005 + 1442695040888963407
		a := Angle(uint32(state >> 32)) // #nosec G115 -- the high word is 32 bits.
		s, c := a.SinCos()
		ns, nc := (-a).SinCos()
		if d := ns + s; d < -1 || d > 1 {
			t.Fatalf("sin(−%d) + sin(%d) = %d units", a, a, d)
		}
		if d := nc - c; d < -1 || d > 1 {
			t.Fatalf("cos(−%d) − cos(%d) = %d units", a, a, d)
		}
	}
}

func BenchmarkAngleFromRadians(b *testing.B) {
	var a Angle
	for i := range b.N {
		a += AngleFromRadians(Fine(int64(i) * 2654435761))
	}
	_ = a
}

func BenchmarkFineRadians(b *testing.B) {
	for i := range b.N {
		sinkFine += Angle(
			uint32(i) * 2654435761,
		).FineRadians()
		// #nosec G115 -- the wrap is the intent.
	}
}

func BenchmarkFineSinCos(b *testing.B) {
	var s, c Fine
	for i := range b.N {
		s, c = FineSinCos(Fine(int64(i)*2654435761) >> 8)
		sinkFine += s + c
	}
}

func BenchmarkFineAtan2(b *testing.B) {
	var a Angle
	for i := range b.N {
		a += FineAtan2(Fine(int64(i)%2001-1000)<<20, Fine(int64(i)%1999-999)<<20)
	}
	_ = a
}
