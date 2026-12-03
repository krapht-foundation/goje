package collide_test

import (
	"errors"
	"math"
	"math/rand/v2"
	"testing"

	"github.com/krapht-foundation/goje/engine/collide"
	"github.com/krapht-foundation/goje/engine/fixed"
)

func circle(id uint64, cx, cy, diameter fixed.Num) collide.Shape {
	return collide.Shape{
		ID:        id,
		Footprint: units(cx-diameter/2, cy-diameter/2, cx-diameter/2+diameter, cy-diameter/2+diameter),
		Vertical:  collide.Interval{Bottom: 0, Top: 32},
		Kind:      collide.Circle,
	}
}

func hitIDs(hits []collide.Hit) []uint64 {
	ids := make([]uint64, len(hits))
	for i, h := range hits {
		ids[i] = h.ID
	}
	return ids
}

func TestQueryUsesTheOutlineNotTheBoundingBox(t *testing.T) {
	t.Parallel()

	// A circle of radius 5 units centered at (100, 100). A box whose corner is at
	// (103, 104) is exactly 5 away, a 3-4-5 triangle, so it only touches.
	world := mustWorld(t, 2, 2, []collide.Shape{
		solid(1, units(103, 104, 120, 120)),
		solid(2, units(103, 103, 120, 120)),
	}, nil)
	hits, err := world.Query(nil, nil, circle(9, 100, 100, 10))
	if err != nil {
		t.Fatal(err)
	}
	if got := hitIDs(hits); len(got) != 1 || got[0] != 2 {
		t.Errorf("hits = %v, want only solid 2: solid 1 touches the circle", got)
	}
}

func TestCapsuleCoversItsEndsAndItsMiddle(t *testing.T) {
	t.Parallel()

	// A vertical capsule 10 wide and 40 tall: a segment from (105, 55) to (105, 85)
	// with radius 5, so it spans y in [50, 90).
	capsule := collide.Shape{
		ID:        5,
		Footprint: units(100, 50, 110, 90),
		Vertical:  collide.Interval{Bottom: 0, Top: 32},
		Kind:      collide.Capsule,
	}
	world := mustWorld(t, 2, 2, []collide.Shape{capsule}, nil)
	tests := map[string]struct {
		q    collide.Shape
		want bool
	}{
		"middle, beside the segment": {solid(9, units(109, 70, 130, 72)), true},
		"flush against the middle":   {solid(9, units(110, 70, 130, 72)), false},
		"inside the end cap":         {circle(9, 105, 53, 4), true},
		"outside the end cap corner": {solid(9, units(108, 50, 130, 51)), false},
	}
	for name, test := range tests {
		hits, err := world.Query(nil, nil, test.q)
		if err != nil {
			t.Fatal(err)
		}
		if got := len(hits) == 1; got != test.want {
			t.Errorf("%s: overlap = %t, want %t", name, got, test.want)
		}
	}
}

func TestMalformedShapesAreRefused(t *testing.T) {
	t.Parallel()

	notSquare := circle(1, 100, 100, 10)
	notSquare.Footprint.Max.X += 3
	squareCapsule := notSquare
	squareCapsule.Footprint.Max.X -= 3
	squareCapsule.Kind = collide.Capsule
	unknown := solid(1, units(0, 0, 10, 10))
	unknown.Kind = 9
	for name, s := range map[string]collide.Shape{"non-square circle": notSquare, "square capsule": squareCapsule, "unknown kind": unknown} {
		if _, err := collide.New(2, 2, []collide.Shape{s}, nil); !errors.Is(err, collide.ErrInvalid) {
			t.Errorf("%s in New: err = %v, want ErrInvalid", name, err)
		}
		bodies, _ := collide.NewBodies(2, 2)
		if err := bodies.Set(s); !errors.Is(err, collide.ErrInvalid) {
			t.Errorf("%s in Set: err = %v, want ErrInvalid", name, err)
		}
		world := mustWorld(t, 2, 2, nil, nil)
		if _, err := world.Query(nil, nil, s); !errors.Is(err, collide.ErrInvalid) {
			t.Errorf("%s in Query: err = %v, want ErrInvalid", name, err)
		}
	}
}

