package view

import (
	"errors"
	"hash/fnv"
	"image"
	"image/color"
	"math"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/krapht-foundation/goje/engine"
	"github.com/krapht-foundation/goje/engine/fixed"
)

func fine(n int) fixed.Fine { return fixed.FineFromInt(n) }

func vec(x, y int) fixed.FineVec2 { return fixed.FineVec2{X: fine(x), Y: fine(y)} }

func mustNew(tb testing.TB, cfg Config) *Camera {
	tb.Helper()
	c, err := New(cfg)
	if err != nil {
		tb.Fatal(err)
	}
	return c
}

func TestNewValidates(t *testing.T) {
	ok := Config{Width: 384, Height: 216}
	for _, test := range []struct {
		name string
		edit func(*Config)
		want error
	}{
		{"zero width", func(c *Config) { c.Width = 0 }, ErrViewport},
		{"negative height", func(c *Config) { c.Height = -1 }, ErrViewport},
		{"huge width", func(c *Config) { c.Width = MaxViewport + 1 }, ErrViewport},
		{"bounds beyond the limit", func(c *Config) { c.Bounds = image.Rect(0, 0, MaxCoord+1, 10) }, ErrBounds},
		{"bounds far negative", func(c *Config) { c.Bounds = image.Rect(-MaxCoord-1, 0, 10, 10) }, ErrBounds},
		{"zoom too small", func(c *Config) { c.Zoom = MinZoom - 1 }, ErrZoom},
		{"zoom negative", func(c *Config) { c.Zoom = -fixed.FineOne }, ErrZoom},
		{"zoom too large", func(c *Config) { c.Zoom = MaxZoom + 1 }, ErrZoom},
		{"smooth above one", func(c *Config) { c.Smooth = fixed.FineOne + 1 }, ErrSmooth},
		{"smooth negative", func(c *Config) { c.Smooth = -1 }, ErrSmooth},
		{"dead zone negative", func(c *Config) { c.DeadZone = image.Pt(-1, 0) }, ErrDeadZone},
		{"dead zone huge", func(c *Config) { c.DeadZone = image.Pt(0, MaxCoord+1) }, ErrDeadZone},
	} {
		cfg := ok
		test.edit(&cfg)
		if c, err := New(cfg); !errors.Is(err, test.want) || c != nil {
			t.Errorf("%s: New = %v, %v; want %v", test.name, c, err, test.want)
		}
	}
	if _, err := New(
		Config{
			Width:  MaxViewport,
			Height: 1,
			Zoom:   MaxZoom,
			Bounds: image.Rect(-MaxCoord, -MaxCoord, MaxCoord, MaxCoord),
		},
	); err != nil {
		t.Errorf("extreme valid config: %v", err)
	}
	c := mustNew(t, Config{Width: 100, Height: 50, Bounds: image.Rect(0, 0, 400, 300)})
	if c.Center != vec(200, 150) {
		t.Errorf("a bounded camera starts at %v, want the middle", c.Center)
	}
	if err := c.SetBounds(
		image.Rect(0, 0, MaxCoord+1, 1),
	); !errors.Is(err, ErrBounds) ||
		c.Center != vec(200, 150) {
		t.Errorf("a refused SetBounds changed the camera: %v, %v", err, c.Center)
	}
	if err := c.SetZoom(0); !errors.Is(err, ErrZoom) || c.Zoom() != fixed.FineOne {
		t.Errorf("a refused SetZoom changed the camera: %v, %v", err, c.Zoom())
	}
}

