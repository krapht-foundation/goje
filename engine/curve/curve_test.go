package curve_test

import (
	"errors"
	"hash/fnv"
	"math"
	"testing"

	"github.com/krapht-foundation/goje/engine/curve"
	"github.com/krapht-foundation/goje/engine/fixed"
)

func fine(f float64) fixed.Fine {
	v, ok := fixed.FineFromFloat(f)
	if !ok {
		panic("out of range")
	}
	return v
}

func vec(x, y float64) curve.Vec { return curve.Vec{X: fine(x), Y: fine(y)} }

func vecs(xy ...float64) []curve.Vec {
	pts := make([]curve.Vec, len(xy)/2)
	for i := range pts {
		pts[i] = vec(xy[2*i], xy[2*i+1])
	}
	return pts
}

func dist(a, b curve.Vec) float64 {
	return math.Hypot(a.X.Float64()-b.X.Float64(), a.Y.Float64()-b.Y.Float64())
}

// wavy is an uneven track with unevenly spaced points, closed up to a translation.
func wavy() (pts []curve.Vec, period curve.Vec) {
	return vecs(0, 0, 3, 0, 9, 5, 12, 9, 14, 8, 15, 3, 15.5, 1, 19, 4, 24, 2, 31, 0), vec(36, 0)
}

// wobble is a closed ring of uneven radius and spacing.
func wobble() []curve.Vec {
	return vecs(10, 0, 7, 8, 0, 12, -9, 9, -13, 0, -8, -7, 0, -14, 9, -9)
}

// cluster has two points close together among long gaps, where a uniform Catmull-Rom spline
// makes a kink.
func cluster() []curve.Vec {
	return vecs(0, 0, 20, 0, 20.5, 0.5, 21, 0, 40, 0, 40, 10)
}

func circle(n int, r float64) []curve.Vec {
	pts := make([]curve.Vec, n)
	for i := range pts {
		a := 2 * math.Pi * float64(i) / float64(n)
		pts[i] = vec(r*math.Cos(a), r*math.Sin(a))
	}
	return pts
}

// ref is the same centripetal Catmull-Rom curve in float64, with an arc-length table made of
// fine Simpson steps. It shares no code with the package.
type ref struct {
	pts    [][2]float64
	closed bool
	period [2]float64
	coef   [][4][2]float64
	ts, ls []float64 // Parameter t = segment+u and arc length at each fine knot.
}

const refSteps = 2000 // Fine Simpson intervals per segment.

func newRef(pts []curve.Vec, closed bool, period curve.Vec) *ref {
	r := &ref{closed: closed, period: [2]float64{period.X.Float64(), period.Y.Float64()}}
	for _, p := range pts {
		r.pts = append(r.pts, [2]float64{p.X.Float64(), p.Y.Float64()})
	}
	segs := len(pts) - 1
	if closed {
		segs = len(pts)
	}
	for i := range segs {
		r.coef = append(r.coef, r.segment(i))
	}
	h := 1 / float64(refSteps)
	r.ts, r.ls = []float64{0}, []float64{0}
	for i := range segs {
		// The speed in u jumps at a point, so each interval reads its own segment's ends.
		speed := func(u float64) float64 {
			_, d, _ := r.eval(float64(i) + u)
			return math.Hypot(d[0], d[1])
		}
		for k := range refSteps {
			u := float64(k) * h
			v1 := speed(u + h)
			if k == refSteps-1 {
				v1 = r.endSpeed(i)
			}
			r.ls = append(r.ls, r.ls[len(r.ls)-1]+h/6*(speed(u)+4*speed(u+h/2)+v1))
			r.ts = append(r.ts, float64(i)+u+h)
		}
	}
	return r
}

// endSpeed is |dP/du| at u = 1 of segment i, which eval would read from the next segment.
func (r *ref) endSpeed(i int) float64 {
	c := r.coef[i]
	var d [2]float64
	for k := range 2 {
		d[k] = 3*c[0][k] + 2*c[1][k] + c[2][k]
	}
	return math.Hypot(d[0], d[1])
}