func TestLayersAndMasksDecideWhatInteracts(t *testing.T) {
	t.Parallel()

	const team1, team2 = 2, 4
	// The solid is on the default layer, and the bodies are on team layers.
	world := mustWorld(t, 2, 2, []collide.Shape{solid(1, units(300, 0, 320, 512))}, nil)
	bodies, _ := collide.NewBodies(2, 2)
	for id, layer := range map[uint64]uint32{10: team1, 11: team2} {
		b := body(units(150, 100, 170, 120))
		b.ID, b.Layer = id, layer
		b.Footprint = b.Footprint.Translate(fixed.Vec2{Y: fixed.Num(id-10) * 100})
		if err := bodies.Set(b); err != nil {
			t.Fatal(err)
		}
	}
	// A bolt of team 1 passes its own team and meets the other team and the wall.
	bolt := body(units(100, 100, 110, 110))
	bolt.ID, bolt.Layer, bolt.Mask = 50, team1, ^uint32(team1)
	if r, err := world.MoveAmong(bodies, bolt, 100, 0); err != nil || r.X.Blocked {
		t.Errorf("a bolt should pass its own team: %+v, %v", r, err)
	}
	// Both bodies lie on their own row; line the bolt up with team 2.
	bolt.Footprint = bolt.Footprint.Translate(fixed.Vec2{Y: 100})
	r, err := world.MoveAmong(bodies, bolt, 100, 0)
	if err != nil || r.X.Body != 11 {
		t.Errorf("a bolt should stop at the other team's body 11: %+v, %v", r, err)
	}
	// A shape that masks out the wall layer walks through the wall.
	ghost := body(units(250, 10, 260, 20))
	ghost.Mask = team1 | team2
	if r, err := world.Move(ghost, 100, 0); err != nil || r.X.Blocked {
		t.Errorf("a shape masking out the wall should pass: %+v, %v", r, err)
	}
	// The mask works in both directions: the wall refuses a shape on a layer its
	// mask leaves out, even when the shape would accept the wall.
	masked := mustWorld(t, 2, 2, []collide.Shape{func() collide.Shape {
		s := solid(1, units(300, 0, 320, 512))
		s.Mask = team1
		return s
	}()}, nil)
	other := body(units(250, 10, 260, 20))
	other.Layer = team2
	if r, err := masked.Move(other, 100, 0); err != nil || r.X.Blocked {
		t.Errorf("a wall that only collides with team 1 should not stop team 2: %+v, %v", r, err)
	}
	if r, _ := world.Move(body(units(250, 10, 260, 20)), 100, 0); !r.X.Blocked {
		t.Error("default shapes should still collide")
	}
	// A query respects layers too.
	hits, _ := world.Query(nil, bodies, collide.Shape{
		Footprint: units(0, 0, 512, 512), Vertical: ground, Mask: team2,
	})
	if got := hitIDs(hits); len(got) != 1 || got[0] != 11 {
		t.Errorf("a team 2 query hits %v, want only body 11", got)
	}
}

