package fixed

import (
	"go/ast"
	"go/parser"
	"go/token"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCordicTableMatchesTheStandardLibrary(t *testing.T) {
	t.Parallel()
	for i, got := range cordicAngles {
		want := math.Atan(math.Ldexp(1, -i)) / (2 * math.Pi) * (1 << 48)
		if math.Abs(float64(got)-want) > 1 {
			t.Errorf("cordicAngles[%d] = %d, want about %.2f", i, got, want)
		}
	}
	gain := 1.0
	for i := range cordicSteps {
		gain /= math.Sqrt(1 + math.Ldexp(1, -2*i))
	}
	if got := float64(cordicGain) / (1 << 60); math.Abs(got-gain) > 1e-15 {
		t.Errorf("cordicGain = %v, want %v", got, gain)
	}
	if got := float64(twoPi60) / (1 << 60); math.Abs(got-2*math.Pi) > 1e-15 {
		t.Errorf("twoPi60 = %v, want 2π", got)
	}
	// The table is two thousand times finer than a Fine, so the rounding of SinCos is all that
	// shows.
	for i := range sinTable {
		r := Angle(uint32(i) << (30 - tableBits)).Radians()
		if math.Abs(float64(sinTable[i])/(1<<60)-math.Sin(r)) > 3e-13 ||
			math.Abs(float64(cosTable[i])/(1<<60)-math.Cos(r)) > 3e-13 {
			t.Fatalf("table entry %d is off", i)
		}
	}
}

func TestSinCosAreWithinHalfAUnitOfTheExactValue(t *testing.T) {
	t.Parallel()
	worst := 0.0
	for a := uint64(0); a < 1<<32; a += 4099 { // A prime step visits every kind of offset.
		angle := Angle(a) // #nosec G115 -- a is below 2^32.
		s, c := angle.SinCos()
		r := angle.Radians()
		worst = max(worst, math.Abs(s.Float64()-math.Sin(r)), math.Abs(c.Float64()-math.Cos(r)))
	}
	// Rounding to a Fine is at most half a unit off, and the table adds about 10⁻¹³.
	if limit := 0.5/(1<<FineFrac) + 1e-12; worst > limit {
		t.Errorf("worst error %.3g exceeds %.3g", worst, limit)
	}
	t.Logf("worst sin/cos error: %.3g (one Fine unit is %.3g)", worst, 1.0/(1<<FineFrac))
}

func TestMultiplesOfAQuarterTurnAreExact(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		a        Angle
		sin, cos Fine
	}{
		{0, 0, FineOne},
		{QuarterTurn, FineOne, 0},
		{HalfTurn, 0, -FineOne},
		{HalfTurn + QuarterTurn, -FineOne, 0},
	} {
		if s, co := c.a.SinCos(); s != c.sin || co != c.cos {
			t.Errorf("angle %d: sin %d cos %d, want %d and %d", c.a, s, co, c.sin, c.cos)
		}
	}
	if got := Angle(1 << 29).Sin(); math.Abs(got.Float64()-math.Sqrt2/2) > 1e-9 {
		t.Errorf("sin 45° = %v", got.Float64())
	}
	if got, ok := AngleFromDegrees(30); !ok || math.Abs(got.Sin().Float64()-0.5) > 1e-9 {
		t.Errorf("sin 30° = %v", got.Sin().Float64())
	}
}

func TestAngleArithmeticWraps(t *testing.T) {
	t.Parallel()
	if got := (HalfTurn + QuarterTurn).Add(HalfTurn); got != QuarterTurn {
		t.Errorf("270° + 180° = %d, want 90°", got)
	}
	if got := Angle(0).Sub(QuarterTurn); got != HalfTurn+QuarterTurn {
		t.Errorf("0° − 90° = %d, want 270°", got)
	}
	if got := Angle(10).Sub(Angle(20)).Signed(); got != -10 {
		t.Errorf("shortest turn = %d, want -10", got)
	}
	// The shortest way from 350° to 10° is +20°, across zero.
	a, _ := AngleFromDegrees(10)
	b, _ := AngleFromDegrees(350)
	if d, _ := AngleFromDegrees(20); a.Sub(b) != d || a.Sub(b).Signed() <= 0 {
		t.Errorf("10° − 350° = %v°", a.Sub(b).Degrees())
	}
	if got := QuarterTurn.Neg(); got != HalfTurn+QuarterTurn {
		t.Errorf("Neg = %d", got)
	}
	if got, ok := AngleFromDegrees(-90); !ok || got != HalfTurn+QuarterTurn {
		t.Errorf("-90° = %d, %t", got, ok)
	}
	if _, ok := AngleFromDegrees(math.NaN()); ok {
		t.Error("AngleFromDegrees accepted NaN")
	}
	if got := QuarterTurn.Degrees(); got != 90 {
		t.Errorf("Degrees = %v", got)
	}
}