func TestFollowEasesAndClamps(t *testing.T) {
	c := mustNew(
		t,
		Config{
			Width:  100,
			Height: 60,
			Bounds: image.Rect(0, 0, 1000, 500),
			Smooth: fixed.FineFromRatio(1, 8),
		},
	)
	c.Snap(vec(0, 0))
	if c.Center != vec(50, 30) {
		t.Fatalf("Snap to a corner = %v, want the clamped %v", c.Center, vec(50, 30))
	}
	c.Follow(vec(450, 30))
	want := fine(50) + fine(400)/8
	if c.Center.X != want || c.Center.Y != fine(30) {
		t.Fatalf("first step to %v, want x %v", c.Center, want)
	}
	for range 400 {
		c.Follow(vec(450, 30))
	}
	if c.Center != vec(450, 30) {
		t.Errorf("settled at %v, want (450, 30)", c.Center)
	}
	// A target outside the world is clamped, so the ease settles at the edge and not past it.
	for range 400 {
		c.Follow(vec(5000, -4000))
	}
	if c.Center != vec(950, 30) {
		t.Errorf("settled at %v, want (950, 30)", c.Center)
	}
	// A world smaller than the view on an axis is centered on it.
	small := mustNew(t, Config{Width: 100, Height: 60, Bounds: image.Rect(0, 0, 40, 500)})
	small.Follow(vec(1000, 100))
	if small.Center.X != fine(20) || small.Center.Y != fine(100) {
		t.Errorf("small world: center %v", small.Center)
	}
	// Smooth 1 and the default put the camera on the target in one step.
	for _, s := range []fixed.Fine{0, fixed.FineOne} {
		one := mustNew(t, Config{Width: 10, Height: 10, Smooth: s})
		one.Follow(vec(7, -3))
		if one.Center != vec(7, -3) {
			t.Errorf("smooth %v: center %v", s, one.Center)
		}
	}
}

func TestFollowExtremeTargetsDoNotPanicOrWrap(t *testing.T) {
	extremes := []fixed.Fine{math.MinInt64, math.MaxInt64, 0, -1, 1}
	for _, bounded := range []bool{false, true} {
		cfg := Config{
			Width:    640,
			Height:   360,
			Smooth:   fixed.FineFromRatio(1, 8),
			DeadZone: image.Pt(5, 5),
		}
		if bounded {
			cfg.Bounds = image.Rect(-MaxCoord, -MaxCoord, MaxCoord, MaxCoord)
		}
		c := mustNew(t, cfg)
		for _, x := range extremes {
			for _, y := range extremes {
				c.Follow(fixed.FineVec2{X: x, Y: y})
				c.Follow(fixed.FineVec2{X: y, Y: x})
				c.Snap(fixed.FineVec2{X: x, Y: y})
				_, _ = c.Offset()
				_ = c.VisibleRect()
				_ = c.Engine()
				if bounded && (c.Center.X.Abs() > fine(MaxCoord) || c.Center.Y.Abs() > fine(MaxCoord)) {
					t.Fatalf("center %v left the bounds", c.Center)
				}
			}
		}
	}
}

func TestDeadZone(t *testing.T) {
	c := mustNew(t, Config{Width: 200, Height: 100, DeadZone: image.Pt(20, 10)})
	c.Snap(vec(100, 100))
	c.Follow(vec(115, 92)) // Inside the zone on both axes.
	if c.Center != vec(100, 100) {
		t.Errorf("a target inside the dead zone moved the camera to %v", c.Center)
	}
	c.Follow(vec(130, 92)) // Past the right edge: the target stays on the edge.
	if c.Center != vec(110, 100) {
		t.Errorf("center %v, want (110, 100)", c.Center)
	}
	c.Follow(vec(110, 60))
	if c.Center != vec(110, 70) {
		t.Errorf("center %v, want (110, 70)", c.Center)
	}
	// With a dead zone and smoothing the camera still ends with the target on the zone's edge.
	s := mustNew(
		t,
		Config{Width: 200, Height: 100, DeadZone: image.Pt(20, 10), Smooth: fixed.FineFromRatio(1, 4)},
	)
	for range 100 {
		s.Follow(vec(300, 0))
	}
	if d := (fine(300) - s.Center.X - fine(20)).Abs(); d > fixed.FineFromRatio(1, 1<<20) {
		t.Errorf("smoothed center %v is off the zone edge by %v", s.Center, d)
	}
}

