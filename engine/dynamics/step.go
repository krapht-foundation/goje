package dynamics

import (
	"cmp"
	"fmt"
	"slices"

	"github.com/krapht-foundation/goje/engine/collide"
	"github.com/krapht-foundation/goje/engine/fixed"
)

// fraction is how far along a move a hit is, in 1/65536 of it.
const fractionOne = collide.FractionOne

// pair is two bodies, by index in the sorted list, that touched during a step.
type pair struct{ a, b int }

// contact is one overlapping pair of bodies being solved.
type contact struct {
	a, b     int        // Indices of the lower and the higher ID.
	z        fixed.Fine // The lower of the two bottoms, which orders the solving.
	n        Vec3
	vertical bool
	depth    fixed.Fine // Tiles for a planar contact and pixels for a vertical one.
	bias     fixed.Fine // The separating speed that a bounce asks for.
	acc      fixed.Fine // Accumulated normal impulse.
	accT     fixed.FineVec2
	accZ     fixed.Fine // Accumulated friction along Z of a planar contact, in tiles.
	ia, ib   fixed.Fine // Inverse masses, zero for a body that does not move.
	friction fixed.Fine
	// zeroA and zeroB make a body's velocity count as zero in the contact: a platform that
	// carried its rider by displacement does not also drag it by contact.
	zeroA, zeroB bool
}

// Step advances the space by one tick. It returns ErrEmbedded, wrapped, if a body could
// not be kept out of a solid, which is a defect and not a game error.
func (s *Space) Step() error {
	s.touches = s.touches[:0]
	s.raw = s.raw[:0]
	for range s.cfg.Substeps {
		if err := s.substep(); err != nil {
			return err
		}
	}
	s.finish()
	s.tick++
	return nil
}

func (s *Space) substep() error {
	for i := range s.list {
		b := &s.list[i]
		if b.Asleep {
			continue
		}
		b.restsBelow, b.restsAbove, b.grounded, b.carrier = false, false, false, false
		carry := b.InverseMass == 0 && b.Velocity != (Vec3{})
		if carry {
			s.collectRiders(i)
		}
		s.integrate(b)
		before, from, fromZ := b.Shape, b.Position, b.Z
		if err := s.movePlanar(b); err != nil {
			return err
		}
		s.snap(b)
		if err := s.moveVertical(b); err != nil {
			return err
		}
		b.sync()
		if b.Shape != before {
			if err := s.publish(b); err != nil {
				return err
			}
		}
		if carry {
			d := Vec3{X: b.Position.X.Sub(from.X), Y: b.Position.Y.Sub(from.Y), Z: b.Z.Sub(fromZ)}
			b.carrier = d != (Vec3{})
			if err := s.carryRiders(d); err != nil {
				return err
			}
		}
	}
	if err := s.solveContacts(); err != nil {
		return err
	}
	for i := range s.list {
		if b := &s.list[i]; !b.Asleep {
			b.Supported = b.grounded
		}
	}
	return nil
}

// collectRiders finds the bodies standing on the platform at index p, and the bodies
// standing on those, and leaves them in s.riders marked as carried. A body stands on
// another when its bottom is exactly the other's top and the footprints overlap.
func (s *Space) collectRiders(p int) {
	s.riders = append(s.riders[:0], p)
	s.list[p].carried = true
	for k := 0; k < len(s.riders); k++ {
		base := &s.list[s.riders[k]]
		top := base.top()
		bottom := floorPixels(top)
		s.ids = s.bodies.Overlaps(
			s.ids[:0],
			base.Shape.Footprint,
			collide.Interval{Bottom: bottom - 1, Top: bottom + 2},
		)
		for _, id := range s.ids {
			j, _ := s.find(id)
			r := &s.list[j]
			if r.carried || r.InverseMass == 0 || r.Z != top || !interacts(base.Shape, r.Shape) {
				continue
			}
			if _, _, ok := collide.Separation(base.Shape, r.Shape); ok {
				r.carried = true
				s.riders = append(s.riders, j)
			}
		}
	}
}

// carryRiders shifts the riders that collectRiders found by the displacement of their
// platform, which is the first of them, and clears the marks.
func (s *Space) carryRiders(d Vec3) error {
	for k, j := range s.riders {
		r := &s.list[j]
		r.carried = false
		if k == 0 || d == (Vec3{}) {
			continue
		}
		at, z := r.Position, r.Z
		if err := s.shift(r, d); err != nil {
			return err
		}
		if r.Position != at || r.Z != z {
			s.wake(r)
		}
	}
	return nil
}

