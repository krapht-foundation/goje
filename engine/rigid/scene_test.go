package rigid

import (
	"math"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"
	"unsafe"

	"github.com/krapht-foundation/goje/engine/fixed"
)

// prng is a xorshift generator, so that a scene is the same on every Go version and target.
type prng uint64

func (p *prng) next() uint64 {
	x := uint64(*p)
	x ^= x << 13
	x ^= x >> 7
	x ^= x << 17
	*p = prng(x)
	return x
}

// intn returns an integer from 0 to n-1.
func (p *prng) intn(n int) int { return int(p.next() % uint64(n)) }

// between returns a number of thousandths from lo to hi, both in thousandths.
func (p *prng) between(lo, hi int) fine { return ratio(int64(lo+p.intn(hi-lo+1)), 1000) }

// bin is a floor and two walls around x from -150 to 150, with its floor at y = 0.
func bin(tb testing.TB, w *World) {
	tb.Helper()
	mat := Def{Friction: ratio(5, 10), Restitution: ratio(1, 10)}
	for _, d := range []Def{
		{Shape: Box, Half: vec(fi(170), fi(20)), Pos: vec(0, -fi(20))},
		{Shape: Box, Half: vec(fi(20), fi(300)), Pos: vec(-fi(170), fi(280))},
		{Shape: Box, Half: vec(fi(20), fi(300)), Pos: vec(fi(170), fi(280))},
	} {
		d.Friction, d.Restitution = mat.Friction, mat.Restitution
		mustAdd(tb, w, d)
	}
}

// pile drops n boxes and circles of mixed sizes, materials and angles into a bin.
func pile(tb testing.TB, seed uint64, n int) *World {
	tb.Helper()
	w := New(Config{Gravity: gravity})
	bin(tb, w)
	p := prng(seed)
	for k := range n {
		d := Def{
			Pos:      vec(fi(-120+p.intn(240)), fi(20+k*14)),
			Angle:    p.between(-3000, 3000),
			Vel:      vec(p.between(-1500, 1500), 0),
			Density:  p.between(500, 4000) / 1000,
			Friction: p.between(200, 800), Restitution: p.between(0, 400),
		}
		if p.intn(3) == 0 {
			d.Shape, d.Radius = Circle, p.between(4000, 12000)
		} else {
			d.Shape, d.Half = Box, vec(p.between(4000, 14000), p.between(4000, 14000))
		}
		mustAdd(tb, w, d)
	}
	return w
}

// pileHashes are the hashes of the pile of 40 bodies after 70 and 140 ticks, while it tumbles, and
// after 1,200, when it sleeps. They are the same on every target.
var pileHashes = map[int]uint64{
	70:   0x428d3a05b921bfca,
	140:  0x604f99f2fd180c39,
	1200: 0xc67b0b01b4e8b49e,
}

func TestPileOfFortyBodiesHasPinnedHashes(t *testing.T) {
	w := pile(t, 7, 40)
	done := 0
	for _, tick := range []int{70, 140, 1200} {
		run(w, tick-done)
		done = tick
		t.Logf("tick %d: awake %d, contacts %d, hash %#x", tick, w.Awake(), w.Contacts(), w.Hash())
		if got := w.Hash(); got != pileHashes[tick] {
			t.Errorf(
				"after %d ticks the pile hashes to %#x, want %#x on every target",
				tick,
				got,
				pileHashes[tick],
			)
		}
	}
	for id := range ID(43) {
		if s := w.State(
			id,
		); !s.Static &&
			(s.Pos.X.Abs() > fi(170) || s.Pos.Y < 0 || s.Pos.Y > fi(700)) {
			t.Errorf("body %d left the bin: (%.1f, %.1f)", id, fl(s.Pos.X), fl(s.Pos.Y))
		}
	}
	if w.Dropped() != 0 {
		t.Errorf("%d pairs or contacts did not fit", w.Dropped())
	}
}

