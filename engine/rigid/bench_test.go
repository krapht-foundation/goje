package rigid

import "testing"

// fortress is the scene of a slingshot level: three columns of four boxes with a plank over each
// pair, which is 15 bodies, and a ball thrown at it.
func fortress(tb testing.TB) *World {
	tb.Helper()
	w := New(Config{Gravity: gravity})
	add := func(d Def) {
		if _, err := w.Add(d); err != nil {
			tb.Fatal(err)
		}
	}
	add(Def{Shape: Box, Half: vec(fi(400), fi(20)), Pos: vec(0, -fi(20)), Friction: ratio(6, 10)})
	for c := range 3 {
		for k := range 4 {
			add(
				Def{
					Shape:    Box,
					Half:     vec(fi(8), fi(8)),
					Pos:      vec(fi(100+40*c), fi(8+16*k)),
					Density:  wood,
					Friction: ratio(5, 10),
				},
			)
		}
	}
	add(
		Def{
			Shape:    Box,
			Half:     vec(fi(28), fi(4)),
			Pos:      vec(fi(120), fi(68)),
			Density:  wood,
			Friction: ratio(5, 10),
		},
	)
	add(
		Def{
			Shape:    Box,
			Half:     vec(fi(28), fi(4)),
			Pos:      vec(fi(120), fi(76)),
			Density:  wood,
			Friction: ratio(5, 10),
		},
	)
	add(
		Def{
			Shape:    Circle,
			Radius:   fi(10),
			Pos:      vec(fi(-100), fi(40)),
			Vel:      vec(fi(14), fi(2)),
			Density:  ratio(4, 1000),
			Friction: ratio(5, 10),
		},
	)
	return w
}

// benchTicks steps a world for b.N ticks, restoring the start every 400 ticks so that the scene
// stays lively instead of sleeping, and reports how many bodies were awake on average.
func benchTicks(b *testing.B, start *World) {
	b.Helper()
	w := New(start.cfg)
	if err := w.CopyFrom(start); err != nil {
		b.Fatal(err)
	}
	awake := 0
	b.ReportAllocs()
	b.ResetTimer()
	for i := range b.N {
		if i%400 == 0 {
			_ = w.CopyFrom(start)
		}
		w.Step()
		awake += w.Awake()
	}
	b.ReportMetric(float64(awake)/float64(b.N), "awake")
}

func BenchmarkStep15Bodies(b *testing.B) { benchTicks(b, fortress(b)) }

func BenchmarkStep150Bodies(b *testing.B) {
	benchTicks(b, pile(b, 11, 150))
}

func BenchmarkStepAsleep(b *testing.B) {
	w := fortress(b)
	for range 2000 {
		w.Step()
	}
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		w.Step()
	}
}

// BenchmarkCopyFrom is the cost of resetting a preview world from the real one, for a world made
// with the default capacity of 256 bodies.
func BenchmarkCopyFrom(b *testing.B) {
	src := fortress(b)
	run(src, 30)
	dst := New(src.cfg)
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		if err := dst.CopyFrom(src); err != nil {
			b.Fatal(err)
		}
	}
}