// integrate changes the velocity of a body of finite mass by its forces, gravity, and
// damping, over one substep.
func (s *Space) integrate(b *Body) {
	if b.InverseMass == 0 {
		return
	}
	ax := b.Force.X.Mul(b.InverseMass)
	ay := b.Force.Y.Mul(b.InverseMass)
	az := b.Force.Z.Mul(b.InverseMass).Add(s.cfg.Gravity)
	keep := fixed.FineOne.Sub(b.Damping.Mul(s.dt))
	planar, vertical := fixed.FineFromInt(maxPlanarSpeed), fixed.FineFromInt(maxVerticalSpd)
	v := &b.Velocity
	v.X = mulTrunc(v.X.Add(ax.Mul(s.dt)), keep).Clamp(-planar, planar)
	v.Y = mulTrunc(v.Y.Add(ay.Mul(s.dt)), keep).Clamp(-planar, planar)
	v.Z = v.Z.Add(az.Mul(s.dt)).Clamp(-vertical, vertical)
	b.pulled = false
	if b.Supported && s.ground != nil && s.cfg.Gravity < 0 {
		s.pull(b)
	}
}

// pull accelerates a body that stands on a ramp downhill by gravity's planar part along
// the slope, g·s/(1 + s²) pixels per tick squared for a slope s, in tiles. A body that
// the friction on landing holds, one with s/(1 + s²) at most its friction, is not pulled
// at all, so it neither creeps nor stays awake.
func (s *Space) pull(b *Body) {
	sup, ok := s.ground.Support(b.Shape.Footprint, b.Z, b.DropTicks > 0)
	if !ok || sup.Height != b.Z {
		return
	}
	surface, _ := s.ground.Surface(sup.ID)
	dx, dy := surface.Downhill()
	slope := surface.Slope(s.cfg.PixelsPerTile)
	along := slope.Div(fixed.FineOne.Add(slope.Mul(slope)))
	if (dx == 0 && dy == 0) || along <= b.Friction {
		return
	}
	a := (-s.cfg.Gravity).Mul(along).Mul(s.dt) / fixed.Fine(s.cfg.PixelsPerTile)
	b.Velocity.X = b.Velocity.X.Add(a * fixed.Fine(dx))
	b.Velocity.Y = b.Velocity.Y.Add(a * fixed.Fine(dy))
	b.pulled = true
}

// hit is where a planar step meets a solid or the edge of the board.
type hit struct {
	fraction uint32
	normal   fixed.Vec2 // Away from the obstacle.
	id       uint64     // The solid's ID, or zero for the edge.
}

// scaleFraction returns the part of v that f covers, truncated toward zero.
func scaleFraction(v fixed.FineVec2, f uint32) fixed.FineVec2 {
	return fixed.FineVec2{
		X: fixed.Fine(int64(v.X) * int64(f) / fractionOne),
		Y: fixed.Fine(int64(v.Y) * int64(f) / fractionOne),
	}
}

// movePlanar moves a body along its planar velocity for one substep. It stops at the
// first solid or board edge in the way, responds, and slides on with what is left, up
// to three times.
func (s *Space) movePlanar(b *Body) error {
	if b.Velocity.X == 0 && b.Velocity.Y == 0 {
		return nil
	}
	step := fixed.FineVec2{X: b.Velocity.X.Mul(s.dt), Y: b.Velocity.Y.Mul(s.dt)}
	for hits := 0; ; hits++ {
		target := b.Position.Add(step)
		if !s.walkable(b, target) {
			// A surface that is too tall to climb stops the move on the axis that reaches it.
			onX := fixed.FineVec2{X: target.X, Y: b.Position.Y}
			onY := fixed.FineVec2{X: b.Position.X, Y: target.Y}
			switch {
			case step.X != 0 && step.Y != 0 && s.walkable(b, onX):
				if err := s.creep(b, fixed.FineVec2{Y: step.Y}); err != nil {
					return err
				}
				step.Y, target = 0, fixed.FineVec2{X: onX.X, Y: b.Position.Y}
				b.stop(false, true)
			case step.X != 0 && step.Y != 0 && s.walkable(b, onY):
				if err := s.creep(b, fixed.FineVec2{X: step.X}); err != nil {
					return err
				}
				step.X, target = 0, fixed.FineVec2{X: b.Position.X, Y: onY.Y}
				b.stop(true, false)
			default:
				err := s.creep(b, step)
				b.stop(true, true)
				return err
			}
		}
		delta := b.footprintAt(target).Min.Sub(b.Shape.Footprint.Min)
		if delta == (fixed.Vec2{}) {
			b.Position = target
			b.sync()
			return nil
		}
		h, ok, err := s.planarHit(b, delta)
		if err != nil {
			return err
		}
		if !ok {
			b.Position = target
			b.sync()
			return nil
		}
		b.Position = b.Position.Add(scaleFraction(step, h.fraction))
		b.sync()
		if err := s.clearOfSolids(b, h.normal); err != nil {
			return err
		}
		if b.InverseMass == 0 || hits == 2 {
			return nil
		}
		s.bounce(b, h)
		step = scaleFraction(
			fixed.FineVec2{X: b.Velocity.X.Mul(s.dt), Y: b.Velocity.Y.Mul(s.dt)},
			fractionOne-h.fraction,
		)
	}
}