func (r *ref) at(i int) [2]float64 {
	n := len(r.pts)
	if !r.closed {
		switch {
		case i < 0:
			return [2]float64{2*r.pts[0][0] - r.pts[1][0], 2*r.pts[0][1] - r.pts[1][1]}
		case i >= n:
			return [2]float64{2*r.pts[n-1][0] - r.pts[n-2][0], 2*r.pts[n-1][1] - r.pts[n-2][1]}
		}
		return r.pts[i]
	}
	lap := math.Floor(float64(i) / float64(n))
	k := i - int(lap)*n
	return [2]float64{r.pts[k][0] + lap*r.period[0], r.pts[k][1] + lap*r.period[1]}
}

// tangent is the derivative at point k in the knot parameter, from the Barry-Goldman form.
func (r *ref) tangent(k int) [2]float64 {
	p, q, s := r.at(k-1), r.at(k), r.at(k+1)
	a := math.Sqrt(math.Hypot(q[0]-p[0], q[1]-p[1]))
	b := math.Sqrt(math.Hypot(s[0]-q[0], s[1]-q[1]))
	var m [2]float64
	for c := range 2 {
		m[c] = (q[c]-p[c])/a - (s[c]-p[c])/(a+b) + (s[c]-q[c])/b
	}
	return m
}

func (r *ref) segment(i int) (c [4][2]float64) {
	p0, p1 := r.at(i), r.at(i+1)
	dt := math.Sqrt(math.Hypot(p1[0]-p0[0], p1[1]-p0[1]))
	t0, t1 := r.tangent(i), r.tangent(i+1)
	for k := range 2 {
		m0, m1, d := t0[k]*dt, t1[k]*dt, p1[k]-p0[k]
		c[0][k], c[1][k], c[2][k], c[3][k] = m0+m1-2*d, 3*d-2*m0-m1, m0, p0[k]
	}
	return c
}

// eval returns the position and the first two derivatives at t, in [0, segments].
func (r *ref) eval(t float64) (p, d1, d2 [2]float64) {
	i := min(int(t), len(r.coef)-1)
	u := t - float64(i)
	for k := range 2 {
		c := r.coef[i]
		p[k] = ((c[0][k]*u+c[1][k])*u+c[2][k])*u + c[3][k]
		d1[k] = (3*c[0][k]*u+2*c[1][k])*u + c[2][k]
		d2[k] = 6*c[0][k]*u + 2*c[1][k]
	}
	return p, d1, d2
}

func (r *ref) length() float64 { return r.ls[len(r.ls)-1] }

// atDist inverts the table by bisection and interpolates t linearly.
func (r *ref) atDist(d float64) (p, tan [2]float64, curvature float64) {
	lo, hi := 0, len(r.ls)-1
	for hi-lo > 1 {
		if mid := (lo + hi) / 2; r.ls[mid] <= d {
			lo = mid
		} else {
			hi = mid
		}
	}
	t := r.ts[lo] + (r.ts[lo+1]-r.ts[lo])*(d-r.ls[lo])/(r.ls[lo+1]-r.ls[lo])
	p, d1, d2 := r.eval(t)
	sp := math.Hypot(d1[0], d1[1])
	return p, [2]float64{d1[0] / sp, d1[1] / sp}, (d1[0]*d2[1] - d1[1]*d2[0]) / (sp * sp * sp)
}

// nearest is the brute-force nearest point: a dense scan, then a ternary refinement.
func (r *ref) nearest(p [2]float64) (d, distance float64) {
	f := func(t float64) float64 {
		q, _, _ := r.eval(t)
		return math.Hypot(q[0]-p[0], q[1]-p[1])
	}
	segs := len(r.coef)
	bestT, best := 0.0, math.Inf(1)
	const scan = 4000
	for k := 0; k <= segs*scan; k++ {
		if v := f(float64(k) / scan); v < best {
			bestT, best = float64(k)/scan, v
		}
	}
	lo, hi := max(bestT-1.0/scan, 0), min(bestT+1.0/scan, float64(segs))
	for range 60 {
		a, b := lo+(hi-lo)/3, hi-(hi-lo)/3
		if f(a) < f(b) {
			hi = b
		} else {
			lo = a
		}
	}
	t := (lo + hi) / 2
	i := int(t * refSteps)
	return r.ls[i] + (r.ls[min(i+1, len(r.ls)-1)]-r.ls[i])*(t*refSteps-float64(i)), f(t)
}

