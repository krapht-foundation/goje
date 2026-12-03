package collide_test

import (
	"errors"
	"math"
	"math/rand/v2"
	"testing"

	"github.com/krapht-foundation/goje/engine/collide"
	"github.com/krapht-foundation/goje/engine/fixed"
)

func tilesRect(x0, y0, x1, y1 int) fixed.Rect {
	return fixed.Rect{
		Min: fixed.Vec2{X: fixed.FromInt(x0), Y: fixed.FromInt(y0)},
		Max: fixed.Vec2{X: fixed.FromInt(x1), Y: fixed.FromInt(y1)},
	}
}

// at is a one-unit footprint whose lower corner is at (x, y) units.
func at(x, y fixed.Num) fixed.Rect {
	return fixed.Rect{Min: fixed.Vec2{X: x, Y: y}, Max: fixed.Vec2{X: x + 1, Y: y + 1}}
}

func pixelsOf(h fixed.Fine) float64 { return float64(h) / (1 << fixed.FineFrac) }

func TestRampHeightsRiseInTheNamedDirection(t *testing.T) {
	t.Parallel()

	// A ramp over a 4 by 4 tile area, 0 to 32 pixels, so 8 pixels per tile along its axis.
	foot := tilesRect(2, 2, 6, 6)
	tests := map[collide.SurfaceKind]struct{ low, high fixed.Rect }{
		collide.RampPosX: {at(foot.Min.X, 600), at(foot.Max.X-1, 600)},
		collide.RampNegX: {at(foot.Max.X-1, 600), at(foot.Min.X, 600)},
		collide.RampPosY: {at(600, foot.Min.Y), at(600, foot.Max.Y-1)},
		collide.RampNegY: {at(600, foot.Max.Y-1), at(600, foot.Min.Y)},
	}
	for kind, test := range tests {
		s := collide.Surface{ID: 1, Footprint: foot, Kind: kind, Low: 0, High: 32}
		// A one-unit footprint at the low edge is at 1/1024 of the rise, and at the high edge it is
		// the whole rise, since the footprint's high edge is what counts.
		low, high := pixelsOf(
			s.HeightUnder(clampTo(test.low, foot)),
		), pixelsOf(
			s.HeightUnder(clampTo(test.high, foot)),
		)
		if math.Abs(low-32.0/1024) > 1e-9 || math.Abs(high-32) > 1e-9 {
			t.Errorf("kind %d: heights %.6f and %.6f, want 0.03125 and 32", kind, low, high)
		}
	}
	// The middle of a ramp along X: a footprint ending at the middle is at half the rise.
	s := collide.Surface{ID: 1, Footprint: foot, Kind: collide.RampPosX, Low: 10, High: 42}
	mid := fixed.Rect{
		Min: fixed.Vec2{X: foot.Min.X + 100, Y: foot.Min.Y},
		Max: fixed.Vec2{X: foot.Min.X + 512, Y: foot.Min.Y + 8},
	}
	if h := pixelsOf(s.HeightUnder(mid)); math.Abs(h-26) > 1e-9 {
		t.Errorf("middle height %.6f, want 26", h)
	}
	flat := collide.Surface{ID: 2, Footprint: foot, Low: 7, High: 7}
	if h := flat.HeightUnder(mid); h != fixed.FineFromInt(7) {
		t.Errorf("flat height %d, want 7 pixels", h)
	}
}

// clampTo moves a footprint to lie inside a bounding rectangle along each axis.
func clampTo(r, bound fixed.Rect) fixed.Rect {
	dx, dy := fixed.Num(0), fixed.Num(0)
	if r.Min.X < bound.Min.X {
		dx = bound.Min.X - r.Min.X
	}
	if r.Max.X > bound.Max.X {
		dx = bound.Max.X - r.Max.X
	}
	if r.Min.Y < bound.Min.Y {
		dy = bound.Min.Y - r.Min.Y
	}
	if r.Max.Y > bound.Max.Y {
		dy = bound.Max.Y - r.Max.Y
	}
	return r.Translate(fixed.Vec2{X: dx, Y: dy})
}

