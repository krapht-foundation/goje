package collide

import (
	"fmt"
	"math/bits"
	"slices"

	"github.com/krapht-foundation/goje/engine/fixed"
)

// MaxCast is the longest a ray or sweep may be along each axis, in raw units: twice
// the board's side. A longer cast is refused, which keeps every product below in 64
// bits and 128 bits.
const MaxCast fixed.Num = 2 * MaxSide * fixed.One

// FractionOne is the Fraction of the whole cast.
const FractionOne = 1 << 16

// Source says which set of a query a Hit came from.
type Source uint8

const (
	// Solid is a shape of the World's solids. It is the zero value.
	Solid Source = iota
	// Body is a member of a Bodies set.
	Body
	// Trigger is a shape of the World's triggers.
	Trigger
)

// Fraction is a distance along a cast in 1/65536 of its whole length, rounded
// toward the start, so the point it names is never inside the shape that was hit.
type Fraction uint32

// Of returns the part of v that the fraction covers, truncated toward zero on each
// axis.
func (f Fraction) Of(v fixed.Vec2) fixed.Vec2 {
	return vec(int64(v.X)*int64(f)/FractionOne, int64(v.Y)*int64(f)/FractionOne)
}

// Ray is a point and the straight move it makes. Vertical is the height of the
// ray, which must be non-empty. A zero Mask hits every layer.
type Ray struct {
	Origin, Delta fixed.Vec2
	Vertical      Interval
	Mask          uint32
}

// Query appends the solids, then the bodies, then the triggers that overlap q, each
// group in ascending ID order. The caller owns dst and can reuse its capacity.
// Vertical extents, layers, and masks apply as they do to a move. A body in bodies
// whose ID is q's ID is skipped, so a body can ask what it touches. The shape may
// extend past the board. Query returns ErrInvalid for a shape that is not well
// formed.
func (w *World) Query(dst []Hit, bodies *Bodies, q Shape) ([]Hit, error) {
	if !q.wellFormed() {
		return dst, fmt.Errorf("%w: query shape %d", ErrInvalid, q.ID)
	}
	start := len(dst)
	w.solids.each(w, q.Footprint, q.Vertical, func(s *Shape) bool {
		if q.interacts(s) && q.meets(s) {
			dst = append(dst, Hit{ID: s.ID, Source: Solid})
		}
		return true
	})
	slices.SortFunc(dst[start:], compareHits)
	start = len(dst)
	bodies.each(q.Footprint, q.Vertical, q.ID, func(s *Shape) bool {
		if q.interacts(s) && q.meets(s) {
			dst = append(dst, Hit{ID: s.ID, Source: Body})
		}
		return true
	})
	slices.SortFunc(dst[start:], compareHits)
	start = len(dst)
	w.triggers.each(w, q.Footprint, q.Vertical, func(s *Shape) bool {
		if q.interacts(s) && q.meets(s) {
			dst = append(dst, Hit{ID: s.ID, Source: Trigger})
		}
		return true
	})
	slices.SortFunc(dst[start:], compareHits)
	return dst, nil
}

// Point is Query for the 1/256 tile cell whose lower corner is p. It appends what
// contains the point, in the order of Query, at some height in v, for shapes whose
// layers meet mask. A zero mask meets every layer.
func (w *World) Point(
	dst []Hit,
	bodies *Bodies,
	p fixed.Vec2,
	v Interval,
	mask uint32,
) ([]Hit, error) {
	one := fixed.Vec2{X: 1, Y: 1}
	return w.Query(dst, bodies, Shape{
		Footprint: fixed.Rect{Min: p, Max: p.Add(one)},
		Vertical:  v,
		Mask:      mask,
	})
}

// Raycast finds the first solid or body the ray enters, or reports false when it
// enters none. Triggers never stop a ray. The origin must be inside the board and
// each component of Delta at most MaxCast in size, or Raycast returns ErrOutside or
// ErrInvalid. A zero Delta hits nothing; use Point to ask what contains a point.
//
// See Hit for the result. A ray that starts inside a shape hits it at fraction 0
// with a zero normal. A ray that only grazes a shape, or ends flush against it,
// does not hit it.
func (w *World) Raycast(bodies *Bodies, r Ray) (Hit, bool, error) {
	if r.Vertical.Empty() {
		return Hit{}, false, fmt.Errorf("%w: ray has no height", ErrInvalid)
	}
	if r.Origin.X < 0 || r.Origin.Y < 0 || r.Origin.X > w.maxX || r.Origin.Y > w.maxY {
		return Hit{}, false, fmt.Errorf("%w: ray origin", ErrOutside)
	}
	if err := checkCast(r.Delta); err != nil {
		return Hit{}, false, err
	}
	o := int64(r.Origin.X)
	p := int64(r.Origin.Y)
	probe := Shape{Layer: allLayers, Mask: r.Mask, Vertical: r.Vertical}
	end := r.Origin.Add(r.Delta)
	region := fixed.Rect{
		Min: fixed.Vec2{X: min(r.Origin.X, end.X), Y: min(r.Origin.Y, end.Y)},
		Max: fixed.Vec2{X: max(r.Origin.X, end.X) + 1, Y: max(r.Origin.Y, end.Y) + 1},
	}
	hit, ok := w.cast(bodies, &probe, geom{2 * o, 2 * p, 2 * o, 2 * p, 0}, region, r.Delta)
	return hit, ok, nil
}

