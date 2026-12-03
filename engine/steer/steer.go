// Package steer turns the velocities that agents prefer into velocities that
// keep them apart. It is local steering for crowds: separation from agents that
// overlap, avoidance of agents whose paths cross soon, and yielding to agents
// that go first. It is a pure function of the agents, in exact integer
// arithmetic, so a replay, a save, and an online match need nothing from it.
// It never moves a body; the game applies the velocities it returns.
//
// Positions, radii, and speeds must stay under 2^24 raw units, which is 65,536
// tiles, so that the squares of distances fit in 64 bits.
// See specs/navigation-m40.md.
package steer

import (
	"errors"
	"fmt"
	"math"

	"github.com/krapht-foundation/goje/engine/fixed"
)

// Defaults for the zero values of Config.
const (
	DefaultHorizon            = 24
	DefaultMargin   fixed.Num = fixed.One / 16
	DefaultStrength fixed.Num = fixed.One

	maxAgents  = 65535
	bucketSide = 65 // Buckets on a side at most, so that storage is fixed.
	maxBuckets = bucketSide * bucketSide
)

var (
	// ErrOrder is returned for agents that are not in strictly ascending ID order.
	ErrOrder = errors.New("steer: agents are not in strictly ascending ID order")
	// ErrConfig is returned for a negative configuration value.
	ErrConfig = errors.New("steer: negative configuration value")
	// ErrAgents is returned for more agents than a Crowd was sized for, and
	// for an out slice that does not have the length of the agents.
	ErrAgents = errors.New("steer: wrong number of agents")
)

// Agent is one walker. Positions and lengths are in tiles and speeds in tiles
// per tick, as fixed.Num values.
type Agent struct {
	ID        uint64
	Pos       fixed.Vec2
	Radius    fixed.Num
	Preferred fixed.Vec2 // The velocity the agent wants, from a route or a flow field.
	MaxSpeed  fixed.Num
	// Rank decides who goes first at a meeting: a lower rank goes first, and
	// equal ranks go in ID order. A game sets it to the agent's distance to its
	// goal, so that the agent nearest the goal goes first.
	Rank int32
}

// Config tunes Step. A zero value selects the default.
type Config struct {
	Horizon  int       // Ticks to look ahead. Default 24.
	Margin   fixed.Num // Tiles added to the sum of two radii. Default 1/16.
	Strength fixed.Num // Avoidance as a fraction of MaxSpeed. Default 1.
}

func (c Config) resolve() (Config, error) {
	if c.Horizon < 0 || c.Margin < 0 || c.Strength < 0 {
		return c, ErrConfig
	}
	if c.Horizon == 0 {
		c.Horizon = DefaultHorizon
	}
	if c.Margin == 0 {
		c.Margin = DefaultMargin
	}
	if c.Strength == 0 {
		c.Strength = DefaultStrength
	}
	return c, nil
}

// Crowd holds the storage that Step reuses. It must not be copied or used
// concurrently.
type Crowd struct {
	agents int
	start  []int32 // Bucket b holds order[start[b]:start[b+1]].
	cursor []int32
	order  []int32
	bucket []int32
}

// New allocates a Crowd for up to n agents, at most 65,535.
func New(n int) (*Crowd, error) {
	if n < 0 || n > maxAgents {
		return nil, fmt.Errorf("steer: %d agents: must be 0–%d", n, maxAgents)
	}
	return &Crowd{
		agents: n,
		start:  make([]int32, maxBuckets+1),
		cursor: make([]int32, maxBuckets),
		order:  make([]int32, n),
		bucket: make([]int32, n),
	}, nil
}

// grid is the bucket grid of one Step.
type grid struct {
	cols, rows int
	size       int64 // Bucket side in raw units.
	minX, minY int64
}

