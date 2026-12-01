package engine

import "github.com/krapht-foundation/goje/engine/gmath"

// Isometric projects a square ground grid onto a diamond grid. HalfTileWidth
// and HalfTileHeight are the positive screen-pixel half-extents of a tile.
type Isometric struct {
	HalfTileWidth  float64
	HalfTileHeight float64
}

// Project converts ground coordinates in tiles and elevation in screen pixels
// to offsets from the screen origin. Positive elevation moves the result up.
func (p Isometric) Project(x, y, elevation float64) (screenX, screenY float64) {
	return (x - y) * p.HalfTileWidth, (x+y)*p.HalfTileHeight - elevation
}

// Unproject maps projected pixels back to tile coordinates on the given
// elevation plane. Pass zero to find the ground point; the projection alone
// cannot tell which elevation produced the input point.
func (p Isometric) Unproject(projectedX, projectedY, elevation float64) (x, y float64) {
	difference := projectedX / p.HalfTileWidth
	sum := (projectedY + elevation) / p.HalfTileHeight
	return 0.5*sum + 0.5*difference, 0.5*sum - 0.5*difference
}

// ProjectPoint is Project for a typed ground point, with the elevation in screen pixels. The
// result is in the unprojected-to-camera space, so only a Camera can take it further.
func (p Isometric) ProjectPoint(
	g gmath.Point[gmath.Ground],
	elevation float64,
) gmath.Point[gmath.Projected] {
	x, y := p.Project(g.X, g.Y, elevation)
	return gmath.At[gmath.Projected](x, y)
}

// UnprojectPoint is Unproject for a typed point, on the given elevation plane.
func (p Isometric) UnprojectPoint(
	q gmath.Point[gmath.Projected],
	elevation float64,
) gmath.Point[gmath.Ground] {
	x, y := p.Unproject(q.X, q.Y, elevation)
	return gmath.At[gmath.Ground](x, y)
}

// Affine returns the projection of the ground plane at elevation zero as a transform, so that it
// composes with others. A view turned by a quarter turn, for example, is
// gmath.Rotate(math.Pi/2).Then(projection.Affine()). Elevation is a shift of the result, which
// gmath.Translate(0, -elevation) adds.
func (p Isometric) Affine() gmath.Affine {
	return gmath.Affine{
		XX: p.HalfTileWidth,
		XY: -p.HalfTileWidth,
		YX: p.HalfTileHeight,
		YY: p.HalfTileHeight,
	}
}
