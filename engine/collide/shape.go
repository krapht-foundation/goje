package collide

import (
	"math/bits"

	"github.com/krapht-foundation/goje/engine/fixed"
)

// Kind is the outline of a shape's footprint. See specs/queries-m34.md.
type Kind uint8

const (
	// Box fills its footprint. It is the zero value, so every shape written before
	// kinds existed is a box.
	Box Kind = iota
	// Circle is the disc inscribed in a square footprint.
	Circle
	// Capsule is a rectangle with a half disc on each end of its longer side. Its
	// footprint is not square, and the shorter side is its diameter. A capsule is
	// always aligned with an axis.
	Capsule
)

const (
	// defaultLayer is the layer of a shape whose Layer is zero.
	defaultLayer uint32 = 1
	// allLayers is the mask of a shape whose Mask is zero.
	allLayers = ^uint32(0)
)

// layer returns the shape's layer set, with zero meaning the default layer.
func (s *Shape) layer() uint32 {
	if s.Layer == 0 {
		return defaultLayer
	}
	return s.Layer
}

// mask returns the layers the shape collides with, with zero meaning every layer.
func (s *Shape) mask() uint32 {
	if s.Mask == 0 {
		return allLayers
	}
	return s.Mask
}

// interacts reports whether each shape's layer meets the other's mask.
func (s *Shape) interacts(o *Shape) bool {
	if s.Layer|s.Mask|o.Layer|o.Mask == 0 {
		return true // The common case: nothing is filtered.
	}
	return s.layer()&o.mask() != 0 && o.layer()&s.mask() != 0
}

// meets reports whether s overlaps o. The index has already found that the
// footprints overlap, which is all that two boxes need.
func (s *Shape) meets(o *Shape) bool {
	return (s.Kind == Box && o.Kind == Box) || overlap(s.geom(), o.geom())
}

// wellFormed reports whether the shape has a non-empty footprint and vertical
// extent, a known kind, and a footprint that suits the kind.
func (s *Shape) wellFormed() bool {
	if s.Footprint.Empty() || s.Vertical.Empty() {
		return false
	}
	size := s.Footprint.Size()
	switch s.Kind {
	case Box:
		return true
	case Circle:
		return size.X == size.Y
	case Capsule:
		return size.X != size.Y
	}
	return false
}

// geom is a rounded rectangle: every point within r of the core rectangle. A box
// has radius 0, a circle has a core that is one point, and a capsule has a core
// that is a segment. Coordinates are twice the raw fixed-point values, so the
// center of an odd-sized circle is a whole number.
type geom struct{ x0, y0, x1, y1, r int64 }

func (s *Shape) geom() geom {
	fp := s.Footprint
	x0, y0, x1, y1 := int64(fp.Min.X), int64(fp.Min.Y), int64(fp.Max.X), int64(fp.Max.Y)
	w, h := x1-x0, y1-y0
	switch s.Kind {
	case Box:
	case Circle:
		return geom{x0 + x1, y0 + y1, x0 + x1, y0 + y1, w}
	case Capsule:
		if w < h {
			return geom{x0 + x1, 2*y0 + w, x0 + x1, 2*y1 - w, w}
		}
		return geom{2*x0 + h, y0 + y1, 2*x1 - h, y0 + y1, h}
	}
	return geom{2 * x0, 2 * y0, 2 * x1, 2 * y1, 0}
}

// overlap reports whether the interiors of two rounded rectangles share a point.
// Shapes that only touch do not overlap.
func overlap(a, b geom) bool {
	r := a.r + b.r
	gx, gy := max(b.x0-a.x1, a.x0-b.x1), max(b.y0-a.y1, a.y0-b.y1)
	if r == 0 {
		return gx < 0 && gy < 0
	}
	gx, gy = max(gx, 0), max(gy, 0)
	return gx*gx+gy*gy < r*r
}

// orient maps a geometry so that a move along the chosen axis and direction
// becomes a move toward larger X.
func (g geom) orient(vertical, negative bool) geom {
	if vertical {
		g.x0, g.y0, g.x1, g.y1 = g.y0, g.x0, g.y1, g.x1
	}
	if negative {
		g.x0, g.x1 = -g.x1, -g.x0
	}
	return g
}

// axisReach returns how far, in raw units, an oriented mover can travel toward
// larger X before it would overlap the oriented obstacle, and false when the
// obstacle cannot block that move. The reach rounds down, so the mover never
// overlaps what it stops at.
func axisReach(m, o geom) (int64, bool) {
	r := m.r + o.r
	gy := max(o.y0-m.y1, m.y0-o.y1)
	if gy >= r {
		return 0, false
	}
	// Obstacles that start behind the leading edge are behind the mover, or the
	// mover already overlaps them, which the caller rejects before moving.
	gx := o.x0 - m.x1
	if gx < 0 {
		return 0, false
	}
	gy = max(gy, 0)
	// The cores must stay sqrt(r²-gy²) apart along X, rounded up to a whole unit.
	gap := int64(
		isqrtCeil(0, uint64(r*r-gy*gy)),
	) // #nosec G115 -- gy < r, so the radicand is positive.
	return max(gx-gap, 0) >> 1, true
}

// isqrtCeil returns the smallest s with s·s ≥ hi·2⁶⁴+lo, for a value below 2⁷⁴.
func isqrtCeil(hi, lo uint64) uint64 {
	if hi == 0 && lo == 0 {
		return 0
	}
	n := bits.Len64(lo)
	if hi != 0 {
		n = 64 + bits.Len64(hi)
	}
	// 2^⌈n/2⌉ is at least the root, and Newton's method falls from there.
	x := uint64(1) << ((n + 1) / 2)
	for {
		q, _ := bits.Div64(hi, lo, x)
		y := (x + q) >> 1
		if y >= x {
			break
		}
		x = y
	}
	if sh, sl := bits.Mul64(x, x); sh < hi || (sh == hi && sl < lo) {
		x++
	}
	return x
}

// vec makes a vector of raw units.
func vec(
	x, y int64,
) fixed.Vec2 {
	return fixed.Vec2{X: fixed.Num(x), Y: fixed.Num(y)}
} // #nosec G115 -- callers pass small values.
