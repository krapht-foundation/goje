package flutter_test

import (
	"errors"
	"math"
	"testing"

	"github.com/krapht-foundation/goje/engine/fixed"
	"github.com/krapht-foundation/goje/engine/flutter"
)

func vec(x, y int) fixed.Vec2 { return fixed.Vec2{X: fixed.FromInt(x), Y: fixed.FromInt(y)} }

func config() flutter.Config {
	return flutter.Config{
		Home:    fixed.Rect{Min: vec(10, 10), Max: vec(16, 14)},
		Flowers: []fixed.Vec2{vec(12, 11), vec(14, 12), vec(15, 13)},
		Speed:   fixed.FineFromRatio(1, 40),
		Fear:    fixed.FromInt(2),
		Rest:    [2]int{60, 120},
	}
}

func must(tb testing.TB, seed uint64, n int, c flutter.Config) *flutter.Swarm {
	tb.Helper()
	s, err := flutter.New(seed, n, c)
	if err != nil {
		tb.Fatal(err)
	}
	return s
}

func inside(t *testing.T, s *flutter.Swarm, home fixed.Rect) {
	t.Helper()
	for i := range s.Flyers {
		p := s.Flyers[i].Tile()
		if p.X < home.Min.X || p.X > home.Max.X || p.Y < home.Min.Y || p.Y > home.Max.Y {
			t.Fatalf("flyer %d left home %v: %v", i, home, p)
		}
	}
}

func TestStaysHomeLandsAndIsRepeatable(t *testing.T) {
	c := config()
	a, b := must(t, 5, 6, c), must(t, 5, 6, c)
	landed := false
	for range 3000 {
		a.Step(nil)
		b.Step(nil)
		inside(t, a, c.Home)
		for i := range a.Flyers {
			landed = landed || a.Flyers[i].State == flutter.Rest
		}
	}
	if !landed {
		t.Fatal("no flyer ever landed")
	}
	for i := range a.Flyers {
		if a.Flyers[i] != b.Flyers[i] {
			t.Fatalf("flyer %d differs between identical swarms", i)
		}
	}
	if a.Rand.State() != b.Rand.State() {
		t.Fatal("random streams diverged")
	}
	if other := must(t, 6, 6, c); other.Flyers[0] == must(t, 5, 6, c).Flyers[0] {
		t.Fatal("two seeds gave the same first flyer")
	}
}

func TestScatterAndReturn(t *testing.T) {
	s := must(t, 1, 1, config())
	f := &s.Flyers[0]
	s.Step([]fixed.Vec2{f.Tile()})
	if f.State != flutter.Scatter {
		t.Fatalf("state = %d, want Scatter", f.State)
	}
	for range 200 {
		s.Step(nil)
	}
	if f.State == flutter.Scatter {
		t.Fatal("flyer never calmed down")
	}
}

func TestWanderingFlyersNeverLand(t *testing.T) {
	c := config()
	c.Flowers = nil
	s := must(t, 2, 4, c)
	for range 1500 {
		s.Step(nil)
		inside(t, s, c.Home)
		for i := range s.Flyers {
			if s.Flyers[i].State == flutter.Rest {
				t.Fatal("a firefly landed")
			}
		}
	}
}

func TestLandedFlyerScattersFromEveryDirection(t *testing.T) {
	c := config()
	c.Flowers = c.Flowers[:1]
	s := must(t, 3, 1, c)
	f := &s.Flyers[0]
	for f.State != flutter.Rest {
		s.Step(nil)
	}
	for _, off := range []fixed.Vec2{{}, vec(1, 0), vec(-1, 0), vec(0, 1), vec(0, -1), vec(1, 1)} {
		f.State = flutter.Rest
		s.Step([]fixed.Vec2{f.Tile().Add(off)})
		if f.State != flutter.Scatter {
			t.Fatalf("threat at offset %v: state %d", off, f.State)
		}
		if off != (fixed.Vec2{}) && f.Vel.Dot(fixed.Vec2{X: off.X, Y: off.Y}.Fine()) >= 0 {
			t.Fatalf("threat at offset %v: velocity %v does not point away", off, f.Vel)
		}
	}
}

func TestAFastFlyerStillLands(t *testing.T) {
	c := config()
	c.Speed = flutter.MaxSpeed
	s := must(t, 4, 8, c)
	landed := 0
	for range 500 {
		s.Step(nil)
		inside(t, s, c.Home)
		for i := range s.Flyers {
			if s.Flyers[i].State == flutter.Rest {
				landed++
			}
		}
	}
	if landed == 0 {
		t.Fatal("no fast flyer landed")
	}
}

