package curve

import (
	"errors"
	"math"
	"slices"

	"github.com/krapht-foundation/goje/engine/fixed"
)

// Vec is a point or a direction in metres, or in whatever unit the control points use.
type Vec = fixed.FineVec2

// MaxCoord bounds the coordinates of a control point and of a period: 2²³ units, the range of
// a fixed.Num. Inside it every intermediate value of the construction and of a lookup stays
// far from the limits of a Fine, so the accuracy in the documentation holds.
const MaxCoord fixed.Fine = 1 << (fixed.FineFrac + 23)

const (
	shift = 5 // Each segment has 1<<shift table intervals.
	steps = 1 << shift
	// minSpeed is the least |dP/du| the table accepts, in length units per unit of u, and so
	// the least distance between two neighbouring control points. A shorter one means two
	// points on top of each other, or a curve that stalls.
	minSpeed = fixed.Fine(1) << (fixed.FineFrac - 4)
	step     = fixed.FineOne >> shift // The width of a table interval in u.
	// maxIterations bounds the refinement of the nearest point inside one table interval.
	maxIterations = 12
	// uTolerance ends the refinement: a step in u below 2⁻²⁴ moves the point by less than a
	// 16-millionth of its segment.
	uTolerance = fixed.FineOne >> 24
)

var (
	two, three, four, six = fixed.FineFromInt(
		2,
	), fixed.FineFromInt(
		3,
	), fixed.FineFromInt(
		4,
	), fixed.FineFromInt(
		6,
	)

	// ErrTooFew is returned for fewer than two points of an open path or three of a closed one.
	ErrTooFew = errors.New("curve: an open path needs at least 2 points and a closed one 3")
	// ErrDegenerate is returned when two neighbouring control points are closer than 1/16 of a
	// unit, so that the curve has no speed there.
	ErrDegenerate = errors.New("curve: control points are too close together")
	// ErrRange is returned when a coordinate of a point or of the period is beyond MaxCoord.
	ErrRange = errors.New("curve: a coordinate is beyond MaxCoord")
)

// Sample is the state of the curve at one distance.
type Sample struct {
	Pos Vec // Position, including the period of every whole lap.
	Tan Vec // Unit tangent in the direction of travel.
	// Curvature is the turning rate in radians per length unit, positive when the curve turns
	// toward its left (counterclockwise with y up).
	Curvature fixed.Fine
}

// Angle returns the heading of the tangent as a turn fraction, 0 along +x.
func (s Sample) Angle() fixed.Angle { return fixed.FineAtan2(s.Tan.Y, s.Tan.X) }

// Spline is a Catmull-Rom curve through control points, with an arc-length table. The zero
// value holds no curve: its Length is 0 and its lookups return the zero Sample, until New or
// Reset builds one. Segment i runs from point i to point i+1, with the parameter u in [0, 1].
type Spline struct {
	period Vec
	closed bool
	coef   [][4]Vec     // Per segment the cubic a u³ + b u² + c u + d.
	cum    []fixed.Fine // Arc length from point 0 to each table knot, 1+segments*steps of them.
	speed  []fixed.Fine // |dP/du| at the start, the middle, and the end of each table interval.
	n      int
}

// New builds an open path through points, or a closed one that returns from the last point to
// the first when closed is set. See Reset. The spline it returns after an error holds no curve.
func New(points []Vec, closed bool) (*Spline, error) {
	s := &Spline{}
	err := s.Reset(points, closed)
	return s, err
}

// NewPeriodic builds a path that is closed up to a translation. See ResetPeriodic.
func NewPeriodic(points []Vec, period Vec) (*Spline, error) {
	s := &Spline{}
	err := s.ResetPeriodic(points, period)
	return s, err
}