// creep moves a body as far along step as it stays walkable, found by bisection on the
// fraction of the move, so that it ends against a tall surface and not up to a substep
// short of it. It does nothing if a solid is on the way: the first hit is for the regular
// move to find.
func (s *Space) creep(b *Body, step fixed.FineVec2) error {
	lo, hi := uint32(0), uint32(fractionOne)
	for hi-lo > 1 {
		mid := (lo + hi) / 2
		if s.walkable(b, b.Position.Add(scaleFraction(step, mid))) {
			lo = mid
		} else {
			hi = mid
		}
	}
	if lo == 0 {
		return nil
	}
	target := b.Position.Add(scaleFraction(step, lo))
	delta := b.footprintAt(target).Min.Sub(b.Shape.Footprint.Min)
	if delta == (fixed.Vec2{}) {
		return nil
	}
	if _, ok, err := s.planarHit(b, delta); ok || err != nil {
		return err
	}
	b.Position = target
	b.sync()
	return nil
}

func (s *Space) planarHit(b *Body, delta fixed.Vec2) (best hit, found bool, err error) {
	h, ok, err := s.world.Sweep(nil, s.walking(b), delta)
	if err != nil {
		return hit{}, false, fmt.Errorf("dynamics: body %d: %w", b.ID, err)
	}
	if ok {
		if h.Fraction == 0 && h.Normal == (fixed.Vec2{}) {
			return hit{}, false, fmt.Errorf("%w: body %d and solid %d", ErrEmbedded, b.ID, h.ID)
		}
		best, found = hit{uint32(h.Fraction), h.Normal, h.ID}, true
	}
	if f, n, ok := s.edgeHit(b.Shape.Footprint, delta); ok && (!found || f <= best.fraction) {
		best, found = hit{f, n, 0}, true
	}
	return best, found, nil
}

// walking is the shape that a body sweeps along the ground: its own, with the bottom
// raised by the step height, so that a solid no higher than a step does not stop it.
func (s *Space) walking(b *Body) collide.Shape {
	q := b.Shape
	q.Vertical.Bottom = min(q.Vertical.Bottom+s.cfg.StepHeight, q.Vertical.Top-1)
	return q
}

// walkable reports whether the body can stand with its center at p, as far as surfaces
// go: no surface under the footprint cuts into the body higher than a step above its
// bottom. A surface at or above the body's top is overhead and does not matter.
func (s *Space) walkable(b *Body, p fixed.FineVec2) bool {
	if s.ground == nil {
		return true
	}
	sup, ok := s.ground.Support(b.footprintAt(p), b.top()-1, true)
	return !ok || sup.Height <= b.Z.Add(pixels(s.cfg.StepHeight))
}

// stop zeroes the planar velocity components of a body that a tall surface blocked,
// unless it has infinite mass, which only its game moves.
func (b *Body) stop(x, y bool) {
	if b.InverseMass == 0 {
		return
	}
	if x {
		b.Velocity.X = 0
	}
	if y {
		b.Velocity.Y = 0
	}
}

// snap puts a body on the highest support within a step above its bottom, and, if it
// was supported and is not rising, within a step below it.
func (s *Space) snap(b *Body) {
	if s.cfg.StepHeight == 0 {
		return
	}
	step := pixels(s.cfg.StepHeight)
	h, ok := s.supportBelow(b, b.Z.Add(step), b.Z.Sub(step))
	switch {
	case !ok:
	case h >= b.Z:
		b.Z, b.restsBelow, b.grounded = h, true, true
	case b.Supported && b.Velocity.Z <= 0:
		b.Z, b.restsBelow, b.grounded = h, true, true
	}
}

