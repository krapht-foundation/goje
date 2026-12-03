package grid

import (
	"fmt"
	"slices"
)

// Step costs and limits of weighted routes and fields. A step costs the cost of
// the cell it enters times cardinalCost, or times diagonalCost for a diagonal
// step. 99/70 is within 0.01% of the square root of 2, and the sum over a
// route of at most 128×128 cells of costs up to maxCost stays inside int32.
const (
	cardinalCost = 70
	diagonalCost = 99
	maxCost      = 255
)

// neighbors lists the steps of a search in the order that breaks ties: +X, +Y,
// −X, −Y, then +X+Y, −X+Y, −X−Y, +X−Y.
var neighbors = [8]struct{ dx, dy int }{
	{1, 0}, {0, 1}, {-1, 0}, {0, -1}, {1, 1}, {-1, 1}, {-1, -1}, {1, -1},
}

// unseen marks a cell no search has reached.
const unseen = -1

// entry is a node of the open set. f is the estimated total cost and g the
// cost so far; a search leaves stale entries in the heap and skips them.
type entry struct{ f, g, cell int32 }

func (a entry) before(b entry) bool {
	if a.f != b.f {
		return a.f < b.f
	}
	if a.g != b.g {
		return a.g < b.g
	}
	return a.cell < b.cell
}

// search is the reusable storage of a weighted route or a flow field build.
type search struct {
	dist   []int32
	parent []int32
	closed []bool
	heap   []entry
}

func newSearch(cells int) *search {
	return &search{
		dist: make([]int32, cells), parent: make([]int32, cells), closed: make([]bool, cells),
	}
}

func (s *search) reset() {
	for i := range s.dist {
		s.dist[i] = unseen
	}
	clear(s.closed)
	s.heap = s.heap[:0]
}

func (s *search) push(e entry) {
	s.heap = append(s.heap, e)
	for i := len(s.heap) - 1; i > 0; {
		p := (i - 1) / 2
		if !s.heap[i].before(s.heap[p]) {
			break
		}
		s.heap[i], s.heap[p] = s.heap[p], s.heap[i]
		i = p
	}
}

func (s *search) pop() entry {
	top := s.heap[0]
	last := len(s.heap) - 1
	s.heap[0] = s.heap[last]
	s.heap = s.heap[:last]
	for i := 0; ; {
		l, r, m := 2*i+1, 2*i+2, i
		if l < last && s.heap[l].before(s.heap[m]) {
			m = l
		}
		if r < last && s.heap[r].before(s.heap[m]) {
			m = r
		}
		if m == i {
			return top
		}
		s.heap[i], s.heap[m] = s.heap[m], s.heap[i]
		i = m
	}
}

// stepCost returns the cost of entering a cell of the given cost by neighbor
// k, which is diagonal from index 4.
func stepCost(cost int32, k int) int32 {
	if k >= 4 {
		return cost * diagonalCost
	}
	return cost * cardinalCost
}

// costOf returns the cost of a cell, 0 if it is blocked, clamped to maxCost.
func costOf(f func(x, y int) int, x, y int) int32 {
	return int32(
		min(f(x, y), maxCost),
	) // #nosec G115 -- clamped to 255; a negative cost is blocked below.
}

// octile returns a lower bound of the cost of a route over dx by dy cells.
func octile(dx, dy int) int32 {
	dx, dy = max(dx, -dx), max(dy, -dy)
	return int32(
		cardinalCost*(dx+dy) - (2*cardinalCost-diagonalCost)*min(dx, dy),
	) // #nosec G115 -- at most 70·256.
}