// Reset rebuilds the spline in place, reusing its storage, so an editor can call it on every
// change of a point. The curve passes through every point, in order. A path needs 2 points, or
// 3 when closed, and neighbouring points at least 1/16 of a unit apart. A closed path has one
// more segment, from the last point back to the first.
//
// The curve is a centripetal Catmull-Rom spline: the knot interval of a segment is the square
// root of its chord, which cannot make a cusp or a loop inside a segment, where the uniform
// spline does when points are unevenly spaced. Its tangent is continuous at every point, and
// so is the arc-length parameter. An open path ends with the ghost points of a reflection,
// the first before point 0 and the last after point n−1, each as far from the end point as its
// neighbour but on the other side, so the curve leaves the end point along its first chord
// and the path of two points is a straight line.
//
// After an error the spline holds no curve until a Reset succeeds. The cost is a few
// microseconds for each segment and no allocation once the storage has grown.
func (s *Spline) Reset(points []Vec, closed bool) error {
	return s.build(points, closed, Vec{})
}

// ResetPeriodic rebuilds the spline as a path that is closed up to a translation: point n is
// point 0 moved by period, so the path repeats, lap after lap, beside itself. A track drawn
// in side view, from the start of one lap to the start of the next, is one. A zero period is a
// ring, as Reset with closed set builds. See Reset.
func (s *Spline) ResetPeriodic(points []Vec, period Vec) error {
	return s.build(points, true, period)
}

// source reads the control points as the endless sequence the construction wants.
type source struct {
	points []Vec
	period Vec
	closed bool
}

// at returns point i. A closed path continues on the next lap, shifted by the period, and an
// open one has its ghost points one step beyond each end.
func (c source) at(i int) Vec {
	n := len(c.points)
	switch {
	case c.closed:
		lap, k := i/n, i%n
		if k < 0 {
			lap, k = lap-1, k+n
		}
		return c.points[k].Add(c.period.Scale(fixed.FineFromInt(lap)))
	case i < 0:
		return c.points[0].Add(c.points[0]).Sub(c.points[1])
	case i >= n:
		return c.points[n-1].Add(c.points[n-1]).Sub(c.points[n-2])
	}
	return c.points[i]
}

// knot returns the centripetal knot interval of a chord, the square root of its length.
func knot(chord Vec) (fixed.Fine, error) {
	l := hypot(chord)
	if l < minSpeed {
		return 0, ErrDegenerate
	}
	return l.Sqrt(), nil
}

// tangent returns the derivative of the curve at point k with respect to the knot parameter,
// the three-point form of the non-uniform Catmull-Rom spline.
func (c source) tangent(k int) (Vec, error) {
	p, q, r := c.at(k-1), c.at(k), c.at(k+1)
	d0, d1 := q.Sub(p), r.Sub(q)
	a, err := knot(d0)
	if err != nil {
		return Vec{}, err
	}
	b, err := knot(d1)
	if err != nil {
		return Vec{}, err
	}
	return divide(d0, a).Sub(divide(r.Sub(p), a.Add(b))).Add(divide(d1, b)), nil
}

func divide(v Vec, f fixed.Fine) Vec { return Vec{X: v.X.Div(f), Y: v.Y.Div(f)} }

func inRange(v Vec) bool { return v.X.Abs() <= MaxCoord && v.Y.Abs() <= MaxCoord }