// supportBelow returns the height of the highest support under the body's footprint
// between low and high: the top of a solid, a surface, or the floor.
func (s *Space) supportBelow(b *Body, high, low fixed.Fine) (best fixed.Fine, found bool) {
	if floor := pixels(s.cfg.Floor); floor >= low && floor <= high {
		best, found = floor, true
	}
	if sup, ok := s.ground.Support(
		b.Shape.Footprint,
		high,
		b.DropTicks > 0,
	); ok &&
		sup.Height >= low &&
		(!found || sup.Height > best) {
		best, found = sup.Height, true
	}
	q := b.Shape
	// A solid whose top is exactly low only touches an interval that starts there.
	q.Vertical = collide.Interval{Bottom: floorPixels(low) - 1, Top: floorPixels(high) + 1}
	hits, err := s.world.Query(s.hits[:0], nil, q)
	s.hits = hits
	if err != nil {
		return best, found // A body is well formed, so this does not happen.
	}
	for _, h := range hits {
		if h.Source != collide.Solid {
			continue
		}
		if sh, ok := s.world.Solid(h.ID); ok {
			if top := pixels(sh.Vertical.Top); top >= low && top <= high && (!found || top > best) {
				best, found = top, true
			}
		}
	}
	return best, found
}

// edgeHit returns where a footprint that moves by delta first leaves the board.
func (s *Space) edgeHit(
	f fixed.Rect,
	delta fixed.Vec2,
) (fraction uint32, normal fixed.Vec2, ok bool) {
	axis := func(lo, hi, size, d fixed.Num) (uint32, bool) {
		var room int64
		switch {
		case d > 0:
			room = int64(size) - int64(hi)
		case d < 0:
			room, d = int64(lo), -d
		default:
			return 0, false
		}
		if int64(d) <= room {
			return 0, false
		}
		return uint32(
			room * fractionOne / int64(d),
		), true // #nosec G115 -- room < d, so the quotient is below 65536.
	}
	fx, okx := axis(f.Min.X, f.Max.X, fixed.FromInt(s.width), delta.X)
	fy, oky := axis(f.Min.Y, f.Max.Y, fixed.FromInt(s.height), delta.Y)
	switch {
	case okx && (!oky || fx <= fy):
		return fx, fixed.Vec2{X: -sign(delta.X) * fixed.One}, true
	case oky:
		return fy, fixed.Vec2{Y: -sign(delta.Y) * fixed.One}, true
	}
	return 0, fixed.Vec2{}, false
}

func sign(n fixed.Num) fixed.Num {
	switch {
	case n < 0:
		return -1
	case n > 0:
		return 1
	}
	return 0
}

// clearOfSolids checks that a body placed at a hit is outside every solid, and backs it
// off along the normal by a unit, and once more, if not.
func (s *Space) clearOfSolids(b *Body, n fixed.Vec2) error {
	for range 2 {
		if !s.touchesSolidAs(s.walking(b)) {
			return nil
		}
		b.Position.X = b.Position.X.Add(fixed.Fine(int64(n.X) << (fixed.FineFrac - 2*fixed.Frac)))
		b.Position.Y = b.Position.Y.Add(fixed.Fine(int64(n.Y) << (fixed.FineFrac - 2*fixed.Frac)))
		b.sync()
	}
	if s.touchesSolidAs(s.walking(b)) {
		return fmt.Errorf("%w: body %d after a hit", ErrEmbedded, b.ID)
	}
	return nil
}

// bounce removes the speed of a body into a surface, returns part of it, and applies
// friction along the surface.
func (s *Space) bounce(b *Body, h hit) {
	n := fixed.FineVec2{X: h.normal.X.Fine(), Y: h.normal.Y.Fine()}
	v := &b.Velocity
	vn := v.X.Mul(n.X).Add(v.Y.Mul(n.Y))
	if vn >= 0 {
		return
	}
	closing := vn.Neg()
	e := fixed.Fine(0)
	if closing > s.cfg.RestSpeed {
		e = b.Restitution
	}
	k := vn.Mul(fixed.FineOne.Add(e))
	v.X, v.Y = v.X.Sub(n.X.Mul(k)), v.Y.Sub(n.Y.Mul(k))
	// Friction takes the smaller of the tangential speed and the friction limit.
	tx, ty := n.Y.Neg(), n.X
	vt := v.X.Mul(tx).Add(v.Y.Mul(ty))
	dv := min(vt.Abs(), b.Friction.Mul(closing))
	if vt < 0 {
		dv = dv.Neg()
	}
	v.X, v.Y = v.X.Sub(tx.Mul(dv)), v.Y.Sub(ty.Mul(dv))
	s.raw = append(s.raw, Contact{
		A: b.ID, B: h.id, Static: true,
		Normal:  Vec3{X: n.X.Neg(), Y: n.Y.Neg()},
		Impulse: closing.Mul(fixed.FineOne.Add(e)).Div(b.InverseMass),
	})
}

// moveVertical moves a body along Z for one substep and stops it on a support, or at a
// ceiling.
func (s *Space) moveVertical(b *Body) error {
	if b.Velocity.Z == 0 {
		return nil
	}
	target := b.Z.Add(b.Velocity.Z.Mul(s.dt))
	if b.Velocity.Z < 0 {
		return s.fall(b, target)
	}
	return s.rise(b, target)
}

