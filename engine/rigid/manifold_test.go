package rigid

import (
	"math"
	"slices"
	"testing"

	"github.com/krapht-foundation/goje/engine/fixed"
)

func mkBody(t *testing.T, d Def) *body {
	t.Helper()
	b, err := newBody(d)
	if err != nil {
		t.Fatalf("newBody(%+v): %v", d, err)
	}
	return &b
}

// box is a box of half size 8 at (x, y), turned by angle radians.
func box(x, y, angle float64) Def {
	return Def{
		Shape:   Box,
		Half:    vec(fi(8), fi(8)),
		Pos:     vec(flt(x), flt(y)),
		Angle:   flt(angle),
		Density: wood,
	}
}

func flt(v float64) fine {
	f, ok := fixed.FineFromFloat(v)
	if !ok {
		panic("out of range")
	}
	return f
}

type want struct {
	n      [2]float64
	sep    []float64 // The separation of each point, in order of x.
	xs     []float64 // The x of each point on the reference face.
	margin float64
}

// manifoldOf runs collide and returns the points sorted by x.
func manifoldOf(t *testing.T, a, b *body, margin float64) (contact, bool) {
	t.Helper()
	var c contact
	ok := collide(a, b, flt(margin), &c)
	if ok {
		pts := c.p[:c.np]
		slices.SortFunc(pts, func(p, q point) int {
			switch {
			case p.pos.X < q.pos.X:
				return -1
			case p.pos.X > q.pos.X:
				return 1
			}
			return 0
		})
	}
	return c, ok
}

func near(got, want, tol float64) bool { return math.Abs(got-want) <= tol }

func checkManifold(t *testing.T, name string, a, b *body, w want) contact {
	t.Helper()
	m := w.margin
	if m == 0 {
		m = 0.5
	}
	c, ok := manifoldOf(t, a, b, m)
	if !ok {
		t.Fatalf("%s: no contact", name)
	}
	if c.np != len(w.sep) {
		t.Fatalf("%s: %d points, want %d", name, c.np, len(w.sep))
	}
	if !near(fl(c.n.X), w.n[0], 0.001) || !near(fl(c.n.Y), w.n[1], 0.001) {
		t.Errorf(
			"%s: normal (%.4f, %.4f), want (%.4f, %.4f)",
			name,
			fl(c.n.X),
			fl(c.n.Y),
			w.n[0],
			w.n[1],
		)
	}
	for k := range c.np {
		if !near(fl(c.p[k].sep), w.sep[k], 0.002) {
			t.Errorf("%s: point %d separation %.4f, want %.4f", name, k, fl(c.p[k].sep), w.sep[k])
		}
		if len(w.xs) > 0 && !near(fl(c.p[k].pos.X), w.xs[k], 0.002) {
			t.Errorf("%s: point %d at x=%.4f, want %.4f", name, k, fl(c.p[k].pos.X), w.xs[k])
		}
	}
	return c
}