// checkInvariants verifies what must hold after every Step, whatever the input.
func checkInvariants(t *testing.T, w *World, statics map[ID]Vec, when string) {
	t.Helper()
	awake := 0
	for id := range ID(len(w.bodies)) {
		s := w.State(id)
		if !s.Alive {
			continue
		}
		switch {
		case s.Pos.X.Abs() > maxCoord || s.Pos.Y.Abs() > maxCoord:
			t.Fatalf("%s: body %d left the world: %v", when, id, s.Pos)
		case s.Vel.X.Abs() > maxSpeed || s.Vel.Y.Abs() > maxSpeed || s.Spin.Abs() > maxSpin:
			t.Fatalf("%s: body %d runs at %v spin %v", when, id, s.Vel, s.Spin)
		case s.Angle < -fixed.FinePi || s.Angle > fixed.FinePi:
			t.Fatalf("%s: body %d is turned by %v", when, id, s.Angle)
		case s.Asleep && (s.Vel != Vec{} || s.Spin != 0):
			t.Fatalf("%s: sleeping body %d moves", when, id)
		case s.Static && s.Vel != Vec{}:
			t.Fatalf("%s: static body %d moves", when, id)
		}
		if p, ok := statics[id]; ok && p != s.Pos {
			t.Fatalf("%s: static body %d moved from %v to %v", when, id, p, s.Pos)
		}
		if !s.Static && !s.Asleep {
			awake++
		}
	}
	if awake != w.Awake() {
		t.Fatalf("%s: Awake is %d, want %d", when, w.Awake(), awake)
	}
	for _, e := range w.Events() {
		if e.A >= e.B || !w.State(e.A).Alive || !w.State(e.B).Alive || e.Impulse < w.cfg.EventFloor {
			t.Fatalf("%s: bad event %+v", when, e)
		}
	}
	for k := range w.cur {
		if k > 0 && w.cur[k-1].key >= w.cur[k].key {
			t.Fatalf("%s: contacts are not sorted by key", when)
		}
	}
}

// watchdog fails the test when f does not return, which is how an endless loop shows.
func watchdog(t *testing.T, limit time.Duration, f func()) {
	t.Helper()
	done := make(chan struct{})
	go func() { defer close(done); f() }()
	select {
	case <-done:
	case <-time.After(limit):
		t.Fatal("the solver did not return")
	}
}

func TestSeededSweepKeepsItsInvariants(t *testing.T) {
	var contacts, events, sleepers int
	for seed := uint64(1); seed <= 24; seed++ {
		p := prng(seed * 7919)
		cfg := Config{
			MaxBodies: 80, Substeps: 1 + p.intn(10), Iterations: 1 + p.intn(8),
			Gravity: -p.between(100, 600), SleepTicks: 5 + p.intn(40),
			LinearDamping: p.between(0, 100), AngularDamping: p.between(0, 100),
		}
		w, twin := New(cfg), New(cfg)
		bin(t, w)
		for range 40 {
			d := Def{
				Pos:   vec(fi(p.intn(280)-140), fi(p.intn(300))),
				Angle: p.between(-6000, 6000), Vel: vec(p.between(-3000, 3000), p.between(-3000, 3000)),
				Spin: p.between(-300, 300), Density: p.between(0, 3000) / 1000,
				Friction: p.between(0, 1200), Restitution: p.between(0, 1000), Group: uint8(p.intn(3)),
			}
			if p.intn(4) == 0 {
				d.Density = 0
			}
			if p.intn(2) == 0 {
				d.Shape, d.Radius = Circle, p.between(1000, 20000)
			} else {
				d.Shape, d.Half = Box, vec(p.between(2000, 14000), p.between(2000, 14000))
			}
			_, _ = w.Add(d)
		}
		watchdog(t, 30*time.Second, func() {
			for tick := range 120 {
				when := "seed " + strconv.FormatUint(seed, 10) + " tick " + strconv.Itoa(tick)
				switch p.intn(12) {
				case 0:
					w.SetVelocity(ID(p.intn(80)), vec(p.between(-90000, 90000), p.between(-90000, 90000)))
				case 1:
					w.ApplyImpulse(
						ID(p.intn(80)),
						vec(p.between(-50000, 50000), p.between(-50000, 50000)),
						vec(fi(p.intn(400)-200), fi(p.intn(300))),
					)
				case 2:
					w.Remove(ID(p.intn(80)))
				case 3:
					w.Wake(ID(p.intn(80)))
				case 4:
					w.SetPosition(ID(p.intn(80)), vec(fi(p.intn(400)-200), fi(p.intn(300))))
				case 5:
					_, _ = w.Add(
						Def{
							Shape:   Circle,
							Radius:  fi(5),
							Pos:     vec(fi(p.intn(300)-150), fi(200)),
							Density: wood,
						},
					)
				}
				w.Step()
				checkInvariants(t, w, nil, when)
				contacts += w.Contacts()
				events += len(w.Events())
				sleepers += len(w.frozen)
				if tick%20 == 0 {
					if err := twin.CopyFrom(w); err != nil || twin.Hash() != w.Hash() {
						t.Fatalf("%s: the copy differs: %v", when, err)
					}
					w.Step()
					twin.Step()
					if twin.Hash() != w.Hash() {
						t.Fatalf("%s: the copy stepped to another state", when)
					}
				}
			}
		})
		if w.Dropped() != 0 {
			t.Errorf("seed %d: %d pairs or contacts did not fit", seed, w.Dropped())
		}
	}
	// The sweep must meet contacts, impacts, and sleeping islands, or it checks nothing.
	t.Logf("contact-ticks %d, events %d, sleeping contact-ticks %d", contacts, events, sleepers)
	if contacts < 20000 || events < 500 || sleepers < 1000 {
		t.Errorf(
			"the sweep is too tame: %d contact-ticks, %d events, %d sleeping",
			contacts,
			events,
			sleepers,
		)
	}
}

