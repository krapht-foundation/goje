# Move along a path

An enemy that patrols between waypoints, a platform that rides a rail, a camera that glides through a level, a projectile that follows a groove, and a roller coaster on its track all do the same thing: an object has a distance along a curve, and the game turns that distance into a place and a heading. [`engine/curve`](../specs/curve-v1.md) does the turning, with the same bits on every desktop and browser target, so a replay or an online match agrees. The package is Preview in [the stability tiers](stability.md). The numbers are in `fixed.Fine`, described in the [math guide](math.md).

## When to use it

Use a `curve.Spline` when the route is authored as a handful of points and the motion must be smooth, and when speed is a property of the object and not of the points. The package measures in true arc length, so an object that moves 3 units a second moves 3 units a second on a bend and on a straight. Use [navigation](navigation.md) for a route over a grid of cells and the steering behaviors of `engine/steer` for an agent that avoids others on its own. A path has no thickness and no collision: put the object's body on the position it returns.

## Build a path from control points

```go
var whole = fixed.FineFromInt

func buildRail() (*curve.Spline, error) {
	pts := []curve.Vec{{}, {X: whole(6), Y: whole(2)}, {X: whole(12)}, {X: whole(18), Y: whole(4)}}
	return curve.New(pts, false)
}
```

The curve passes through every point, in order, and leaves each one without a corner. `New(points, false)` is an open path with two ends, `New(points, true)` is a ring that returns from the last point to the first, and `NewPeriodic(points, period)` is a track that is closed up to a translation: point n is point 0 moved by `period`, so a side view of a circuit joins its own copy one period along. A path needs two points, or three when it is closed, neighbouring points at least 1/16 of a unit apart, and coordinates within `curve.MaxCoord`, which is the range of a `fixed.Num`. Otherwise the constructor returns `ErrTooFew`, `ErrDegenerate`, or `ErrRange` and no spline holds a curve. Nothing panics for authored data.

The spline is a centripetal Catmull-Rom curve. A cluster of points that sit close together among long gaps makes the common uniform kind of spline kink, and the centripetal kind does not: on a test with two points a half unit apart between gaps of 20 units, the peak curvature is 150 times lower. It is a little more bent than the uniform kind where the spacing is merely uneven, by a factor of two in the worst case that was tried. An open path leaves its first point along its first chord and reaches its last along its last chord, as if a mirror image of the neighbouring point sat beyond each end, so a path of two points is a straight line.

## Move by distance with a cursor

```go
func patrol(rail *curve.Spline) {
	cur := rail.Cursor()
	speed := fixed.FineFromInt(3) // Units a second.
	dt := fixed.FineFromRatio(1, 60)
	var d fixed.Fine
	for range 600 { // Ten seconds of ticks.
		d = d.Add(speed.Mul(dt))
		s := cur.Seek(d)
		_ = s.Pos               // Where the body goes.
		_ = s.Angle().Degrees() // The way it faces, 0 along +x.
	}
}
```

`Seek` returns a `Sample`: `Pos`, a unit tangent `Tan`, and a signed `Curvature` in radians a unit, positive when the path turns to its left with y up. `s.Angle()` is the heading of the tangent as a `fixed.Angle`, which `fixed.Vec2.Rotate` and the canvas transforms accept. A `Cursor` remembers its last table interval, so a distance that grows a little each tick costs no search, and it returns the same sample as `rail.At(d)`. The distance is the game's state: add a speed times the tick to it, keep it in the saved game and in the hash, and never derive it from the position.

## A platform that ping-pongs on an open path

An open path clamps. A distance below 0 or above `Length()` gives the sample of that end, and the package never reports more. What happens at an end, whether the object stops, turns around, or is removed, is the game's:

```go
type platform struct {
	cur    curve.Cursor
	length fixed.Fine
	d      fixed.Fine
	speed  fixed.Fine // Negative on the way back.
}

func (p *platform) step(dt fixed.Fine) curve.Sample {
	p.d = p.d.Add(p.speed.Mul(dt))
	switch {
	case p.d >= p.length:
		p.d, p.speed = p.length, p.speed.Abs().Neg()
	case p.d <= 0:
		p.d, p.speed = 0, p.speed.Abs()
	}
	return p.cur.Seek(p.d)
}
```

Make it with `platform{cur: rail.Cursor(), length: rail.Length(), speed: fixed.FineFromInt(5)}`. A camera rail is the same, with the camera following `Pos` and a dwell time at each end.

## Close a loop

A ring needs no end handling: on a closed path a distance wraps around, so `d` can grow for ever, and `Seek(d)` gives the point on the current lap. For a track that repeats beside itself, `NewPeriodic` returns the sample on lap k shifted by k periods, in both directions, so `Pos` keeps growing along the track. `Length()` is the length of one lap and `PointDist(i)` is the distance to control point i, for a marker or a station at a point.

## Speed from the slope: a roller coaster

A car on a track speeds up going down and slows going up. With y pointing up, the tangent's `Tan.Y` is the sine of the slope, so gravity along the track is `−g × Tan.Y`, and the state `[distance, speed]` is a system for [`engine/ode`](simulation.md):

