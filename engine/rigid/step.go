package rigid

import (
	"slices"

	"github.com/krapht-foundation/goje/engine/fixed"
)

// Step advances the world by one tick. It allocates nothing.
func (w *World) Step() {
	w.events = w.events[:0]
	for k := range w.cfg.Substeps {
		w.substep(k == 0)
	}
	w.events = slices.DeleteFunc(w.events, func(e Event) bool { return e.Impulse < w.cfg.EventFloor })
	w.sleep()
}

func (w *World) substep(first bool) {
	dt, g := w.dt, w.cfg.Gravity.Mul(w.dt)
	ld := fixed.FineOne - w.cfg.LinearDamping.Mul(dt)
	ad := fixed.FineOne - w.cfg.AngularDamping.Mul(dt)
	for _, i := range w.order {
		b := &w.bodies[i]
		if b.static || b.asleep {
			continue
		}
		b.vel = Vec{X: b.vel.X.Mul(ld), Y: b.vel.Y.Mul(ld).Add(g)}
		b.spin = b.spin.Mul(ad)
		w.bounds(b)
	}
	w.findPairs()
	w.narrow(first)
	w.prepare()
	for range w.cfg.Iterations {
		w.solve()
	}
	w.bounce()
	w.report()
	for _, i := range w.order {
		b := &w.bodies[i]
		if b.static || b.asleep {
			continue
		}
		w.integrate(b)
	}
}

// integrate moves a body by its velocity for one substep and keeps its state inside the limits
// of the world. A body that reaches the edge of the world stops there.
func (w *World) integrate(b *body) {
	b.vel = clampVec(b.vel, maxSpeed)
	b.spin = b.spin.Clamp(-maxSpin, maxSpin)
	b.pos = b.pos.Add(b.vel.Scale(w.dt))
	if b.pos.X.Abs() > maxCoord {
		b.pos.X, b.vel.X = b.pos.X.Clamp(-maxCoord, maxCoord), 0
	}
	if b.pos.Y.Abs() > maxCoord {
		b.pos.Y, b.vel.Y = b.pos.Y.Clamp(-maxCoord, maxCoord), 0
	}
	if b.spin != 0 {
		b.angle += b.spin.Mul(w.dt)
		if b.angle > fixed.FinePi || b.angle < -fixed.FinePi {
			b.angle = b.angle.Wrap(-fixed.FinePi, fixed.FinePi)
		}
		if b.shape == Box {
			b.r = rotation(b.angle)
		}
	}
	w.bounds(b)
}

// findPairs sorts the bodies along X and lists the pairs of overlapping boxes that can collide
// and are not both at rest, as sorted keys. A sleeping body that an awake one reaches wakes
// first, and the search starts again, because the woken body may reach others.
func (w *World) findPairs() {
	o := w.order
	// The order is nearly sorted from one substep to the next, which the insertion sort
	// handles in linear time. The sort of the slice package would cost more here.
	for i := 1; i < len(o); i++ {
		for j := i; j > 0 && w.before(o[j], o[j-1]); j-- {
			o[j], o[j-1] = o[j-1], o[j]
		}
	}
	for {
		w.pairs = w.pairs[:0]
		woke := false
		for x, i := range o {
			bi := &w.bodies[i]
			for _, j := range o[x+1:] {
				bj := &w.bodies[j]
				if bj.minX > bi.maxX {
					break
				}
				if bj.minY > bi.maxY || bj.maxY < bi.minY || (bi.static && bj.static) ||
					(bi.group != 0 && bi.group == bj.group) {
					continue
				}
				switch {
				case (bi.static || bi.asleep) && (bj.static || bj.asleep):
					continue
				case !bi.static && bi.asleep:
					w.wake(i)
					woke = true
				case !bj.static && bj.asleep:
					w.wake(j)
					woke = true
				}
				if len(w.pairs) < cap(w.pairs) {
					w.pairs = append(w.pairs, pairKey(i, j))
				} else {
					w.dropped++
				}
			}
		}
		if !woke {
			break
		}
	}
	slices.Sort(w.pairs)
}

// before orders two bodies by their left edge, and by ID when the edges are equal, so that the
// order does not depend on how the bodies were arranged before.
func (w *World) before(i, j int32) bool {
	a, b := &w.bodies[i], &w.bodies[j]
	if a.minX != b.minX {
		return a.minX < b.minX
	}
	return i < j
}

func pairKey(i, j int32) uint64 {
	if i > j {
		i, j = j, i
	}
	return uint64(i)<<32 | uint64(j) // #nosec G115 -- IDs are not negative.
}

