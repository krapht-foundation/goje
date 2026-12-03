package grid_test

import (
	"math/rand/v2"
	"testing"

	"github.com/krapht-foundation/goje/engine/grid"
)

// board is a random board for the tests: a cost per cell, 0 for a wall.
type board struct {
	w, h  int
	costs []int
}

func (b board) cost(x, y int) int { return b.costs[y*b.w+x] }

func randomBoard(rng *rand.Rand) board {
	w, h := 2+rng.IntN(11), 2+rng.IntN(11)
	b := board{w: w, h: h, costs: make([]int, w*h)}
	for i := range b.costs {
		switch r := rng.IntN(10); {
		case r < 2:
			b.costs[i] = 0
		case r < 3:
			b.costs[i] = 1 + rng.IntN(300) // Above 255 counts as 255.
		default:
			b.costs[i] = 1 + rng.IntN(5)
		}
	}
	return b
}

func clamp(c int) int { return min(c, 255) }

// walkable reports whether a cell is inside the board and not a wall.
func (b board) walkable(x, y int) bool {
	return x >= 0 && y >= 0 && x < b.w && y < b.h && b.cost(x, y) > 0
}

var steps = [8][2]int{{1, 0}, {0, 1}, {-1, 0}, {0, -1}, {1, 1}, {-1, 1}, {-1, -1}, {1, -1}}

// allowed reports whether a step from (x, y) by steps[k] is legal.
func (b board) allowed(x, y, k int) bool {
	dx, dy := steps[k][0], steps[k][1]
	if !b.walkable(x+dx, y+dy) {
		return false
	}
	return k < 4 || (b.walkable(x+dx, y) && b.walkable(x, y+dy))
}

func (b board) stepCost(x, y, k int) int {
	c := clamp(b.cost(x+steps[k][0], y+steps[k][1]))
	if k >= 4 {
		return c * 99
	}
	return c * 70
}

// reference returns the cost of the cheapest route from every cell to goal by
// a plain Dijkstra over reversed steps, or -1 where there is none.
func (b board) reference(goals []grid.Cell) []int {
	dist := make([]int, b.w*b.h)
	done := make([]bool, len(dist))
	for i := range dist {
		dist[i] = -1
	}
	for _, g := range goals {
		if b.walkable(g.X, g.Y) {
			dist[g.Y*b.w+g.X] = 0
		}
	}
	for {
		best := -1
		for i, d := range dist {
			if d >= 0 && !done[i] && (best < 0 || d < dist[best]) {
				best = i
			}
		}
		if best < 0 {
			return dist
		}
		done[best] = true
		x, y := best%b.w, best/b.w
		for k := range steps {
			cx, cy := x-steps[k][0], y-steps[k][1]
			if !b.walkable(cx, cy) || !b.allowed(cx, cy, k) {
				continue
			}
			if d := dist[best] + b.stepCost(cx, cy, k); dist[cy*b.w+cx] < 0 || d < dist[cy*b.w+cx] {
				dist[cy*b.w+cx] = d
			}
		}
	}
}

// routeCost checks that route is a chain of legal steps from start and returns its cost.
func routeCost(t *testing.T, b board, start grid.Cell, route []grid.Cell) int {
	t.Helper()
	total, at := 0, start
	for _, c := range route {
		k := -1
		for i, s := range steps {
			if at.X+s[0] == c.X && at.Y+s[1] == c.Y {
				k = i
			}
		}
		if k < 0 || !b.allowed(at.X, at.Y, k) {
			t.Fatalf("illegal step %v to %v", at, c)
		}
		total += b.stepCost(at.X, at.Y, k)
		at = c
	}
	return total
}

func TestWeightedRouteCostMatchesAReferenceDijkstra(t *testing.T) {
	t.Parallel()
	rng := rand.New(rand.NewPCG(40, 1))
	for range 2000 {
		b := randomBoard(rng)
		r := router(t, b.w, b.h)
		goal := grid.Cell{X: rng.IntN(b.w), Y: rng.IntN(b.h)}
		want := b.reference([]grid.Cell{goal})
		for range 4 {
			start := grid.Cell{X: rng.IntN(b.w), Y: rng.IntN(b.h)}
			route, ok := r.AppendWeightedRoute(nil, start, goal, b.cost)
			d := want[start.Y*b.w+start.X]
			switch {
			case !b.walkable(start.X, start.Y) || !b.walkable(goal.X, goal.Y):
				if ok {
					t.Fatalf("route %v to %v through a wall", start, goal)
				}
			case d < 0:
				if ok {
					t.Fatalf("route %v to %v where there is none", start, goal)
				}
			case !ok:
				t.Fatalf("no route %v to %v, reference cost %d", start, goal, d)
			case start == goal:
				if len(route) != 0 {
					t.Fatalf("route of %d steps from a cell to itself", len(route))
				}
			default:
				if got := routeCost(t, b, start, route); got != d || route[len(route)-1] != goal {
					t.Fatalf("route %v to %v costs %d, reference %d", start, goal, got, d)
				}
			}
			again, _ := r.AppendWeightedRoute(nil, start, goal, b.cost)
			if len(again) != len(route) {
				t.Fatalf("a second query found another route")
			}
			for i := range again {
				if again[i] != route[i] {
					t.Fatalf("a second query found another route")
				}
			}
		}
	}
}