func (s *Spline) build(points []Vec, closed bool, period Vec) error {
	s.n, s.coef = 0, s.coef[:0] // Nothing is valid until the end.
	n := len(points)
	if n < 2 || closed && n < 3 {
		return ErrTooFew
	}
	if !inRange(period) || slices.ContainsFunc(points, func(p Vec) bool { return !inRange(p) }) {
		return ErrRange
	}
	segments := n - 1
	if closed {
		segments = n
	}
	src := source{points: points, period: period, closed: closed}
	coef := slices.Grow(s.coef, segments)
	cum := slices.Grow(s.cum[:0], segments*steps+1)
	speed := slices.Grow(s.speed[:0], 3*segments*steps)
	for i := range segments {
		m0, err := src.tangent(i)
		if err != nil {
			return err
		}
		m1, err := src.tangent(i + 1)
		if err != nil {
			return err
		}
		p0, p1 := src.at(i), src.at(i+1)
		dt, err := knot(p1.Sub(p0))
		if err != nil {
			return err
		}
		m0, m1 = m0.Scale(dt), m1.Scale(dt) // The Hermite form wants tangents per unit of u.
		delta := p1.Sub(p0)
		coef = append(coef, [4]Vec{
			m0.Add(m1).Sub(delta.Scale(two)),
			delta.Scale(three).Sub(m0.Scale(two)).Sub(m1),
			m0,
			p0,
		})
	}
	total := fixed.Fine(0)
	cum = append(cum, 0)
	for i := range coef {
		v0 := hypot(derivative(&coef[i], 0)) // The speed in u jumps at a point, where dt changes.
		for k := range steps {
			u0 := fixed.Fine(k) * step
			mid, end := hypot(derivative(&coef[i], u0+step/2)), hypot(derivative(&coef[i], u0+step))
			if min(v0, mid, end) < minSpeed {
				return ErrDegenerate
			}
			// Simpson's rule on the speed of the interval.
			total = total.Add(v0.Add(mid.Mul(four)).Add(end).Mul(step).Div(six))
			cum, speed = append(cum, total), append(speed, v0, mid, end)
			v0 = end
		}
	}
	s.n, s.closed, s.period, s.coef, s.cum, s.speed = n, closed, period, coef, cum, speed
	return nil
}

// Len is the number of control points.
func (s *Spline) Len() int { return s.n }

// Length is the arc length of the path, or of one lap of a closed one. It is 0 for a spline
// that holds no curve and saturates for a path of absurd size.
func (s *Spline) Length() fixed.Fine {
	if s.n == 0 {
		return 0
	}
	return s.cum[len(s.cum)-1]
}

// PointDist is the distance from the start to control point i, for i from 0 to Len−1, and to
// the start of the next lap for i equal to Len on a closed path. It panics for another i.
func (s *Spline) PointDist(i int) fixed.Fine { return s.cum[i*steps] }

// At returns the sample at distance d from point 0. On an open path a distance outside
// [0, Length] gives the sample of the nearer end, so the path never leaves its ends. On a
// closed path it continues onto the neighbouring lap, shifted by the period, in both
// directions.
func (s *Spline) At(d fixed.Fine) Sample {
	c := Cursor{s: s}
	return c.Seek(d)
}

// Cursor follows a spline by distance. It remembers the table interval of its last position,
// so a distance that moves a little costs no search. It is a cache: two cursors at the same
// distance give the same sample, and a cursor stays valid across a Reset of its spline.
type Cursor struct {
	s *Spline
	j int
}

// Cursor returns a cursor on s.
func (s *Spline) Cursor() Cursor { return Cursor{s: s} }

// Seek returns the sample at distance d, as At does.
func (c *Cursor) Seek(d fixed.Fine) Sample {
	s := c.s
	if s.n == 0 {
		return Sample{}
	}
	length := s.Length()
	var lap int
	if s.closed {
		q, r := int64(d)/int64(length), int64(d)%int64(length)
		if r < 0 {
			q, r = q-1, r+int64(length)
		}
		lap, d = int(
			q,
		), fixed.Fine(
			r,
		) // #nosec G115 -- a lap count of 2^63 is beyond any use, and FineFromInt saturates.
	} else {
		d = d.Clamp(0, length)
	}
	c.j = s.find(d, c.j)
	j := c.j
	// Inside the interval the arc length is a cubic in w, the position in the interval from 0
	// to 1. Two Newton steps from the proportional guess solve it.
	q := s.interval(j)
	c0 := d.Sub(s.cum[j])
	w := c0.Div(s.cum[j+1].Sub(s.cum[j]))
	for range 2 {
		w = w.Sub(q.arc(w).Sub(c0).Div(step.Mul(q.speed(w))))
	}
	u := fixed.Fine(j%steps)*step + w.Clamp(0, fixed.FineOne).Mul(step)
	p, d1, d2 := eval(&s.coef[j>>shift], u)
	sp := hypot(d1)
	t := divide(d1, sp)
	return Sample{
		Pos:       p.Add(s.period.Scale(fixed.FineFromInt(lap))),
		Tan:       t,
		Curvature: t.X.Mul(d2.Y).Sub(t.Y.Mul(d2.X)).Div(sp).Div(sp),
	}
}