// AppendWeightedRoute appends a cheapest route from start to goal, found by
// A*. A step costs the cost of the cell it enters times 70, or times 99 for a
// diagonal step, which is allowed only when both cells it passes between are
// walkable. A cost of 0 or less blocks a cell, and a cost above 255 counts as
// 255. The route excludes start and includes goal. Equal-cost routes are
// chosen by a fixed rule, so the result is the same on every target. Invalid,
// blocked, and unreachable endpoints return dst unchanged and false, and a
// walkable start equal to goal succeeds without appending. cost must be
// non-nil and stable during the search; it is called only for cells in
// bounds. The first call allocates the search storage, and later calls with
// room in dst allocate nothing.
func (r *Router) AppendWeightedRoute(
	dst []Cell,
	start, goal Cell,
	cost func(x, y int) int,
) ([]Cell, bool) {
	if !r.contains(start) || !r.contains(goal) || costOf(cost, start.X, start.Y) <= 0 {
		return dst, false
	}
	if start == goal {
		return dst, true
	}
	if costOf(cost, goal.X, goal.Y) <= 0 {
		return dst, false
	}
	if r.search == nil {
		r.search = newSearch(r.width * r.height)
	}
	s := r.search
	s.reset()
	from, to := int32(
		start.Y*r.width+start.X,
	), int32(
		goal.Y*r.width+goal.X,
	) // #nosec G115 -- at most 16,384 cells.
	s.dist[from], s.parent[from] = 0, from
	s.push(entry{f: octile(goal.X-start.X, goal.Y-start.Y), cell: from})
	for len(s.heap) > 0 {
		e := s.pop()
		if s.closed[e.cell] || e.g != s.dist[e.cell] {
			continue
		}
		s.closed[e.cell] = true
		if e.cell == to {
			return r.appendWeighted(dst, to), true
		}
		x, y := int(e.cell)%r.width, int(e.cell)/r.width
		for k, n := range neighbors {
			next := Cell{X: x + n.dx, Y: y + n.dy}
			if !r.contains(next) {
				continue
			}
			c := costOf(cost, next.X, next.Y)
			if c <= 0 || (k >= 4 && (!r.walkableBy(cost, x+n.dx, y) || !r.walkableBy(cost, x, y+n.dy))) {
				continue
			}
			index := int32(next.Y*r.width + next.X) // #nosec G115 -- at most 16,384 cells.
			g := e.g + stepCost(c, k)
			if s.closed[index] || (s.dist[index] != unseen && g >= s.dist[index]) {
				continue
			}
			s.dist[index], s.parent[index] = g, e.cell
			s.push(entry{f: g + octile(goal.X-next.X, goal.Y-next.Y), g: g, cell: index})
		}
	}
	return dst, false
}

func (r *Router) walkableBy(cost func(x, y int) int, x, y int) bool {
	return r.contains(Cell{X: x, Y: y}) && costOf(cost, x, y) > 0
}

func (r *Router) appendWeighted(dst []Cell, goal int32) []Cell {
	length := 0
	for c := goal; r.search.parent[c] != c; c = r.search.parent[c] {
		length++
	}
	end := len(dst) + length
	dst = slices.Grow(dst, length)[:end]
	for i, c := end-1, goal; i >= end-length; i, c = i-1, r.search.parent[c] {
		dst[i] = Cell{X: int(c) % r.width, Y: int(c) / r.width}
	}
	return dst
}

// Field is a flow field: for every cell of a board, the cost of the cheapest
// route to the nearest goal and the first step of a walk toward it. Create it
// with NewField and fill it with Build. One build serves any number of agents.
type Field struct {
	s       *search
	width   int
	height  int
	cost    []int32 // The cost of each cell at the last Build; 0 if blocked.
	dir     []int8  // Index into neighbors of the step from each cell, or -1.
	open    []uint64
	version uint64
}

// NewField allocates a field for a board of 1–128 cells on each side.
func NewField(width, height int) (*Field, error) {
	if width < 1 || height < 1 || width > maxSide || height > maxSide {
		return nil, fmt.Errorf("grid size %d×%d: dimensions must be 1–%d", width, height, maxSide)
	}
	cells := width * height
	f := &Field{
		s: newSearch(cells), width: width, height: height,
		cost: make([]int32, cells), dir: make([]int8, cells),
	}
	for i := range f.dir {
		f.dir[i] = -1
	}
	for i := range f.s.dist {
		f.s.dist[i] = unseen
	}
	return f, nil
}

// Version returns the number of builds so far. A game compares it with the
// version it last used to know that the field changed.
func (f *Field) Version() uint64 { return f.version }

