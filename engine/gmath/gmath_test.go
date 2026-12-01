package gmath

import (
	"image/color"
	"math"
	"testing"
)

func near(a, b float64) bool {
	return math.Abs(a-b) <= 1e-9*math.Max(1, math.Max(math.Abs(a), math.Abs(b)))
}

func nearVec(a, b Vec2) bool { return near(a.X, b.X) && near(a.Y, b.Y) }

func TestVec2(t *testing.T) {
	t.Parallel()
	v := Vec2{3, 4}
	if v.Len() != 5 || v.Dist(Vec2{}) != 5 {
		t.Errorf("Len = %v", v.Len())
	}
	if got := v.Normalize(); !nearVec(got, Vec2{0.6, 0.8}) {
		t.Errorf("Normalize = %v", got)
	}
	if got := (Vec2{}).Normalize(); got != (Vec2{}) {
		t.Errorf("Normalize of zero = %v", got)
	}
	if v.Dot(v.Perp()) != 0 || v.Cross(v) != 0 || (Vec2{1, 0}).Cross(Vec2{0, 1}) != 1 {
		t.Error("Dot, Cross, or Perp is wrong")
	}
	if got := (Vec2{1, 0}).Rotate(math.Pi / 2); !nearVec(got, Vec2{0, 1}) {
		t.Errorf("Rotate = %v", got)
	}
	if got := FromAngle(math.Pi / 3).Angle(); !near(got, math.Pi/3) {
		t.Errorf("Angle = %v", got)
	}
	a, b := Vec2{1, 2}, Vec2{5, -6}
	if a.Lerp(b, 0) != a || a.Lerp(b, 1) != b || a.Lerp(b, 0.5) != (Vec2{3, -2}) {
		t.Error("Lerp misses an end or the middle")
	}
	if got := a.Add(b).Sub(b).Mul(2).Neg(); got != (Vec2{-2, -4}) {
		t.Errorf("Add, Sub, Mul, Neg = %v", got)
	}
}

func TestVec3(t *testing.T) {
	t.Parallel()
	v := Vec3{2, 3, 6}
	if v.Len() != 7 {
		t.Errorf("Len = %v", v.Len())
	}
	if got := (Vec3{1, 0, 0}).Cross(Vec3{0, 1, 0}); got != (Vec3{0, 0, 1}) {
		t.Errorf("x × y = %v", got)
	}
	if got := v.Normalize().Len(); !near(got, 1) {
		t.Errorf("Normalize has length %v", got)
	}
	if got := (Vec3{}).Normalize(); got != (Vec3{}) {
		t.Errorf("Normalize of zero = %v", got)
	}
	if v.Dot(Vec3{1, 1, 1}) != 11 || v.XY() != (Vec2{2, 3}) {
		t.Error("Dot or XY is wrong")
	}
	if got := (Vec3{}).Lerp(v, 0.5); got != (Vec3{1, 1.5, 3}) {
		t.Errorf("Lerp = %v", got)
	}
	if got := v.Add(v).Sub(v).Mul(2).Neg(); got != (Vec3{-4, -6, -12}) {
		t.Errorf("Add, Sub, Mul, Neg = %v", got)
	}
}

func TestAffineComposesInTheOrderItIsRead(t *testing.T) {
	t.Parallel()
	// Scale by two, turn a quarter, then move by (10, 0): (1, 0) → (2, 0) → (0, 2) → (10, 2).
	m := Scale(2, 2).Then(Rotate(math.Pi / 2)).Then(Translate(10, 0))
	if got := m.Apply(Vec2{1, 0}); !nearVec(got, Vec2{10, 2}) {
		t.Errorf("Apply = %v", got)
	}
	// A direction ignores the move.
	if got := m.ApplyDir(Vec2{1, 0}); !nearVec(got, Vec2{0, 2}) {
		t.Errorf("ApplyDir = %v", got)
	}
	// The other order moves first, and so lands somewhere else.
	n := Translate(10, 0).Then(Rotate(math.Pi / 2)).Then(Scale(2, 2))
	if got := n.Apply(Vec2{1, 0}); !nearVec(got, Vec2{0, 22}) {
		t.Errorf("reversed Apply = %v", got)
	}
	if got := Identity.Apply(Vec2{7, 8}); got != (Vec2{7, 8}) {
		t.Errorf("Identity moved a point to %v", got)
	}
}