func nearKnot(s *curve.Spline, d float64) bool {
	for i := range s.Len() + 1 {
		if i < s.Len() || s.PointDist(i-1) != s.Length() {
			if math.Abs(s.PointDist(i).Float64()-d) < 1e-3 {
				return true
			}
		}
	}
	return false
}

// worst measures the position, tangent, and curvature of s against the reference over a sweep
// of n distances.
func worst(t *testing.T, s *curve.Spline, r *ref, n int) (pos, tan, curv, unit float64) {
	t.Helper()
	for i := range n + 1 {
		d := float64(i) * r.length() / float64(n)
		p, tg, k := r.atDist(d)
		smp := s.At(fine(d))
		pos = max(pos, math.Hypot(smp.Pos.X.Float64()-p[0], smp.Pos.Y.Float64()-p[1]))
		tan = max(tan, math.Hypot(smp.Tan.X.Float64()-tg[0], smp.Tan.Y.Float64()-tg[1]))
		if !nearKnot(s, d) { // Curvature jumps at a point, and the table decides which side.
			curv = max(curv, math.Abs(smp.Curvature.Float64()-k))
		}
		unit = max(unit, math.Abs(math.Hypot(smp.Tan.X.Float64(), smp.Tan.Y.Float64())-1))
	}
	return pos, tan, curv, unit
}

func TestAgreesWithFloat64Reference(t *testing.T) {
	t.Parallel()
	pts, period := wavy()
	hard := cluster()
	for _, c := range []struct {
		name                        string
		build                       func() (*curve.Spline, error)
		r                           *ref
		lenTol, posTol, tanTol, cvt float64
	}{
		{"open", func() (*curve.Spline, error) { return curve.New(pts, false) }, newRef(pts, false, curve.Vec{}), 3e-6, 1.5e-5, 6e-5, 4e-4},
		{"periodic", func() (*curve.Spline, error) { return curve.NewPeriodic(pts, period) }, newRef(pts, true, period), 3e-6, 1.5e-5, 6e-5, 4e-4},
		{"ring", func() (*curve.Spline, error) { return curve.New(wobble(), true) }, newRef(wobble(), true, curve.Vec{}), 3e-6, 3e-6, 1e-6, 1e-6},
		{"cluster", func() (*curve.Spline, error) { return curve.New(hard, false) }, newRef(hard, false, curve.Vec{}), 1.5e-5, 3e-5, 5e-5, 5e-4},
	} {
		s, err := c.build()
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		e := math.Abs(s.Length().Float64() - c.r.length())
		t.Logf("%s: length %.5g off by %.3g", c.name, c.r.length(), e)
		if e > c.lenTol {
			t.Errorf("%s: length off by %.3g", c.name, e)
		}
		pos, tan, curv, unit := worst(t, s, c.r, 4000)
		t.Logf(
			"%s: position %.3g, tangent %.3g, curvature %.3g, |tangent|-1 %.3g",
			c.name,
			pos,
			tan,
			curv,
			unit,
		)
		if pos > c.posTol || tan > c.tanTol || curv > c.cvt || unit > 1e-8 {
			t.Errorf("%s: beyond the bounds %g %g %g and unit 1e-8", c.name, c.posTol, c.tanTol, c.cvt)
		}
	}
}