// wake wakes a sleeping body and, through the contacts it kept, everything asleep against it.
// The kept contacts of the woken bodies join the last substep's, so that they warm start the
// next one.
func (w *World) wake(i int32) {
	b := &w.bodies[i]
	if !b.live || b.static || !b.asleep {
		return
	}
	b.asleep, b.calm = false, 0
	for changed := true; changed; {
		changed = false
		for k := range w.frozen {
			c := &w.frozen[k]
			ba, bb := &w.bodies[c.a], &w.bodies[c.b]
			if !ba.static && !ba.asleep && !bb.static && bb.asleep {
				bb.asleep, bb.calm, changed = false, 0, true
			} else if !bb.static && !bb.asleep && !ba.static && ba.asleep {
				ba.asleep, ba.calm, changed = false, 0, true
			}
		}
	}
	moved, n := false, 0
	for k := range w.frozen {
		c := &w.frozen[k]
		ba, bb := &w.bodies[c.a], &w.bodies[c.b]
		switch {
		case (ba.static || ba.asleep) && (bb.static || bb.asleep):
			w.frozen[n] = *c
			n++
		case len(w.cur) < cap(w.cur):
			w.cur = append(w.cur, *c)
			moved = true
		default:
			w.dropped++
		}
	}
	w.frozen = w.frozen[:n]
	if moved {
		slices.SortFunc(w.cur, func(a, b contact) int { return cmpKey(a.key, b.key) })
	}
}