func TestRampHeightMatchesAFloatingPointReference(t *testing.T) {
	t.Parallel()

	rng := rand.New(rand.NewPCG(3, 4))
	kinds := []collide.SurfaceKind{
		collide.RampPosX,
		collide.RampNegX,
		collide.RampPosY,
		collide.RampNegY,
	}
	for range 5000 {
		x0, y0 := rng.IntN(20), rng.IntN(20)
		foot := tilesRect(x0, y0, x0+1+rng.IntN(20), y0+1+rng.IntN(20))
		low := int32(rng.IntN(1000))
		s := collide.Surface{
			ID:        1,
			Footprint: foot,
			Kind:      kinds[rng.IntN(4)],
			Low:       low,
			High:      low + 1 + int32(rng.IntN(2000)),
		}
		w, h := foot.Size().X, foot.Size().Y
		rect := fixed.Rect{
			Min: fixed.Vec2{
				X: foot.Min.X + fixed.Num(rng.IntN(int(w))),
				Y: foot.Min.Y + fixed.Num(rng.IntN(int(h))),
			},
		}
		rect.Max = fixed.Vec2{
			X: rect.Min.X + 1 + fixed.Num(rng.IntN(300)),
			Y: rect.Min.Y + 1 + fixed.Num(rng.IntN(300)),
		}
		var along, length float64
		switch s.Kind {
		case collide.RampPosX:
			along, length = float64(min(rect.Max.X, foot.Max.X)-foot.Min.X), float64(w)
		case collide.RampNegX:
			along, length = float64(foot.Max.X-rect.Min.X), float64(w)
		case collide.RampPosY:
			along, length = float64(min(rect.Max.Y, foot.Max.Y)-foot.Min.Y), float64(h)
		default:
			along, length = float64(foot.Max.Y-rect.Min.Y), float64(h)
		}
		want := float64(s.Low) + float64(s.High-s.Low)*along/length
		if got := pixelsOf(s.HeightUnder(rect)); math.Abs(got-want) > 1e-6 {
			t.Fatalf("%+v under %v: height %.9f, want %.9f", s, rect, got, want)
		}
	}
}

func TestSlopeIsTheRiseOverTheRunInPixels(t *testing.T) {
	t.Parallel()

	// 32 pixels over one tile of 32 pixels is a slope of 1, and over four tiles it is 1/4.
	one := collide.Surface{
		ID:        1,
		Footprint: tilesRect(0, 0, 1, 1),
		Kind:      collide.RampPosX,
		Low:       0,
		High:      32,
	}
	four := collide.Surface{
		ID:        1,
		Footprint: tilesRect(0, 0, 4, 1),
		Kind:      collide.RampNegY,
		Low:       0,
		High:      32,
	}
	if one.Slope(32) != fixed.FineOne {
		t.Errorf("slope %d, want exactly 1", one.Slope(32))
	}
	if got := pixelsOf(four.Slope(32)); got != 32.0/32 {
		// Along Y the length is one tile, so the slope is 1, which shows that the axis is the ramp's
		// own.
		t.Errorf("slope along Y %.6f, want 1", got)
	}
	wide := collide.Surface{
		ID:        1,
		Footprint: tilesRect(0, 0, 4, 1),
		Kind:      collide.RampPosX,
		Low:       0,
		High:      32,
	}
	if got := pixelsOf(wide.Slope(32)); got != 0.25 {
		t.Errorf("slope over four tiles %.6f, want 0.25", got)
	}
	if dx, dy := wide.Downhill(); dx != -1 || dy != 0 {
		t.Errorf("a ramp rising along +X runs downhill along -X, got %d, %d", dx, dy)
	}
}

func TestGroundSupportPicksTheHighestSurfaceAtOrBelowTheLimit(t *testing.T) {
	t.Parallel()

	ground, err := collide.NewGround(10, 10, []collide.Surface{
		{ID: 3, Footprint: tilesRect(0, 0, 4, 4), Low: 20, High: 20},
		{ID: 1, Footprint: tilesRect(0, 0, 10, 10), Low: 0, High: 0},
		{ID: 2, Footprint: tilesRect(2, 2, 6, 6), Low: 8, High: 8, OneWay: true},
		{ID: 4, Footprint: tilesRect(0, 0, 4, 4), Low: 20, High: 20},
	})
	if err != nil {
		t.Fatal(err)
	}
	in := tilesRect(3, 3, 4, 4) // Under surfaces 1, 2, 3, and 4.
	for name, test := range map[string]struct {
		atMost  fixed.Fine
		skip    bool
		want    uint64
		wantOK  bool
		wantTop fixed.Fine
	}{
		"above everything: the lowest ID of the two highest": {fixed.FineFromInt(100), false, 3, true, fixed.FineFromInt(20)},
		"between the ledge and the deck":                     {fixed.FineFromInt(19), false, 2, true, fixed.FineFromInt(8)},
		"skipping one-way surfaces":                          {fixed.FineFromInt(19), true, 1, true, 0},
		"exactly at a surface":                               {fixed.FineFromInt(8), false, 2, true, fixed.FineFromInt(8)},
		"below the floor":                                    {-1, false, 0, false, 0},
	} {
		got, ok := ground.Support(in, test.atMost, test.skip)
		if ok != test.wantOK || got.ID != test.want || (ok && got.Height != test.wantTop) {
			t.Errorf("%s: got %+v, %t, want %d, %t", name, got, ok, test.want, test.wantOK)
		}
	}
	if _, ok := ground.Support(tilesRect(8, 8, 9, 9), fixed.FineFromInt(100), false); !ok {
		t.Error("the floor reaches the far corner")
	}
	var nilGround *collide.Ground
	if _, ok := nilGround.Support(in, fixed.FineFromInt(100), false); ok {
		t.Error("a nil ground has no support")
	}
}