// find returns the table interval j with cum[j] <= d < cum[j+1], starting the search at hint,
// or the last interval for d at the end.
func (s *Spline) find(d fixed.Fine, hint int) int {
	last := len(s.cum) - 2
	hint = min(hint, last)
	for _, j := range [...]int{hint, hint + 1, hint - 1} {
		if j >= 0 && j <= last && s.cum[j] <= d && d < s.cum[j+1] {
			return j
		}
	}
	lo, hi := 0, last
	for lo < hi {
		mid := (lo + hi + 1) / 2
		if s.cum[mid] <= d {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	return lo
}

// quad is the speed inside a table interval: the parabola through its end and middle samples,
// the one Simpson's rule integrated for the table, as v0 + beta w + gamma w² for the position
// w in the interval from 0 to 1.
type quad struct{ v0, beta, gamma fixed.Fine }

func (s *Spline) interval(j int) quad {
	v0, vm, v1 := s.speed[3*j], s.speed[3*j+1], s.speed[3*j+2]
	return quad{
		v0:    v0,
		beta:  vm.Mul(four).Sub(v0.Mul(three)).Sub(v1),
		gamma: v0.Add(v1).Sub(vm.Mul(two)).Mul(two),
	}
}

// speed is |dP/du| at w.
func (q quad) speed(w fixed.Fine) fixed.Fine { return q.v0.Add(w.Mul(q.beta.Add(q.gamma.Mul(w)))) }

// arc is the length of the interval from 0 to w.
func (q quad) arc(w fixed.Fine) fixed.Fine {
	return step.Mul(w).Mul(q.v0.Add(w.Mul(q.beta.Div(two).Add(q.gamma.Mul(w).Div(three)))))
}

// Project returns the point of the path nearest to p: its distance d along the path, in
// [0, Length], and dist, how far p is from it. Where several points are equally near, it
// returns the one with the least d. On a path that is closed up to a translation it searches
// the first lap only, so subtract a whole number of periods from p first when p is on another
// lap, and add that many laps of Length to d. In the tests dist is within 10⁻⁶ of a unit of the
// true distance and the point named by d is as near, for segments of about 10 units; the error
// grows in proportion to the length of the segments, as that of At does. It allocates nothing.
// It skips the segments that cannot hold the nearest point, so the cost is about 10 to 13
// microseconds for 74 segments, four times that in WebAssembly, and it grows with the number of
// segments that are near p.
func (s *Spline) Project(p Vec) (d, dist fixed.Fine) {
	if s.n == 0 {
		return 0, 0
	}
	// Any control point is a point of the path, so the nearest of them bounds the answer from
	// above, and every segment that cannot beat the bound is skipped.
	bound := fixed.Fine(math.MaxInt64)
	for i := range s.coef {
		bound = min(bound, hypot(s.coef[i][3].Sub(p)))
	}
	best, bestJ, bestU := fixed.Fine(math.MaxInt64), 0, fixed.Fine(0)
	for seg := range s.coef {
		c := &s.coef[seg]
		if boxDist(c, p) > bound {
			continue
		}
		a := c[3]
		for k := range steps {
			j := seg*steps + k
			lo := fixed.Fine(k) * step
			b := position(c, lo+step)
			// The curve is within half its arc length of the chord, so this interval cannot hold
			// a point nearer than the chord's distance less that.
			chord, along := chordNearest(p, a, b)
			if chord.Sub((s.cum[j+1]-s.cum[j])/2) <= bound {
				u := nearest(c, p, lo, lo+step, lo+along.Mul(step))
				if r := hypot(position(c, u).Sub(p)); r < best {
					best, bound, bestJ, bestU = r, min(bound, r), j, u
				}
			}
			a = b
		}
	}
	w := (bestU - fixed.Fine(bestJ%steps)*step) << shift
	return min(s.cum[bestJ]+s.interval(bestJ).arc(w), s.cum[bestJ+1]), best
}

// chordNearest returns the distance from p to the chord ab, and the fraction of the chord at
// the nearest point.
func chordNearest(p, a, b Vec) (dist, along fixed.Fine) {
	ab := b.Sub(a)
	l := hypot(ab)
	if l == 0 {
		return hypot(p.Sub(a)), 0
	}
	e := divide(ab, l)
	pa := p.Sub(a)
	x := pa.X.Mul(e.X).Add(pa.Y.Mul(e.Y)).Clamp(0, l)
	return hypot(pa.Sub(e.Scale(x))), x.Div(l)
}

// nearest returns the u in [lo, hi] at which segment c is nearest to p, which it brackets
// by the sign of the slope of the distance, with Newton steps from the guess and bisection
// whenever a step leaves the bracket. The slope is (P−p)·P′ divided by |P′|, so that it does
// not overflow for a point far away.
func nearest(c *[4]Vec, p Vec, lo, hi, guess fixed.Fine) fixed.Fine {
	slope := func(u fixed.Fine) (g, dg fixed.Fine) {
		pos, d1, d2 := eval(c, u)
		sp := hypot(d1)
		t, r := divide(d1, sp), pos.Sub(p)
		return r.X.Mul(t.X).Add(r.Y.Mul(t.Y)), sp.Add(r.X.Mul(d2.X).Add(r.Y.Mul(d2.Y)).Div(sp))
	}
	if g, _ := slope(lo); g >= 0 {
		return lo
	}
	if g, _ := slope(hi); g <= 0 {
		return hi
	}
	u := guess.Clamp(lo, hi)
	for range maxIterations {
		g, dg := slope(u)
		if g > 0 {
			hi = u
		} else {
			lo = u
		}
		next := u.Sub(g.Div(dg))
		if dg <= 0 || next <= lo || next >= hi {
			next = lo + (hi-lo)/2
		}
		if (next - u).Abs() < uTolerance {
			return next
		}
		u = next
	}
	return u
}

func hypot(v Vec) fixed.Fine { return fixed.FineHypot(v.X, v.Y) }

// position is P of a segment at u.
func position(c *[4]Vec, u fixed.Fine) Vec {
	return c[0].Scale(u).Add(c[1]).Scale(u).Add(c[2]).Scale(u).Add(c[3])
}

// derivative is dP/du of a segment at u.
func derivative(c *[4]Vec, u fixed.Fine) Vec {
	return c[0].Scale(three.Mul(u)).Add(c[1].Scale(two)).Scale(u).Add(c[2])
}

// eval returns P, dP/du and d²P/du² of a segment at u.
func eval(c *[4]Vec, u fixed.Fine) (p, d1, d2 Vec) {
	d2 = c[0].Scale(six.Mul(u)).Add(c[1].Scale(two))
	return position(c, u), derivative(c, u), d2
}

// boxDist is a lower bound of the distance from p to a segment: the distance to the box of
// its Bézier control points, which hold the segment in their convex hull.
func boxDist(c *[4]Vec, p Vec) fixed.Fine {
	end := position(c, fixed.FineOne)
	b1 := c[3].Add(divide(c[2], three))
	b2 := end.Sub(divide(derivative(c, fixed.FineOne), three))
	gap := func(v, p0, p1, p2, p3 fixed.Fine) fixed.Fine {
		return max(min(p0, p1, p2, p3).Sub(v), v.Sub(max(p0, p1, p2, p3)), 0)
	}
	return hypot(Vec{
		X: gap(p.X, c[3].X, b1.X, b2.X, end.X),
		Y: gap(p.Y, c[3].Y, b1.Y, b2.Y, end.Y),
	})
}
