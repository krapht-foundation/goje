// Package flutter moves small flyers such as butterflies and fireflies: a smooth
// random walk with a pull toward flowers, landing and resting on them, scattering
// from a threat and then returning, and a wing phase and a bobbing height for drawing.
//
// A swarm is cosmetic by design. All arithmetic is fixed-point and every random number
// comes from one engine/rng stream that the Swarm owns, so a swarm is exactly
// repeatable from its seed, but nothing here reads or changes game state, and a game
// must keep it out of its state hash, its snapshot, and its rules. A flyer that
// affected a rule would turn every wing flap into a possible desync, and a swarm that
// starts again after a load looks the same to a player. The contract is
// specs/flutter-v1.md.
package flutter

import (
	"errors"
	"fmt"
	"slices"

	"github.com/krapht-foundation/goje/engine/fixed"
	"github.com/krapht-foundation/goje/engine/rng"
)

// Limits of a swarm. A garden of a few dozen flyers is typical.
const (
	MaxFliers  = 4096
	MaxFlowers = 1024
	// MaxSpeed is the top speed a Config may ask for, in tiles a tick.
	MaxSpeed = fixed.FineOne
	// MaxRest is the longest rest a Config may ask for, in ticks.
	MaxRest = 1 << 20
)

// ErrConfig means a Config or a flyer count that New refuses.
var ErrConfig = errors.New("flutter: invalid configuration")

// State is what a flyer is doing.
type State uint8

const (
	// Fly is heading for a flower, or a wander point.
	Fly State = iota
	// Rest is landed on a flower.
	Rest
	// Scatter is fleeing a threat in a straight line.
	Scatter
)

const (
	flapFly  = uint32(1 << 29) // Wing phase advance per tick: a flap every 4 ticks.
	flapRest = uint32(1 << 26)
)

// Config describes the garden. Positions are in tiles.
type Config struct {
	// Home is the rectangle the flyers stay in. It may be a single point or a line, and
	// New refuses one whose Max is below its Min.
	Home fixed.Rect
	// Flowers are where flyers land, each inside Home. With none the flyers wander and
	// never land.
	Flowers []fixed.Vec2
	// Speed is the top speed in tiles a tick, above 0 and at most MaxSpeed. A flyer lands
	// when it is within the larger of 1/10 tile and Speed of its flower, so a fast flyer
	// cannot orbit a flower it never reaches.
	Speed fixed.Fine
	// Fear is the distance in tiles within which a threat scatters a flyer. 0 means never.
	Fear fixed.Num
	// Rest is the fewest and the most ticks a landed flyer stays, with
	// 0 <= Rest[0] <= Rest[1] <= MaxRest.
	Rest [2]int
}

func (c *Config) validate(n int) error {
	h := c.Home
	switch {
	case n < 0 || n > MaxFliers:
		return fmt.Errorf("%w: %d flyers, want 0 to %d", ErrConfig, n, MaxFliers)
	case h.Max.X < h.Min.X || h.Max.Y < h.Min.Y:
		return fmt.Errorf("%w: home %v is inverted", ErrConfig, h)
	case len(c.Flowers) > MaxFlowers:
		return fmt.Errorf("%w: %d flowers, want at most %d", ErrConfig, len(c.Flowers), MaxFlowers)
	case c.Speed <= 0 || c.Speed > MaxSpeed:
		return fmt.Errorf("%w: speed %v, want above 0 and at most %v", ErrConfig, c.Speed, MaxSpeed)
	case c.Fear < 0:
		return fmt.Errorf("%w: negative fear", ErrConfig)
	case c.Rest[0] < 0 || c.Rest[1] < c.Rest[0] || c.Rest[1] > MaxRest:
		return fmt.Errorf("%w: rest %v, want 0 <= from <= to <= %d", ErrConfig, c.Rest, MaxRest)
	}
	for i, p := range c.Flowers {
		if p.X < h.Min.X || p.X > h.Max.X || p.Y < h.Min.Y || p.Y > h.Max.Y {
			return fmt.Errorf("%w: flower %d at %v is outside home", ErrConfig, i, p)
		}
	}
	return nil
}

// Flyer is one butterfly or firefly. Fields are plain data.
type Flyer struct {
	Pos, Vel fixed.FineVec2 // Tiles and tiles a tick.
	Goal     fixed.FineVec2 // The wander point or the flower being approached.
	Z        fixed.Fine     // Height above the ground in tiles.
	Phase    uint32         // Wing and bob phase, a fixed.Angle.
	State    State
	Left     int32 // Ticks left in Rest or Scatter.
	Target   int32 // Index of the flower being approached, or -1.
}

// Swarm is the flyers and their random stream.
type Swarm struct {
	Flyers []Flyer
	Rand   rng.Rand
	cfg    Config
	arrive fixed.Fine // Squared distance at which a flyer lands.
}

// New places n flyers at random spots inside the home rectangle, with n from 0 to
// MaxFliers. It returns ErrConfig for a count or a Config that cannot work, and copies
// the flower list.
func New(seed uint64, n int, cfg Config) (*Swarm, error) {
	if err := cfg.validate(n); err != nil {
		return nil, err
	}
	cfg.Flowers = slices.Clone(cfg.Flowers)
	reach := max(cfg.Speed, fixed.FineFromRatio(1, 10))
	s := &Swarm{Flyers: make([]Flyer, n), Rand: rng.New(seed), cfg: cfg, arrive: reach.Mul(reach)}
	for i := range s.Flyers {
		f := &s.Flyers[i]
		f.Pos = s.randomPoint()
		f.Phase = s.Rand.Uint32()
		f.Target = -1
		s.retarget(f)
	}
	return s, nil
}