// Sweep finds the first solid or body that body touches on its way along the
// straight move delta, or reports false when it touches none. Triggers never stop
// a sweep. Unlike Move it travels along the line itself and does not slide, so a
// diagonal sweep cannot pass through the corner of a wall, and it reports what it
// hits and how far along it is, and it does not move anything.
//
// body must be well formed and inside the board and each component of delta at most
// MaxCast in size, or Sweep returns ErrInvalid or ErrOutside. A body that already
// overlaps a shape hits it at fraction 0 with a zero normal, and a body that is
// flush against a shape does not hit it until it moves into it. A body in bodies
// with body's own ID is ignored.
func (w *World) Sweep(bodies *Bodies, body Shape, delta fixed.Vec2) (Hit, bool, error) {
	if !body.wellFormed() {
		return Hit{}, false, fmt.Errorf("%w: body %d", ErrInvalid, body.ID)
	}
	if !w.contains(body.Footprint) {
		return Hit{}, false, fmt.Errorf("%w: body %d", ErrOutside, body.ID)
	}
	if err := checkCast(delta); err != nil {
		return Hit{}, false, err
	}
	region := body.Footprint.Union(body.Footprint.Translate(delta))
	hit, ok := w.cast(bodies, &body, body.geom(), region, delta)
	return hit, ok, nil
}

func checkCast(delta fixed.Vec2) error {
	if delta.X.Abs() > MaxCast || delta.Y.Abs() > MaxCast {
		return fmt.Errorf("%w: a cast may be at most %d tiles on each axis", ErrInvalid, 2*MaxSide)
	}
	return nil
}

// before reports whether h is nearer than o: by fraction, then solids before
// bodies, then the lowest ID.
func (h *Hit) before(o *Hit) bool {
	if h.Fraction != o.Fraction {
		return h.Fraction < o.Fraction
	}
	if h.Source != o.Source {
		return h.Source < o.Source
	}
	return h.ID < o.ID
}

// caster finds the nearest hit as the index visits shapes.
type caster struct {
	probe  *Shape
	mover  geom
	dx, dy int64 // The move, in the doubled units of geom.
	best   Hit
	found  bool
	source Source
}

func (c *caster) visit(s *Shape) bool {
	if !c.probe.interacts(s) {
		return true
	}
	f, n, ok := castGeom(c.mover, s.geom(), c.dx, c.dy)
	if !ok {
		return true
	}
	h := Hit{ID: s.ID, Source: c.source, Fraction: f, Normal: n}
	if !c.found || h.before(&c.best) {
		c.best, c.found = h, true
	}
	return true
}

func (w *World) cast(
	bodies *Bodies,
	probe *Shape,
	mover geom,
	region fixed.Rect,
	delta fixed.Vec2,
) (Hit, bool) {
	if delta == (fixed.Vec2{}) {
		return Hit{}, false
	}
	c := caster{probe: probe, mover: mover, dx: 2 * int64(delta.X), dy: 2 * int64(delta.Y)}
	c.source = Solid
	w.solids.each(w, region, probe.Vertical, c.visit)
	c.source = Body
	bodies.each(region, probe.Vertical, probe.ID, c.visit)
	return c.best, c.found
}

// entry collects the earliest way into a rounded rectangle.
type entry struct {
	found, inside bool
	f             Fraction
	n             fixed.Vec2
}

func (e *entry) add(f Fraction, n fixed.Vec2) {
	if !e.found || f < e.f {
		e.found, e.f, e.n = true, f, n
	}
}

