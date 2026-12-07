package rigid

import (
	"math"
	"slices"
)

// sleep counts the calm ticks of each body, and puts an island to sleep when every body in it has
// been calm long enough. An island is a set of dynamic bodies joined by contacts; a static body
// does not join two. The contacts inside a sleeping island are kept for its wake.
func (w *World) sleep() {
	for _, i := range w.order {
		b := &w.bodies[i]
		if b.static || b.asleep {
			continue
		}
		lin := b.vel.X.Abs() + b.vel.Y.Abs()
		spin := b.spin.Abs().Mul(max(b.hx, b.hy))
		if lin < w.cfg.SleepSpeed && spin < w.cfg.SleepSpin {
			b.calm++
		} else {
			b.calm = 0
		}
		w.uf[i], w.islandCalm[i] = i, math.MaxInt32
	}
	for k := range w.cur {
		c := &w.cur[k]
		if !w.bodies[c.a].static && !w.bodies[c.b].static {
			w.uf[w.find(c.a)] = w.find(c.b)
		}
	}
	for _, i := range w.order {
		if b := &w.bodies[i]; !b.static && !b.asleep {
			r := w.find(i)
			w.islandCalm[r] = min(w.islandCalm[r], b.calm)
		}
	}
	slept := false
	for _, i := range w.order {
		b := &w.bodies[i]
		if !b.static && !b.asleep && int(w.islandCalm[w.find(i)]) >= w.cfg.SleepTicks {
			b.asleep, b.vel, b.spin, slept = true, Vec{}, 0, true
			w.bounds(b)
		}
	}
	if !slept {
		return
	}
	n := 0
	for k := range w.cur {
		c := &w.cur[k]
		a, b := &w.bodies[c.a], &w.bodies[c.b]
		switch {
		case !a.static && !a.asleep || !b.static && !b.asleep:
			w.cur[n] = *c
			n++
		case len(w.frozen) < cap(w.frozen):
			// The baseline of a sleeping contact is its load, so that the impacts that follow a
			// wake do not depend on what happened before the sleep.
			for m := range c.np {
				c.p[m].base = c.p[m].pn
			}
			w.frozen = append(w.frozen, *c)
		default:
			w.dropped++
		}
	}
	w.cur = w.cur[:n]
	slices.SortFunc(w.frozen, func(a, b contact) int { return cmpKey(a.key, b.key) })
}

func (w *World) find(i int32) int32 {
	for w.uf[i] != i {
		w.uf[i] = w.uf[w.uf[i]]
		i = w.uf[i]
	}
	return i
}