func TestPassesThroughPointsWithContinuousTangent(t *testing.T) {
	t.Parallel()
	pts, period := wavy()
	const eps = 1e-5
	source := map[string][]curve.Vec{"open": pts, "ring": wobble(), "periodic": pts}
	for name, build := range map[string]func() (*curve.Spline, error){
		"open":     func() (*curve.Spline, error) { return curve.New(pts, false) },
		"ring":     func() (*curve.Spline, error) { return curve.New(wobble(), true) },
		"periodic": func() (*curve.Spline, error) { return curve.NewPeriodic(pts, period) },
	} {
		s, err := build()
		if err != nil {
			t.Fatal(err)
		}
		for i := range s.Len() {
			d := s.PointDist(i)
			if got := s.At(d).Pos; dist(got, source[name][i]) > 2e-5 {
				t.Errorf("%s: curve misses point %d: %v want %v", name, i, got, source[name][i])
			}
			if i == 0 || i == s.Len()-1 && name == "open" {
				continue
			}
			before, after := s.At(d.Sub(fine(eps))), s.At(d.Add(fine(eps)))
			if gap := dist(before.Tan, after.Tan); gap > 1e-4 {
				t.Errorf("%s: tangent jumps by %.3g at point %d", name, gap, i)
			}
			if gap := dist(before.Pos, after.Pos); gap > 3e-5 {
				t.Errorf("%s: position jumps by %.3g at point %d", name, gap, i)
			}
		}
	}
	// The ends of the closed ones are knots too.
	for _, build := range []func() (*curve.Spline, error){
		func() (*curve.Spline, error) { return curve.New(wobble(), true) },
		func() (*curve.Spline, error) { return curve.NewPeriodic(pts, period) },
	} {
		s, _ := build()
		if gap := dist(
			s.At(s.Length().Sub(fine(eps))).Tan,
			s.At(s.Length().Add(fine(eps))).Tan,
		); gap > 1e-4 {
			t.Errorf("tangent jumps by %.3g at the closing point", gap)
		}
	}
}

func TestClosedPathsWrapAndPeriodicOnesTranslate(t *testing.T) {
	t.Parallel()
	pts, period := wavy()
	track, _ := curve.NewPeriodic(pts, period)
	ring, _ := curve.New(wobble(), true)
	for _, d := range []float64{0, 1.5, 17.25, 40} {
		a, b, c := track.At(
			fine(d),
		), track.At(
			fine(d).Add(track.Length()),
		), track.At(
			fine(d).Sub(track.Length()),
		)
		if b.Tan != a.Tan || b.Curvature != a.Curvature || b.Pos != a.Pos.Add(period) {
			t.Errorf("lap is not a translated copy at %g: %v vs %v", d, a, b)
		}
		if c.Tan != a.Tan || c.Pos != a.Pos.Sub(period) {
			t.Errorf("previous lap is not a translated copy at %g: %v vs %v", d, a, c)
		}
		if r := ring.At(fine(d)); ring.At(fine(d).Add(ring.Length().Mul(fine(3)))) != r {
			t.Errorf("ring does not repeat after 3 laps at %g", d)
		}
	}
	if track.At(fine(-2)).Pos != track.At(track.Length().Sub(fine(2))).Pos.Sub(period) {
		t.Error("negative distance does not continue on the previous lap")
	}
	// The extremes saturate and do not panic.
	for _, d := range []fixed.Fine{math.MinInt64, math.MaxInt64} {
		_ = track.At(d)
		_ = ring.At(d)
	}
}

func TestOpenPathsClampAtTheEnds(t *testing.T) {
	t.Parallel()
	pts, _ := wavy()
	s, err := curve.New(pts, false)
	if err != nil {
		t.Fatal(err)
	}
	start, end := s.At(0), s.At(s.Length())
	if start.Pos != pts[0] || dist(end.Pos, pts[len(pts)-1]) > 2e-5 {
		t.Errorf("ends at %v and %v", start.Pos, end.Pos)
	}
	for _, d := range []fixed.Fine{-fine(5), math.MinInt64} {
		if s.At(d) != start {
			t.Errorf("distance %v is not clamped to the start", d)
		}
	}
	for _, d := range []fixed.Fine{s.Length().Add(fine(5)), math.MaxInt64} {
		if s.At(d) != end {
			t.Errorf("distance %v is not clamped to the end", d)
		}
	}
	if s.PointDist(s.Len()-1) != s.Length() {
		t.Error("the last point is not at the length")
	}
	// The ghost points leave the end along the first chord, and two points are a line.
	if e := dist(start.Tan, vec(1, 0)); e > 1e-4 {
		t.Errorf("start tangent %v is not along the first chord", start.Tan)
	}
	two, err := curve.New(vecs(1, 1, 4, 5), false)
	if err != nil {
		t.Fatal(err)
	}
	if e := math.Abs(two.Length().Float64() - 5); e > 1e-6 {
		t.Errorf("two points are %g long", two.Length().Float64())
	}
	if m := two.At(fine(2.5)); dist(m.Pos, vec(2.5, 3)) > 1e-6 || m.Curvature != 0 {
		t.Errorf("middle of a line: %+v", m)
	}
}