func TestAtan2IsWithinOneUnitOfTheExactDirection(t *testing.T) {
	t.Parallel()
	check := func(y, x Num) {
		t.Helper()
		got := Atan2(y, x)
		want := math.Atan2(float64(y), float64(x))
		if want < 0 {
			want += 2 * math.Pi
		}
		diff := math.Abs(math.Remainder(got.Radians()-want, 2*math.Pi))
		// One Angle unit is 1.46e-9 radians. The result rounds to the nearest, so half a unit
		// plus the float error of the reference is the bound; one unit leaves room.
		if diff > 1.46e-9 {
			t.Fatalf("Atan2(%d, %d) = %v rad, want %v (off by %.3g)", y, x, got.Radians(), want, diff)
		}
	}
	for _, y := range samples() {
		for _, x := range []Num{0, 1, -1, 3, -3, 255, 256, -256, 1 << 20, -(1 << 20), Max, Min, 12345, -777} {
			if x != 0 || y != 0 {
				check(y, x)
			}
		}
	}
	for d := range 3600 {
		a, _ := AngleFromDegrees(float64(d) / 10)
		v := a.Vec2(FromInt(1000))
		check(v.Y, v.X)
	}
	for _, c := range []struct {
		y, x Num
		want Angle
	}{
		{0, 0, 0},
		{0, 5, 0},
		{5, 0, QuarterTurn},
		{0, -5, HalfTurn},
		{-5, 0, HalfTurn + QuarterTurn},
		{7, 7, 1 << 29},
		{7, -7, 1<<29 + QuarterTurn},
		{Min, 0, HalfTurn + QuarterTurn},
	} {
		if got := Atan2(c.y, c.x); got != c.want {
			t.Errorf("Atan2(%d, %d) = %d, want %d", c.y, c.x, got, c.want)
		}
	}
}

func TestRotateAndDirection(t *testing.T) {
	t.Parallel()
	v := Vec2{FromInt(3), FromInt(4)}
	for _, c := range []struct {
		a    Angle
		want Vec2
	}{
		{0, v},
		{QuarterTurn, Vec2{FromInt(-4), FromInt(3)}},
		{HalfTurn, Vec2{FromInt(-3), FromInt(-4)}},
		{HalfTurn + QuarterTurn, Vec2{FromInt(4), FromInt(-3)}},
	} {
		if got := v.Rotate(c.a); got != c.want {
			t.Errorf("Rotate(%d) = %v, want %v", c.a, got, c.want)
		}
	}
	if got := QuarterTurn.Vec2(FromInt(5)); got != (Vec2{0, FromInt(5)}) {
		t.Errorf("Vec2 of a quarter turn = %v", got)
	}
	if got := QuarterTurn.Vec2(FromInt(-5)); got != (Vec2{0, FromInt(-5)}) {
		t.Errorf("Vec2 with a negative length = %v", got)
	}
	// A turn by any angle keeps the length and adds the angle.
	for a := Angle(12345); a < Angle(1)<<31; a += 70001371 {
		r := v.Rotate(a)
		if d := r.Length() - v.Length(); d < -1 || d > 1 {
			t.Fatalf("Rotate(%d) changes the length by %d", a, d)
		}
		if d := r.Angle().Sub(v.Angle()).Sub(a).Signed(); d < -2<<22 || d > 2<<22 {
			// One Num unit at a length of five is 1/1280 of a radian, about 1.2e6 Angle units.
			t.Fatalf("Rotate(%d) turns by %d units too much", a, d)
		}
	}
}

func TestTanSaturatesAtAQuarterTurn(t *testing.T) {
	t.Parallel()
	if got := QuarterTurn.Tan(); got != math.MaxInt64 {
		t.Errorf("tan 90° = %d, want saturation", got)
	}
	if got := (HalfTurn + QuarterTurn).Tan(); got != math.MinInt64 {
		t.Errorf("tan 270° = %d, want negative saturation", got)
	}
	if got, _ := AngleFromDegrees(45); math.Abs(got.Tan().Float64()-1) > 1e-8 {
		t.Errorf("tan 45° = %v", got.Tan().Float64())
	}
}