func TestRaycastAgainstBoxes(t *testing.T) {
	t.Parallel()

	world := mustWorld(t, 4, 2, []collide.Shape{solid(7, units(100, 0, 150, 200))}, nil)
	ray := func(ox, oy, dx, dy fixed.Num) (collide.Hit, bool) {
		hit, ok, err := world.Raycast(nil, collide.Ray{
			Origin: fixed.Vec2{X: ox, Y: oy}, Delta: fixed.Vec2{X: dx, Y: dy}, Vertical: ground,
		})
		if err != nil {
			t.Fatal(err)
		}
		return hit, ok
	}

	hit, ok := ray(0, 100, 200, 0)
	want := collide.Hit{ID: 7, Fraction: collide.FractionOne / 2, Normal: fixed.Vec2{X: -fixed.One}}
	if !ok || hit != want {
		t.Errorf("head-on ray = %+v, %t, want %+v", hit, ok, want)
	}
	if _, ok := ray(0, 100, 100, 0); ok {
		t.Error("a ray that ends exactly on the face must not hit")
	}
	if _, ok := ray(0, 0, 200, 0); ok {
		t.Error("a ray along the edge of a box must not hit")
	}
	if hit, ok := ray(
		200,
		100,
		-200,
		0,
	); !ok || hit.Normal != (fixed.Vec2{X: fixed.One}) ||
		hit.Fraction != collide.FractionOne/4 {
		t.Errorf("ray from the right = %+v, %t, want fraction 1/4 and normal +X", hit, ok)
	}
	if hit, ok := ray(125, 100, 200, 0); !ok || hit.Fraction != 0 || hit.Normal != (fixed.Vec2{}) {
		t.Errorf("a ray that starts inside = %+v, %t, want fraction 0 and a zero normal", hit, ok)
	}
	if hit, ok := ray(100, 100, -50, 0); ok {
		t.Errorf("a ray leaving a face it touches hit %+v", hit)
	}
	if hit, ok := ray(
		100,
		100,
		50,
		0,
	); !ok || hit.Fraction != 0 ||
		hit.Normal != (fixed.Vec2{X: -fixed.One}) {
		t.Errorf("a ray entering a face it touches = %+v, %t, want fraction 0 and normal -X", hit, ok)
	}
	if _, ok := ray(10, 10, 0, 0); ok {
		t.Error("a zero ray must hit nothing")
	}
	// A diagonal ray enters through the top face.
	if hit, ok := ray(110, 0, 0, 100); !ok || hit.Fraction != 0 {
		t.Errorf("a ray from the top edge, inside the x range = %+v, %t", hit, ok)
	}
	// Exact placement: Of truncates toward zero.
	if got := collide.Fraction(collide.FractionOne / 2).
		Of(fixed.Vec2{X: 201, Y: -201}); got != (fixed.Vec2{X: 100, Y: -100}) {
		t.Errorf("Of at fraction 1/2 = %v, want truncation toward zero", got)
	}
}

func TestRaycastAgainstACircle(t *testing.T) {
	t.Parallel()

	world := mustWorld(t, 4, 2, []collide.Shape{circle(3, 100, 100, 40)}, nil)
	cast := func(oy fixed.Num) (collide.Hit, bool) {
		hit, ok, err := world.Raycast(nil, collide.Ray{
			Origin: fixed.Vec2{X: 0, Y: oy}, Delta: fixed.Vec2{X: 200}, Vertical: ground,
		})
		if err != nil {
			t.Fatal(err)
		}
		return hit, ok
	}
	// Through the center the ray enters at x = 80, which is 0.4 of the way.
	hit, ok := cast(100)
	if !ok || hit.ID != 3 || hit.Fraction != 26214 || hit.Normal != (fixed.Vec2{X: -fixed.One}) {
		t.Errorf("center ray = %+v, %t, want fraction 26214 and normal -X", hit, ok)
	}
	if hit, ok := cast(80); ok {
		t.Errorf("a ray along the tangent hit %+v", hit)
	}
	if hit, ok := cast(81); !ok || hit.Normal.Y >= 0 || hit.Normal.X >= 0 {
		t.Errorf(
			"a ray just inside the tangent = %+v, %t, want a normal that points up and left",
			hit,
			ok,
		)
	}
	// Along the 3-4-5 triangle the ray meets the circle at exactly its radius.
	if _, ok := cast(80 + 1); !ok {
		t.Error("a chord of the circle must hit")
	}
}

func TestCastsPreferTheNearestThenSolidsThenTheLowestID(t *testing.T) {
	t.Parallel()

	world := mustWorld(t, 4, 2, []collide.Shape{
		solid(9, units(100, 0, 120, 200)),
		solid(4, units(300, 0, 320, 200)),
	}, nil)
	bodies, _ := collide.NewBodies(4, 2)
	for _, id := range []uint64{2, 3} {
		b := body(units(100, 0, 120, 200))
		b.ID = id
		if err := bodies.Set(b); err != nil {
			t.Fatal(err)
		}
	}
	hit, ok, err := world.Raycast(bodies, collide.Ray{
		Origin: fixed.Vec2{Y: 100}, Delta: fixed.Vec2{X: 400}, Vertical: ground,
	})
	if err != nil || !ok || hit.ID != 9 || hit.Source != collide.Solid {
		t.Errorf("tie = %+v, %t, %v, want solid 9 before bodies 2 and 3", hit, ok, err)
	}
	if err := bodies.Remove(2); !err {
		t.Fatal("remove")
	}
	world = mustWorld(t, 4, 2, nil, nil)
	hit, _, _ = world.Raycast(bodies, collide.Ray{
		Origin: fixed.Vec2{Y: 100}, Delta: fixed.Vec2{X: 400}, Vertical: ground,
	})
	if hit.ID != 3 || hit.Source != collide.Body {
		t.Errorf("hit = %+v, want body 3", hit)
	}
}