func TestBoxBoxManifolds(t *testing.T) {
	floor := mkBody(t, Def{Shape: Box, Half: vec(fi(50), fi(10)), Pos: vec(0, fi(-10))})
	r2 := math.Sqrt2
	t.Run("face on face, resting", func(t *testing.T) {
		b := mkBody(t, box(0, 8, 0))
		checkManifold(
			t,
			"rest",
			floor,
			b,
			want{n: [2]float64{0, 1}, sep: []float64{0, 0}, xs: []float64{-8, 8}},
		)
	})
	t.Run("face on face, sunk", func(t *testing.T) {
		b := mkBody(t, box(0, 7, 0))
		checkManifold(
			t,
			"sunk",
			floor,
			b,
			want{n: [2]float64{0, 1}, sep: []float64{-1, -1}, xs: []float64{-8, 8}},
		)
	})
	t.Run("the floor as the second body flips the normal", func(t *testing.T) {
		b := mkBody(t, box(0, 7, 0))
		checkManifold(
			t,
			"flipped",
			b,
			floor,
			want{n: [2]float64{0, -1}, sep: []float64{-1, -1}, xs: []float64{-8, 8}},
		)
	})
	t.Run("tilted: the low corner sinks and the high one hovers", func(t *testing.T) {
		// The box turns by 0.1 about its center at height 8: its corners are 16·sin(0.1) apart.
		b := mkBody(t, box(0, 8, 0.1))
		drop := 16 * math.Sin(0.1)
		c, ok := manifoldOf(t, floor, b, 2)
		if !ok || c.np != 2 {
			t.Fatalf("tilted box: ok=%v points=%d, want 2", ok, c.np)
		}
		if got := math.Abs(fl(c.p[1].sep) - fl(c.p[0].sep)); !near(got, drop, 0.01) {
			t.Errorf("the corners differ in height by %.4f, want %.4f", got, drop)
		}
		if !near(fl(c.n.Y), 1, 0.001) {
			t.Errorf("normal %.4f, want the floor's", fl(c.n.Y))
		}
		// At the default margin the hovering corner is too far to be a contact.
		if c, _ := manifoldOf(t, floor, b, 0.5); c.np != 1 {
			t.Errorf("at margin 0.5 the tilted box has %d points, want 1", c.np)
		}
	})
	t.Run("vertex on face", func(t *testing.T) {
		b := mkBody(t, box(0, 8*r2-1, math.Pi/4))
		c := checkManifold(
			t,
			"diamond",
			floor,
			b,
			want{n: [2]float64{0, 1}, sep: []float64{-1}, xs: []float64{0}},
		)
		if c.p[0].id == 0 {
			t.Error("the diamond's vertex has no feature id")
		}
	})
	t.Run("a box above a larger one has the larger as the reference", func(t *testing.T) {
		small := mkBody(t, box(0, 7, 0))
		big := mkBody(t, Def{Shape: Box, Half: vec(fi(50), fi(10)), Pos: vec(0, fi(-10))})
		c := checkManifold(
			t,
			"small above",
			small,
			big,
			want{n: [2]float64{0, -1}, sep: []float64{-1, -1}, xs: []float64{-8, 8}},
		)
		// The ids of the two orders differ, and each matches itself from substep to substep.
		d, _ := manifoldOf(t, big, small, 0.5)
		if c.p[0].id == 0 || d.p[0].id == 0 {
			t.Error("a point has no feature id")
		}
	})
	t.Run("partial overlap clips to the shared face", func(t *testing.T) {
		a := mkBody(t, box(0, 8, 0))
		b := mkBody(t, box(12, 23.5, 0))
		checkManifold(
			t,
			"offset",
			a,
			b,
			want{n: [2]float64{0, 1}, sep: []float64{-0.5, -0.5}, xs: []float64{4, 8}},
		)
	})
	t.Run("side by side", func(t *testing.T) {
		a := mkBody(t, box(0, 8, 0))
		b := mkBody(t, box(16.3, 8, 0))
		checkManifold(t, "adjacent", a, b, want{n: [2]float64{1, 0}, sep: []float64{0.3, 0.3}})
		if _, ok := manifoldOf(t, a, mkBody(t, box(17, 8, 0)), 0.5); ok {
			t.Error("boxes 1 apart touch at margin 0.5")
		}
	})
	t.Run("corner against corner", func(t *testing.T) {
		a := mkBody(t, box(0, 0, math.Pi/4))
		b := mkBody(t, box(16*r2-1, 0, math.Pi/4))
		// Vertex to vertex has no single face; the solver takes a face of either diamond.
		c, ok := manifoldOf(t, a, b, 0.5)
		if !ok || fl(c.n.X) < 0.7 || math.Abs(fl(c.n.X)*fl(c.n.X)+fl(c.n.Y)*fl(c.n.Y)-1) > 0.001 {
			t.Fatalf(
				"diamonds: ok=%v normal (%.3f, %.3f), want a unit normal pointing right",
				ok,
				fl(c.n.X),
				fl(c.n.Y),
			)
		}
		for k := range c.np {
			if s := fl(c.p[k].sep); s > 0 || s < -1.5 {
				t.Errorf("diamonds: separation %.3f, want from -1.5 to 0", s)
			}
		}
	})
	t.Run("a feature id survives a small move", func(t *testing.T) {
		a := mkBody(t, box(0, 8, 0))
		b1, b2 := mkBody(t, box(3, 23.5, 0.01)), mkBody(t, box(3.2, 23.4, 0.012))
		c1, _ := manifoldOf(t, a, b1, 0.5)
		c2, _ := manifoldOf(t, a, b2, 0.5)
		if c1.np != 2 || c2.np != 2 || c1.p[0].id != c2.p[0].id || c1.p[1].id != c2.p[1].id ||
			c1.p[0].id == c1.p[1].id {
			t.Errorf(
				"ids %v and %v, want the same two distinct ids",
				[]uint32{c1.p[0].id, c1.p[1].id},
				[]uint32{c2.p[0].id, c2.p[1].id},
			)
		}
	})
}