func TestEngineCameraAgreesWithTheView(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	for range 2000 {
		zoom := fixed.FineFromRatio(int64(rng.IntN(15*64)+4), 64) // 1/16 to 16.
		c := mustNew(t, Config{Width: 1 + rng.IntN(500), Height: 1 + rng.IntN(300), Zoom: zoom})
		c.Snap(
			fixed.FineVec2{
				X: fixed.Fine(rng.Int64N(1<<40) - 1<<39),
				Y: fixed.Fine(rng.Int64N(1<<40) - 1<<39),
			},
		)
		ox, oy := c.Offset()
		cam := c.Engine()
		for _, p := range []image.Point{{0, 0}, {37, -12}, {-500, 900}} {
			x, y := cam.ToLogical(float64(p.X), float64(p.Y))
			sx, sy := c.ToScreen(vec(p.X, p.Y))
			if math.Abs(x-sx.Float64()) > 1e-6*(1+math.Abs(x)) ||
				math.Abs(y-sy.Float64()) > 1e-6*(1+math.Abs(y)) {
				t.Fatalf(
					"zoom %v: engine camera maps %v to (%v, %v), ToScreen to (%v, %v) offset (%d, %d)",
					c.Zoom(),
					p,
					x,
					y,
					sx.Float64(),
					sy.Float64(),
					ox,
					oy,
				)
			}
		}
		r := c.VisibleRect()
		for _, edge := range []struct {
			world  int
			screen float64
			x, low bool
		}{{r.Min.X, 0, true, true}, {r.Max.X, float64(c.width), true, false}, {r.Min.Y, 0, false, true}, {r.Max.Y, float64(c.height), false, false}} {
			var s float64
			if edge.x {
				s, _ = cam.ToLogical(float64(edge.world), 0)
			} else {
				_, s = cam.ToLogical(0, float64(edge.world))
			}
			const slack = 1e-6
			if edge.low && s > slack || !edge.low && s < edge.screen-slack {
				t.Fatalf(
					"zoom %v: rect %v leaves the view uncovered (edge %d at %v)",
					c.Zoom(),
					r,
					edge.world,
					s,
				)
			}
			// At most one pixel of the view's own size too large.
			if edge.low && s < -c.Zoom().Float64()-1e-6 ||
				!edge.low && s > edge.screen+c.Zoom().Float64()+1e-6 {
				t.Fatalf(
					"zoom %v: rect %v is larger than needed (edge %d at %v)",
					c.Zoom(),
					r,
					edge.world,
					s,
				)
			}
		}
	}
}

func TestToWorldInvertsToScreen(t *testing.T) {
	for _, zoom := range []fixed.Fine{fixed.FineOne, 2 * fixed.FineOne, fixed.FineFromRatio(1, 2), fixed.FineFromRatio(3, 2)} {
		c := mustNew(t, Config{Width: 384, Height: 216, Zoom: zoom})
		c.Snap(fixed.FineVec2{X: fixed.FineFromRatio(12345, 7), Y: fixed.FineFromRatio(-999, 3)})
		for _, p := range []image.Point{{0, 0}, {383, 215}, {100, 50}} {
			w := c.ToWorld(fine(p.X), fine(p.Y))
			x, y := c.ToScreen(w)
			if (x-fine(p.X)).Abs() > 4 || (y-fine(p.Y)).Abs() > 4 {
				t.Errorf(
					"zoom %v: pixel %v goes to the world %v and back to (%v, %v)",
					zoom,
					p,
					w,
					x.Float64(),
					y.Float64(),
				)
			}
		}
	}
	// At zoom 1 and a whole-pixel center the middle of the view is the center.
	c := mustNew(t, Config{Width: 100, Height: 50})
	c.Snap(vec(30, 40))
	if w := c.ToWorld(fine(50), fine(25)); w != vec(30, 40) {
		t.Errorf("middle of the view is %v, want the center", w)
	}
}

func TestPixels(t *testing.T) {
	for _, test := range []struct {
		in   float64
		want fixed.Fine
	}{
		{0, 0},
		{1, fine(1)},
		{-2.5, fixed.FineFromRatio(-5, 2)},
		{0.03, fixed.FineFromRatio(1, 16) * 0},
		{0.04, fixed.FineFromRatio(1, 16)},
		{math.NaN(), 0},
		{math.Inf(1), fine(MaxCoord)},
		{math.Inf(-1), fine(-MaxCoord)},
		{1e300, fine(MaxCoord)},
	} {
		if got := Pixels(test.in); got != test.want {
			t.Errorf("Pixels(%v) = %v, want %v", test.in, got, test.want)
		}
	}
}