func pixels(n int32) fixed.Fine { return fixed.Fine(n) << fixed.FineFrac }

func floorPixels(
	f fixed.Fine,
) int32 {
	return int32(f >> fixed.FineFrac)
} // #nosec G115 -- heights are small.

// fall moves the body down toward target, landing on the highest support between.
func (s *Space) fall(b *Body, target fixed.Fine) error {
	bottom, low := floorPixels(b.Z), floorPixels(target)
	best, found := pixels(s.cfg.Floor), target < pixels(s.cfg.Floor)
	var id uint64
	var onSurface bool
	if low < bottom {
		q := b.Shape
		q.Vertical = collide.Interval{Bottom: low, Top: bottom}
		var err error
		if s.hits, err = s.world.Query(s.hits[:0], nil, q); err != nil {
			return fmt.Errorf("dynamics: body %d: %w", b.ID, err)
		}
		for _, h := range s.hits {
			if h.Source != collide.Solid {
				continue
			}
			sh, ok := s.world.Solid(h.ID)
			if top := sh.Vertical.Top; ok && top <= bottom && pixels(top) > target &&
				(!found || pixels(top) > best) {
				best, found, id, onSurface = pixels(top), true, h.ID, false
			}
		}
	}
	// A one-way surface holds up a body that starts at or above it, as any support does.
	if sup, ok := s.ground.Support(
		b.Shape.Footprint,
		b.Z,
		b.DropTicks > 0,
	); ok &&
		sup.Height > target &&
		(!found || sup.Height > best) {
		best, found, id, onSurface = sup.Height, true, sup.ID, true
	}
	if !found {
		b.Z = target
		return nil
	}
	b.Z, b.restsBelow, b.grounded = best, true, true
	if b.InverseMass != 0 {
		s.verticalBounce(b, id, true, onSurface)
	}
	return nil
}

// rise moves the body up toward target, stopping under the lowest ceiling between.
func (s *Space) rise(b *Body, target fixed.Fine) error {
	height := pixels(b.Height)
	top0, topT := floorPixels(b.Z)+b.Height, floorPixels(target.Add(height))
	if topT < top0 {
		b.Z = target
		return nil
	}
	q := b.Shape
	q.Vertical = collide.Interval{Bottom: top0, Top: topT + 1}
	var err error
	if s.hits, err = s.world.Query(s.hits[:0], nil, q); err != nil {
		return fmt.Errorf("dynamics: body %d: %w", b.ID, err)
	}
	best, found, id := int32(0), false, uint64(0)
	for _, h := range s.hits {
		if h.Source != collide.Solid {
			continue
		}
		sh, ok := s.world.Solid(h.ID)
		if low := sh.Vertical.Bottom; ok && low >= top0 && pixels(low) < target.Add(height) &&
			(!found || low < best) {
			best, found, id = low, true, h.ID
		}
	}
	if !found {
		b.Z = target
		return nil
	}
	b.Z, b.restsAbove = pixels(best).Sub(height), true
	if b.InverseMass != 0 {
		s.verticalBounce(b, id, false, false)
	}
	return nil
}

// verticalBounce handles a body that stopped on a support, or under a ceiling, with the
// speed it had.
func (s *Space) verticalBounce(b *Body, id uint64, landed, onSurface bool) {
	closing := b.Velocity.Z.Abs()
	closingTiles := closing / fixed.Fine(s.cfg.PixelsPerTile)
	e := fixed.Fine(0)
	if closingTiles > s.cfg.RestSpeed {
		e = b.Restitution
	}
	rebound := closing.Mul(e)
	normalZ := fixed.FineOne
	if landed {
		b.Velocity.Z = rebound
		normalZ = -normalZ // The support is below.
	} else {
		b.Velocity.Z = rebound.Neg()
	}
	s.slow(b, b.Friction.Mul(closingTiles))
	s.raw = append(s.raw, Contact{
		A: b.ID, B: id, Static: true, Ground: onSurface,
		Normal:  Vec3{Z: normalZ},
		Impulse: closing.Mul(fixed.FineOne.Add(e)).Div(b.InverseMass),
	})
}

// slow takes up to limit from the planar speed of a body.
func (s *Space) slow(b *Body, limit fixed.Fine) {
	speed := length(b.Velocity.X, b.Velocity.Y)
	if speed <= limit {
		b.Velocity.X, b.Velocity.Y = 0, 0
		return
	}
	k := speed.Sub(limit).Div(speed)
	b.Velocity.X, b.Velocity.Y = b.Velocity.X.Mul(k), b.Velocity.Y.Mul(k)
}