func TestStraightLineAndCircle(t *testing.T) {
	t.Parallel()
	// Unevenly spaced collinear points still make a straight line at constant height.
	line, err := curve.New(vecs(0, 1, 1, 1, 4, 1, 6, 1, 20, 1), false)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range []float64{0, 0.7, 3.3, 7.9, 12.5, 19.9} {
		smp := line.At(fine(d))
		if math.Abs(smp.Pos.X.Float64()-d) > 1e-6 || smp.Pos.Y != fine(1) || smp.Tan != vec(1, 0) ||
			smp.Curvature != 0 {
			t.Errorf("straight line at %g: %+v", d, smp)
		}
	}
	const r = 10.0
	ring, err := curve.New(circle(32, r), true)
	if err != nil {
		t.Fatal(err)
	}
	if e := math.Abs(ring.Length().Float64()-2*math.Pi*r) / (2 * math.Pi * r); e > 2e-3 {
		t.Errorf("circle length off by %.3g of itself", e)
	}
	for i := range 64 {
		smp := ring.At(ring.Length().Mul(fixed.FineFromRatio(int64(i), 64)))
		x, y := smp.Pos.X.Float64(), smp.Pos.Y.Float64()
		if e := math.Abs(math.Hypot(x, y) - r); e > 0.01 {
			t.Errorf("point %d is %.3g off the circle", i, e)
		}
		if e := math.Abs(smp.Tan.X.Float64()*x/r + smp.Tan.Y.Float64()*y/r); e > 5e-3 {
			t.Errorf("tangent %d is %.3g off perpendicular to the radius", i, e)
		}
		if e := math.Abs(smp.Curvature.Float64()*r - 1); e > 0.04 {
			t.Errorf("curvature %d is %.3g of 1/r off", i, e)
		}
		// Counterclockwise: the tangent at angle a points to a + a quarter turn.
		if smp.Tan.X.Float64()*(-y/r)+smp.Tan.Y.Float64()*(x/r) < 0.99 {
			t.Errorf("tangent %d runs the wrong way", i)
		}
	}
	if a := line.At(fine(5)).Angle(); a != 0 {
		t.Errorf("heading of a line along +x is %v", a)
	}
}

func TestMovesAtConstantSpeedAndNeverBackwards(t *testing.T) {
	t.Parallel()
	pts, period := wavy()
	s, _ := curve.NewPeriodic(pts, period)
	const h = 0.01
	prev := s.At(0)
	var worstExcess, worstShort float64
	for i := 1; i <= int(2*s.Length().Float64()/h); i++ {
		smp := s.At(fine(float64(i) * h))
		moved := dist(smp.Pos, prev.Pos)
		// The chord is never longer than the arc, and falls short of it by the sagitta only.
		worstExcess = max(worstExcess, moved-h)
		worstShort = max(worstShort, h-moved)
		if forward := (smp.Pos.X.Float64()-prev.Pos.X.Float64())*prev.Tan.X.Float64() +
			(smp.Pos.Y.Float64()-prev.Pos.Y.Float64())*prev.Tan.Y.Float64(); forward <= 0 {
			t.Fatalf("moves backwards at %g", float64(i)*h)
		}
		prev = smp
	}
	t.Logf("a step of %g moved %.3g too far and %.3g too short at worst", h, worstExcess, worstShort)
	if worstExcess > 6e-6 || worstShort > 1e-5 {
		t.Errorf("speed is not constant in arc length: %.3g over, %.3g under", worstExcess, worstShort)
	}
}