func (s *Swarm) randomPoint() fixed.FineVec2 {
	h := s.cfg.Home
	return fixed.Vec2{X: s.Rand.Num(h.Min.X, h.Max.X), Y: s.Rand.Num(h.Min.Y, h.Max.Y)}.Fine()
}

// retarget picks the next flower, or a wander point when there are none.
func (s *Swarm) retarget(f *Flyer) {
	f.State = Fly
	if n := len(s.cfg.Flowers); n > 0 {
		f.Target = int32(s.Rand.IntN(n)) // #nosec G115 -- at most MaxFlowers.
		f.Goal = s.cfg.Flowers[f.Target].Fine()
		return
	}
	f.Goal = s.randomPoint()
}

// Step advances every flyer one tick and allocates nothing. threats are positions in
// tiles that scare flyers, such as the player's.
func (s *Swarm) Step(threats []fixed.Vec2) {
	for i := range s.Flyers {
		s.step(&s.Flyers[i], threats)
	}
}

func (s *Swarm) step(f *Flyer, threats []fixed.Vec2) {
	c := &s.cfg
	rate := flapFly
	if f.State == Rest {
		rate = flapRest
	}
	f.Phase += rate
	if f.State != Scatter && c.Fear > 0 {
		for _, t := range threats {
			d := f.Pos.Vec2().Sub(t)
			// The box test first keeps the common far threat to two comparisons.
			if d.X.Abs() < c.Fear && d.Y.Abs() < c.Fear &&
				int64(d.X)*int64(d.X)+int64(d.Y)*int64(d.Y) < int64(c.Fear)*int64(c.Fear) {
				f.State, f.Left = Scatter, int32(
					s.Rand.Range(50, 110),
				) // #nosec G115 -- a small constant range.
				away := d.Fine().Normalize()
				if away == (fixed.FineVec2{}) {
					away = fixed.FineVec2{X: fixed.FineOne}
				}
				f.Vel = away.Scale(c.Speed.Mul(fixed.FineFromInt(2)))
				break
			}
		}
	}
	switch f.State {
	case Rest:
		f.Vel = fixed.FineVec2{}
		f.Z = f.Z.Mul(fixed.FineFromRatio(7, 8))
		f.Left--
		if f.Left <= 0 {
			s.retarget(f)
		}
		return
	case Scatter:
		f.Left--
		if f.Left <= 0 {
			s.retarget(f)
		}
	case Fly:
		to := f.Goal.Sub(f.Pos)
		if len(c.Flowers) > 0 && to.LengthSq() < s.arrive {
			f.State, f.Vel, f.Left = Rest, fixed.FineVec2{}, int32(
				s.Rand.Range(c.Rest[0], c.Rest[1]+1),
			) // #nosec G115 -- at most MaxRest.
			return
		}
		if len(c.Flowers) == 0 && to.LengthSq() < fixed.FineFromRatio(1, 16) {
			s.retarget(f)
			to = f.Goal.Sub(f.Pos)
		}
		pull := c.Speed.Div(fixed.FineFromInt(12))
		jx, jy := s.jitter(pull), s.jitter(pull)
		f.Vel = f.Vel.Add(to.Normalize().Scale(pull)).Add(fixed.FineVec2{X: jx, Y: jy})
		f.Vel = f.Vel.Scale(fixed.FineFromRatio(15, 16))
		if f.Vel.Length() > c.Speed {
			f.Vel = f.Vel.Normalize().Scale(c.Speed)
		}
	}
	f.Pos = f.Pos.Add(f.Vel)
	lo, hi := c.Home.Min.Fine(), c.Home.Max.Fine()
	if f.Pos.X < lo.X || f.Pos.X > hi.X {
		f.Pos.X, f.Vel.X = f.Pos.X.Clamp(lo.X, hi.X), f.Vel.X.Neg()
	}
	if f.Pos.Y < lo.Y || f.Pos.Y > hi.Y {
		f.Pos.Y, f.Vel.Y = f.Pos.Y.Clamp(lo.Y, hi.Y), f.Vel.Y.Neg()
	}
	// Bob: height follows the wing phase; a scattered flyer climbs a little.
	sin, _ := fixed.Angle(f.Phase << 1).SinCos()
	base := fixed.FineFromRatio(3, 8)
	if f.State == Scatter {
		base = fixed.FineFromRatio(3, 4)
	}
	f.Z = base.Add(sin.Mul(fixed.FineFromRatio(1, 16)))
}

// jitter draws a random acceleration from -pull to pull, to the thousandth.
func (s *Swarm) jitter(pull fixed.Fine) fixed.Fine {
	return fixed.FineFromRatio(int64(s.Rand.IntN(2001)-1000), 1000).Mul(pull)
}

// WingsOpen reports which of the two wing frames to draw.
func (f *Flyer) WingsOpen() bool { return f.Phase>>31 == 0 }

// Tile is the ground position in tiles, for drawing.
func (f *Flyer) Tile() fixed.Vec2 { return f.Pos.Vec2() }

// Height is the height above the ground in tiles, for drawing.
func (f *Flyer) Height() fixed.Num { return f.Z.Num() }
