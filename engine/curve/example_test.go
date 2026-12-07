package curve_test

import (
	"fmt"

	"github.com/krapht-foundation/goje/engine/curve"
	"github.com/krapht-foundation/goje/engine/fixed"
)

// A patrol along an open path at 3 units a second, one tick at a time. The cursor moves a little
// each tick, and the heading comes from the tangent.
func Example() {
	whole := fixed.FineFromInt
	rail, err := curve.New([]curve.Vec{
		{}, {X: whole(6), Y: whole(2)}, {X: whole(12)}, {X: whole(18), Y: whole(4)},
	}, false)
	if err != nil {
		panic(err)
	}
	cur := rail.Cursor()
	var d fixed.Fine
	step := fixed.FineFromRatio(3, 60)
	for tick := 1; tick <= 240; tick++ {
		d = d.Add(step)
		if tick%120 == 0 {
			s := cur.Seek(d)
			fmt.Printf("at %.2f: (%.2f, %.2f) heading %.1f degrees\n",
				d.Float64(), s.Pos.X.Float64(), s.Pos.Y.Float64(), s.Angle().Degrees())
		}
	}
	// Output:
	// at 6.00: (5.64, 1.99) heading 4.4 degrees
	// at 12.00: (11.23, 0.02) heading 350.8 degrees
}

// Project snaps a point to the nearest point of the path.
func ExampleSpline_Project() {
	whole := fixed.FineFromInt
	rail, err := curve.New([]curve.Vec{{}, {X: whole(10)}, {X: whole(30)}}, false)
	if err != nil {
		panic(err)
	}
	d, off := rail.Project(curve.Vec{X: whole(7), Y: whole(-3)})
	fmt.Printf("distance %.3f, off the path by %.3f\n", d.Float64(), off.Float64())
	// Output: distance 7.000, off the path by 3.000
}