func TestExtremeInputsNeitherPanicNorHang(t *testing.T) {
	lim := maxCoord
	scenes := map[string]func(w *World){
		"corners of the world at the speed limit": func(w *World) {
			for _, s := range []fine{-1, 1} {
				mustAdd(
					t,
					w,
					Def{
						Shape:       Circle,
						Radius:      fi(3),
						Pos:         vec(s*lim, s*lim),
						Vel:         vec(s*maxSpeed, s*maxSpeed),
						Spin:        maxSpin,
						Density:     wood,
						Restitution: fixed.FineOne,
					},
				)
				mustAdd(
					t,
					w,
					Def{
						Shape:   Box,
						Half:    vec(fi(2), fi(2)),
						Pos:     vec(-s*lim, s*lim),
						Vel:     vec(s*maxSpeed, -s*maxSpeed),
						Spin:    -maxSpin,
						Density: wood,
					},
				)
			}
		},
		"thinnest wall against the fastest ball": func(w *World) {
			mustAdd(
				t,
				w,
				Def{
					Shape:    Box,
					Half:     vec(ratio(1, 256), fi(100)),
					Pos:      vec(fi(1000), 0),
					Friction: fi(1000),
				},
			)
			mustAdd(
				t,
				w,
				Def{
					Shape:       Circle,
					Radius:      ratio(1, 256),
					Pos:         Vec{},
					Vel:         vec(maxSpeed, 0),
					Density:     fi(4000),
					Restitution: fixed.FineOne,
				},
			)
		},
		"the largest static body under a pile": func(w *World) {
			mustAdd(t, w, Def{Shape: Box, Half: vec(maxExtent, maxExtent), Pos: vec(0, -maxExtent)})
			for k := range 60 {
				mustAdd(
					t,
					w,
					Def{
						Shape:    Box,
						Half:     vec(fi(5), fi(5)),
						Pos:      vec(fi(k%5), fi(6+k)),
						Density:  wood,
						Friction: fi(1 << 10),
					},
				)
			}
		},
		"a hundred bodies on one spot": func(w *World) {
			for range 100 {
				mustAdd(t, w, Def{Shape: Box, Half: vec(fi(4), fi(4)), Pos: vec(0, 0), Density: wood})
				mustAdd(t, w, Def{Shape: Circle, Radius: fi(4), Pos: vec(0, 0), Density: wood})
			}
		},
		"extreme masses side by side": func(w *World) {
			mustAdd(
				t,
				w,
				Def{
					Shape:   Box,
					Half:    vec(fi(500), fi(500)),
					Pos:     vec(0, 0),
					Density: ratio(5, 1000),
					Vel:     vec(fi(100), 0),
				},
			)
			mustAdd(
				t,
				w,
				Def{Shape: Circle, Radius: ratio(1, 4), Pos: vec(fi(520), 0), Density: ratio(1, 100)},
			)
			mustAdd(
				t,
				w,
				Def{Shape: Box, Half: vec(fi(4), fi(4)), Pos: vec(fi(600), 0), Density: ratio(1, 100000)},
			)
		},
		"identical thin boxes crossed": func(w *World) {
			for k := range 12 {
				mustAdd(
					t,
					w,
					Def{
						Shape:   Box,
						Half:    vec(fi(50), ratio(1, 256)),
						Pos:     vec(0, 0),
						Angle:   ratio(int64(k), 4),
						Density: wood,
					},
				)
			}
		},
		"gravity at the limit": func(w *World) {
			mustAdd(t, w, Def{Shape: Box, Half: vec(fi(1000), fi(10)), Pos: vec(0, -fi(10))})
			mustAdd(t, w, Def{Shape: Box, Half: vec(fi(8), fi(8)), Pos: vec(0, fi(30)), Density: wood})
		},
	}
	for name, build := range scenes {
		for _, cfg := range []Config{
			{},
			{Gravity: -maxSpeed, Substeps: 64, Iterations: 64, Margin: maxExtent, Slop: maxExtent, PushLimit: maxSpeed, RestSpeed: 1},
			{Substeps: 1, Iterations: 1, Gravity: maxSpeed},
		} {
			w := New(cfg)
			build(w)
			statics := map[ID]Vec{}
			for id := range ID(len(w.bodies)) {
				if s := w.State(id); s.Alive && s.Static {
					statics[id] = s.Pos
				}
			}
			ticks := 40
			if cfg.Substeps == 64 {
				ticks = 2 // 4,096 solver passes a tick, which is slow by construction.
			}
			watchdog(t, 60*time.Second, func() {
				for tick := range ticks {
					w.Step()
					checkInvariants(t, w, statics, name+" tick "+strconv.Itoa(tick))
				}
			})
		}
	}
}