```go
// valley is one lap of a track in side view, y up, that repeats every 60 units.
func valley() (*curve.Spline, error) {
	pts := []curve.Vec{
		{X: whole(0), Y: whole(20)}, {X: whole(6), Y: whole(19)}, {X: whole(12), Y: whole(8)},
		{X: whole(16), Y: whole(2)}, {X: whole(22), Y: whole(5)}, {X: whole(30), Y: whole(12)},
		{X: whole(36), Y: whole(8)}, {X: whole(40), Y: whole(4)}, {X: whole(44), Y: whole(12)},
		{X: whole(52), Y: whole(20)},
	}
	return curve.NewPeriodic(pts, curve.Vec{X: whole(60)})
}

func ride(track *curve.Spline) (distance, speed fixed.Fine) {
	g := fixed.FineFromRatio(981, 100)
	friction := fixed.FineFromRatio(1, 50) // Rolling resistance a second.
	cur := track.Cursor()
	f := func(dy, y []fixed.Fine) {
		dy[0] = y[1]
		dy[1] = g.Mul(cur.Seek(y[0]).Tan.Y).Neg().Sub(friction.Mul(y[1]))
	}
	y := []fixed.Fine{0, 0} // At rest at the start, which is the top of a hill.
	rk := ode.NewRK4(2)
	h := fixed.FineFromRatio(1, 240) // Four substeps of a tick.
	// One minute of substeps.
	for range 60 * 60 * 4 {
		rk.Step(f, y, h)
	}
	return y[0], y[1]
}
```

Without friction the energy `v²÷2 + g×y` stays constant, and a measured ride of two minutes on this track, with the friction set to zero, kept it within 5×10⁻⁷ of its value, so the car keeps returning to its start height. When there is no friction and the car never reverses, `fixed.Fine.Sqrt` gives the speed from the height alone, `v = √(2g(y₀ − y))`, with no integration. The integration is needed once the car can stall and roll back, which the energy formula cannot show. The centripetal acceleration for a readout is `v²×Curvature`. A screen whose y points down flips the sign of the slope term, or draws the world mirrored. The roller coaster that motivated the package is a closed track made with `NewPeriodic`, a cursor, this one equation, and a lift hill that adds a constant to the acceleration.

## Snap to the path

`Project(p)` returns the distance of the point on the path nearest to `p` and how far `p` is from it:

```go
func snap(rail *curve.Spline, mouse curve.Vec, radius fixed.Fine) (fixed.Fine, bool) {
	d, off := rail.Project(mouse)
	return d, off <= radius
}
```

An editor uses it to pick the curve under the pointer, and a magnet uses it to put an object on a rail it comes near. On a path that is closed up to a translation it looks at the first lap only: subtract whole periods from `p` first and add the laps back to the distance.

## Rebuild when an editor drags a point

`Reset(points, closed)` and `ResetPeriodic(points, period)` rebuild a spline in place, reusing its storage, and allocate nothing once it has grown. A cursor stays valid across a rebuild, and a distance past the new end is clamped by an open path. After an error the spline holds no curve, so an editor keeps its last good points and restores them:

```go
func drag(rail *curve.Spline, pts []curve.Vec, i int, to curve.Vec) {
	old := pts[i]
	pts[i] = to
	if err := rail.Reset(pts, false); err != nil {
		pts[i] = old // Two points on top of each other, or out of range.
		_ = rail.Reset(pts, false)
	}
}
```

## Accuracy and cost

Measured on an Apple M-series laptop, with a path of 74 segments, and under WebAssembly in Node:

| Call | Native | WebAssembly |
| --- | --- | --- |
| `Seek` or `At` | 175 to 190 ns | 650 to 850 ns |
| `Project` | 10 to 13 µs | 42 to 54 µs |
| `Reset`, 74 segments | 200 µs | 720 µs |

The accuracy against a `float64` reference with a table a hundred times finer is, for a track of 43 units: the arc length within 9×10⁻⁷, the position within 6×10⁻⁶, the tangent within 3×10⁻⁵, and the curvature within 2×10⁻⁴ per unit, away from the points where the curvature of this kind of spline jumps. The position error grows in proportion to the size of the path, about 10⁻⁷ of it, the tangent error does not change with the scale, and the curvature error falls with it. The tangent has length 1 within 3×10⁻¹⁰. A step of 0.01 along the path moves the point by 0.01 within 4×10⁻⁶. `Project` is within 10⁻⁶ of the brute-force distance in the tests. Everything is integer arithmetic, so a hash of a seeded sweep is the same natively, on linux/amd64, and in WebAssembly.

## What it does not do

The package has one curve: a Catmull-Rom spline through the points. It has no Bézier or B-spline basis and no points that pull a curve without lying on it, no parallel curve or offset for a road with lanes, and no third dimension. A path in 3D is built from two or three splines that share a distance, for example one for the ground plane and one for the height against the distance, or it is left to the game. It does not move objects, decide what happens at an end, or avoid collisions: those belong to the game. A closed path needs at least three points, a point that is less than 1/16 of a unit from its neighbour is an error, and a track whose points double back on themselves, such as the first and last point of an open path used as a ring, has a cusp and is rejected as degenerate.