func TestWeightedRouteOnAnOpenBoardHasTheOctileLength(t *testing.T) {
	t.Parallel()
	r := router(t, 20, 20)
	open := func(int, int) int { return 1 }
	for _, c := range []struct{ dx, dy int }{{7, 0}, {5, 5}, {9, 3}, {-4, 11}, {0, -8}} {
		start := grid.Cell{X: 8, Y: 8}
		goal := grid.Cell{X: 8 + c.dx, Y: 8 + c.dy}
		route, ok := r.AppendWeightedRoute(nil, start, goal, open)
		diag := min(max(c.dx, -c.dx), max(c.dy, -c.dy))
		straight := max(max(c.dx, -c.dx), max(c.dy, -c.dy)) - diag
		if !ok || len(route) != diag+straight {
			t.Errorf("%v to %v: %d steps, want %d", start, goal, len(route), diag+straight)
		}
	}
}

func TestWeightedRoutePrefersAFastRoadOverAShorterWalk(t *testing.T) {
	t.Parallel()
	r := router(t, 9, 3)
	cost := func(x, y int) int {
		if y == 2 {
			return 1
		}
		return 9 // Swamp.
	}
	route, ok := r.AppendWeightedRoute(nil, grid.Cell{X: 0, Y: 0}, grid.Cell{X: 8, Y: 0}, cost)
	if !ok {
		t.Fatal("no route")
	}
	onRoad := 0
	for _, c := range route {
		if c.Y == 2 {
			onRoad++
		}
	}
	if onRoad < 6 {
		t.Fatalf("only %d of %d steps on the road: %v", onRoad, len(route), route)
	}
}

func TestWeightedRouteNeverCutsACorner(t *testing.T) {
	t.Parallel()
	r := router(t, 3, 3)
	// A wall on the anti-diagonal: the diagonal from the middle to a corner is cut by walls.
	cost := func(x, y int) int {
		if (x == 1 && y == 0) || (x == 0 && y == 1) {
			return 0
		}
		return 1
	}
	if route, ok := r.AppendWeightedRoute(
		nil,
		grid.Cell{X: 0, Y: 0},
		grid.Cell{X: 2, Y: 2},
		cost,
	); ok {
		t.Fatalf("a route %v leaves the cornered start", route)
	}
}

func TestWeightedRoutePreservesTheBufferOnFailure(t *testing.T) {
	t.Parallel()
	r := router(t, 4, 4)
	dst := []grid.Cell{{X: 9, Y: 9}}
	wall := func(x, y int) int {
		if x == 2 {
			return 0
		}
		return 1
	}
	for _, c := range []struct{ start, goal grid.Cell }{
		{grid.Cell{X: 0, Y: 0}, grid.Cell{X: 3, Y: 3}},  // Unreachable.
		{grid.Cell{X: 0, Y: 0}, grid.Cell{X: 2, Y: 1}},  // Blocked goal.
		{grid.Cell{X: 2, Y: 0}, grid.Cell{X: 0, Y: 0}},  // Blocked start.
		{grid.Cell{X: -1, Y: 0}, grid.Cell{X: 0, Y: 0}}, // Outside.
		{grid.Cell{X: 0, Y: 0}, grid.Cell{X: 0, Y: 4}},  // Outside.
	} {
		got, ok := r.AppendWeightedRoute(dst, c.start, c.goal, wall)
		if ok || len(got) != 1 || got[0] != dst[0] {
			t.Errorf("%v to %v: %v, %t", c.start, c.goal, got, ok)
		}
	}
	if got, ok := r.AppendWeightedRoute(dst, grid.Cell{}, grid.Cell{}, wall); !ok || len(got) != 1 {
		t.Errorf("a cell to itself: %v, %t", got, ok)
	}
}