func TestHashCoversEveryFieldThatAStepReads(t *testing.T) {
	w := pile(t, 3, 14)
	run(w, 400) // Some bodies sleep and some are awake, with contacts in both tables.
	if len(w.cur) == 0 || len(w.frozen) == 0 {
		t.Fatalf(
			"the scene has %d awake and %d sleeping contacts, want some of each",
			len(w.cur),
			len(w.frozen),
		)
	}
	// A field is hashed, or it is derived from the hashed ones or reset before a Step reads it.
	bodyDerived := map[string]bool{
		"r":    true,
		"invM": true,
		"invI": true,
		"minX": true,
		"maxX": true,
		"minY": true,
		"maxY": true,
	}
	contactDerived := map[string]bool{"a": true, "b": true, "n": true, "mu": true, "e": true}
	pointDerived := map[string]bool{
		"pos":    true,
		"rA":     true,
		"rB":     true,
		"sep":    true,
		"base":   true,
		"vn0":    true,
		"massN":  true,
		"massT":  true,
		"target": true,
	}
	base := w.Hash()
	changes := func(name string, v reflect.Value) {
		t.Helper()
		v = reflect.NewAt(v.Type(), unsafe.Pointer(v.UnsafeAddr())).Elem() // Reach unexported fields.
		old := reflect.New(v.Type()).Elem()
		old.Set(v)
		switch v.Kind() {
		case reflect.Bool:
			v.SetBool(!v.Bool())
		case reflect.Int, reflect.Int32, reflect.Int64:
			v.SetInt(v.Int() + 1)
			if strings.HasSuffix(name, ".np") { // A manifold has at most two points.
				v.SetInt(3 - old.Int())
			}
		case reflect.Uint8, reflect.Uint32, reflect.Uint64:
			v.SetUint(v.Uint() + 1)
		case reflect.Struct:
			x := v.FieldByName("X")
			x.SetInt(x.Int() + 1)
		default:
			t.Fatalf("%s has kind %v, which this test does not know", name, v.Kind())
		}
		if w.Hash() == base {
			t.Errorf("%s is not in the hash, and is not listed as derived", name)
		}
		v.Set(old)
	}
	live := &w.bodies[3]
	if !live.live {
		t.Fatal("body 3 is not live")
	}
	bt := reflect.TypeFor[body]()
	for k := range bt.NumField() {
		if f := bt.Field(k); !bodyDerived[f.Name] {
			changes("body."+f.Name, reflect.ValueOf(live).Elem().Field(k))
		}
	}
	for _, list := range [...]struct {
		name string
		c    *contact
	}{{"cur", &w.cur[0]}, {"frozen", &w.frozen[0]}} {
		ct := reflect.TypeFor[contact]()
		for k := range ct.NumField() {
			f := ct.Field(k)
			switch {
			case f.Name == "p":
				pt := reflect.TypeFor[point]()
				for m := range pt.NumField() {
					if g := pt.Field(m); !pointDerived[g.Name] {
						changes(
							list.name+".p."+g.Name,
							reflect.ValueOf(list.c).Elem().Field(k).Index(0).Field(m),
						)
					}
				}
			case !contactDerived[f.Name]:
				changes(list.name+"."+f.Name, reflect.ValueOf(list.c).Elem().Field(k))
			}
		}
	}
	if w.Hash() != base {
		t.Fatal("the test did not restore the world")
	}
}