func TestGridVisibleMatchesABruteForce(t *testing.T) {
	g := Grid{Cols: 23, Rows: 17, Size: 16}
	c := mustNew(t, Config{Width: 120, Height: 70})
	rng := rand.New(rand.NewPCG(3, 4))
	for range 3000 {
		c.Snap(
			fixed.FineVec2{
				X: fixed.Fine(rng.Int64N(int64(fine(500)))) - fine(80),
				Y: fixed.Fine(rng.Int64N(int64(fine(400)))) - fine(80),
			},
		)
		margin := rng.IntN(40) - 5
		got := g.Visible(c, margin)
		view := c.VisibleRect().Inset(-max(margin, 0))
		var want image.Rectangle
		first := true
		for y := range g.Rows {
			for x := range g.Cols {
				cell := image.Rect(x*g.Size, y*g.Size, (x+1)*g.Size, (y+1)*g.Size)
				if cell.Overlaps(view) {
					if first {
						want, first = image.Rect(x, y, x+1, y+1), false
					} else {
						want = want.Union(image.Rect(x, y, x+1, y+1))
					}
				}
			}
		}
		if got != want && (!got.Empty() || !want.Empty()) {
			t.Fatalf("center %v margin %d: Visible = %v, brute force = %v", c.Center, margin, got, want)
		}
	}
	for _, bad := range []Grid{{}, {Cols: 3, Rows: 3}, {Cols: 0, Rows: 3, Size: 4}, {Cols: 3, Rows: -1, Size: 4}} {
		if r := bad.Visible(c, 8); !r.Empty() {
			t.Errorf("grid %+v: Visible = %v, want empty", bad, r)
		}
	}
	if r := g.Visible(c, 1<<62); r != image.Rect(0, 0, g.Cols, g.Rows) {
		t.Errorf("a huge margin gives %v", r)
	}
}

type record struct {
	engine.CanvasDefaults
	images []image.Rectangle
	dst    [][4]float32
}

func (r *record) Clear(color.NRGBA)                         {}
func (r *record) Rect(_, _, _, _ float32, _ color.NRGBA)    {}
func (r *record) Line(_, _, _, _, _ float32, _ color.NRGBA) {}
func (r *record) ImageTinted(image.Rectangle, float32, float32, float32, float32, color.NRGBA) {
}

func (r *record) Image(src image.Rectangle, x, y, w, h float32) {
	r.images = append(r.images, src)
	r.dst = append(r.dst, [4]float32{x, y, w, h})
}

func TestGridDrawLayersInOrderAndClamped(t *testing.T) {
	g := Grid{Cols: 4, Rows: 3, Size: 10}
	ground := func(x, y int) (image.Rectangle, bool) { return image.Rect(0, 0, 10, 10), true }
	overlay := func(x, y int) (image.Rectangle, bool) { return image.Rect(10, 0, 20, 10), x == y }
	var r record
	g.Draw(&r, image.Rect(-5, -5, 99, 99), ground, overlay)
	if len(r.images) != 12+3 {
		t.Fatalf("drew %d images, want 15", len(r.images))
	}
	for i, d := range r.dst[:12] {
		if want := [4]float32{
			float32(i % 4 * 10),
			float32(i / 4 * 10),
			10,
			10,
		}; d != want ||
			r.images[i] != image.Rect(0, 0, 10, 10) {
			t.Fatalf("ground image %d is %v at %v, want %v", i, r.images[i], d, want)
		}
	}
	for i, d := range r.dst[12:] {
		if want := [4]float32{
			float32(i * 10),
			float32(i * 10),
			10,
			10,
		}; d != want ||
			r.images[12+i] != image.Rect(10, 0, 20, 10) {
			t.Fatalf("overlay image %d at %v, want %v", i, d, want)
		}
	}
	r = record{}
	g.Draw(&r, image.Rect(1, 1, 3, 2), ground)
	if len(r.images) != 2 {
		t.Errorf("a sub-range drew %d images, want 2", len(r.images))
	}
	for _, bad := range []Grid{{}, {Cols: 4, Rows: 3}, {Cols: -4, Rows: 3, Size: 10}} {
		r = record{}
		bad.Draw(&r, image.Rect(0, 0, 4, 3), ground)
		if len(r.images) != 0 {
			t.Errorf("grid %+v drew %d images", bad, len(r.images))
		}
	}
	r = record{}
	g.Draw(&r, image.Rect(0, 0, 4, 3))
	g.Draw(&r, image.Rectangle{}, ground)
	if len(r.images) != 0 {
		t.Errorf("no layers or an empty range drew %d images", len(r.images))
	}
}