func TestAffineInverseUndoesTheTransform(t *testing.T) {
	t.Parallel()
	for _, m := range []Affine{
		Translate(3, -4),
		Scale(2, 0.5).Then(Rotate(0.7)).Then(Translate(5, 6)),
		Scale(-1, 1).Then(Rotate(2)), // A flip has a negative determinant.
		{XX: 1, XY: 2, X0: 3, YX: 0.5, YY: 4, Y0: -2},
	} {
		inv, ok := m.Inverse()
		if !ok {
			t.Fatalf("%v has no inverse", m)
		}
		for _, p := range []Vec2{{0, 0}, {1, 0}, {-3, 7}, {100, -250}} {
			if got := inv.Apply(m.Apply(p)); !nearVec(got, p) {
				t.Errorf("%v: inverse gave %v for %v", m, got, p)
			}
		}
		if id := m.Then(inv); !near(id.XX, 1) || !near(id.YY, 1) || !near(id.XY, 0) || !near(id.X0, 0) {
			t.Errorf("%v then its inverse = %v", m, id)
		}
	}
	for _, m := range []Affine{{}, Scale(1, 0), {XX: 1, XY: 2, YX: 2, YY: 4}, {XX: math.NaN(), YY: 1}} {
		if _, ok := m.Inverse(); ok {
			t.Errorf("%v has an inverse", m)
		}
	}
}

func TestTransformScalesThenTurnsThenMoves(t *testing.T) {
	t.Parallel()
	tr := Transform{Position: Vec2{10, 0}, Rotation: math.Pi / 2, Scale: Vec2{2, 3}}
	if got := tr.Affine().Apply(Vec2{1, 1}); !nearVec(got, Vec2{7, 2}) {
		t.Errorf("Apply = %v, want (7, 2)", got)
	}
	if d := tr.Affine().Det(); !near(d, 6) {
		t.Errorf("Det = %v", d)
	}
}

type tileSpace struct{}

func TestPointsKeepTheirSpace(t *testing.T) {
	t.Parallel()
	p := At[Ground](1, 2)
	q := p.Add(Vec2{2, 2})
	if q.Sub(p) != (Vec2{2, 2}) || q.Vec() != (Vec2{3, 4}) || p.Lerp(q, 0.5) != At[Ground](2, 3) {
		t.Errorf("Add, Sub, Vec, or Lerp is wrong: %v", q)
	}
	// This line would not compile: var _ Point[Logical] = p.
	_ = At[tileSpace](0, 0)
}

func TestScalarHelpers(t *testing.T) {
	t.Parallel()
	if Lerp(2, 10, 0) != 2 || Lerp(2, 10, 1) != 10 || Lerp(2, 10, 0.5) != 6 || Lerp(2, 10, 2) != 18 {
		t.Error("Lerp is wrong")
	}
	// a + (b−a)×1 is not b in floating point for these ends, and Lerp must still hit b.
	if got := Lerp(0.1, 0.7, 1); got != 0.7 {
		t.Errorf("Lerp(0.1, 0.7, 1) = %v", got)
	}
	if InverseLerp(100, 300, 150) != 0.25 || InverseLerp(5, 5, 9) != 0 {
		t.Error("InverseLerp is wrong")
	}
	if Remap(5, 0, 10, 100, 200) != 150 || Remap(5, 0, 10, 200, 100) != 150 ||
		Remap(3, 7, 7, 99, 100) != 99 {
		t.Error("Remap is wrong")
	}
	if Clamp(5, 1, 3) != 3 || Clamp(-5, 1, 3) != 1 || Clamp(2, 3, 1) != 3 {
		t.Error("Clamp is wrong")
	}
	for _, c := range []struct{ v, low, high, want float64 }{
		{5, 0, 10, 5}, {10, 0, 10, 0}, {-1, 0, 10, 9}, {23, 0, 10, 3}, {-23, 0, 10, 7}, {4, 3, 3, 3},
	} {
		if got := Wrap(c.v, c.low, c.high); got != c.want {
			t.Errorf("Wrap(%v, %v, %v) = %v, want %v", c.v, c.low, c.high, got, c.want)
		}
	}
	if Smoothstep(0, 1, -1) != 0 || Smoothstep(0, 1, 2) != 1 || Smoothstep(0, 1, 0.5) != 0.5 {
		t.Error("Smoothstep is wrong")
	}
	if Smootherstep(0, 1, -1) != 0 || Smootherstep(0, 1, 2) != 1 ||
		!near(Smootherstep(0, 1, 0.5), 0.5) {
		t.Error("Smootherstep is wrong")
	}
}