// calm reports whether a body is slower than the sleep speed.
func (s *Space) calm(b *Body) bool {
	vz := b.Velocity.Z / fixed.Fine(s.cfg.PixelsPerTile)
	sq := b.Velocity.X.Mul(b.Velocity.X).Add(b.Velocity.Y.Mul(b.Velocity.Y)).Add(vz.Mul(vz))
	return sq < s.cfg.SleepSpeed.Mul(s.cfg.SleepSpeed)
}

func layerOf(sh collide.Shape) uint32 {
	if sh.Layer == 0 {
		return 1
	}
	return sh.Layer
}

func maskOf(sh collide.Shape) uint32 {
	if sh.Mask == 0 {
		return ^uint32(0)
	}
	return sh.Mask
}

func interacts(a, b collide.Shape) bool {
	return layerOf(a)&maskOf(b) != 0 && layerOf(b)&maskOf(a) != 0
}

// solveContacts finds the overlapping pairs, solves them, and pulls them apart.
func (s *Space) solveContacts() error {
	s.contacts = s.contacts[:0]
	for i := range s.list {
		a := &s.list[i]
		if a.Asleep {
			continue
		}
		v := a.Shape.Vertical
		s.ids = s.bodies.Overlaps(
			s.ids[:0],
			a.Shape.Footprint,
			collide.Interval{Bottom: v.Bottom - 1, Top: v.Top + 1},
		)
		for _, id := range s.ids {
			j, _ := s.find(id)
			b := &s.list[j]
			if j == i || (!b.Asleep && j < i) || !interacts(a.Shape, b.Shape) ||
				(a.InverseMass == 0 && b.InverseMass == 0) {
				continue
			}
			// A calm body that rests on a sleeper does not wake it, though its speed before the
			// solver holds this substep's gravity: that would wake the sleeper every few ticks.
			if b.Asleep && a.Calm == 0 && !s.calm(a) {
				s.wake(b)
			}
			if c, ok := s.newContact(min(i, j), max(i, j)); ok {
				s.contacts = append(s.contacts, c)
			}
		}
	}
	slices.SortFunc(s.contacts, func(x, y contact) int {
		if c := cmp.Compare(x.z, y.z); c != 0 {
			return c
		}
		if c := cmp.Compare(x.a, y.a); c != 0 {
			return c
		}
		return cmp.Compare(x.b, y.b)
	})
	s.propagateSupport()
	for it := range s.cfg.Iterations {
		// Alternating the direction carries a push through a stack both ways.
		if it%2 == 0 {
			for k := range s.contacts {
				s.solve(&s.contacts[k])
			}
			continue
		}
		for k := len(s.contacts) - 1; k >= 0; k-- {
			s.solve(&s.contacts[k])
		}
	}
	for k := range s.contacts {
		c := &s.contacts[k]
		if err := s.correct(c); err != nil {
			return err
		}
		s.touches = append(s.touches, pair{c.a, c.b})
		if c.acc > 0 {
			s.raw = append(
				s.raw,
				Contact{A: s.list[c.a].ID, B: s.list[c.b].ID, Normal: c.n, Impulse: c.acc},
			)
		}
	}
	return nil
}

// newContact builds the contact of the bodies at the two indices, lo below hi, if their
// outlines and heights overlap.
func (s *Space) newContact(lo, hi int) (contact, bool) {
	a, b := &s.list[lo], &s.list[hi]
	normal, d, ok := collide.Separation(a.Shape, b.Shape)
	if !ok {
		return contact{}, false
	}
	overlap := min(a.top(), b.top()).Sub(max(a.Z, b.Z))
	if overlap < 0 {
		return contact{}, false
	}
	c := contact{a: lo, b: hi, z: min(a.Z, b.Z), friction: min(a.Friction, b.Friction)}
	ppt := fixed.Fine(s.cfg.PixelsPerTile)
	if planar := d.Fine(); planar < overlap/ppt {
		c.n = Vec3{X: normal.X.Fine(), Y: normal.Y.Fine()}
		c.depth = planar
	} else {
		c.vertical, c.depth = true, overlap
		centerA, centerB := a.Z.Add(a.top()), b.Z.Add(b.top())
		if centerB >= centerA {
			c.n.Z = fixed.FineOne
		} else {
			c.n.Z = -fixed.FineOne
		}
	}
	if !a.Asleep {
		c.ia = a.InverseMass
	}
	if !b.Asleep {
		c.ib = b.InverseMass
	}
	if c.ia+c.ib == 0 {
		return contact{}, false
	}
	if c.vertical {
		lowerIsA := c.n.Z > 0
		c.zeroA, c.zeroB = lowerIsA && a.carrier, !lowerIsA && b.carrier
	}
	// The bounce is fixed from the speeds before the first pass.
	closing := relNormal(s.velocities(&c)).Neg()
	threshold := s.cfg.RestSpeed
	if c.vertical {
		threshold *= ppt
	}
	if closing > threshold {
		c.bias = max(a.Restitution, b.Restitution).Mul(closing)
	}
	return c, true
}

