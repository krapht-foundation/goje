package dynamics

import (
	"github.com/krapht-foundation/goje/engine/collide"
	"github.com/krapht-foundation/goje/engine/fixed"
)

// SupportKind says what a body stands on. See Space.Support.
type SupportKind uint8

const (
	// NoSupport is the zero value: the body is in the air, rising, or not in the space.
	NoSupport SupportKind = iota
	// OnSolid means the body stands on the top of a solid.
	OnSolid
	// OnSurface means the body stands on a ground surface, a ramp or a ledge.
	OnSurface
	// OnFloor means the body stands on the floor, Config.Floor.
	OnFloor
	// OnBody means the body stands on another body: a crate, a character, or a lift.
	OnBody
)

// supportSlack is how far, in pixels, a body's bottom may differ from the top of what it
// stands on and still stand on it. The solver leaves a resting stack within a few units
// of 2⁻³² pixel of exact, and a body that moves is a whole pixel's worth of speed away.
const supportSlack = fixed.FineOne / 256

// Support returns what the body with the given ID stands on, and the ID of the solid,
// surface, or body, which is zero for the floor and for NoSupport. A body stands on
// something when its bottom is the top of it, to within 1/256 pixel, the footprints
// overlap, the two interact by layer and mask, and the body is not rising. When several
// things qualify, a solid wins over a surface, a surface over the floor, and the floor
// over a body, and the lowest ID breaks a tie.
//
// Unlike Body.Supported, which is false for a body on another body so that the body is
// not pulled down into what carries it, Support reports bodies too. A game that asks
// whether a character may jump asks for Support to return something other than
// NoSupport. Support reads the current state at the time of the call, changes none, is
// not part of a snapshot or a hash, and allocates nothing once warm. Like the rest of a
// Space it is not safe for concurrent use.
func (s *Space) Support(id uint64) (kind SupportKind, ref uint64) {
	i, ok := s.find(id)
	if !ok {
		return NoSupport, 0
	}
	b := &s.list[i]
	if b.Velocity.Z > 0 {
		return NoSupport, 0
	}
	at := func(top fixed.Fine) bool { return (b.Z - top).Abs() <= supportSlack }

	// The tops that qualify are whole pixels for solids, so the pixel just below the body's
	// bottom, or the one at it, holds them all.
	bottom := floorPixels(b.Z.Add(supportSlack))
	q := b.Shape
	q.Vertical = collide.Interval{Bottom: bottom - 1, Top: bottom + 1}
	if hits, err := s.world.Query(s.hits[:0], nil, q); err == nil {
		s.hits = hits
		for _, h := range hits {
			if h.Source != collide.Solid {
				continue
			}
			if sh, ok := s.world.Solid(h.ID); ok && at(pixels(sh.Vertical.Top)) {
				return OnSolid, h.ID
			}
		}
	}
	if sup, ok := s.ground.Support(
		b.Shape.Footprint,
		b.Z.Add(supportSlack),
		b.DropTicks > 0,
	); ok && at(sup.Height) {
		return OnSurface, sup.ID
	}
	if at(pixels(s.cfg.Floor)) {
		return OnFloor, 0
	}
	s.ids = s.bodies.Overlaps(
		s.ids[:0],
		b.Shape.Footprint,
		collide.Interval{Bottom: bottom - 1, Top: bottom + 1},
	)
	var best uint64
	for _, other := range s.ids {
		j, found := s.find(other)
		if !found || j == i || (best != 0 && other > best) {
			continue
		}
		o := &s.list[j]
		if !at(o.top()) || !interacts(o.Shape, b.Shape) {
			continue
		}
		if _, _, overlap := collide.Separation(o.Shape, b.Shape); overlap {
			best = other
		}
	}
	if best != 0 {
		return OnBody, best
	}
	return NoSupport, 0
}
