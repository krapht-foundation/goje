package gmath

// Ground, Projected, and Logical name the coordinate spaces of a 2.5D view. They carry no
// data. They only tag a Point, so that the compiler rejects a ground position used as a screen
// position.
type (
	// Ground is the square tile grid of the simulation, in tiles.
	Ground struct{}
	// Projected is the flat picture of the ground, in unzoomed pixels, before the camera.
	Projected struct{}
	// Logical is the viewport after the camera, in logical pixels. The host maps it to the
	// framebuffer.
	Logical struct{}
)

// Point is a position in the space S. It has the same layout as Vec2 and a different type, so a
// conversion between spaces is a function that names both ends.
type Point[S any] struct{ X, Y float64 }

// At returns the point (x, y) in the space S.
func At[S any](x, y float64) Point[S] { return Point[S]{x, y} }

// Vec returns the coordinates as a plain vector, which drops the space.
func (p Point[S]) Vec() Vec2 { return Vec2(p) }

// Add returns p moved by the offset v.
func (p Point[S]) Add(v Vec2) Point[S] { return Point[S]{p.X + v.X, p.Y + v.Y} }

// Sub returns the offset from q to p. Both points must be in the same space.
func (p Point[S]) Sub(q Point[S]) Vec2 { return Vec2{p.X - q.X, p.Y - q.Y} }

// Lerp returns the point t of the way from p to q, exactly p at 0 and q at 1.
func (p Point[S]) Lerp(q Point[S], t float64) Point[S] {
	return Point[S]{Lerp(p.X, q.X, t), Lerp(p.Y, q.Y, t)}
}