func TestHashSeparatesNearbyHistories(t *testing.T) {
	a, b := pile(t, 5, 20), pile(t, 5, 20)
	run(a, 200)
	run(b, 200)
	if a.Hash() != b.Hash() {
		t.Fatal("two runs of the same scene differ")
	}
	b.SetVelocity(5, vec(a.State(5).Vel.X+1, a.State(5).Vel.Y))
	if a.Hash() == b.Hash() {
		t.Error("a changed velocity is not in the hash")
	}
}

func TestIslandsSleepAndWakeSeparately(t *testing.T) {
	w := newWorld(t)
	left := addBox(t, w, fi(-100), fi(8), fi(8), fi(8))
	right := addBox(t, w, fi(100), fi(8), fi(8), fi(8))
	run(w, 120)
	if !w.State(left).Asleep || !w.State(right).Asleep {
		t.Fatal("the boxes did not sleep")
	}
	mustAdd(
		t,
		w,
		Def{Shape: Circle, Radius: fi(6), Pos: vec(fi(-140), fi(8)), Vel: vec(fi(6), 0), Density: wood},
	)
	run(w, 15)
	if w.State(left).Asleep || !w.State(right).Asleep {
		t.Errorf("after a hit on the left box: left asleep %v, right asleep %v, want false and true",
			w.State(left).Asleep, w.State(right).Asleep)
	}
}

func TestSlidingBoxStopsAtTheCoulombDistance(t *testing.T) {
	w := newWorld(t)
	id := mustAdd(
		t,
		w,
		Def{
			Shape:    Box,
			Half:     vec(fi(8), fi(8)),
			Pos:      vec(0, fi(8)),
			Vel:      vec(fi(3), 0),
			Density:  wood,
			Friction: ratio(5, 10),
		},
	)
	run(w, 120)
	// The contact's friction is the geometric mean of 0.5 and 0.6, and the box slides v²÷(2μg).
	mu := math.Sqrt(0.5 * 0.6)
	want := 9 / (2 * mu * 0.3)
	if got := fl(w.State(id).Pos.X); !near(got, want, 0.05*want) {
		t.Errorf("slid %.2f, want %.2f within 5%%", got, want)
	}
}

func TestDiscStartsRollingAtTwoThirdsOfItsSpeed(t *testing.T) {
	w := newWorld(t)
	id := mustAdd(
		t,
		w,
		Def{
			Shape:    Circle,
			Radius:   fi(8),
			Pos:      vec(0, fi(8)),
			Vel:      vec(fi(3), 0),
			Density:  wood,
			Friction: ratio(5, 10),
		},
	)
	run(w, 100)
	s := w.State(id)
	// Friction slows the center and spins the disc up until v = ωr, which for a solid disc is 2/3 v₀.
	if !near(fl(s.Vel.X), 2, 0.06) || !near(-fl(s.Spin)*8, fl(s.Vel.X), 0.06) {
		t.Errorf("velocity %.3f and ωr %.3f, want 2 and the same", fl(s.Vel.X), -fl(s.Spin)*8)
	}
}