func TestCellAt(t *testing.T) {
	g := Grid{Cols: 4, Rows: 3, Size: 16}
	for _, test := range []struct {
		p    fixed.FineVec2
		x, y int
		ok   bool
	}{
		{vec(0, 0), 0, 0, true},
		{fixed.FineVec2{X: fine(16) - 1, Y: fine(47)}, 0, 2, true},
		{vec(16, 16), 1, 1, true},
		{vec(63, 47), 3, 2, true},
		{vec(64, 0), 4, 0, false},
		{fixed.FineVec2{X: -1, Y: 0}, -1, 0, false},
		{vec(-16, -17), -1, -2, false},
	} {
		x, y, ok := g.CellAt(test.p)
		if x != test.x || y != test.y || ok != test.ok {
			t.Errorf(
				"CellAt(%v) = %d, %d, %v; want %d, %d, %v",
				test.p,
				x,
				y,
				ok,
				test.x,
				test.y,
				test.ok,
			)
		}
	}
	if _, _, ok := (Grid{}).CellAt(vec(0, 0)); ok {
		t.Error("an empty grid holds a cell")
	}
	x, y, ok := g.CellAt(fixed.FineVec2{X: math.MaxInt64, Y: math.MinInt64})
	if ok {
		t.Errorf("saturated point is in cell %d, %d", x, y)
	}
}

func TestOrderIsStableBackToFront(t *testing.T) {
	var o Order
	o.Add(40, 1, 0)
	o.Add(10, 2, 1)
	o.Add(40, 3, 2)
	o.Add(25, 4, 3)
	o.Sort()
	want := []int{2, 4, 1, 3}
	for i, it := range o.Items() {
		if it.Kind != want[i] {
			t.Fatalf("position %d is kind %d, want %d", i, it.Kind, want[i])
		}
	}
	if o.Len() != 4 {
		t.Errorf("Len = %d", o.Len())
	}
	o.Reset()
	if o.Len() != 0 || len(o.Items()) != 0 {
		t.Fatal("Reset kept items")
	}
	// Extreme keys compare without the wraparound of a subtraction.
	o.Add(math.MaxInt, 1, 0)
	o.Add(math.MinInt, 2, 0)
	o.Add(0, 3, 0)
	o.Sort()
	if k := o.Items(); k[0].Kind != 2 || k[1].Kind != 3 || k[2].Kind != 1 {
		t.Errorf("extreme keys sorted as %v", k)
	}
}

func TestOrderMatchesAStableReference(t *testing.T) {
	rng := rand.New(rand.NewPCG(5, 6))
	var o Order
	for range 200 {
		o.Reset()
		n := rng.IntN(300)
		for i := range n {
			o.Add(rng.IntN(12)-4, rng.IntN(3), i)
		}
		want := slices.Clone(o.Items())
		slices.SortStableFunc(want, func(a, b Item) int { return a.Key - b.Key })
		o.Sort()
		if !slices.Equal(o.Items(), want) {
			t.Fatalf("n=%d: order differs from the reference", n)
		}
	}
}

// TestGoldenCameraSweep pins the center and the draw offset of a follow sweep, so that a
// change to the arithmetic cannot pass unseen. The hash is the same on every target.
func TestGoldenCameraSweep(t *testing.T) {
	c := mustNew(t, Config{
		Width: 384, Height: 216, Bounds: image.Rect(0, 0, 48*16, 36*16),
		Smooth: fixed.FineFromRatio(1, 8), DeadZone: image.Pt(24, 12), Zoom: fixed.FineFromRatio(3, 2),
	})
	rng := rand.New(rand.NewPCG(7, 8))
	h := fnv.New64a()
	put := func(v int64) {
		var b [8]byte
		for i := range b {
			b[i] = byte(v >> (8 * i))
		}
		h.Write(b[:])
	}
	target := vec(100, 100)
	for i := range 4000 {
		if i%250 == 0 {
			target = vec(rng.IntN(900)-60, rng.IntN(700)-60)
		}
		c.Follow(target)
		ox, oy := c.Offset()
		r := c.VisibleRect()
		for _, v := range []int64{int64(c.Center.X), int64(c.Center.Y), int64(ox), int64(oy), int64(r.Min.X), int64(r.Max.Y)} {
			put(v)
		}
	}
	if got, want := h.Sum64(), uint64(0x23d6bef9f1af79af); got != want {
		t.Fatalf("hash = %#x, want %#x", got, want)
	}
}