// propagateSupport marks the bodies that rest, directly or through other bodies, on a
// support, a sleeper, or a body of infinite mass, and freezes them in the contacts that
// press them down. The contacts are in order of height, so one pass carries the support
// up a whole stack: "shock propagation". Without it, a pass that only exchanges impulses
// between neighbors needs as many iterations as the stack has bodies.
func (s *Space) propagateSupport() {
	for k := range s.contacts {
		c := &s.contacts[k]
		if !c.vertical {
			continue
		}
		lower, upper := &s.list[c.a], &s.list[c.b]
		lowerIsA := c.n.Z > 0
		if !lowerIsA {
			lower, upper = upper, lower
		}
		if lower.restsBelow || lower.Asleep || lower.InverseMass == 0 {
			c.freeze(lowerIsA)
			upper.restsBelow = true
		}
		if upper.restsAbove {
			c.freeze(!lowerIsA)
		}
	}
}

// freeze makes the first, or the second, body of a contact immovable.
func (c *contact) freeze(first bool) {
	if first {
		c.ia = 0
	} else {
		c.ib = 0
	}
}

// velocities returns the velocities of the two bodies of a contact as the contact sees
// them, and the contact's normal.
func (s *Space) velocities(c *contact) (va, vb, n Vec3) {
	va, vb = s.list[c.a].Velocity, s.list[c.b].Velocity
	if c.zeroA {
		va = Vec3{}
	}
	if c.zeroB {
		vb = Vec3{}
	}
	return va, vb, c.n
}

func relNormal(va, vb, n Vec3) fixed.Fine {
	return vb.X.Sub(va.X).Mul(n.X).Add(vb.Y.Sub(va.Y).Mul(n.Y)).Add(vb.Z.Sub(va.Z).Mul(n.Z))
}

// push applies the impulse j along the direction d to the bodies of a contact: opposite
// to the first and with the second.
func (s *Space) push(c *contact, d Vec3) {
	a, b := &s.list[c.a], &s.list[c.b]
	a.Velocity = a.Velocity.add(Vec3{d.X.Mul(c.ia).Neg(), d.Y.Mul(c.ia).Neg(), d.Z.Mul(c.ia).Neg()})
	b.Velocity = b.Velocity.add(Vec3{d.X.Mul(c.ib), d.Y.Mul(c.ib), d.Z.Mul(c.ib)})
}

// solve applies a normal impulse and then friction to one contact.
func (s *Space) solve(c *contact) {
	inv := c.ia + c.ib
	j := c.bias.Sub(relNormal(s.velocities(c))).Div(inv)
	total := max(c.acc.Add(j), 0)
	j, c.acc = total.Sub(c.acc), total
	s.push(c, Vec3{c.n.X.Mul(j), c.n.Y.Mul(j), c.n.Z.Mul(j)})

	va, vb, _ := s.velocities(c)
	rx, ry := vb.X.Sub(va.X), vb.Y.Sub(va.Y)
	limit := c.friction.Mul(c.acc)
	if c.vertical {
		limit /= fixed.Fine(s.cfg.PixelsPerTile)
		next := fixed.FineVec2{X: c.accT.X.Sub(rx.Div(inv)), Y: c.accT.Y.Sub(ry.Div(inv))}
		if l := length(next.X, next.Y); l > limit {
			k := limit.Div(l)
			next = fixed.FineVec2{X: next.X.Mul(k), Y: next.Y.Mul(k)}
		}
		d := Vec3{X: next.X.Sub(c.accT.X), Y: next.Y.Sub(c.accT.Y)}
		c.accT = next
		s.push(c, d)
		return
	}
	tx, ty := c.n.Y.Neg(), c.n.X
	vt := rx.Mul(tx).Add(ry.Mul(ty))
	next := c.accT.X.Sub(vt.Div(inv)).Clamp(limit.Neg(), limit)
	jt := next.Sub(c.accT.X)
	c.accT.X = next
	s.push(c, Vec3{X: tx.Mul(jt), Y: ty.Mul(jt)})

	// The tangent plane of a planar contact also holds Z, which has its own clamp. The
	// impulse is in tiles like the limit, so it is scaled to pixels for the velocity.
	va, vb, _ = s.velocities(c)
	ppt := fixed.Fine(s.cfg.PixelsPerTile)
	nextZ := c.accZ.Sub(vb.Z.Sub(va.Z).Div(inv)/ppt).Clamp(limit.Neg(), limit)
	jz := nextZ.Sub(c.accZ)
	c.accZ = nextZ
	s.push(c, Vec3{Z: jz * ppt})
}

