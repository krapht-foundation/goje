package collide_test

import (
	"math/rand/v2"
	"testing"

	"github.com/krapht-foundation/goje/engine/collide"
	"github.com/krapht-foundation/goje/engine/fixed"
)

func TestSeparationOfBoxesUsesTheSmallerOverlap(t *testing.T) {
	t.Parallel()

	a := solid(1, units(0, 0, 100, 100))
	tests := map[string]struct {
		b      collide.Shape
		normal fixed.Vec2
		depth  fixed.Num
		ok     bool
	}{
		"nearest edge is the right one": {
			solid(2, units(90, 20, 190, 80)),
			fixed.Vec2{X: fixed.One},
			10,
			true,
		},
		"nearest edge is the lower one": {
			solid(2, units(20, 95, 80, 195)),
			fixed.Vec2{Y: fixed.One},
			5,
			true,
		},
		"on the other side, so negative": {
			solid(2, units(-30, 20, 5, 80)),
			fixed.Vec2{X: -fixed.One},
			5,
			true,
		},
		"above, so negative Y": {
			solid(2, units(20, -30, 80, 5)),
			fixed.Vec2{Y: -fixed.One},
			5,
			true,
		},
		"a tie goes along positive X": {
			solid(2, units(95, 95, 195, 195)),
			fixed.Vec2{X: fixed.One},
			5,
			true,
		},
		"inside, out the nearest side": {
			solid(2, units(10, 10, 90, 60)),
			fixed.Vec2{Y: -fixed.One},
			60,
			true,
		},
		"touching": {solid(2, units(100, 0, 200, 100)), fixed.Vec2{}, 0, false},
	}
	for name, test := range tests {
		normal, depth, ok := collide.Separation(a, test.b)
		if normal != test.normal || depth != test.depth || ok != test.ok {
			t.Errorf(
				"%s: got %v, %d, %t, want %v, %d, %t",
				name,
				normal,
				depth,
				ok,
				test.normal,
				test.depth,
				test.ok,
			)
		}
	}
}

func TestSeparationOfRoundShapes(t *testing.T) {
	t.Parallel()

	// Two circles of radius 5 whose centers are 6 apart along X overlap by 4.
	normal, depth, ok := collide.Separation(circle(1, 100, 100, 10), circle(2, 106, 100, 10))
	if !ok || normal != (fixed.Vec2{X: fixed.One}) || depth != 4 {
		t.Errorf("circles: %v, %d, %t, want +X, 4, true", normal, depth, ok)
	}
	// On a 3-4 offset the centers are 5 apart, so the overlap is 5 and the normal is
	// the 3-4-5 direction.
	normal, depth, ok = collide.Separation(circle(1, 100, 100, 10), circle(2, 103, 104, 10))
	if !ok || depth != 5 || normal.X <= 0 || normal.Y <= normal.X {
		t.Errorf("diagonal circles: %v, %d, %t", normal, depth, ok)
	}
	// Reversing the arguments reverses the normal and keeps the depth.
	back, backDepth, _ := collide.Separation(circle(2, 103, 104, 10), circle(1, 100, 100, 10))
	if backDepth != depth || back.X != -normal.X || back.Y != -normal.Y {
		t.Errorf("reversed: %v, %d, want %v, %d", back, backDepth, normal.Neg(), depth)
	}
	// A circle against a box below it: the nearest core point is the box's top edge.
	normal, depth, ok = collide.Separation(
		circle(1, 100, 100, 10),
		solid(2, units(80, 103, 120, 140)),
	)
	if !ok || normal != (fixed.Vec2{Y: fixed.One}) || depth != 2 {
		t.Errorf("circle above a box: %v, %d, %t, want +Y, 2, true", normal, depth, ok)
	}
	// Circles that only touch do not separate.
	if _, _, ok := collide.Separation(circle(1, 100, 100, 10), circle(2, 110, 100, 10)); ok {
		t.Error("circles that touch must not overlap")
	}
}

func TestSeparationPullsApartWhatQueryFound(t *testing.T) {
	t.Parallel()

	// Moving b by the depth along the normal always ends the overlap, and moving it by one
	// unit less does not, on randomized pairs of all kinds.
	rng := rand.New(rand.NewPCG(5, 6))
	var found int
	for range 60000 {
		a, b := randomKinded(rng, 1), randomKinded(rng, 2)
		normal, depth, ok := collide.Separation(a, b)
		if overlaps := queryOverlaps(t, a, b); overlaps != ok {
			t.Fatalf(
				"%v and %v: Separation says %t, Query says %t",
				a.Footprint,
				b.Footprint,
				ok,
				overlaps,
			)
		}
		if !ok {
			continue
		}
		found++
		// The normal is a unit vector, give or take the rounding of its components.
		if n2 := int(
			normal.X,
		)*int(
			normal.X,
		) + int(
			normal.Y,
		)*int(
			normal.Y,
		); n2 < 255*255 ||
			n2 > 257*257 {
			t.Fatalf("normal %v is not a unit vector", normal)
		}
		moved := b
		moved.Footprint = b.Footprint.Translate(fixed.Vec2{
			X: fixed.Num(int64(normal.X) * int64(depth+1) / 256),
			Y: fixed.Num(int64(normal.Y) * int64(depth+1) / 256),
		})
		if inside(boardSide, moved.Footprint) && queryOverlaps(t, a, moved) && a.Kind == collide.Box &&
			b.Kind == collide.Box {
			t.Fatalf(
				"boxes %v and %v still overlap after moving b by %d along %v",
				a.Footprint,
				b.Footprint,
				depth,
				normal,
			)
		}
	}
	if found < 500 {
		t.Fatalf("only %d overlapping pairs, so the check is too weak", found)
	}
}

// queryOverlaps asks Query, the oracle for overlap, whether q touches the single solid s.
func queryOverlaps(tb testing.TB, q, s collide.Shape) bool {
	tb.Helper()
	s.ID = 1
	world, err := collide.New(boardSide, boardSide, []collide.Shape{s}, nil)
	if err != nil {
		tb.Fatal(err)
	}
	hits, err := world.Query(nil, nil, q)
	if err != nil {
		tb.Fatal(err)
	}
	return len(hits) == 1
}

func TestWorldSizeAndSolidLookup(t *testing.T) {
	t.Parallel()

	world := mustWorld(
		t,
		5,
		7,
		[]collide.Shape{solid(9, units(0, 0, 10, 10)), solid(3, units(20, 20, 30, 30))},
		nil,
	)
	if w, h := world.Size(); w != 5 || h != 7 {
		t.Errorf("Size = %d, %d, want 5, 7", w, h)
	}
	if s, ok := world.Solid(3); !ok || s.Footprint != units(20, 20, 30, 30) {
		t.Errorf("Solid(3) = %v, %t", s, ok)
	}
	if _, ok := world.Solid(4); ok {
		t.Error("Solid(4) found a solid that does not exist")
	}
}