func TestHotPathsAllocateNothing(t *testing.T) {
	g := Grid{Cols: 48, Rows: 36, Size: 16}
	c := mustNew(
		t,
		Config{
			Width:  384,
			Height: 216,
			Bounds: image.Rect(0, 0, 768, 576),
			Smooth: fixed.FineFromRatio(1, 8),
		},
	)
	var o Order
	for i := range 64 {
		o.Add(i, 0, i)
	}
	var rec record
	rec.images = make([]image.Rectangle, 0, 4096)
	rec.dst = make([][4]float32, 0, 4096)
	tile := func(x, y int) (image.Rectangle, bool) { return image.Rect(0, 0, 16, 16), true }
	tile2 := func(x, y int) (image.Rectangle, bool) { return image.Rect(16, 0, 32, 16), true }
	n := testing.AllocsPerRun(20, func() {
		c.Follow(vec(300, 200))
		_ = c.Engine()
		cells := g.Visible(c, 16)
		rec.images, rec.dst = rec.images[:0], rec.dst[:0]
		g.Draw(&rec, cells, tile, tile2)
		_, _, _ = g.CellAt(c.ToWorld(Pixels(10.3), Pixels(4)))
		o.Reset()
		for i := range 64 {
			o.Add(64-i, 0, i)
		}
		o.Sort()
	})
	if n != 0 {
		t.Errorf("allocations = %v, want 0", n)
	}
}

func BenchmarkFollow(b *testing.B) {
	c, _ := New(
		Config{
			Width:    384,
			Height:   216,
			Bounds:   image.Rect(0, 0, 768, 576),
			Smooth:   fixed.FineFromRatio(1, 8),
			DeadZone: image.Pt(8, 8),
		},
	)
	b.ReportAllocs()
	for i := 0; b.Loop(); i++ {
		c.Follow(vec(i&511, i&255))
	}
}

func BenchmarkVisibleCells(b *testing.B) {
	g := Grid{Cols: 48, Rows: 36, Size: 16}
	c, _ := New(Config{Width: 384, Height: 216, Bounds: image.Rect(0, 0, 768, 576)})
	b.ReportAllocs()
	var n int
	for b.Loop() {
		n += g.Visible(c, 16).Dx()
	}
	_ = n
}

// nullCanvas counts calls and does no work, so the benchmark measures the loop.
type nullCanvas struct {
	engine.CanvasDefaults
	n int
}

func (c *nullCanvas) Clear(color.NRGBA)                         {}
func (c *nullCanvas) Rect(_, _, _, _ float32, _ color.NRGBA)    {}
func (c *nullCanvas) Line(_, _, _, _, _ float32, _ color.NRGBA) {}
func (c *nullCanvas) ImageTinted(image.Rectangle, float32, float32, float32, float32, color.NRGBA) {
}
func (c *nullCanvas) Image(image.Rectangle, float32, float32, float32, float32) { c.n++ }

// BenchmarkDrawGrid draws two layers of the 25 by 15 cells that a 384 by 216 view shows.
func BenchmarkDrawGrid(b *testing.B) {
	g := Grid{Cols: 48, Rows: 36, Size: 16}
	c, _ := New(Config{Width: 384, Height: 216, Bounds: image.Rect(0, 0, 768, 576)})
	tile := func(x, y int) (image.Rectangle, bool) { return image.Rect(x&15*16, 0, x&15*16+16, 16), true }
	tile2 := func(x, y int) (image.Rectangle, bool) { return image.Rect(0, 16, 16, 32), x&1 == 0 }
	var cv nullCanvas
	b.ReportAllocs()
	for b.Loop() {
		g.Draw(&cv, g.Visible(c, 0), tile, tile2)
	}
}

func BenchmarkOrderSort256(b *testing.B) {
	var o Order
	b.ReportAllocs()
	for b.Loop() {
		o.Reset()
		for i := range 256 {
			o.Add(i*37%101, 0, i)
		}
		o.Sort()
	}
}