// correct pulls the bodies of a contact apart by the penetration beyond the slop, in
// proportion to their inverse masses.
func (s *Space) correct(c *contact) error {
	var depth fixed.Fine
	if c.vertical {
		// Bodies below this contact in a stack have moved since it was found.
		lower, upper := &s.list[c.a], &s.list[c.b]
		if c.n.Z < 0 {
			lower, upper = upper, lower
		}
		depth = lower.top().Sub(upper.Z)
		if c.depth > fixed.FineFromInt(maxLift) { // Only a deep overlap is capped.
			depth = min(depth, fixed.FineFromInt(maxLift))
		}
	} else {
		depth = min(max(c.depth.Sub(s.cfg.Slop.Fine()), 0), fixed.Num(maxCorrection).Fine())
	}
	if depth <= 0 {
		return nil
	}
	inv := c.ia + c.ib
	wa := c.ia.Div(inv)
	wb := fixed.FineOne.Sub(wa)
	da, db := depth.Mul(wa), depth.Mul(wb)
	if err := s.shift(
		&s.list[c.a],
		Vec3{c.n.X.Mul(da).Neg(), c.n.Y.Mul(da).Neg(), c.n.Z.Mul(da).Neg()},
	); err != nil {
		return err
	}
	return s.shift(&s.list[c.b], Vec3{c.n.X.Mul(db), c.n.Y.Mul(db), c.n.Z.Mul(db)})
}

// shift moves a body by d unless that leaves the board, goes below the floor, or enters
// a solid.
func (s *Space) shift(b *Body, d Vec3) error {
	if d == (Vec3{}) {
		return nil
	}
	old, oldZ := b.Position, b.Z
	oldShape := b.Shape
	b.Position = fixed.FineVec2{X: old.X.Add(d.X), Y: old.Y.Add(d.Y)}
	b.Z = oldZ.Add(d.Z)
	b.sync()
	if !s.inside(b) || b.Z < pixels(s.cfg.Floor) || s.touchesSolid(b) {
		b.Position, b.Z, b.Shape = old, oldZ, oldShape
		return nil
	}
	// A footprint that kept its rounded place needs no new entry in the set.
	if b.Shape != oldShape {
		return s.publish(b)
	}
	return nil
}

// finish updates the sleep counters, clears the forces, and prepares the events.
func (s *Space) finish() {
	for i := range s.list {
		s.list[i].disturbed = false
	}
	for _, p := range s.touches {
		a, b := &s.list[p.a], &s.list[p.b]
		if !s.calm(a) || !s.calm(b) {
			a.disturbed, b.disturbed = true, true
		}
	}
	for i := range s.list {
		b := &s.list[i]
		b.Force = Vec3{}
		if b.Asleep || b.InverseMass == 0 {
			continue
		}
		if b.DropTicks > 0 {
			b.DropTicks--
		}
		if !s.calm(b) || b.disturbed || b.pulled {
			b.Calm = 0
			continue
		}
		b.Calm++
		if int(b.Calm) >= s.cfg.SleepTicks {
			b.Asleep, b.Velocity = true, Vec3{}
		}
	}
	slices.SortStableFunc(s.raw, func(x, y Contact) int {
		if c := cmp.Compare(x.A, y.A); c != 0 {
			return c
		}
		if c := cmp.Compare(x.B, y.B); c != 0 {
			return c
		}
		if c := cmp.Compare(boolInt(x.Static), boolInt(y.Static)); c != 0 {
			return c
		}
		return cmp.Compare(boolInt(x.Ground), boolInt(y.Ground))
	})
	s.events, s.dropped = s.events[:0], 0
	for i := 0; i < len(s.raw); {
		j, total := i, fixed.Fine(0)
		for j < len(s.raw) && s.raw[j].A == s.raw[i].A && s.raw[j].B == s.raw[i].B && s.raw[j].Static == s.raw[i].Static && s.raw[j].Ground == s.raw[i].Ground {
			total = total.Add(s.raw[j].Impulse)
			j++
		}
		c := s.raw[i]
		c.Impulse = total
		switch {
		case total < s.cfg.EventImpulse:
		case len(s.events) < MaxEvents:
			s.events = append(s.events, c)
		default:
			s.dropped++
		}
		i = j
	}
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