func TestEveryEasingStartsAtZeroAndEndsAtOne(t *testing.T) {
	t.Parallel()
	curves := map[string]Easing{
		"Linear": Linear, "Quad": Quad, "Cubic": Cubic, "Sine": Sine, "Expo": Expo,
		"Back": Back, "Elastic": Elastic, "Bounce": Bounce,
	}
	for name, e := range curves {
		for shape, f := range map[string]Easing{"in": e, "out": e.Out(), "inout": e.InOut()} {
			if got := f(0); !near(got, 0) && !(name == "Expo" && math.Abs(got) < 1e-3) {
				t.Errorf("%s %s at 0 = %v", name, shape, got)
			}
			if got := f(
				1,
			); !near(got, 1) &&
				!(name == "Expo" && shape == "out" && math.Abs(got-1) < 1e-3) {
				t.Errorf("%s %s at 1 = %v", name, shape, got)
			}
		}
	}
}

func TestEasingsHaveTheirShape(t *testing.T) {
	t.Parallel()
	// Curves that do not leave [0, 1] rise without ever falling.
	for name, e := range map[string]Easing{"Quad": Quad, "Cubic": Cubic, "Sine": Sine, "Expo": Expo} {
		for _, f := range []Easing{e, e.Out(), e.InOut()} {
			prev := f(0)
			for i := 1; i <= 100; i++ {
				v := f(float64(i) / 100)
				if v < prev-1e-12 {
					t.Fatalf("%s falls at %d/100: %v after %v", name, i, v, prev)
				}
				prev = v
			}
		}
	}
	if !(Quad(0.5) < 0.5 && Quad.Out()(0.5) > 0.5 && near(Quad.InOut()(0.5), 0.5)) {
		t.Error("Quad does not start slow, end slow, and pass the middle in the middle")
	}
	// Back dips below zero before it rises, and elastic and bounce reach past their ends or touch
	// them.
	if Back(0.2) >= 0 {
		t.Errorf("Back(0.2) = %v, want below zero", Back(0.2))
	}
	if Elastic.Out()(0.1) <= 1 {
		t.Errorf("Elastic out(0.1) = %v, want past 1", Elastic.Out()(0.1))
	}
	if got := Bounce.Out()(1.0 / 2.75 * 1.5); got < 0.7 || got > 1 {
		t.Errorf("Bounce out inside the first bounce = %v", got)
	}
}

func TestBezier(t *testing.T) {
	t.Parallel()
	p0, p1, p2, p3 := Vec2{0, 0}, Vec2{0, 10}, Vec2{10, 10}, Vec2{10, 0}
	if QuadBezier(p0, p1, p3, 0) != p0 || QuadBezier(p0, p1, p3, 1) != p3 {
		t.Error("QuadBezier misses an end")
	}
	if got := QuadBezier(p0, p1, p3, 0.5); !nearVec(got, Vec2{2.5, 5}) {
		t.Errorf("QuadBezier midpoint = %v", got)
	}
	if CubicBezier(p0, p1, p2, p3, 0) != p0 || CubicBezier(p0, p1, p2, p3, 1) != p3 {
		t.Error("CubicBezier misses an end")
	}
	if got := CubicBezier(p0, p1, p2, p3, 0.5); !nearVec(got, Vec2{5, 7.5}) {
		t.Errorf("CubicBezier midpoint = %v", got)
	}
	// A straight line of control points is a straight line, at an even pace.
	a, b := Vec2{0, 0}, Vec2{9, 3}
	if got := CubicBezier(
		a,
		a.Lerp(b, 1.0/3),
		a.Lerp(b, 2.0/3),
		b,
		0.25,
	); !nearVec(
		got,
		Vec2{2.25, 0.75},
	) {
		t.Errorf("a straight cubic at 1/4 = %v", got)
	}
}

func TestDampDoesNotDependOnTheFrameRate(t *testing.T) {
	t.Parallel()
	run := func(steps int) float64 {
		v := 0.0
		for range steps {
			v = Damp(v, 10, 4, 1.0/float64(steps))
		}
		return v
	}
	want := 10 * (1 - math.Exp(-4))
	for _, steps := range []int{1, 2, 30, 60, 144} {
		if got := run(steps); !near(got, want) {
			t.Errorf("%d steps reached %v, want %v", steps, got, want)
		}
	}
}