func TestCursorMatchesAtAndNothingAllocates(t *testing.T) {
	t.Parallel()
	pts, period := wavy()
	open, _ := curve.New(pts, false)
	track, _ := curve.NewPeriodic(pts, period)
	for _, s := range []*curve.Spline{open, track} {
		c := s.Cursor()
		for i := range 2000 {
			d := fine(float64(i*37%900)/10 - 20) // Jumps both ways, and past both ends.
			if got, want := c.Seek(d), s.At(d); got != want {
				t.Fatalf("cursor and At disagree at %v", d)
			}
		}
	}
}

func TestCursorSurvivesAReset(t *testing.T) {
	t.Parallel()
	pts, _ := wavy()
	s, _ := curve.New(pts, false)
	c := s.Cursor()
	c.Seek(s.Length())
	if err := s.Reset(pts[:3], false); err != nil {
		t.Fatal(err)
	}
	if got, want := c.Seek(fine(1)), s.At(fine(1)); got != want {
		t.Errorf("cursor after a Reset gives %v, want %v", got, want)
	}
}

func TestProjectFindsTheNearestPoint(t *testing.T) {
	t.Parallel()
	pts, period := wavy()
	hard := cluster()
	for _, c := range []struct {
		name   string
		s      func() (*curve.Spline, error)
		r      *ref
		points []float64 // x, y pairs, some on the path, some beside it, some beyond the ends.
	}{
		{
			"open", func() (*curve.Spline, error) { return curve.New(pts, false) }, newRef(pts, false, curve.Vec{}),
			[]float64{0, 0, 5, 5, 10, 2, 14, 12, 15.2, 2, 20, 4, 24, 2, 31, 0, -3, -2, 35, 3, 12, 20, 16, 5, 8, -30},
		},
		{
			"ring", func() (*curve.Spline, error) { return curve.New(wobble(), true) }, newRef(wobble(), true, curve.Vec{}),
			[]float64{10, 0, 0, 0, 5, 5, -12, 3, 20, 20, 0, -14, 8, -8, -3, 10, 0, 12.5},
		},
		{
			"periodic", func() (*curve.Spline, error) { return curve.NewPeriodic(pts, period) }, newRef(pts, true, period),
			[]float64{0, 0, 5, 5, 10, 2, 14, 12, 18, -3, 30, 1, 20, 20},
		},
		{
			"cluster", func() (*curve.Spline, error) { return curve.New(hard, false) }, newRef(hard, false, curve.Vec{}),
			[]float64{20.2, 0.2, 21, 1, 10, 3, 40, 5, 41, 11},
		},
	} {
		s, err := c.s()
		if err != nil {
			t.Fatal(err)
		}
		var worstDist, worstAlong float64
		for i := 0; i+1 < len(c.points); i += 2 {
			p := vec(c.points[i], c.points[i+1])
			d, got := s.Project(p)
			_, want := c.r.nearest([2]float64{p.X.Float64(), p.Y.Float64()})
			worstDist = max(worstDist, math.Abs(got.Float64()-want))
			// The point the distance names must be the point nearest to p.
			worstAlong = max(worstAlong, math.Abs(dist(s.At(d).Pos, p)-want))
			if d < 0 || d > s.Length() {
				t.Errorf("%s: distance %v is outside the path", c.name, d)
			}
		}
		t.Logf(
			"%s: distance to the curve off by %.3g, the point named by d by %.3g",
			c.name,
			worstDist,
			worstAlong,
		)
		if worstDist > 1e-6 || worstAlong > 1e-6 {
			t.Errorf("%s: nearest point is off by %.3g and %.3g", c.name, worstDist, worstAlong)
		}
	}
}