func TestNoTunnelingThroughAThinWall(t *testing.T) {
	// A wall one unit thick, a ball of radius 6 and a box of half size 6 that is turned, from
	// every height that does not clear the wall, at speeds up to 300 a tick, 15 times a launch.
	pass := func(speed, dy int, box bool) bool {
		w := New(Config{})
		mustAdd(
			t,
			w,
			Def{
				Shape:    Box,
				Half:     vec(ratio(1, 2), fi(30)),
				Pos:      vec(fi(100), fi(30)),
				Friction: ratio(2, 10),
			},
		)
		d := Def{
			Shape:    Circle,
			Radius:   fi(6),
			Pos:      vec(fi(20), fi(66-dy)),
			Vel:      vec(fi(speed), 0),
			Density:  ratio(2, 1000),
			Friction: ratio(5, 10),
		}
		if box {
			d = Def{
				Shape:    Box,
				Half:     vec(fi(6), fi(6)),
				Angle:    ratio(3, 10),
				Pos:      d.Pos,
				Vel:      d.Vel,
				Density:  d.Density,
				Friction: d.Friction,
			}
		}
		ball := mustAdd(t, w, d)
		run(w, 60)
		return w.State(ball).Pos.X > fi(100)
	}
	for _, box := range []bool{false, true} {
		for speed := 20; speed <= 300; speed += 20 {
			for dy := 12; dy <= 60; dy += 4 {
				if pass(speed, dy, box) {
					t.Errorf("box=%v passed through the wall at %d a tick, %d below its top", box, speed, dy)
				}
			}
		}
	}
}

func TestMassRatioOfTenHolds(t *testing.T) {
	w := newWorld(t)
	light := mustAdd(
		t,
		w,
		Def{
			Shape:    Box,
			Half:     vec(fi(8), fi(8)),
			Pos:      vec(0, fi(8)),
			Density:  wood,
			Friction: ratio(5, 10),
		},
	)
	heavy := mustAdd(
		t,
		w,
		Def{
			Shape:    Box,
			Half:     vec(fi(8), fi(8)),
			Pos:      vec(0, fi(24)),
			Density:  10 * wood,
			Friction: ratio(5, 10),
		},
	)
	run(w, 600)
	if y := fl(w.State(light).Pos.Y); y < 7 || y > 8.01 {
		t.Errorf("the light box is at y=%.2f, want 8 less the slop", y)
	}
	if y := fl(w.State(heavy).Pos.Y); y < 22.5 || y > 24.01 || !w.State(heavy).Asleep {
		t.Errorf(
			"the heavy box is at y=%.2f, want 24 less the slop, asleep=%v",
			y,
			w.State(heavy).Asleep,
		)
	}
}

func TestSlowBodyInSpaceSleeps(t *testing.T) {
	// Without gravity a body that drifts under SleepSpeed is calm and alone in its island, so it
	// sleeps in place. The guide tells a space game to lower the threshold.
	w := New(Config{})
	id := mustAdd(t, w, Def{Shape: Circle, Radius: fi(5), Vel: vec(ratio(1, 100), 0), Density: wood})
	fast := mustAdd(
		t,
		w,
		Def{Shape: Circle, Radius: fi(5), Pos: vec(0, fi(50)), Vel: vec(ratio(1, 2), 0), Density: wood},
	)
	run(w, 100)
	if s := w.State(id); !s.Asleep || s.Vel != (Vec{}) {
		t.Errorf("the slow body is asleep %v at speed %v", s.Asleep, s.Vel)
	}
	if w.State(fast).Asleep {
		t.Error("the body at half a unit a tick fell asleep")
	}
	w2 := New(Config{SleepSpeed: ratio(1, 1000)})
	slow := mustAdd(
		t,
		w2,
		Def{Shape: Circle, Radius: fi(5), Vel: vec(ratio(1, 100), 0), Density: wood},
	)
	run(w2, 100)
	if w2.State(slow).Asleep {
		t.Error("a lower SleepSpeed did not keep the slow body awake")
	}
}