func TestCircleManifolds(t *testing.T) {
	boxB := mkBody(t, box(0, 0, 0))
	circle := func(x, y, r float64) *body {
		return mkBody(t, Def{Shape: Circle, Radius: flt(r), Pos: vec(flt(x), flt(y)), Density: wood})
	}
	t.Run("circle above a face", func(t *testing.T) {
		checkManifold(
			t,
			"face",
			boxB,
			circle(2, 11, 4),
			want{n: [2]float64{0, 1}, sep: []float64{-1}, xs: []float64{2}},
		)
		// With the circle first the normal runs from the circle to the box.
		checkManifold(
			t,
			"face, circle first",
			circle(2, 11, 4),
			boxB,
			want{n: [2]float64{0, -1}, sep: []float64{-1}},
		)
	})
	t.Run("circle at a corner", func(t *testing.T) {
		// The center is 3 and 4 beyond the corner, so 5 away, and the radius is 5.5.
		checkManifold(
			t,
			"corner",
			boxB,
			circle(11, 12, 5.5),
			want{n: [2]float64{0.6, 0.8}, sep: []float64{-0.5}},
		)
	})
	t.Run("circle with its center inside", func(t *testing.T) {
		// The nearest face is the right one, 1 away, and the circle must travel 1+2 to leave.
		checkManifold(t, "inside", boxB, circle(7, 2, 2), want{n: [2]float64{1, 0}, sep: []float64{-3}})
	})
	t.Run("circle on a rotated box", func(t *testing.T) {
		rb := mkBody(t, box(0, 0, math.Pi/2))
		checkManifold(t, "rotated", rb, circle(0, 12, 4), want{n: [2]float64{0, 1}, sep: []float64{0}})
	})
	t.Run("circle against circle", func(t *testing.T) {
		checkManifold(
			t,
			"pair",
			circle(0, 0, 3),
			circle(5, 0, 3),
			want{n: [2]float64{1, 0}, sep: []float64{-1}, xs: []float64{2.5}},
		)
		checkManifold(
			t,
			"concentric",
			circle(0, 0, 3),
			circle(0, 0, 3),
			want{n: [2]float64{0, 1}, sep: []float64{-6}},
		)
	})
	t.Run("speculative distance", func(t *testing.T) {
		if _, ok := manifoldOf(t, boxB, circle(0, 12.6, 4), 0.5); ok {
			t.Error("a circle 0.6 above touches at margin 0.5")
		}
		checkManifold(
			t,
			"near",
			boxB,
			circle(0, 12.4, 4),
			want{n: [2]float64{0, 1}, sep: []float64{0.4}},
		)
	})
	t.Run("a point a raw unit from the box has a unit normal", func(t *testing.T) {
		c := mkBody(t, Def{Shape: Circle, Radius: fi(1), Pos: vec(fi(8)+1, 0), Density: wood})
		checkManifold(t, "tiny", boxB, c, want{n: [2]float64{1, 0}, sep: []float64{-1}})
	})
}