// Step writes into out[i] the velocity for agents[i]. The agents must be in
// strictly ascending ID order, and out must have the length of agents. For
// each agent, over the neighbors it may meet within the horizon:
//
//  1. Separation pushes the agent away from a neighbor it overlaps, with the
//     margin counted in, by the overlap: in full if it ranks after the
//     neighbor, not at all if it ranks before, and in half if they rank alike.
//  2. Avoidance adds a velocity sideways, away from where a neighbor ahead will
//     be at the closest approach, and to the right if it will be dead ahead. It
//     applies to a neighbor that comes the other way or ranks before the agent.
//     It is as large as Strength·MaxSpeed when the paths cross now and falls to
//     nothing at the horizon, and the sum is at most Strength·MaxSpeed, so two
//     agents that meet head on pass on each other's right.
//  3. Yielding scales the preferred velocity by the time left before the paths
//     cross, as a fraction of the horizon, when the neighbor ranks before the
//     agent. Within 60° of head on the scale falls below zero, and the agent
//     backs off, which is what lets a crowd out of a doorway that two crowds
//     meet in.
//
// The preferred velocity scaled by the yielding, the avoidance, and the
// separation are added, and the sum is clamped to MaxSpeed. A warm Step
// allocates nothing.
func (c *Crowd) Step(agents []Agent, out []fixed.Vec2, cfg Config) error {
	cfg, err := cfg.resolve()
	if err != nil {
		return err
	}
	if len(agents) > c.agents || len(out) != len(agents) {
		return ErrAgents
	}
	for i := 1; i < len(agents); i++ {
		if agents[i].ID <= agents[i-1].ID {
			return ErrOrder
		}
	}
	if len(agents) == 0 {
		return nil
	}
	g := c.fill(agents, cfg)
	for i := range agents {
		out[i] = c.one(agents, i, g, cfg)
	}
	return nil
}

// fill sorts the agents into square buckets as wide as two agents can be and
// still meet within the horizon.
func (c *Crowd) fill(agents []Agent, cfg Config) grid {
	var maxSpeed, maxRadius int64
	g := grid{minX: int64(agents[0].Pos.X), minY: int64(agents[0].Pos.Y)}
	maxX, maxY := g.minX, g.minY
	for i := range agents {
		a := &agents[i]
		g.minX, maxX = min(g.minX, int64(a.Pos.X)), max(maxX, int64(a.Pos.X))
		g.minY, maxY = min(g.minY, int64(a.Pos.Y)), max(maxY, int64(a.Pos.Y))
		maxSpeed = max(maxSpeed, int64(a.MaxSpeed), int64(a.Preferred.Length()))
		maxRadius = max(maxRadius, int64(a.Radius))
	}
	// Two agents close at twice the top speed.
	g.size = max(
		2*maxSpeed*int64(cfg.Horizon)+2*maxRadius+int64(cfg.Margin),
		max(maxX-g.minX, maxY-g.minY)/(bucketSide-1)+1,
	)
	g.cols, g.rows = int((maxX-g.minX)/g.size)+1, int((maxY-g.minY)/g.size)+1
	buckets := g.cols * g.rows
	clear(c.start[:buckets+1])
	for i := range agents {
		b := int32(
			(int64(agents[i].Pos.Y)-g.minY)/g.size*int64(g.cols) + (int64(agents[i].Pos.X)-g.minX)/g.size,
		) // #nosec G115 -- at most 65×65 buckets.
		c.bucket[i] = b
		c.start[b+1]++
	}
	for b := 1; b <= buckets; b++ {
		c.start[b] += c.start[b-1]
	}
	copy(c.cursor[:buckets], c.start[:buckets])
	for i := range agents {
		b := c.bucket[i]
		c.order[c.cursor[b]] = int32(i) // #nosec G115 -- at most 65,535 agents.
		c.cursor[b]++
	}
	return g
}

// goesBefore reports whether a ranks ahead of b.
func goesBefore(a, b *Agent) bool {
	return a.Rank < b.Rank || (a.Rank == b.Rank && a.ID < b.ID)
}

func sat(v int64) fixed.Num { return fixed.Num(min(max(v, math.MinInt32), math.MaxInt32)) }