func TestCastsRefuseBadArguments(t *testing.T) {
	t.Parallel()

	world := mustWorld(t, 2, 2, nil, nil)
	r := collide.Ray{Origin: fixed.Vec2{X: 1, Y: 1}, Delta: fixed.Vec2{X: 1}, Vertical: ground}
	bad := map[string]struct {
		ray collide.Ray
		err error
	}{
		"outside": {
			collide.Ray{Origin: fixed.Vec2{X: -1}, Delta: r.Delta, Vertical: ground},
			collide.ErrOutside,
		},
		"too long": {
			collide.Ray{Origin: r.Origin, Delta: fixed.Vec2{X: collide.MaxCast + 1}, Vertical: ground},
			collide.ErrInvalid,
		},
		"no height": {collide.Ray{Origin: r.Origin, Delta: r.Delta}, collide.ErrInvalid},
	}
	for name, test := range bad {
		if _, _, err := world.Raycast(nil, test.ray); !errors.Is(err, test.err) {
			t.Errorf("%s: err = %v, want %v", name, err, test.err)
		}
	}
	if _, _, err := world.Sweep(
		nil,
		body(units(-1, 0, 5, 5)),
		fixed.Vec2{X: 1},
	); !errors.Is(
		err,
		collide.ErrOutside,
	) {
		t.Errorf("a sweep from outside: err = %v, want ErrOutside", err)
	}
}

// fgeom is a shape as floating-point numbers, for the references only.
type fgeom struct{ x0, y0, x1, y1, r float64 }

func floatShape(s collide.Shape, ox, oy float64) fgeom {
	x0, y0 := float64(s.Footprint.Min.X)+ox, float64(s.Footprint.Min.Y)+oy
	x1, y1 := float64(s.Footprint.Max.X)+ox, float64(s.Footprint.Max.Y)+oy
	w, h := x1-x0, y1-y0
	switch s.Kind {
	case collide.Box:
	case collide.Circle:
		return fgeom{x0 + w/2, y0 + h/2, x0 + w/2, y0 + h/2, w / 2}
	case collide.Capsule:
		if w < h {
			return fgeom{x0 + w/2, y0 + w/2, x0 + w/2, y1 - w/2, w / 2}
		}
		return fgeom{x0 + h/2, y0 + h/2, x1 - h/2, y0 + h/2, h / 2}
	}
	return fgeom{x0, y0, x1, y1, 0}
}

func floatOverlap(a, b fgeom) bool {
	r := a.r + b.r
	gx, gy := math.Max(b.x0-a.x1, a.x0-b.x1), math.Max(b.y0-a.y1, a.y0-b.y1)
	if r == 0 {
		return gx < 0 && gy < 0
	}
	return math.Hypot(math.Max(gx, 0), math.Max(gy, 0)) < r
}

// boardSide is the side in tiles of the boards of the randomized tests.
const boardSide = 4

// randomKinded places a shape of a random kind well inside a board of side tiles.
func randomKinded(rng *rand.Rand, id uint64) collide.Shape {
	span := fixed.Num(boardSide * 256)
	size := func() fixed.Num { return 10 + fixed.Num(rng.IntN(70)) }
	s := collide.Shape{ID: id, Vertical: collide.Interval{Bottom: 0, Top: 32}}
	w, h := size(), size()
	switch rng.IntN(3) {
	case 1:
		s.Kind, h = collide.Circle, w
	case 2:
		s.Kind = collide.Capsule
		if rng.IntN(2) == 0 {
			h = w + 1 + fixed.Num(rng.IntN(60))
		} else {
			w, h = w+1+fixed.Num(rng.IntN(60)), w
		}
	}
	x, y := fixed.Num(rng.IntN(int(span-w))), fixed.Num(rng.IntN(int(span-h)))
	s.Footprint = units(x, y, x+w, y+h)
	return s
}