// castGeom returns where the mover, moving by (dx, dy), first overlaps o. It treats
// the move as a point travelling through the rounded rectangle whose core is o's
// core grown by the mover's core and whose radius is the sum of the radii. That
// shape is the union of two rectangles and, when the radius is not zero, four
// discs, and the entry is the earliest entry into any of them.
func castGeom(m, o geom, dx, dy int64) (Fraction, fixed.Vec2, bool) {
	r := m.r + o.r
	x0, x1 := o.x0-m.x1, o.x1-m.x0
	y0, y1 := o.y0-m.y1, o.y1-m.y0
	var e entry
	if y0 < y1 {
		e.rect(x0-r, y0, x1+r, y1, dx, dy)
	}
	if r > 0 {
		if x0 < x1 {
			e.rect(x0, y0-r, x1, y1+r, dx, dy)
		}
		for i := range 4 {
			cx, cy := x0, y0
			if i&1 != 0 {
				cx = x1
			}
			if i&2 != 0 {
				cy = y1
			}
			// A core with no width or no height has fewer distinct corners.
			if (i&1 != 0 && x0 == x1) || (i&2 != 0 && y0 == y1) {
				continue
			}
			e.disc(cx, cy, r, dx, dy)
		}
	}
	switch {
	case e.inside:
		return 0, fixed.Vec2{}, true
	case e.found:
		return e.f, e.n, true
	}
	return 0, fixed.Vec2{}, false
}

// ratio is n/d with d > 0.
type ratio struct{ n, d int64 }

func (a ratio) less(b ratio) bool { return a.n*b.d < b.n*a.d }

const far = 1 << 40

// span returns when a point at 0 moving by d along one axis is inside (lo, hi).
func span(lo, hi, d int64) (enter, exit ratio, ok bool) {
	switch {
	case d == 0:
		return ratio{-far, 1}, ratio{far, 1}, lo < 0 && hi > 0
	case d > 0:
		return ratio{lo, d}, ratio{hi, d}, true
	}
	return ratio{-hi, -d}, ratio{-lo, -d}, true
}

// rect adds the entry into the open rectangle (x0, x1) × (y0, y1).
func (e *entry) rect(x0, y0, x1, y1, dx, dy int64) {
	enx, exx, okx := span(x0, x1, dx)
	eny, exy, oky := span(y0, y1, dy)
	if !okx || !oky {
		return
	}
	enter, exit, face := enx, exx, fixed.Vec2{X: -fixed.One}
	if dx < 0 {
		face = fixed.Vec2{X: fixed.One}
	}
	if enter.less(eny) {
		enter, face = eny, fixed.Vec2{Y: -fixed.One}
		if dy < 0 {
			face = fixed.Vec2{Y: fixed.One}
		}
	}
	if exy.less(exit) {
		exit = exy
	}
	// The open interval (enter, exit) must meet [0, 1) of the cast.
	if !enter.less(exit) || exit.n <= 0 || enter.n >= enter.d {
		return
	}
	if enter.n < 0 {
		e.inside = true
		return
	}
	e.add(Fraction(enter.n*FractionOne/enter.d), face) // #nosec G115 -- enter is in [0, 1).
}

// disc adds the entry into the open disc of radius r around (cx, cy).
func (e *entry) disc(cx, cy, r, dx, dy int64) {
	ox, oy := -cx, -cy
	a, b, c := dx*dx+dy*dy, ox*dx+oy*dy, ox*ox+oy*oy-r*r
	switch {
	case c < 0:
		e.inside = true
		return
	case b >= 0:
		return // Moving away, or along the tangent.
	case c == 0:
		e.add(0, radial(ox, oy))
		return
	}
	// The cast meets the disc where a·t² + 2b·t + c = 0, so the first t is
	// c / (-b + √(b²-ac)). b² and ac need up to 74 bits.
	bh, bl := bits.Mul64(uint64(-b), uint64(-b)) // #nosec G115 -- b is negative here.
	ah, al := bits.Mul64(uint64(a), uint64(c))   // #nosec G115 -- a and c are positive here.
	if bh < ah || (bh == ah && bl <= al) {
		return // The line misses the disc, or only touches it.
	}
	dl, borrow := bits.Sub64(bl, al, 0)
	dh, _ := bits.Sub64(bh, ah, borrow)
	// t < 1 exactly when c+b < √D, which holds outright for c+b ≤ 0 and
	// otherwise when the end of the cast is inside the disc.
	if c+b > 0 && a+2*b+c >= 0 {
		return
	}
	// Rounding the root up makes t, and so the fraction, round toward the start.
	s := int64(
		isqrtCeil(dh, dl),
	) // #nosec G115 -- D < 2^75, so its root is below 2^38.
	f := c * FractionOne / (s - b) // c < 2^38, so the product fits.
	e.add(
		Fraction(f),
		radial(ox*FractionOne+dx*f, oy*FractionOne+dy*f),
	) // #nosec G115 -- f is in [0, 65536).
}

// radial returns the unit vector along (x, y), which may be large.
func radial(x, y int64) fixed.Vec2 {
	// Only the direction matters, so scale the components into a Num.
	shift := max(
		bits.Len64(uint64(max(abs64(x), abs64(y))))-30,
		0,
	) // #nosec G115 -- the maximum is non-negative.
	return vec(x>>shift, y>>shift).WithLength(fixed.One)
}

func abs64(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}