func TestGroundReportsASpanningSurfaceOnce(t *testing.T) {
	t.Parallel()

	// A surface across many tiles is found once, so the count of supports a lookup sees is
	// the count of surfaces, not of tiles. Equal heights make the lowest ID win, so ten
	// overlapping surfaces test that each is considered, by giving the last one the top.
	surfaces := make([]collide.Surface, 0, 10)
	for i := range 10 {
		surfaces = append(
			surfaces,
			collide.Surface{
				ID:        uint64(i + 1),
				Footprint: tilesRect(0, 0, 20, 20),
				Low:       int32(i),
				High:      int32(i),
			},
		)
	}
	ground, err := collide.NewGround(20, 20, surfaces)
	if err != nil {
		t.Fatal(err)
	}
	got, ok := ground.Support(tilesRect(1, 1, 18, 18), fixed.FineFromInt(100), false)
	if !ok || got.ID != 10 {
		t.Errorf("Support = %+v, %t, want surface 10", got, ok)
	}
}

func TestNewGroundRefusesMalformedSurfaces(t *testing.T) {
	t.Parallel()

	good := collide.Surface{ID: 1, Footprint: tilesRect(0, 0, 2, 2), Low: 3, High: 3}
	for name, surfaces := range map[string][]collide.Surface{
		"zero ID":           {{Footprint: tilesRect(0, 0, 1, 1)}},
		"empty":             {{ID: 1}},
		"outside":           {{ID: 1, Footprint: tilesRect(4, 4, 6, 6)}},
		"flat with a rise":  {{ID: 1, Footprint: tilesRect(0, 0, 1, 1), Low: 1, High: 2}},
		"ramp without rise": {{ID: 1, Footprint: tilesRect(0, 0, 1, 1), Kind: collide.RampPosX, Low: 2, High: 2}},
		"negative height":   {{ID: 1, Footprint: tilesRect(0, 0, 1, 1), Low: -1, High: -1}},
		"too high":          {{ID: 1, Footprint: tilesRect(0, 0, 1, 1), Low: 40000, High: 40000}},
		"unknown kind":      {{ID: 1, Footprint: tilesRect(0, 0, 1, 1), Kind: 9}},
		"duplicate ID":      {good, good},
	} {
		if _, err := collide.NewGround(4, 4, surfaces); !errors.Is(err, collide.ErrInvalid) {
			t.Errorf("%s: err = %v, want ErrInvalid", name, err)
		}
	}
	ground, err := collide.NewGround(4, 4, []collide.Surface{good})
	if err != nil {
		t.Fatal(err)
	}
	if s, ok := ground.Surface(1); !ok || s != good {
		t.Errorf("Surface(1) = %+v, %t", s, ok)
	}
	if _, ok := ground.Surface(2); ok {
		t.Error("Surface(2) found a surface that does not exist")
	}
}

func TestGroundSupportMatchesABruteForceOnRandomLayouts(t *testing.T) {
	t.Parallel()

	rng := rand.New(rand.NewPCG(11, 12))
	kinds := []collide.SurfaceKind{
		collide.Flat,
		collide.RampPosX,
		collide.RampNegX,
		collide.RampPosY,
		collide.RampNegY,
	}
	for range 200 {
		surfaces := make([]collide.Surface, 0, 40)
		for i := range 40 {
			x0, y0 := rng.IntN(20), rng.IntN(20)
			s := collide.Surface{
				ID: uint64(i + 1), Footprint: tilesRect(x0, y0, x0+1+rng.IntN(10), y0+1+rng.IntN(10)),
				Kind: kinds[rng.IntN(len(kinds))], Low: int32(rng.IntN(200)), OneWay: rng.IntN(4) == 0,
			}
			s.High = s.Low
			if s.Kind != collide.Flat {
				s.High += 1 + int32(rng.IntN(100))
			}
			surfaces = append(surfaces, s)
		}
		ground, err := collide.NewGround(32, 32, surfaces)
		if err != nil {
			t.Fatal(err)
		}
		for range 50 {
			x, y := fixed.Num(rng.IntN(30*256)), fixed.Num(rng.IntN(30*256))
			rect := fixed.Rect{
				Min: fixed.Vec2{X: x, Y: y},
				Max: fixed.Vec2{X: x + 1 + fixed.Num(rng.IntN(600)), Y: y + 1 + fixed.Num(rng.IntN(600))},
			}
			atMost, skip := fixed.FineFromInt(rng.IntN(300)), rng.IntN(2) == 0
			var want collide.Support
			var wantOK bool
			for _, s := range surfaces { // In ascending ID order, so the first of equal heights wins.
				if !s.Footprint.Overlaps(rect) || (s.OneWay && skip) {
					continue
				}
				if h := s.HeightUnder(rect); h <= atMost && (!wantOK || h > want.Height) {
					want, wantOK = collide.Support{ID: s.ID, Height: h, OneWay: s.OneWay}, true
				}
			}
			if got, ok := ground.Support(rect, atMost, skip); ok != wantOK || got != want {
				t.Fatalf(
					"Support(%v, %d, %t) = %+v, %t, want %+v, %t",
					rect,
					atMost,
					skip,
					got,
					ok,
					want,
					wantOK,
				)
			}
		}
	}
}