func TestFieldMatchesAReferenceAndWalksToAGoal(t *testing.T) {
	t.Parallel()
	rng := rand.New(rand.NewPCG(40, 2))
	for range 500 {
		b := randomBoard(rng)
		f, err := grid.NewField(b.w, b.h)
		if err != nil {
			t.Fatal(err)
		}
		goals := make([]grid.Cell, 1+rng.IntN(3))
		for i := range goals {
			goals[i] = grid.Cell{X: rng.IntN(b.w), Y: rng.IntN(b.h)}
		}
		f.Build(goals, b.cost)
		want := b.reference(goals)
		isGoal := func(c grid.Cell) bool {
			for _, g := range goals {
				if g == c && b.walkable(g.X, g.Y) {
					return true
				}
			}
			return false
		}
		for y := range b.h {
			for x := range b.w {
				c := grid.Cell{X: x, Y: y}
				d, ok := f.Distance(c)
				if w := want[y*b.w+x]; ok != (w >= 0) || (ok && int(d) != w) {
					t.Fatalf("distance at %v = %d, %t; reference %d", c, d, ok, w)
				}
				if !ok {
					continue
				}
				for at := c; !isGoal(at); {
					step, ok := f.Direction(at)
					if !ok {
						t.Fatalf("no step from %v on the way from %v", at, c)
					}
					next := grid.Cell{X: at.X + step.X, Y: at.Y + step.Y}
					d0, _ := f.Distance(at)
					d1, ok := f.Distance(next)
					if !ok || d1 >= d0 {
						t.Fatalf("step %v to %v does not lower the distance: %d to %d", at, next, d0, d1)
					}
					at = next
				}
			}
		}
	}
}

func TestFieldRebuildEqualsABuildFromScratch(t *testing.T) {
	t.Parallel()
	rng := rand.New(rand.NewPCG(40, 3))
	a, b := randomBoard(rng), randomBoard(rng)
	b.w, b.h, b.costs = a.w, a.h, append(b.costs[:0], make([]int, a.w*a.h)...)
	for i := range b.costs {
		b.costs[i] = 1 + rng.IntN(4)
	}
	goals := []grid.Cell{{X: 0, Y: 0}}
	reused, _ := grid.NewField(a.w, a.h)
	fresh, _ := grid.NewField(a.w, a.h)
	reused.Build(goals, a.cost)
	reused.Build(goals, b.cost)
	fresh.Build(goals, b.cost)
	if reused.Version() != 2 || fresh.Version() != 1 {
		t.Fatalf("versions %d and %d", reused.Version(), fresh.Version())
	}
	for y := range a.h {
		for x := range a.w {
			c := grid.Cell{X: x, Y: y}
			d1, ok1 := reused.Distance(c)
			d2, ok2 := fresh.Distance(c)
			s1, k1 := reused.Direction(c)
			s2, k2 := fresh.Direction(c)
			if d1 != d2 || ok1 != ok2 || s1 != s2 || k1 != k2 {
				t.Fatalf("cell %v differs after a rebuild", c)
			}
		}
	}
}

func TestFieldWithNoUsableGoalIsUnreachable(t *testing.T) {
	t.Parallel()
	f, _ := grid.NewField(3, 3)
	f.Build([]grid.Cell{{X: -1, Y: 0}, {X: 1, Y: 1}}, func(x, y int) int {
		if x == 1 && y == 1 {
			return 0
		}
		return 1
	})
	if _, ok := f.Distance(grid.Cell{}); ok {
		t.Fatal("a cell is reachable with every goal blocked or outside")
	}
	if _, err := grid.NewField(0, 4); err == nil {
		t.Fatal("a field of width 0")
	}
}

func TestWarmWeightedRoutesAndFieldBuildsDoNotAllocate(t *testing.T) {
	rng := rand.New(rand.NewPCG(40, 4))
	b := randomBoard(rng)
	for b.w*b.h < 60 {
		b = randomBoard(rng)
	}
	for i := range b.costs {
		b.costs[i] = 1 + i%3
	}
	r := router(t, b.w, b.h)
	f, _ := grid.NewField(b.w, b.h)
	buf := make([]grid.Cell, 0, b.w*b.h)
	goals := []grid.Cell{{X: b.w - 1, Y: b.h - 1}}
	r.AppendWeightedRoute(buf, grid.Cell{}, goals[0], b.cost)
	f.Build(goals, b.cost)
	if n := testing.AllocsPerRun(20, func() {
		r.AppendWeightedRoute(buf, grid.Cell{}, goals[0], b.cost)
		f.Build(goals, b.cost)
	}); n != 0 {
		t.Fatalf("%v allocations", n)
	}
}