func (c *Crowd) one(agents []Agent, i int, g grid, cfg Config) fixed.Vec2 {
	a := &agents[i]
	ax, ay := int64(a.Pos.X), int64(a.Pos.Y)
	px, py := int64(a.Preferred.X), int64(a.Preferred.Y)
	moving := px != 0 || py != 0
	horizon := int64(cfg.Horizon)
	var sepX, sepY, avoidX, avoidY int64
	yield := horizon
	bx, by := int((ax-g.minX)/g.size), int((ay-g.minY)/g.size)
	for ny := max(by-1, 0); ny <= min(by+1, g.rows-1); ny++ {
		for nx := max(bx-1, 0); nx <= min(bx+1, g.cols-1); nx++ {
			b := ny*g.cols + nx
			for k := c.start[b]; k < c.start[b+1]; k++ {
				j := int(c.order[k])
				if j == i {
					continue
				}
				o := &agents[j]
				rx, ry := int64(o.Pos.X)-ax, int64(o.Pos.Y)-ay
				reach := int64(a.Radius) + int64(o.Radius) + int64(cfg.Margin)
				if d2 := rx*rx + ry*ry; d2 < reach*reach {
					x, y := separation(a, o, rx, ry, reach, moving)
					sepX, sepY = sepX+x, sepY+y
				}
				if !moving {
					continue
				}
				vx, vy := int64(o.Preferred.X)-px, int64(o.Preferred.Y)-py
				pv := rx*vx + ry*vy
				// Only a neighbor ahead can be met, and only if it comes the other way or goes
				// first. A neighbor that goes the same way and goes second is the one that
				// reacts, so a leader at a doorway is not pushed off its line.
				ox, oy := int64(o.Preferred.X), int64(o.Preferred.Y)
				dot := px*ox + py*oy
				if pv >= 0 || rx*px+ry*py <= 0 || (dot >= 0 && !goesBefore(o, a)) {
					continue
				}
				// The tick of closest approach, rounded down, within the horizon.
				t := min(-pv/(vx*vx+vy*vy), horizon)
				cx, cy := rx+vx*t, ry+vy*t
				if t >= horizon || cx*cx+cy*cy >= reach*reach {
					continue
				}
				// Steer away from where the neighbor will be, to the right if it is dead ahead.
				side := fixed.Vec2{X: sat(-py), Y: sat(px)}
				if px*cy-py*cx > 0 {
					side = side.Neg()
				}
				side = side.WithLength(
					sat(int64(a.MaxSpeed) * int64(cfg.Strength) / int64(fixed.One) * (horizon - t) / horizon),
				)
				avoidX, avoidY = avoidX+int64(side.X), avoidY+int64(side.Y)
				if goesBefore(o, a) {
					if 4*dot*dot > (px*px+py*py)*(ox*ox+oy*oy) &&
						dot < 0 { // Within 60° of head on: back off.
						yield = min(yield, 3*t-horizon)
					} else {
						yield = min(yield, t)
					}
				}
			}
		}
	}
	if m := int64(
		cfg.Strength,
	) * int64(
		a.MaxSpeed,
	) / int64(
		fixed.One,
	); avoidX*avoidX+avoidY*avoidY > m*m {
		avoid := fixed.Vec2{X: sat(avoidX), Y: sat(avoidY)}.WithLength(sat(m))
		avoidX, avoidY = int64(avoid.X), int64(avoid.Y)
	}
	x := px*yield/horizon + avoidX + sepX
	y := py*yield/horizon + avoidY + sepY
	v := fixed.Vec2{X: sat(x), Y: sat(y)}
	if m := int64(a.MaxSpeed); x*x+y*y > m*m {
		v = v.WithLength(a.MaxSpeed)
	}
	return v
}

// separation returns the push that moves a away from o, which is at the offset
// (rx, ry) and closer than reach.
func separation(a, o *Agent, rx, ry, reach int64, moving bool) (x, y int64) {
	var weight int64 // In halves.
	switch {
	case a.Rank == o.Rank:
		weight = 1
	case goesBefore(o, a):
		weight = 2
	default:
		return 0, 0
	}
	away := fixed.Vec2{X: sat(-rx), Y: sat(-ry)}
	dist := int64(fixed.Vec2{X: sat(rx), Y: sat(ry)}.Length())
	if rx == 0 && ry == 0 {
		// Coincident centers: split along the right of the agent's path, by ID.
		away = fixed.Vec2{X: fixed.One}
		if moving {
			away = fixed.Vec2{X: sat(-int64(a.Preferred.Y)), Y: a.Preferred.X}
		}
		if a.ID > o.ID {
			away = away.Neg()
		}
	}
	push := away.WithLength(sat((reach - dist) * weight / 2))
	return int64(push.X), int64(push.Y)
}
