package dynamics_test

import (
	"testing"

	"github.com/krapht-foundation/goje/engine/collide"
	"github.com/krapht-foundation/goje/engine/dynamics"
	"github.com/krapht-foundation/goje/engine/fixed"
)

// TestAFastBodyStopsAtTheFootOfATallSurfaceNotASubstepShort moves a body toward a surface
// that is too tall to climb at speeds from 0.05 to 3 tiles per tick, straight along each
// axis and on a diagonal that slides along the foot, and checks that it ends within one unit of the
// foot. The move
// that a tall surface refuses is shortened to where it stops being refused, and not
// dropped, which left a gap of up to the whole move.
func TestAFastBodyStopsAtTheFootOfATallSurfaceNotASubstepShort(t *testing.T) {
	t.Parallel()

	cliff := collide.Surface{ID: 1, Footprint: area(20, 20, 24, 24), Low: 20, High: 20}
	for _, speed := range []float64{0.05, 0.3, 0.9, 1.7, 3} {
		for _, dir := range []struct {
			name  string
			x, y  float64
			start [2]int
			gap   func(f fixed.Rect) fixed.Num // The distance from the body to the cliff.
		}{
			{"+X", 1, 0, [2]int{17, 21}, func(f fixed.Rect) fixed.Num { return cliff.Footprint.Min.X - f.Max.X }},
			{"-X", -1, 0, [2]int{25, 21}, func(f fixed.Rect) fixed.Num { return f.Min.X - cliff.Footprint.Max.X }},
			{"+Y", 0, 1, [2]int{21, 17}, func(f fixed.Rect) fixed.Num { return cliff.Footprint.Min.Y - f.Max.Y }},
			{"+Y with a slide on X", 0.05, 1, [2]int{21, 17}, func(f fixed.Rect) fixed.Num { return cliff.Footprint.Min.Y - f.Max.Y }},
			{"-X with a slide on Y", -1, 0.05, [2]int{25, 21}, func(f fixed.Rect) fixed.Num { return f.Min.X - cliff.Footprint.Max.X }},
			{"-Y", 0, -1, [2]int{21, 25}, func(f fixed.Rect) fixed.Num { return f.Min.Y - cliff.Footprint.Max.Y }},
		} {
			s := terrain(t, nil, []collide.Surface{cliff}, dynamics.Config{
				Gravity: fine(-0.5), StepHeight: 8, Substeps: 2,
			})
			mustAdd(t, s, walker(1, dir.start[0], dir.start[1], speed*dir.x, speed*dir.y))
			mustStep(t, s, 60)
			if gap := dir.gap(body(t, s, 1).Shape.Footprint); gap < 0 || gap > 1 {
				t.Errorf(
					"speed %v along %s: the gap to the cliff is %d units, want 0 or 1",
					speed,
					dir.name,
					gap,
				)
			}
		}
	}
}