func TestSweepAgreesWithSamplingTheMove(t *testing.T) {
	t.Parallel()

	const samples = 2048
	rng := rand.New(rand.NewPCG(7, 8))
	var hits, misses int
	for round := range 3000 {
		n := 3 + rng.IntN(8)
		solids := make([]collide.Shape, 0, n)
		for i := range n {
			solids = append(solids, randomKinded(rng, uint64(i+1)))
		}
		world := mustWorld(t, boardSide, boardSide, solids, nil)
		mover := randomKinded(rng, 100)
		if h, _ := world.Query(nil, nil, mover); len(h) > 0 {
			continue
		}
		delta := fixed.Vec2{X: fixed.Num(rng.IntN(1000) - 500), Y: fixed.Num(rng.IntN(1000) - 500)}
		if !inside(boardSide, mover.Footprint.Translate(delta)) {
			// The reference moves whole, so keep the destination on the board.
			continue
		}
		hit, ok, err := world.Sweep(nil, mover, delta)
		if err != nil {
			t.Fatal(err)
		}
		// The first sampled time at which the moved shape overlaps a solid.
		first, firstID := -1, uint64(0)
		for k := 0; k <= samples && first < 0; k++ {
			ox, oy := float64(delta.X)*float64(k)/samples, float64(delta.Y)*float64(k)/samples
			m := floatShape(mover, ox, oy)
			for _, s := range solids {
				if floatOverlap(m, floatShape(s, 0, 0)) {
					first, firstID = k, s.ID
					break
				}
			}
		}
		if first < 0 {
			misses++
			if ok {
				t.Errorf("round %d: sweep hit %+v but no sample overlaps", round, hit)
			}
			continue
		}
		hits++
		if !ok {
			t.Errorf("round %d: sweep missed but sample %d overlaps solid %d", round, first, firstID)
			continue
		}
		got, sampled := float64(hit.Fraction)/collide.FractionOne, float64(first)/samples
		if got > sampled || sampled-got > 1.0/samples+4.0/collide.FractionOne {
			t.Errorf("round %d: fraction %.6f, first sampled overlap at %.6f", round, got, sampled)
		}
	}
	if hits < 60 || misses < 60 {
		t.Fatalf("the sample is lopsided: %d hits and %d misses", hits, misses)
	}
}

func TestMoveAgreesWithAUnitStepReference(t *testing.T) {
	t.Parallel()

	rng := rand.New(rand.NewPCG(11, 12))
	var blocked int
	for round := range 600 {
		n := 1 + rng.IntN(8)
		solids := make([]collide.Shape, 0, n)
		for i := range n {
			solids = append(solids, randomKinded(rng, uint64(i+1)))
		}
		world := mustWorld(t, boardSide, boardSide, solids, nil)
		mover := randomKinded(rng, 100)
		if h, _ := world.Query(nil, nil, mover); len(h) > 0 {
			continue
		}
		dx, dy := fixed.Num(rng.IntN(600)-300), fixed.Num(rng.IntN(600)-300)
		got, err := world.Move(mover, dx, dy)
		if err != nil {
			t.Fatalf("round %d: %v", round, err)
		}

		want := mover
		step := func(dx, dy fixed.Num) {
			unit := fixed.Vec2{X: fixed.Num(sign(dx)), Y: fixed.Num(sign(dy))}
			for range max(dx, -dx, dy, -dy) {
				next := want
				next.Footprint = want.Footprint.Translate(unit)
				if !inside(boardSide, next.Footprint) {
					return
				}
				if h, _ := world.Query(nil, nil, next); len(h) > 0 {
					return
				}
				want = next
			}
		}
		step(dx, 0)
		step(0, dy)
		if got.Body.Footprint != want.Footprint {
			t.Fatalf("round %d: %v moved by (%d, %d) ended at %v, want %v",
				round, mover.Footprint, dx, dy, got.Body.Footprint, want.Footprint)
		}
		if got.X.Blocked || got.Y.Blocked {
			blocked++
		}
	}
	if blocked < 100 {
		t.Fatalf("only %d moves were blocked, so the check is too weak", blocked)
	}
}