// A hash over many results is the same on every target, which a test of the exact values
// cannot say for the whole table. The same number is checked natively and as WebAssembly.
func TestTrigonometryGoldenHash(t *testing.T) {
	t.Parallel()
	h := uint64(14695981039346656037)
	mix := func(v uint64) { h = (h ^ v) * 1099511628211 }
	for a := uint64(0); a < 1<<32; a += 65537 {
		s, c := Angle(a).SinCos() // #nosec G115 -- a is below 2^32.
		mix(uint64(s))            // #nosec G115 -- only the bits matter.
		mix(uint64(c))            // #nosec G115 -- only the bits matter.
	}
	ss := samples()
	for i, y := range ss {
		mix(uint64(Atan2(y, ss[(i*7+1)%len(ss)])))
	}
	const want = 0xf1ce11b7ecc8293
	if h != want {
		t.Errorf("golden hash = %#x, want %#x", h, uint64(want))
	}
}

// Simulation packages must not call the standard library's trigonometry, whose results may
// differ between architectures, import its random number generators, which are seeded
// randomly or promise no stable stream, or import the presentation packages gmath and effects.
// Presentation code may use all of these. The last rule keeps an effect from reaching a rule.
func TestSimulationPackagesAvoidStandardTrigonometryAndRandomness(t *testing.T) {
	t.Parallel()
	banned := map[string]bool{
		"Sin": true, "Cos": true, "Tan": true, "Sincos": true, "Asin": true, "Acos": true,
		"Atan": true, "Atan2": true, "Sinh": true, "Cosh": true, "Tanh": true,
	}
	for _, dir := range []string{
		".", "../collide", "../grid", "../vision", "../replay", "../lockstep", "../matchlog",
		"../save", "../rng", "../../examples/skirmish", "../../examples/hero/arena", "../../examples/hero/control",
	} {
		files, err := filepath.Glob(filepath.Join(dir, "*.go"))
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range files {
			if strings.HasSuffix(name, "_test.go") {
				continue
			}
			src, err := os.ReadFile(name)
			if err != nil {
				t.Fatal(err)
			}
			f, err := parser.ParseFile(token.NewFileSet(), name, src, 0)
			if err != nil {
				t.Fatal(err)
			}
			for _, spec := range f.Imports {
				switch spec.Path.Value {
				case `"math/rand"`, `"math/rand/v2"`, `"crypto/rand"`,
					`"github.com/krapht-foundation/goje/engine/gmath"`,
					`"github.com/krapht-foundation/goje/engine/effects"`:
					t.Errorf("%s imports %s", name, spec.Path.Value)
				}
			}
			ast.Inspect(f, func(n ast.Node) bool {
				if sel, ok := n.(*ast.SelectorExpr); ok {
					if id, isID := sel.X.(*ast.Ident); isID && id.Name == "math" && banned[sel.Sel.Name] {
						t.Errorf("%s calls math.%s", name, sel.Sel.Name)
					}
				}
				return true
			})
		}
	}
}

var sinkFine Fine

func BenchmarkSinCos(b *testing.B) {
	var s, c Fine
	for i := range b.N {
		s, c = Angle(uint32(i) * 2654435761).SinCos() // #nosec G115 -- the wrap is the intent.
		sinkFine += s + c                             // Keeps the compiler from dropping the call.
	}
}

func BenchmarkAtan2(b *testing.B) {
	var a Angle
	for i := range b.N {
		a = Atan2(Num(i%2001-1000), Num(i%1999-999))
	}
	_ = a
}

// The standard library's versions are the reference for speed. They are several times faster
// but may differ between targets, which RFC 0026 explains.
func BenchmarkStdSinCos(b *testing.B) {
	var s, c float64
	for i := range b.N {
		s, c = math.Sincos(
			float64(uint32(i)*2654435761) * 2 * math.Pi / (1 << 32),
		) // #nosec G115 -- the wrap is the intent.
	}
	_, _ = s, c
}

func BenchmarkStdAtan2(b *testing.B) {
	var a float64
	for i := range b.N {
		a = math.Atan2(float64(i%2001-1000), float64(i%1999-999))
	}
	_ = a
}
