// Package navbench builds the crowd scene that measures and tests M40's
// navigation: a wall across the board with a door in it, and a crowd that
// crosses through the door to the far edge. The scene uses a flow field for the
// way, steering for the crowd, and kinematic movement among bodies, so it is
// the whole stack of the milestone.
package navbench

import (
	"fmt"

	"github.com/krapht-foundation/goje/engine/collide"
	"github.com/krapht-foundation/goje/engine/fixed"
	"github.com/krapht-foundation/goje/engine/grid"
	"github.com/krapht-foundation/goje/engine/steer"
)

const (
	// AgentSize is the side of an agent's square footprint, in raw units: half a tile.
	AgentSize fixed.Num = fixed.One / 2
	// Speed is how far an agent walks in a tick at most, in raw units.
	Speed fixed.Num = 24

	spacing    fixed.Num = fixed.One * 3 / 4 // Between agents at the start.
	wallTop              = 8                 // Pixels; the walls and bodies share a vertical extent.
	idBase               = 1                 // Agent IDs; wall IDs start at wallBase.
	wallBase             = 1 << 20
	agentLayer           = 1
	wallCost             = 6 // The cost of a cell beside a wall; other cells cost 1.
)

// Doorway is the scene. Create it with NewDoorway and advance it with Step.
type Doorway struct {
	width, height int
	doorWidth     int
	wallX         int // The column of the wall.
	doorTop       int // The first row of the door.
	open          bool

	blocked []bool // Wall cells; the door's cells are included while it is closed.
	world   *collide.World
	bodies  *collide.Bodies
	field   *grid.Field
	crowd   *steer.Crowd
	cost    func(x, y int) int
	goals   []grid.Cell // The right edge, for agents that walk east.
	back    *grid.Field // The way west, to the left edge.
	east    int         // Agents with an index below this walk east.

	shapes []collide.Shape // Each agent's body, by index; IDs ascend with the index.
	slots  []fixed.Vec2    // Where each agent ends up, far to near the wall in the order the columns cross.
	agents []steer.Agent
	out    []fixed.Vec2
	tick   uint64
	off    bool // Steering is off: agents walk at the velocity they prefer.

	// Progress tracking: each agent's lowest field distance and the ticks since it improved.
	best     []int32
	stalled  []int
	maxStall int
}

// NewDoorway builds a board of width by height tiles with a wall across its
// middle and a door of doorWidth tiles in the wall, open. east agents stand in a
// dense block on the left and walk through the door to the right, and then west
// agents stand in a dense block on the right and walk through it to the left,
// the other way. Their IDs ascend in that order. The board is at most 128 tiles
// on a side.
func NewDoorway(width, height, doorWidth, east, west int) (*Doorway, error) {
	agents := east + west
	if width < 8 || height < 4 || doorWidth < 1 || doorWidth >= height-1 || east < 0 || west < 0 {
		return nil, fmt.Errorf(
			"navbench: a %d×%d board with a door of %d and %d agents",
			width,
			height,
			doorWidth,
			agents,
		)
	}
	d := &Doorway{
		east: east, width: width, height: height, doorWidth: doorWidth,
		wallX: width / 2, doorTop: (height - doorWidth) / 2, open: true,
		blocked: make([]bool, width*height),
	}
	for y := range height {
		d.blocked[y*width+d.wallX] = y < d.doorTop || y >= d.doorTop+doorWidth
	}
	d.cost = func(x, y int) int {
		if d.blocked[y*d.width+x] {
			return 0
		}
		// Cells next to a wall cost more, so that routes keep to the middle of a lane
		// and line up with a door before they reach it.
		for _, n := range [...][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
			if nx, ny := x+n[0], y+n[1]; nx >= 0 && ny >= 0 && nx < d.width && ny < d.height &&
				d.blocked[ny*d.width+nx] {
				return wallCost
			}
		}
		return 1
	}
	for y := range height {
		d.goals = append(d.goals, grid.Cell{X: width - 1, Y: y})
	}
	var err error
	if d.back, err = grid.NewField(width, height); err != nil {
		return nil, err
	}
	if d.bodies, err = collide.NewBodies(width, height); err != nil {
		return nil, err
	}
	if d.field, err = grid.NewField(width, height); err != nil {
		return nil, err
	}
	if d.crowd, err = steer.New(agents); err != nil {
		return nil, err
	}
	if buildErr := d.rebuild(); buildErr != nil {
		return nil, buildErr
	}
	if placeErr := d.place(agents); placeErr != nil {
		return nil, placeErr
	}
	return d, nil
}

