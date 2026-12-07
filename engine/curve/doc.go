// Package curve moves an object along a smooth path by distance, in fixed.Fine, so that a
// patrol, a rail, a track, or a camera move gives the same bits on every desktop and browser
// target. A Spline is built from control points as a centripetal Catmull-Rom curve, so it
// passes through every point and its tangent is continuous at each of them. It turns a
// distance along the curve, measured in true arc length, into a position, a unit tangent, and
// a signed curvature, and it finds the point of the path nearest to a given point. Everything
// is exact integer arithmetic, and a lookup allocates nothing. See specs/curve-v1.md for the
// rules and docs/paths.md for a guide.
//
// A path is open, closed, or closed up to a translation. An open path has two ends, and a
// distance beyond one of them is clamped to it: the game decides whether the object stops,
// turns around, or leaves. A closed path is a ring, and distances wrap around it. A path that
// is closed up to a translation is a track whose end joins the start of a copy of itself, one
// period away, as a side view of a circuit does:
//
//	pts := []curve.Vec{{}, {X: fixed.FineFromInt(4), Y: fixed.FineFromInt(1)}, {X:
//
// fixed.FineFromInt(8)}}
//
//	rail, err := curve.New(pts, false)
//	if err != nil {
//		return err
//	}
//	cur := rail.Cursor()
//	smp := cur.Seek(d) // Position, heading, and curvature at distance d.
//
// A Cursor remembers where it last looked, so a distance that changes a little each tick costs
// no search. Reset rebuilds a spline in place, for an editor that drags a point.
//
// The package has one curve type. It has no Bézier or B-spline basis, no parallel curve, and
// no third dimension: a path in 3D is made of two or three splines that share a distance, or
// is left to the game.
package curve
