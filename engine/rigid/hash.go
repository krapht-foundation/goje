package rigid

// Hash digests, at the end of a Step or between calls, every bit of state that a later Step reads:
// each body's shape, material, motion,
// sleep counter and flags, the contacts with the impulses that warm start the next substep, and
// the sleeping contacts, all in a fixed order. Two worlds with the same hash step the same. The
// Config is not part of it, and neither are the events of the last Step, which no later Step
// reads. Use it to compare a replay with a recording, as the guide shows.
func (w *World) Hash() uint64 {
	h := uint64(14695981039346656037)
	put := func(v uint64) {
		for range 8 {
			h = (h ^ (v & 0xff)) * 1099511628211
			v >>= 8
		}
	}
	// The hash takes the bit pattern of a signed number, so the conversions are exact.
	putInt := func(v int64) { put(uint64(v)) } // #nosec G115 -- The bit pattern is wanted.
	for i := range w.bodies {
		b := &w.bodies[i]
		if !b.live {
			put(0)
			continue
		}
		flags := uint64(1) | uint64(b.shape)<<1 | uint64(b.group)<<8
		if b.asleep {
			flags |= 1 << 16
		}
		if b.static {
			flags |= 1 << 17
		}
		put(flags)
		put(uint64(b.tag))
		for _, v := range [...]fine{
			b.hx, b.hy, b.pos.X, b.pos.Y, b.vel.X, b.vel.Y, b.angle, b.spin, b.mass, b.mu, b.e,
		} {
			putInt(int64(v))
		}
		putInt(int64(b.calm))
	}
	for _, list := range [...][]contact{w.cur, w.frozen} {
		put(uint64(len(list)))
		for k := range list {
			c := &list[k]
			put(c.key)
			putInt(int64(c.np))
			for m := range c.np {
				put(uint64(c.p[m].id))
				putInt(int64(c.p[m].pn))
				putInt(int64(c.p[m].pt))
			}
		}
	}
	return h
}