// rebuild makes the world and the field from the current walls.
func (d *Doorway) rebuild() error {
	var solids []collide.Shape
	for i, wall := range d.blocked {
		if !wall {
			continue
		}
		x, y := i%d.width, i/d.width
		solids = append(solids, collide.Shape{
			ID: wallBase + uint64(i), Vertical: collide.Interval{Top: wallTop},
			Footprint: fixed.Rect{
				Min: fixed.Vec2{X: fixed.FromInt(x), Y: fixed.FromInt(y)},
				Max: fixed.Vec2{X: fixed.FromInt(x + 1), Y: fixed.FromInt(y + 1)},
			},
		})
	}
	world, err := collide.New(d.width, d.height, solids, nil)
	if err != nil {
		return err
	}
	d.world = world
	d.field.Build(d.goals, d.cost)
	west := make([]grid.Cell, len(d.goals))
	for i, g := range d.goals {
		west[i] = grid.Cell{X: 0, Y: g.Y}
	}
	d.back.Build(west, d.cost)
	return nil
}

// place puts the agents in columns beside the wall, by ascending ID.
func (d *Doorway) place(n int) error {
	rows := int(fixed.FromInt(d.height-2) / spacing)
	d.shapes = make([]collide.Shape, n)
	d.slots = make([]fixed.Vec2, n)
	d.agents = make([]steer.Agent, n)
	d.out = make([]fixed.Vec2, n)
	d.best = make([]int32, n)
	d.stalled = make([]int, n)
	for i := range n {
		group, count := i, d.east
		if i >= d.east {
			group, count = i-d.east, n-d.east
		}
		col, row := group/rows, group%rows
		lastCol := max(count-1, 0) / rows
		at := fixed.Vec2{
			X: fixed.FromInt(2) + spacing*fixed.Num(col), // #nosec G115 -- a few hundred columns at most.
			Y: fixed.FromInt(1) + spacing*fixed.Num(row), // #nosec G115 -- at most the rows of a board.
		}
		back := fixed.Num(lastCol - col) // #nosec G115 -- a few hundred columns at most.
		slot := fixed.Vec2{
			X: fixed.FromInt(d.width-2) - spacing*back - AgentSize/2,
			Y: at.Y + AgentSize/2,
		}
		if i >= d.east { // The west-bound block mirrors the east-bound one.
			at.X = fixed.FromInt(d.width) - at.X - AgentSize
			slot.X = fixed.FromInt(d.width) - slot.X
		}
		if at.X+AgentSize >= fixed.FromInt(d.wallX) && at.X <= fixed.FromInt(d.wallX+1) {
			return fmt.Errorf("navbench: %d agents do not fit beside the wall", n)
		}
		d.slots[i] = slot
		d.shapes[i] = collide.Shape{
			ID:        idBase + uint64(i), // #nosec G115 -- non-negative.
			Footprint: fixed.Rect{Min: at, Max: fixed.Vec2{X: at.X + AgentSize, Y: at.Y + AgentSize}},
			Vertical:  collide.Interval{Top: wallTop},
			Layer:     agentLayer,
		}
		d.best[i] = 1<<31 - 1
		if err := d.bodies.Set(d.shapes[i]); err != nil {
			return err
		}
	}
	return nil
}

// Width and Height return the board size in tiles.
func (d *Doorway) Width() int  { return d.width }
func (d *Doorway) Height() int { return d.height }

// Tick returns the number of steps taken.
func (d *Doorway) Tick() uint64 { return d.tick }

// Agents returns the agents' bodies in ascending ID order. The caller must not change it.
func (d *Doorway) Agents() []collide.Shape { return d.shapes }

// Field returns the flow field the agents follow, for drawing. The caller must not build it.
func (d *Doorway) Field() *grid.Field { return d.field }

// Wall reports whether the cell holds a wall, or the door while it is closed.
func (d *Doorway) Wall(x, y int) bool { return d.blocked[y*d.width+x] }

// DoorOpen reports whether the door is open.
func (d *Doorway) DoorOpen() bool { return d.open }

// DoorRows returns the first row of the door and the number of rows it has. The door is in the wall
// column.
func (d *Doorway) DoorRows() (top, rows int) { return d.doorTop, d.doorWidth }

// WallColumn returns the column of the wall.
func (d *Doorway) WallColumn() int { return d.wallX }

