# Goje paths and curves, version 1

This document is the contract of the `engine/curve` package: a smooth path through control points that an object follows by distance, with the position, the heading, the curvature, and the nearest point, all in `fixed.Fine`. The [paths guide](../docs/paths.md) shows how to use it. The numbers it relies on are in [Fine mathematics, version 1](fine-math-v1.md). The package is Preview in [the stability tiers](../docs/stability.md).

## Scope and ownership

Goje owns the arithmetic: one curve, one rounding rule, and the same bits on every desktop and browser target. The game owns the distance and the speed, what happens at the end of an open path, the units, and what a position means. The package has one curve type, a Catmull-Rom spline. It has no Bézier or B-spline basis, no offset or parallel curve, no third dimension, no function that advances an object, and no rule for the ends: a path in three dimensions is a game's composition of splines.

## Construction

- `New(points, closed)` builds an open path or a ring. `NewPeriodic(points, period)` builds a path closed up to a translation: point n is point 0 plus `period`, and a zero period is a ring. `Reset` and `ResetPeriodic` rebuild a `Spline` in place, reusing its storage, and allocate nothing when the storage is large enough. The period is not a field of the common call because most paths have none, and it is a different function and not an option because a variadic option allocates in `Reset`.
- An open path needs 2 points and a closed one 3. A segment joins two neighbouring points, so an open path has n−1 segments and a closed one n. `ErrTooFew` is returned for fewer.
- Every coordinate of a point and of the period must be within `MaxCoord`, 2²³ units, which is the range of a `fixed.Num`. Otherwise `ErrRange` is returned. The bound keeps every intermediate value of the construction far from the saturation of a `Fine`.
- Two neighbouring points less than 1/16 of a unit apart, including the last and the first of a closed path, return `ErrDegenerate`, as does a speed below 1/16 of a unit a unit of the parameter anywhere in the table. A path that doubles back on itself in a cusp is therefore rejected.
- After an error the spline holds no curve: `Length` is 0 and `At`, `Seek`, and `Project` return zero values, until a `Reset` succeeds. The zero `Spline` is the same.

## The curve

The curve is a centripetal Catmull-Rom spline, which is the Hermite curve through the points with the tangent at point k, in the knot parameter, equal to

(P_k − P_{k−1})÷a − (P_{k+1} − P_{k−1})÷(a+b) + (P_{k+1} − P_k)÷b,

where a and b are the square roots of the lengths of the chords on either side, rounded as `Fine.Sqrt` does. On a segment the Hermite tangents are these times the square root of the segment's chord, and the parameter u runs over [0, 1]. The curve passes through every point, its tangent direction is continuous at every point, and it has no cusp or loop inside a segment, which the uniform Catmull-Rom spline can have where points are unevenly spaced. In a test with two points half a unit apart between gaps of 20 units, the peak curvature times the chord is 18 for this curve and 2,600 for the uniform one, and where spacing is only uneven the centripetal curve bends up to twice as much.

The ends of an open path use ghost points: the point before point 0 is 2P₀ − P₁ and the point after point n−1 is 2P_{n−1} − P_{n−2}. The curve then leaves point 0 along the first chord and reaches the last point along the last chord, and a path of two points is a straight line of constant speed. A closed path continues from point n−1 to point 0 plus the period, and reads its neighbours the same way.

## Arc length

Each segment has 32 table intervals in u. The table holds, for every interval, the speed |dP/du| at its start, middle, and end, and the arc length from the start of the path to its start. The speed in u jumps at a point where the chord lengths on the two sides differ, so each interval keeps its own start speed. The arc length of an interval is Simpson's rule on the three speeds, and `Length` is the total. Inside an interval the speed is the parabola through the three samples, so the arc length is a cubic in the position w of the interval, and two Newton steps from the proportional guess invert it. `At` returns the position, the unit tangent d1÷|d1|, and the signed curvature (t × d2)÷|d1|², positive when the curve turns toward its left with y up. The table is why the speed along the curve is constant in distance and not in u.

## Lookup

- `At(d)` and `Cursor.Seek(d)` give the same sample for the same `d`; the cursor only remembers the interval of its last lookup, so it is a cache. A cursor stays valid across a `Reset`.
- On an open path `d` is clamped to [0, `Length`]. On a closed path it wraps: whole laps are removed, with floor division so that a negative distance continues on the previous lap, and the sample's position is shifted by the period times the number of laps, saturating. The tangent and the curvature of a lap are those of the first.
- `PointDist(i)` is the distance to control point i. `Sample.Angle()` is `FineAtan2` of the tangent.

## Project

`Project(p)` returns the distance d in [0, `Length`] of the point of the path nearest to p and the distance from p to it. It first takes the least distance from p to a point of the path among the control points as an upper bound. It then skips every segment whose Bézier control polygon is farther than the bound, since the segment lies in its convex hull, and in the others it walks the 32 intervals. For each it finds the nearest point of the chord, skips the interval when that distance less half its arc length is above the bound, which is a rigorous lower bound, and otherwise refines the parameter inside the interval by Newton's method on the sign of (P−p)·P′ with bisection whenever a step leaves the bracket, at most 12 steps. Ties go to the least d. On a path that is closed up to a translation it searches the first lap only.

## Verification

The package's tests check, on every target, the arc length, the position, the tangent, and the curvature of an open path, a ring, a periodic track, and a harsh curve against an independent `float64` implementation; the position of every control point; the continuity of the tangent at every point, including the closing point; the translation of every lap; the clamping at the ends; an exactly straight line and a circle of 32 points; the constant speed in arc length and the absence of backward motion; the agreement of a cursor with `At`; `Project` against a brute-force scan; the errors and the saturation for bad input; the absence of allocation in a lookup, `Project`, and `Reset`; and a hash of a seeded sweep. The hash is checked natively, on linux/amd64, and in WebAssembly.
