package skirmish

import "strconv"

// StateFields visits the simulation's state as named 64-bit values, for
// engine.Describer and the desync tools. It covers what Trace and Snapshot cover
// and later steps read: every unit, including its route, the bolts, the alarm,
// the explored cells when vision is on, and the tick. It skips what the level or
// the options fix, and the trigger tracker, which follows from the positions of
// the scouts. Trace, a digest of the whole history, comes last, so that the first
// field that differs between two runs is a real field when one differs.
func (s *Sim) StateFields(visit func(path string, value uint64)) {
	for i := range s.units {
		u := &s.units[i]
		p := "unit[" + strconv.FormatUint(u.ID, 10) + "]."
		visit(p+"team", uint64(u.Team))
		visit(p+"x", fieldBits(int64(u.Body.Footprint.Min.X)))
		visit(p+"y", fieldBits(int64(u.Body.Footprint.Min.Y)))
		visit(p+"x2", fieldBits(int64(u.Body.Footprint.Max.X)))
		visit(p+"y2", fieldBits(int64(u.Body.Footprint.Max.Y)))
		visit(p+"vb", fieldBits(int64(u.Body.Vertical.Bottom)))
		visit(p+"vt", fieldBits(int64(u.Body.Vertical.Top)))
		visit(p+"hp", fieldBits(int64(u.HP)))
		visit(p+"alive", flag(u.Alive))
		visit(p+"cooldown", fieldBits(int64(u.cooldown)))
		visit(p+"chasing", flag(u.chasing))
		visit(p+"alarmed", flag(u.alarmed))
		visit(p+"order", uint64(u.order))
		visit(p+"target", u.target)
		visit(p+"hold", flag(u.hold))
		visit(p+"goal", fieldBits(int64(u.goal)))
		visit(p+"cell", fieldBits(int64(u.cell)))
		visit(p+"heading", fieldBits(int64(u.heading)))
		visit(p+"blocked", fieldBits(int64(u.blocked)))
		visit(p+"repaths", fieldBits(int64(u.repaths)))
		visit(p+"next", fieldBits(int64(u.next)))
		visit(p+"routelen", uint64(len(u.route)))
		route := uint64(fnvOffset)
		for _, c := range u.route {
			route = mix(route, uint64(c))
		}
		visit(p+"route", route)
		visit(p+"lastseen", fieldBits(int64(u.lastSeen)))
		visit(p+"waypoint", fieldBits(int64(u.waypoint)))
	}
	for i := range s.bolts {
		b := &s.bolts[i]
		p := "bolt[" + strconv.Itoa(i) + "]."
		visit(p+"id", b.ID)
		visit(p+"x", fieldBits(int64(b.Body.Footprint.Min.X)))
		visit(p+"y", fieldBits(int64(b.Body.Footprint.Min.Y)))
		visit(p+"vx", fieldBits(int64(b.Velocity.X)))
		visit(p+"vy", fieldBits(int64(b.Velocity.Y)))
		visit(p+"life", fieldBits(int64(b.Life)))
	}
	visit("boltseq", s.boltSeq)
	visit("alarm", flag(s.alarm))
	if s.radius != 0 {
		for k, w := range s.explored {
			visit("explored["+strconv.Itoa(k)+"]", w)
		}
		for k, w := range s.guardExplored {
			visit("guardexplored["+strconv.Itoa(k)+"]", w)
		}
	}
	visit("tick", s.tick)
	visit("trace", s.trace)
}

// fieldBits passes a signed value as its 64-bit two's complement.
func fieldBits(v int64) uint64 {
	return uint64(v) // #nosec G115 -- the bits are kept on purpose.
}

func flag(b bool) uint64 { return uint64(boolByte(b)) }