// SetDoor opens or closes the door and rebuilds the field, so that the crowd
// finds the way around, or has none. Closing is refused, and false returned,
// while an agent overlaps the door's cells. Opening, and closing a door that is
// already closed, always succeed.
func (d *Doorway) SetDoor(open bool) (bool, error) {
	if open == d.open {
		return true, nil
	}
	if !open {
		rect := fixed.Rect{
			Min: fixed.Vec2{X: fixed.FromInt(d.wallX), Y: fixed.FromInt(d.doorTop)},
			Max: fixed.Vec2{X: fixed.FromInt(d.wallX + 1), Y: fixed.FromInt(d.doorTop + d.doorWidth)},
		}
		if len(d.bodies.Overlaps(nil, rect, collide.Interval{Top: wallTop})) > 0 {
			return false, nil
		}
	}
	for y := d.doorTop; y < d.doorTop+d.doorWidth; y++ {
		d.blocked[y*d.width+d.wallX] = !open
	}
	d.open = open
	return true, d.rebuild()
}

// Crossed reports whether agent i is at least six tiles beyond the wall, on the side it was heading
// for.
func (d *Doorway) Crossed(i int) bool {
	fp := d.shapes[i].Footprint
	if i < d.east {
		return fp.Min.X >= fixed.FromInt(d.wallX+6)
	}
	return fp.Max.X <= fixed.FromInt(d.wallX-5)
}

// SetSteering turns steering on, which is the default, or off. With it off every agent walks
// at the velocity it prefers and only collision keeps agents apart. It exists so that a check
// can show that the crowd needs steering.
func (d *Doorway) SetSteering(on bool) { d.off = !on }

// Arrived returns how many agents have crossed.
func (d *Doorway) Arrived() int {
	n := 0
	for i := range d.shapes {
		if d.Crossed(i) {
			n++
		}
	}
	return n
}

// MaxStall returns the most ticks an agent that had not yet crossed went
// without a new lowest distance to the goal, over the whole run.
func (d *Doorway) MaxStall() int { return d.maxStall }

// Step advances the crowd one tick: every agent reads the field, steering turns
// the preferred velocities into safe ones, and the agents move in ID order.
func (d *Doorway) Step() error {
	for i := range d.shapes {
		fp := d.shapes[i].Footprint
		center := fixed.Vec2{X: (fp.Min.X + fp.Max.X) / 2, Y: (fp.Min.Y + fp.Max.Y) / 2}
		cell := grid.Cell{X: center.X.Floor(), Y: center.Y.Floor()}
		field, past := d.field, center.X >= fixed.FromInt(d.wallX+2)
		if i >= d.east {
			field, past = d.back, center.X <= fixed.FromInt(d.wallX-1)
		}
		dist, _ := field.Distance(cell)
		a := &d.agents[i]
		*a = steer.Agent{
			ID: d.shapes[i].ID, Pos: center, Radius: AgentSize / 2, MaxSpeed: Speed, Rank: dist,
		}
		if past { // Past the door: walk to the slot and stop there.
			if to := d.slots[i].Sub(center); to.Length() > Speed/2 {
				a.Preferred = to.WithLength(Speed)
			}
			continue
		}
		if step, ok := field.Direction(cell); ok {
			target := fixed.Vec2{
				X: fixed.FromInt(
					cell.X+step.X,
				) + fixed.One/2,
				Y: fixed.FromInt(cell.Y+step.Y) + fixed.One/2,
			}
			a.Preferred = target.Sub(center).WithLength(Speed)
		}
		if !d.Crossed(i) {
			if dist < d.best[i] {
				d.best[i], d.stalled[i] = dist, 0
			} else {
				d.stalled[i]++
				d.maxStall = max(d.maxStall, d.stalled[i])
			}
		}
	}
	if d.off {
		for i := range d.agents {
			d.out[i] = d.agents[i].Preferred
		}
	} else if err := d.crowd.Step(d.agents, d.out, steer.Config{}); err != nil {
		return err
	}
	for i := range d.shapes {
		result, err := d.world.MoveAmong(d.bodies, d.shapes[i], d.out[i].X, d.out[i].Y)
		if err != nil {
			return fmt.Errorf("navbench: move agent %d: %w", d.shapes[i].ID, err)
		}
		d.shapes[i] = result.Body
		if err := d.bodies.Set(result.Body); err != nil {
			return err
		}
	}
	d.tick++
	return nil
}

// Hash returns a digest of every agent's position, the door, and the tick.
func (d *Doorway) Hash() uint64 {
	h := uint64(14695981039346656037)
	mix := func(v uint64) { h = (h ^ v) * 1099511628211 }
	mix(d.tick)
	mix(boolBits(d.open))
	for i := range d.shapes {
		mix(uint64(uint32(d.shapes[i].Footprint.Min.X))) // #nosec G115 -- the bits are kept.
		mix(uint64(uint32(d.shapes[i].Footprint.Min.Y))) // #nosec G115 -- the bits are kept.
	}
	return h
}

func boolBits(v bool) uint64 {
	if v {
		return 1
	}
	return 0
}