func TestConfigIsChecked(t *testing.T) {
	bad := func(edit func(*flutter.Config)) flutter.Config {
		c := config()
		edit(&c)
		return c
	}
	cases := map[string]flutter.Config{
		"inverted x": bad(
			func(c *flutter.Config) { c.Home.Min.X, c.Home.Max.X = c.Home.Max.X, c.Home.Min.X },
		),
		"inverted y": bad(
			func(c *flutter.Config) { c.Home.Min.Y, c.Home.Max.Y = c.Home.Max.Y, c.Home.Min.Y },
		),
		"flower outside": bad(func(c *flutter.Config) { c.Flowers[1] = vec(17, 12) }),
		"too many": bad(
			func(c *flutter.Config) { c.Flowers = make([]fixed.Vec2, flutter.MaxFlowers+1) },
		),
		"zero speed":     bad(func(c *flutter.Config) { c.Speed = 0 }),
		"negative speed": bad(func(c *flutter.Config) { c.Speed = -1 }),
		"speed too high": bad(func(c *flutter.Config) { c.Speed = flutter.MaxSpeed + 1 }),
		"negative fear":  bad(func(c *flutter.Config) { c.Fear = -1 }),
		"negative rest":  bad(func(c *flutter.Config) { c.Rest = [2]int{-1, 5} }),
		"reversed rest":  bad(func(c *flutter.Config) { c.Rest = [2]int{9, 5} }),
		"huge rest":      bad(func(c *flutter.Config) { c.Rest = [2]int{0, math.MaxInt} }),
	}
	for name, c := range cases {
		if _, err := flutter.New(1, 3, c); !errors.Is(err, flutter.ErrConfig) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
	for _, n := range []int{-1, flutter.MaxFliers + 1, math.MaxInt} {
		if _, err := flutter.New(1, n, config()); !errors.Is(err, flutter.ErrConfig) {
			t.Errorf("n = %d: err = %v", n, err)
		}
	}
}

func TestExtremeButValidConfigs(t *testing.T) {
	point := vec(5, 5)
	cases := map[string]flutter.Config{
		"a point": {
			Home:  fixed.Rect{Min: point, Max: point},
			Speed: flutter.MaxSpeed,
			Fear:  fixed.FromInt(1),
		},
		"a point with a flower": {
			Home:    fixed.Rect{Min: point, Max: point},
			Flowers: []fixed.Vec2{point},
			Speed:   1,
			Rest:    [2]int{0, 0},
		},
		"a line": {
			Home:  fixed.Rect{Min: vec(0, 3), Max: vec(9, 3)},
			Speed: fixed.FineFromRatio(1, 100),
		},
		"the largest": {
			Home: fixed.Rect{
				Min: fixed.Vec2{X: fixed.Min, Y: fixed.Min},
				Max: fixed.Vec2{X: fixed.Max, Y: fixed.Max},
			},
			Flowers: []fixed.Vec2{{X: fixed.Min, Y: fixed.Max}},
			Speed:   flutter.MaxSpeed,
			Fear:    fixed.Max,
			Rest:    [2]int{flutter.MaxRest, flutter.MaxRest},
		},
	}
	threats := []fixed.Vec2{{X: fixed.Min, Y: fixed.Max}, {}, {X: fixed.Max, Y: fixed.Min}}
	for name, c := range cases {
		s := must(t, 8, 20, c)
		for range 400 {
			s.Step(threats)
			inside(t, s, c.Home)
		}
		_ = name
	}
	s := must(t, 1, 0, config())
	s.Step([]fixed.Vec2{vec(1, 1)})
	if len(s.Flyers) != 0 {
		t.Fatal("a swarm of 0 has flyers")
	}
	if big := must(t, 1, flutter.MaxFliers, config()); len(big.Flyers) != flutter.MaxFliers {
		t.Fatal("MaxFliers refused")
	}
}

func TestNewCopiesTheFlowers(t *testing.T) {
	c := config()
	s := must(t, 1, 3, c)
	c.Flowers[0] = vec(99, 99)
	for range 100 {
		s.Step(nil)
	}
	inside(t, s, config().Home)
}

func TestDrawingHelpers(t *testing.T) {
	s := must(t, 1, 1, config())
	f := &s.Flyers[0]
	open, closed := 0, 0
	for range 64 {
		s.Step(nil)
		if f.WingsOpen() {
			open++
		} else {
			closed++
		}
		if h := f.Height(); h < 0 || h > fixed.FromInt(2) {
			t.Fatalf("height %v", h)
		}
	}
	if open == 0 || closed == 0 {
		t.Fatalf("wings never flapped: %d open, %d closed", open, closed)
	}
}

// A seeded sweep of swarms is pinned natively, on linux/amd64, and under WebAssembly.
func TestGoldenSweep(t *testing.T) {
	sum := uint64(14695981039346656037)
	mix := func(x uint64) { sum = (sum ^ x) * 1099511628211 }
	for seed := uint64(1); seed <= 8; seed++ {
		s := must(t, seed, 10, config())
		for tick := range 1500 {
			var threats []fixed.Vec2
			if tick%400 == 100 {
				threats = []fixed.Vec2{vec(13, 12)}
			}
			s.Step(threats)
		}
		for i := range s.Flyers {
			f := &s.Flyers[i]
			mix(uint64(f.Pos.X))
			mix(uint64(f.Pos.Y))
			mix(uint64(f.Z))
			mix(uint64(f.Phase))
			mix(uint64(f.State))
		}
		mix(s.Rand.State())
	}
	const want uint64 = 0xcbaf3822f188e356
	if sum != want {
		t.Fatalf("sweep = %#x, want %#x", sum, want)
	}
}

func TestStepAllocatesNothing(t *testing.T) {
	s := must(t, 1, 64, config())
	threats := []fixed.Vec2{vec(13, 12)}
	if n := testing.AllocsPerRun(200, func() { s.Step(threats) }); n != 0 {
		t.Fatalf("%v allocations", n)
	}
}

func BenchmarkStep(b *testing.B) {
	s, _ := flutter.New(1, 64, config())
	threats := []fixed.Vec2{vec(13, 12)}
	b.ReportAllocs()
	for b.Loop() {
		s.Step(threats)
	}
}