func inside(side int, r fixed.Rect) bool {
	limit := fixed.FromInt(side)
	return r.Min.X >= 0 && r.Min.Y >= 0 && r.Max.X <= limit && r.Max.Y <= limit
}

func sign(n fixed.Num) int {
	switch {
	case n < 0:
		return -1
	case n > 0:
		return 1
	}
	return 0
}

func TestCircleSlidesAxisByAxisAndStopsAtTheSurface(t *testing.T) {
	t.Parallel()

	// A circle of radius 20 at (100, 100), and a mover of radius 5 on a row 10 above
	// its center: it must stop where the centers are sqrt(25² - 10²) apart.
	world := mustWorld(t, 4, 4, []collide.Shape{circle(1, 300, 300, 40)}, nil)
	mover := circle(2, 100, 290, 10)
	r, err := world.Move(mover, 400, 0)
	if err != nil {
		t.Fatal(err)
	}
	// The contact point is at x = 300 - sqrt(625-100) = 300 - 22.91, so the mover's
	// center stops at 277 once rounded down to a whole unit.
	if got := r.Body.Footprint.Center().X; got != 277 {
		t.Errorf("center X = %d, want 277", got)
	}
	if !r.X.Blocked || r.X.Solid != 1 {
		t.Errorf("X contact = %+v, want solid 1", r.X)
	}
	if h, _ := world.Query(nil, nil, r.Body); len(h) != 0 {
		t.Errorf("the mover overlaps %v after stopping", h)
	}
	// Past the circle's top, in line with a row above it, nothing blocks.
	free, _ := world.Move(circle(2, 100, 270, 10), 400, 0)
	if free.X.Blocked {
		t.Errorf("a mover that clears the circle was blocked: %+v", free.X)
	}
}

func TestQueriesAllocateNothing(t *testing.T) {
	world := mustWorld(t, 4, 4, []collide.Shape{
		circle(1, 300, 300, 40), solid(2, units(500, 100, 540, 200)),
	}, nil)
	bodies, _ := collide.NewBodies(4, 4)
	b := circle(30, 700, 300, 30)
	if err := bodies.Set(b); err != nil {
		t.Fatal(err)
	}
	mover := circle(40, 100, 300, 12)
	buf := make([]collide.Hit, 0, 16)
	ray := collide.Ray{
		Origin:   fixed.Vec2{X: 10, Y: 300},
		Delta:    fixed.Vec2{X: 900, Y: 10},
		Vertical: ground,
	}
	allocs := testing.AllocsPerRun(100, func() {
		buf, _ = world.Query(buf[:0], bodies, circle(41, 300, 300, 100))
		buf, _ = world.Point(buf[:0], bodies, fixed.Vec2{X: 300, Y: 300}, ground, 0)
		if _, _, err := world.Raycast(bodies, ray); err != nil {
			t.Fatal(err)
		}
		if _, _, err := world.Sweep(bodies, mover, fixed.Vec2{X: 900, Y: 30}); err != nil {
			t.Fatal(err)
		}
		if _, err := world.MoveAmong(bodies, mover, 400, 5); err != nil {
			t.Fatal(err)
		}
	})
	if allocs != 0 {
		t.Errorf("a warm query allocates %v times, want 0", allocs)
	}
}

func TestSweepCatchesWhatTheTwoLegMoveSkips(t *testing.T) {
	t.Parallel()

	// A wall sits on the diagonal. Move goes along X and then along Y, so it passes
	// under and beside the wall, and only the straight sweep meets it.
	world := mustWorld(t, 2, 2, []collide.Shape{solid(1, units(40, 40, 60, 60))}, nil)
	mover := circle(2, 5, 5, 10)
	r, err := world.Move(mover, 100, 100)
	if err != nil || r.X.Blocked || r.Y.Blocked {
		t.Fatalf("Move = %+v, %v, want a free move", r, err)
	}
	hit, ok, err := world.Sweep(nil, mover, fixed.Vec2{X: 100, Y: 100})
	if err != nil || !ok || hit.ID != 1 {
		t.Fatalf("Sweep = %+v, %t, %v, want a hit on solid 1", hit, ok, err)
	}
}