func TestSmoothDampArrivesWithoutOvershoot(t *testing.T) {
	t.Parallel()
	for _, dt := range []float64{1.0 / 30, 1.0 / 60, 1.0 / 144} {
		v, vel := 0.0, 0.0
		for range int(2 / dt) {
			v, vel = SmoothDamp(v, 10, vel, 0.3, dt)
			if v > 10+1e-9 {
				t.Fatalf("dt %v overshot to %v", dt, v)
			}
		}
		if math.Abs(v-10) > 0.01 {
			t.Errorf("dt %v ended at %v, want about 10", dt, v)
		}
	}
	// The path is about the same at two frame rates.
	at := func(dt float64) float64 {
		v, vel := 0.0, 0.0
		for range int(math.Round(0.3 / dt)) {
			v, vel = SmoothDamp(v, 10, vel, 0.3, dt)
		}
		return v
	}
	if math.Abs(at(1.0/30)-at(1.0/120)) > 0.15 {
		t.Errorf("0.3 s gives %v at 30 Hz and %v at 120 Hz", at(1.0/30), at(1.0/120))
	}
	if v, vel := SmoothDamp(4, 4, 0, 0.3, 0.016); v != 4 || vel != 0 {
		t.Errorf("a body at rest on its target moved to %v with velocity %v", v, vel)
	}
	if v, _ := SmoothDamp(0, 10, 0, 0, 1); math.Abs(v-10) > 1e-6 {
		t.Errorf("a zero smooth time reached %v, want a jump to 10", v)
	}
}

func TestLerpColor(t *testing.T) {
	t.Parallel()
	red, blue := color.NRGBA{255, 0, 0, 255}, color.NRGBA{0, 0, 255, 255}
	if got := LerpColor(red, blue, 0); got != red {
		t.Errorf("t=0 gave %v", got)
	}
	if got := LerpColor(red, blue, 1); got != blue {
		t.Errorf("t=1 gave %v", got)
	}
	if got := LerpColor(red, blue, 0.5); got != (color.NRGBA{128, 0, 128, 255}) {
		t.Errorf("midpoint = %v", got)
	}
	if got := LerpColor(red, blue, 7); got != blue {
		t.Errorf("t=7 gave %v, want it limited to the end", got)
	}
	// A transparent end contributes no color: red fading out stays red, and not a dark red.
	if got := LerpColor(red, color.NRGBA{0, 0, 0, 0}, 0.5); got != (color.NRGBA{255, 0, 0, 128}) {
		t.Errorf("fade out = %v, want red at half alpha", got)
	}
	if got := LerpColor(color.NRGBA{}, color.NRGBA{}, 0.5); got != (color.NRGBA{}) {
		t.Errorf("transparent to transparent = %v", got)
	}
}

func TestHSVRoundTrips(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		c       color.NRGBA
		h, s, v float64
	}{
		{color.NRGBA{255, 0, 0, 255}, 0, 1, 1},
		{color.NRGBA{0, 255, 0, 255}, 120, 1, 1},
		{color.NRGBA{0, 0, 255, 255}, 240, 1, 1},
		{color.NRGBA{255, 255, 0, 255}, 60, 1, 1},
		{color.NRGBA{128, 128, 128, 255}, 0, 0, 128.0 / 255},
		{color.NRGBA{0, 0, 0, 255}, 0, 0, 0},
	} {
		h, s, v := ToHSV(c.c)
		if !near(h, c.h) || !near(s, c.s) || !near(v, c.v) {
			t.Errorf("ToHSV(%v) = %v, %v, %v, want %v, %v, %v", c.c, h, s, v, c.h, c.s, c.v)
		}
		if got := FromHSV(c.h, c.s, c.v, 255); got != c.c {
			t.Errorf("FromHSV(%v, %v, %v) = %v, want %v", c.h, c.s, c.v, got, c.c)
		}
	}
	for r := 0; r < 256; r += 17 {
		for g := 0; g < 256; g += 17 {
			for b := 0; b < 256; b += 17 {
				c := color.NRGBA{uint8(r), uint8(g), uint8(b), 200} // #nosec G115 -- below 256.
				h, s, v := ToHSV(c)
				if got := FromHSV(h, s, v, 200); got != c {
					t.Fatalf("%v round-trips to %v through %v, %v, %v", c, got, h, s, v)
				}
			}
		}
	}
	if got := FromHSV(360+120, 1, 1, 255); got != (color.NRGBA{0, 255, 0, 255}) {
		t.Errorf("a hue past 360 gave %v", got)
	}
	if got := FromHSV(-120, 2, 2, 255); got != (color.NRGBA{0, 0, 255, 255}) {
		t.Errorf("a negative hue with saturation above one gave %v", got)
	}
}
