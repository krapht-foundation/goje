package vision

import "github.com/krapht-foundation/goje/engine/grid"

// CastLit is Cast with a second, smaller radius for the light that the viewer carries. It calls
// visit once for each cell that Cast visits at radius, in the same order, and passes lit as true
// for the cells within lightRadius of origin, by the same test, dx² + dy² ≤ lightRadius². A
// roguelike's torch lights the cells near it, and the player still sees a cell farther away that
// something else lights, such as a lit room across a dark hall, so the game decides from lit and
// from its own light map which of the visited cells to draw. A lightRadius of zero or less lights
// only the origin, and one above radius lights every visited cell. CastLit allocates nothing.
func CastLit(
	origin grid.Cell,
	radius, lightRadius int,
	blocked func(x, y int) bool,
	visit func(x, y int, lit bool),
) {
	limit := lightRadius * lightRadius
	if lightRadius < 0 {
		limit = 0
	}
	Cast(origin, radius, blocked, func(x, y int) {
		dx, dy := x-origin.X, y-origin.Y
		visit(x, y, dx*dx+dy*dy <= limit)
	})
}