func TestProjectInvertsAtAndClampsAtTheEnds(t *testing.T) {
	t.Parallel()
	pts, _ := wavy()
	s, _ := curve.New(pts, false)
	for i := range 41 {
		d := s.Length().Mul(fixed.FineFromRatio(int64(i), 40))
		got, off := s.Project(s.At(d).Pos)
		if off > fine(2e-4) || (got-d).Abs() > fine(2e-3) {
			t.Errorf("Project(At(%v)) = %v, %v", d, got, off)
		}
	}
	// Beyond either end the nearest point is the end, at its distance.
	if d, off := s.Project(vec(-10, 0)); d != 0 || math.Abs(off.Float64()-10) > 1e-3 {
		t.Errorf("before the start: %v, %v", d, off)
	}
	if d, _ := s.Project(vec(100, 0)); d != s.Length() {
		t.Errorf("past the end: %v want %v", d, s.Length())
	}
	// The nearest of a line is the foot of the perpendicular.
	line, _ := curve.New(vecs(0, 0, 10, 0, 30, 0), false)
	if d, off := line.Project(
		vec(7, -3),
	); math.Abs(d.Float64()-7) > 1e-5 ||
		math.Abs(off.Float64()-3) > 1e-5 {
		t.Errorf("foot of a perpendicular: %v, %v", d, off)
	}
}

func TestBadInputIsAnErrorNotAPanic(t *testing.T) {
	t.Parallel()
	huge := curve.MaxCoord + 1
	for name, c := range map[string]struct {
		pts    []curve.Vec
		closed bool
		want   error
	}{
		"empty":               {nil, false, curve.ErrTooFew},
		"one point":           {vecs(0, 0), false, curve.ErrTooFew},
		"two points closed":   {vecs(0, 0, 1, 1), true, curve.ErrTooFew},
		"coincident":          {vecs(0, 0, 0, 0, 0, 0, 0, 0), false, curve.ErrDegenerate},
		"repeated point":      {vecs(0, 0, 5, 0, 5, 0, 9, 3), false, curve.ErrDegenerate},
		"closing repeat":      {vecs(0, 0, 5, 0, 5, 5, 0, 0), true, curve.ErrDegenerate},
		"too close":           {vecs(0, 0, 0.01, 0, 5, 3), false, curve.ErrDegenerate},
		"huge":                {[]curve.Vec{{}, {X: huge}, {X: huge, Y: huge}}, false, curve.ErrRange},
		"huge negative":       {[]curve.Vec{{}, {X: math.MinInt64}, {Y: 1}}, false, curve.ErrRange},
		"largest coordinates": {[]curve.Vec{{X: -curve.MaxCoord, Y: -curve.MaxCoord}, {X: curve.MaxCoord}, {Y: curve.MaxCoord}}, true, nil},
	} {
		s, err := curve.New(c.pts, c.closed)
		if !errors.Is(err, c.want) {
			t.Errorf("%s: error %v, want %v", name, err, c.want)
		}
		if err != nil && (s.Length() != 0 || s.Len() != 0 || s.At(fine(1)) != (curve.Sample{})) {
			t.Errorf("%s: a failed spline holds a curve", name)
		}
		if err == nil {
			// Even the largest curve answers without a panic and with a unit tangent.
			smp := s.At(s.Length().Div(fine(3)))
			s.Project(vec(1, 1))
			if e := math.Abs(math.Hypot(smp.Tan.X.Float64(), smp.Tan.Y.Float64()) - 1); e > 1e-6 {
				t.Errorf("%s: tangent is off by %g", name, e)
			}
		}
	}
	if _, err := curve.NewPeriodic(
		vecs(0, 0, 5, 0, 5, 5),
		curve.Vec{X: huge},
	); !errors.Is(
		err,
		curve.ErrRange,
	) {
		t.Errorf("huge period: %v", err)
	}
	var zero curve.Spline
	if zero.Length() != 0 || zero.At(fine(1)) != (curve.Sample{}) {
		t.Error("the zero spline holds a curve")
	}
	if d, off := zero.Project(vec(1, 1)); d != 0 || off != 0 {
		t.Error("the zero spline has a nearest point")
	}
	// A spline that failed is rebuilt by the next success.
	s, _ := curve.New(vecs(0, 0, 5, 0, 5, 5), false)
	if err := s.Reset(vecs(0, 0, 0, 0), false); err == nil {
		t.Fatal("a degenerate path was accepted")
	}
	if err := s.Reset(vecs(0, 0, 5, 0, 5, 5), false); err != nil || s.Length() == 0 {
		t.Errorf("Reset after an error: %v", err)
	}
}