func cmpKey(a, b uint64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

// lookup returns the contact of a pair in a list sorted by key, or nil.
func lookup(list []contact, key uint64) *contact {
	lo, hi := 0, len(list)
	for lo < hi {
		mid := int(uint(lo+hi) >> 1)
		if list[mid].key < key {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	if lo < len(list) && list[lo].key == key {
		return &list[lo]
	}
	return nil
}

// narrow builds the manifolds of the listed pairs, carrying the impulses of a point that has the
// same feature in the previous substep over to it, and then makes them the world's contacts.
func (w *World) narrow(first bool) {
	next := w.next[:0]
	for _, key := range w.pairs {
		i, j := int32(key>>32), int32(key&0xffffffff) // #nosec G115 -- The halves are IDs.
		if len(next) == cap(next) {
			w.dropped++
			continue
		}
		next = next[:len(next)+1]
		c := &next[len(next)-1]
		a, b := &w.bodies[i], &w.bodies[j]
		rel := b.vel.Sub(a.vel)
		margin := w.cfg.Margin + (rel.X.Abs() + rel.Y.Abs()).Mul(w.dt)
		if !collide(a, b, margin, c) {
			next = next[:len(next)-1]
			continue
		}
		c.key, c.a, c.b = key, i, j
		c.mu = a.mu.Mul(b.mu).Sqrt()
		c.e = max(a.e, b.e)
		for k := range c.np {
			c.p[k].pn, c.p[k].pt, c.p[k].base = 0, 0, 0
		}
		if old := lookup(w.cur, key); old != nil {
			for k := range c.np {
				for m := range old.np {
					if old.p[m].id == c.p[k].id {
						c.p[k].pn, c.p[k].pt, c.p[k].base = old.p[m].pn, old.p[m].pt, old.p[m].base
						break
					}
				}
			}
		}
		if first {
			for k := range c.np {
				c.p[k].base = c.p[k].pn
			}
		}
	}
	w.next, w.cur = w.cur, next
}

// prepare computes the effective masses and targets of the contacts and then applies the
// impulses they carried over, so that a resting stack starts each substep nearly solved. The
// closing speed that restitution reads is taken before any of the warm starts.
func (w *World) prepare() {
	for k := range w.cur {
		c := &w.cur[k]
		a, b := &w.bodies[c.a], &w.bodies[c.b]
		t := Vec{X: c.n.Y, Y: -c.n.X}
		for m := range c.np {
			p := &c.p[m]
			p.rA, p.rB = p.pos.Sub(a.pos), p.pos.Sub(b.pos)
			p.massN = effectiveMass(a, b, p, c.n)
			p.massT = effectiveMass(a, b, p, t)
			p.vn0 = relVel(a, b, p).Dot(c.n)
			if p.sep > 0 {
				p.target = -p.sep.Mul(w.invDt)
			} else {
				p.target = min((-p.sep-w.cfg.Slop).Max(0).Mul(w.invDt)/5, w.cfg.PushLimit)
			}
		}
	}
	for k := range w.cur {
		c := &w.cur[k]
		a, b := &w.bodies[c.a], &w.bodies[c.b]
		t := Vec{X: c.n.Y, Y: -c.n.X}
		for m := range c.np {
			p := &c.p[m]
			apply(a, b, p, c.n.Scale(p.pn).Add(t.Scale(p.pt)))
		}
	}
}

// effectiveMass is the mass that a unit impulse along dir meets at the point.
func effectiveMass(a, b *body, p *point, dir Vec) fine {
	ra, rb := p.rA.Cross(dir), p.rB.Cross(dir)
	return fixed.FineOne.Div(
		a.invM.Add(b.invM).Add(a.invI.Mul(ra).Mul(ra)).Add(b.invI.Mul(rb).Mul(rb)),
	)
}

// bounce applies restitution to the contacts that stopped a body this substep, from the closing
// speed that they had before they were solved, as Box2D v3 does, so that a speculative contact
// does not make a body bounce before it touches.
func (w *World) bounce() {
	for k := range w.cur {
		c := &w.cur[k]
		if c.e == 0 {
			continue
		}
		a, b := &w.bodies[c.a], &w.bodies[c.b]
		for m := range c.np {
			p := &c.p[m]
			if p.vn0 > -w.cfg.RestSpeed || p.pn == 0 {
				continue
			}
			dp := p.massN.Mul(relVel(a, b, p).Dot(c.n).Add(c.e.Mul(p.vn0))).Neg()
			next := p.pn.Add(dp).Max(0)
			dp, p.pn = next.Sub(p.pn), next
			apply(a, b, p, c.n.Scale(dp))
		}
	}
}

// report records the impacts of the substep: for each contact, the impulse that its points
// gained over what they carried in, which a body at rest does not.
func (w *World) report() {
	for k := range w.cur {
		c := &w.cur[k]
		var gain fine
		var where Vec
		for m := range c.np {
			gain = gain.Add((c.p[m].pn - c.p[m].base).Max(0))
			where = where.Add(c.p[m].pos)
		}
		if gain < w.gate {
			continue
		}
		where = where.Scale(ratio(1, int64(c.np)))
		i := slices.IndexFunc(w.events, func(e Event) bool { return e.A == ID(c.a) && e.B == ID(c.b) })
		if i >= 0 {
			w.events[i].Impulse = w.events[i].Impulse.Add(gain)
			continue
		}
		if len(w.events) == cap(w.events) {
			w.dropped++
			continue
		}
		w.events = append(w.events, Event{A: ID(c.a), B: ID(c.b), Impulse: gain, Point: where})
	}
}

func relVel(a, b *body, p *point) Vec {
	return b.vel.Add(crossSV(b.spin, p.rB)).Sub(a.vel).Sub(crossSV(a.spin, p.rA))
}

// apply gives b the impulse at the point and a the opposite one. A static body has no inverse
// mass, so it keeps its velocity at zero.
func apply(a, b *body, p *point, impulse Vec) {
	if a.invM != 0 {
		a.vel = a.vel.Sub(impulse.Scale(a.invM))
		a.spin = a.spin.Sub(a.invI.Mul(p.rA.Cross(impulse)))
	}
	if b.invM != 0 {
		b.vel = b.vel.Add(impulse.Scale(b.invM))
		b.spin = b.spin.Add(b.invI.Mul(p.rB.Cross(impulse)))
	}
}

// solve is one pass of sequential impulses over every contact: friction, then the normal.
func (w *World) solve() {
	for k := range w.cur {
		c := &w.cur[k]
		a, b := &w.bodies[c.a], &w.bodies[c.b]
		t := Vec{X: c.n.Y, Y: -c.n.X}
		for m := range c.np {
			p := &c.p[m]
			vt := relVel(a, b, p).Dot(t)
			dp := p.massT.Mul(vt).Neg()
			limit := c.mu.Mul(p.pn)
			next := p.pt.Add(dp).Clamp(-limit, limit)
			dp, p.pt = next.Sub(p.pt), next
			apply(a, b, p, t.Scale(dp))
		}
		for m := range c.np {
			p := &c.p[m]
			vn := relVel(a, b, p).Dot(c.n)
			dp := p.massN.Mul(p.target.Sub(vn))
			next := p.pn.Add(dp).Max(0)
			dp, p.pn = next.Sub(p.pn), next
			apply(a, b, p, c.n.Scale(dp))
		}
	}
}