// Build fills the field by a search from every goal that is in bounds and
// walkable, all at distance 0, and increases Version. A cell's distance is the
// cost of the cheapest route from it to the nearest goal, with the goal's own
// cost included and the cell's own cost not, under the step costs and the
// corner rule of AppendWeightedRoute. With no usable goal, every cell is
// unreachable. cost must be non-nil; it is called once for every cell. A warm
// Build allocates nothing.
func (f *Field) Build(goals []Cell, cost func(x, y int) int) {
	f.version++
	dist, closed := f.s.dist, f.s.closed
	for i := range dist {
		dist[i] = unseen
	}
	clear(closed)
	f.open = f.open[:0]
	for i := range f.cost {
		f.cost[i] = max(costOf(cost, i%f.width, i/f.width), 0)
		f.dir[i] = -1
	}
	for _, g := range goals {
		if g.X < 0 || g.Y < 0 || g.X >= f.width || g.Y >= f.height {
			continue
		}
		index := g.Y*f.width + g.X
		if f.cost[index] > 0 && dist[index] != 0 {
			dist[index] = 0
			f.push(uint64(index)) // #nosec G115 -- non-negative.
		}
	}
	w := f.width
	for len(f.open) > 0 {
		key := f.pop()
		cell := int(uint32(key)) // #nosec G115 -- the low half holds the cell.
		d := int32(key >> 32)    // #nosec G115 -- distances are below 2^31.
		if closed[cell] || d != dist[cell] {
			continue
		}
		closed[cell] = true
		x, y := cell%w, cell/w
		enter := f.cost[cell]
		// A neighbor c steps onto this cell, which costs this cell's cost.
		for k, n := range neighbors {
			cx, cy := x-n.dx, y-n.dy
			if cx < 0 || cy < 0 || cx >= w || cy >= f.height {
				continue
			}
			index := cy*w + cx
			if f.cost[index] <= 0 || closed[index] {
				continue
			}
			if k >= 4 && (f.cost[cy*w+x] <= 0 || f.cost[y*w+cx] <= 0) {
				continue
			}
			g := d + stepCost(enter, k)
			if dist[index] != unseen && g >= dist[index] {
				continue
			}
			dist[index] = g
			f.push(uint64(g)<<32 | uint64(index)) // #nosec G115 -- non-negative.
		}
	}
	for i := range f.dir {
		f.dir[i] = f.bestStep(i)
	}
}

// push and pop keep f.open as a binary min-heap of keys made of the distance in
// the high half and the cell in the low half, so that equal distances order by cell.
func (f *Field) push(key uint64) {
	f.open = append(f.open, key)
	for i := len(f.open) - 1; i > 0; {
		p := (i - 1) / 2
		if f.open[i] >= f.open[p] {
			break
		}
		f.open[i], f.open[p] = f.open[p], f.open[i]
		i = p
	}
}

func (f *Field) pop() uint64 {
	top, last := f.open[0], len(f.open)-1
	f.open[0] = f.open[last]
	f.open = f.open[:last]
	for i := 0; ; {
		l, m := 2*i+1, i
		if l < last && f.open[l] < f.open[m] {
			m = l
		}
		if l+1 < last && f.open[l+1] < f.open[m] {
			m = l + 1
		}
		if m == i {
			return top
		}
		f.open[i], f.open[m] = f.open[m], f.open[i]
		i = m
	}
}

func (f *Field) walkable(x, y int) bool {
	return x >= 0 && y >= 0 && x < f.width && y < f.height && f.cost[y*f.width+x] > 0
}

// bestStep returns the neighbor of a reachable cell that has the smallest
// distance, with ties broken in neighbor order, and -1 for a goal.
func (f *Field) bestStep(index int) int8 {
	d := f.s.dist[index]
	if d <= 0 {
		return -1
	}
	x, y := index%f.width, index/f.width
	best, bestDist := int8(-1), d
	for k, n := range neighbors {
		nx, ny := x+n.dx, y+n.dy
		if !f.walkable(nx, ny) || (k >= 4 && (!f.walkable(nx, y) || !f.walkable(x, ny))) {
			continue
		}
		if nd := f.s.dist[ny*f.width+nx]; nd != unseen && nd < bestDist {
			best, bestDist = int8(k), nd // #nosec G115 -- k is at most 7.
		}
	}
	return best
}

// Distance returns the cost of the cheapest route from c to the nearest goal.
// It reports false for a cell that is outside the board, blocked, or
// unreachable.
func (f *Field) Distance(c Cell) (int32, bool) {
	if c.X < 0 || c.Y < 0 || c.X >= f.width || c.Y >= f.height {
		return 0, false
	}
	d := f.s.dist[c.Y*f.width+c.X]
	return d, d != unseen
}

// Direction returns the step {dx, dy} from c to the neighbor with the smallest
// distance, among those the corner rule allows, with ties broken in the order
// +X, +Y, −X, −Y, +X+Y, −X+Y, −X−Y, +X−Y. It reports false for a goal, for an
// unreachable or blocked cell, and for a cell outside the board. A walk that
// takes Direction at every cell strictly lowers Distance and ends at a goal.
func (f *Field) Direction(c Cell) (Cell, bool) {
	if c.X < 0 || c.Y < 0 || c.X >= f.width || c.Y >= f.height {
		return Cell{}, false
	}
	k := f.dir[c.Y*f.width+c.X]
	if k < 0 {
		return Cell{}, false
	}
	return Cell{X: neighbors[k].dx, Y: neighbors[k].dy}, true
}