func TestLookupsAndResetDoNotAllocate(t *testing.T) {
	// Not parallel: AllocsPerRun measures the whole process.
	pts, period := wavy()
	open, _ := curve.New(pts, false)
	track, _ := curve.NewPeriodic(pts, period)
	c := track.Cursor()
	d, p := fine(21.3), vec(11, 4)
	for name, f := range map[string]func(){
		"At":            func() { open.At(d) },
		"Seek":          func() { c.Seek(d) },
		"Project":       func() { track.Project(p) },
		"Reset":         func() { _ = open.Reset(pts, false) },
		"ResetPeriodic": func() { _ = track.ResetPeriodic(pts, period) },
		"ResetFewer":    func() { _ = track.ResetPeriodic(pts[:5], period) },
	} {
		if n := testing.AllocsPerRun(20, f); n != 0 {
			t.Errorf("%s allocates %v times", name, n)
		}
	}
}

// goldenHash is the FNV-1a hash of a seeded sweep of paths, lookups, and projections. The
// package uses only integer arithmetic, so the value must hold on every target.
const goldenHash uint64 = 0x203928e768a20570

func TestGoldenHash(t *testing.T) {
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
	rnd := func(span float64) curve.Vec { // A point within ±span.
		return vec(float64(next()%2001-1000)/1000*span, float64(next()%2001-1000)/1000*span)
	}
	var s curve.Spline
	for i := range 24 {
		n := 2 + int(next()&7)
		pts := make([]curve.Vec, n)
		for k := range pts {
			pts[k] = rnd(5 + 20*float64(i%4))
		}
		var err error
		switch i % 3 {
		case 0:
			err = s.Reset(pts, false)
		case 1:
			err = s.Reset(pts, true)
		default:
			err = s.ResetPeriodic(pts, rnd(50))
		}
		if err != nil {
			put(-1)
			continue
		}
		put(int64(s.Length()), int64(s.PointDist(1)))
		c := s.Cursor()
		for range 40 {
			d := fixed.Fine(next()) >> (uint(next()&63) % 40) // Every size of distance, both signs.
			smp := c.Seek(d)
			put(
				int64(smp.Pos.X),
				int64(smp.Pos.Y),
				int64(smp.Tan.X),
				int64(smp.Tan.Y),
				int64(smp.Curvature),
				int64(smp.Angle()),
			)
			at, off := s.Project(rnd(30))
			put(int64(at), int64(off))
		}
	}
	got := h.Sum64()
	if goldenHash == 0 {
		t.Fatalf("golden hash is unset; the sweep gives %#x", got)
	}
	if got != goldenHash {
		t.Errorf("sweep hash = %#x, want %#x", got, goldenHash)
	}
}

func benchmarkPath() (pts []curve.Vec, period curve.Vec) {
	pts = make([]curve.Vec, 74)
	for i := range pts {
		a := 2 * math.Pi * float64(i) / float64(len(pts))
		pts[i] = vec(8*float64(i)+40*math.Sin(3*a), 25*math.Cos(2*a))
	}
	return pts, vec(8*float64(len(pts)), 0)
}

func BenchmarkSeek(b *testing.B) {
	pts, period := benchmarkPath()
	s, _ := curve.NewPeriodic(pts, period)
	c := s.Cursor()
	b.Run("cursor", func(b *testing.B) {
		d := fine(5)
		for range b.N {
			c.Seek(d)
			d = d.Add(fine(0.01))
		}
	})
	b.Run("random", func(b *testing.B) {
		for i := range b.N {
			s.At(fine(float64(i % 300)))
		}
	})
}

func BenchmarkProject(b *testing.B) {
	pts, period := benchmarkPath()
	s, _ := curve.NewPeriodic(pts, period)
	b.Run("near", func(b *testing.B) {
		p := s.At(fine(300)).Pos.Add(vec(0, 1))
		for range b.N {
			s.Project(p)
		}
	})
	b.Run("far", func(b *testing.B) {
		for range b.N {
			s.Project(vec(300, 400))
		}
	})
}

func BenchmarkReset(b *testing.B) {
	pts, period := benchmarkPath()
	s, _ := curve.NewPeriodic(pts, period)
	for range b.N {
		_ = s.ResetPeriodic(pts, period)
	}
}
