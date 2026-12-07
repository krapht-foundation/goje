// Package dynamics moves bodies with velocity, mass, gravity, friction, and bounce
// through a collide.World, and keeps them in a collide.Bodies set so that queries and
// casts see them. It is built on the exact shapes and casts of package collide and the
// wide numbers of package fixed, so one history of inputs gives the same state on every
// desktop and browser target. See specs/dynamics-m35.md for the rules and RFC 0035 for
// the design.
//
// Bodies are particles with a shape: they have no rotation. The ground plane is X and
// Y in tiles, and height is Z in projected pixels, the unit of collide.Interval.
package dynamics

import (
	"errors"
	"fmt"
	"slices"

	"github.com/krapht-foundation/goje/engine/collide"
	"github.com/krapht-foundation/goje/engine/fixed"
)

const (
	// MaxBodies is the largest number of bodies in a space, the limit of collide.Bodies.
	MaxBodies = collide.MaxBodies
	// MaxEvents is the most contacts that Space.Events keeps for one step.
	MaxEvents = 4096

	maxPlanarSpeed = 64   // tiles per tick
	maxVerticalSpd = 2048 // pixels per tick
	maxMass        = 65536
	minMass        = fixed.FineOne / 256
	maxFriction    = 16
	maxCorrection  = 32 // units of 1/256 tile per body per substep in the plane
	maxLift        = 4  // pixels per body per substep in height
	maxStepHeight  = 1024
)

var (
	// ErrInvalid reports a configuration, body, or snapshot that is not well formed.
	ErrInvalid = errors.New("dynamics: invalid configuration, body, or state")
	// ErrOutside reports a body that is not fully inside the board.
	ErrOutside = errors.New("dynamics: body outside the board")
	// ErrEmbedded reports a body that overlaps a solid it interacts with. From Step it
	// means a defect, since a step never ends in a solid.
	ErrEmbedded = errors.New("dynamics: body overlaps a solid")
	// ErrNotFound reports an ID that no body in the space has.
	ErrNotFound = errors.New("dynamics: no such body")
)

// Vec3 is a vector of Fine values: X and Y in tiles on the ground plane and Z in
// pixels of height.
type Vec3 struct{ X, Y, Z fixed.Fine }

func (v Vec3) add(w Vec3) Vec3 { return Vec3{v.X.Add(w.X), v.Y.Add(w.Y), v.Z.Add(w.Z)} }

// Config configures a Space. A zero field means its default, shown here.
type Config struct {
	// Gravity is the acceleration along Z in pixels per tick squared. Negative pulls
	// down. Default 0.
	Gravity fixed.Fine
	// Floor is the height in pixels below which no body's bottom goes. Default 0.
	Floor int32
	// PixelsPerTile converts between the units of the plane and of height in the few
	// rules that need both. Default 32.
	PixelsPerTile int32
	// Substeps is the number of substeps per tick: 1, 2, 4, or 8. Default 1.
	Substeps int
	// Iterations is the number of contact solver passes per substep, 1 to 16. Default 4.
	Iterations int
	// StepHeight is the largest rise, in whole pixels, that a body climbs by walking, and
	// the largest drop that it follows, 0 to 1,024. Default 0, which turns off stairs,
	// ramps, and following the ground down.
	StepHeight int32
	// Slop is the planar penetration, in units of 1/256 tile, that is left alone.
	// Default 1.
	Slop fixed.Num
	// RestSpeed is the closing speed, in tiles per tick, at or below which a contact
	// does not bounce. Default 1/64.
	RestSpeed fixed.Fine
	// SleepSpeed is the speed, in tiles per tick, below which a body is calm. Default
	// 1/256.
	SleepSpeed fixed.Fine
	// SleepTicks is how many calm ticks in a row put a body to sleep. Default 30.
	SleepTicks int
	// EventImpulse is the smallest total normal impulse that reports a contact. Default
	// 1/16.
	EventImpulse fixed.Fine
}

func (c Config) resolve() (Config, error) {
	if c.PixelsPerTile == 0 {
		c.PixelsPerTile = 32
	}
	if c.Substeps == 0 {
		c.Substeps = 1
	}
	if c.Iterations == 0 {
		c.Iterations = 4
	}
	if c.Slop == 0 {
		c.Slop = 1
	}
	if c.RestSpeed == 0 {
		c.RestSpeed = fixed.FineOne / 64
	}
	if c.SleepSpeed == 0 {
		c.SleepSpeed = fixed.FineOne / 256
	}
	if c.SleepTicks == 0 {
		c.SleepTicks = 30
	}
	if c.EventImpulse == 0 {
		c.EventImpulse = fixed.FineOne / 16
	}
	switch {
	case c.PixelsPerTile < 1 || c.PixelsPerTile > 1024:
		return c, fmt.Errorf("%w: PixelsPerTile must be 1–1024", ErrInvalid)
	case c.Substeps != 1 && c.Substeps != 2 && c.Substeps != 4 && c.Substeps != 8:
		return c, fmt.Errorf("%w: Substeps must be 1, 2, 4, or 8", ErrInvalid)
	case c.Iterations < 1 || c.Iterations > 16:
		return c, fmt.Errorf("%w: Iterations must be 1–16", ErrInvalid)
	case c.StepHeight < 0 || c.StepHeight > maxStepHeight:
		return c, fmt.Errorf("%w: StepHeight must be 0–%d", ErrInvalid, maxStepHeight)
	case c.Slop < 0 || c.Slop > fixed.One:
		return c, fmt.Errorf("%w: Slop must be at most a tile", ErrInvalid)
	case c.RestSpeed < 0 || c.SleepSpeed < fixed.FineOne/4096 || c.EventImpulse < 0:
		return c, fmt.Errorf(
			"%w: speeds and impulses must not be negative, and SleepSpeed must be at least 1/4096",
			ErrInvalid,
		)
	case c.SleepTicks < 1 || c.SleepTicks > 65535:
		return c, fmt.Errorf("%w: SleepTicks must be 1–65535", ErrInvalid)
	}
	return c, nil
}

// BodyDef describes a body to add. The footprint, vertical extent, kind, layer, and mask
// come from Shape. The body starts with its footprint where Shape puts it and its bottom
// at Shape.Vertical.Bottom.
type BodyDef struct {
	// ID is the body's ID, nonzero and unique in the space. Shape.ID is ignored.
	ID    uint64
	Shape collide.Shape
	// Velocity is the starting velocity in units per tick.
	Velocity Vec3
	// Mass is zero for infinite mass, or between 1/256 and 65,536.
	Mass fixed.Fine
	// Damping is the fraction of planar velocity lost per tick, in [0, 1).
	Damping fixed.Fine
	// Friction is the Coulomb coefficient, in [0, 16].
	Friction fixed.Fine
	// Restitution is the fraction of closing speed returned by a bounce, in [0, 1].
	Restitution fixed.Fine
}

// Body is a copy of a body's state. Change a body only through a Space.
type Body struct {
	ID uint64
	// Shape is the shape that collide sees, rebuilt from Position and Z after every
	// move.
	Shape collide.Shape
	// Position is the center of the footprint in tiles, and Z the bottom in pixels.
	Position fixed.FineVec2
	Z        fixed.Fine
	// Height is the vertical extent in whole pixels.
	Height   int32
	Velocity Vec3
	// Force is what ApplyForce has added for the coming step.
	Force Vec3
	// InverseMass is zero for infinite mass.
	InverseMass, Damping, Friction, Restitution fixed.Fine
	// Calm counts the calm ticks in a row, and Asleep is set once it reaches SleepTicks.
	Calm   uint16
	Asleep bool
	// Supported is set when the last substep ended with the body standing on a surface, the
	// top of a solid, or the floor. A body standing on another body is not supported in this
	// sense, so that it does not follow the ground down into what carries it.
	Supported bool
	// DropTicks is how many more ticks the body ignores one-way surfaces.
	DropTicks uint16

	// disturbed, restsBelow, and restsAbove are scratch state of one step: a touching
	// body that moved, and a body that this substep stopped on a support or under a ceiling.
	disturbed, restsBelow, restsAbove, grounded, pulled, carried, carrier bool
	size                                                                  fixed.Vec2
	half                                                                  fixed.FineVec2
}

// sync rebuilds the shape that collide sees.
func (b *Body) sync() {
	b.Shape.Footprint = b.footprintAt(b.Position)
	bottom := int32(b.Z >> fixed.FineFrac) // #nosec G115 -- a height is a small number of pixels.
	b.Shape.Vertical = collide.Interval{Bottom: bottom, Top: bottom + b.Height}
}

// footprintAt returns the footprint of the body with its center at p: the lower corner
// rounded to the nearest unit, and the size the body was made with.
func (b *Body) footprintAt(p fixed.FineVec2) fixed.Rect {
	lo := fixed.Vec2{X: p.X.Sub(b.half.X).Num(), Y: p.Y.Sub(b.half.Y).Num()}
	return fixed.Rect{Min: lo, Max: lo.Add(b.size)}
}

func (b *Body) top() fixed.Fine { return b.Z.Add(fixed.Fine(b.Height) << fixed.FineFrac) }

// Contact is a collision that a step reported.
type Contact struct {
	// A is the ID of a body. B is the ID of another body or, when Static is set, of a
	// solid, or zero for the board's edge or the floor.
	A, B   uint64
	Static bool
	// Ground is set, with Static, when B is the ID of a surface and not of a solid.
	Ground bool
	// Normal is the unit vector from A toward B.
	Normal Vec3
	// Impulse is the total normal impulse over the tick, in mass times speed.
	Impulse fixed.Fine
}

// Space is a set of bodies in a collide.World. It is not safe for concurrent use.
type Space struct {
	world         *collide.World
	ground        *collide.Ground // Nil means no surfaces.
	bodies        *collide.Bodies
	width, height int
	cfg           Config
	dt            fixed.Fine

	list []Body // Sorted by ID.
	tick uint64

	// Reused between steps so that a warm step allocates nothing.
	contacts []contact
	touches  []pair
	raw      []Contact
	events   []Contact
	dropped  int
	ids      []uint64
	riders   []int
	hits     []collide.Hit
	scratch  []byte
}

// NewSpace makes an empty space for the world and its ground, which it never changes.
// The ground may be nil, and otherwise it must be for a board of the world's size.
func NewSpace(world *collide.World, ground *collide.Ground, cfg Config) (*Space, error) {
	cfg, err := cfg.resolve()
	if err != nil {
		return nil, err
	}
	w, h := world.Size()
	if ground != nil {
		if gw, gh := ground.Size(); gw != w || gh != h {
			return nil, fmt.Errorf(
				"%w: the ground is %d × %d tiles and the world %d × %d",
				ErrInvalid,
				gw,
				gh,
				w,
				h,
			)
		}
	}
	bodies, err := collide.NewBodies(w, h)
	if err != nil {
		return nil, fmt.Errorf("dynamics: %w", err)
	}
	return &Space{
		world: world, ground: ground, bodies: bodies, width: w, height: h, cfg: cfg,
		dt:       fixed.FineOne / fixed.Fine(cfg.Substeps),
		events:   make([]Contact, 0, 64),
		contacts: make([]contact, 0, 256),
	}, nil
}

// Config returns the configuration with its defaults filled in.
func (s *Space) Config() Config { return s.cfg }

// Tick returns the number of steps taken.
func (s *Space) Tick() uint64 { return s.tick }

// Len returns the number of bodies.
func (s *Space) Len() int { return len(s.list) }

// Bodies returns the set that holds the shape of every body, for queries and casts. Do
// not change it.
func (s *Space) Bodies() *collide.Bodies { return s.bodies }

// Events returns the contacts of the last Step, ordered by A and then B. The slice is
// valid until the next Step. Dropped counts the contacts beyond MaxEvents.
func (s *Space) Events() []Contact { return s.events }

// Dropped returns how many contacts of the last Step did not fit in Events.
func (s *Space) Dropped() int { return s.dropped }

func (s *Space) find(id uint64) (int, bool) {
	return slices.BinarySearchFunc(s.list, id, func(b Body, id uint64) int {
		switch {
		case b.ID < id:
			return -1
		case b.ID > id:
			return 1
		}
		return 0
	})
}

// Body returns a copy of the body with the given ID.
func (s *Space) Body(id uint64) (Body, bool) {
	i, ok := s.find(id)
	if !ok {
		return Body{}, false
	}
	return s.list[i], true
}

// Add inserts a body. It returns ErrInvalid for a body that is not well formed,
// ErrOutside for one that is not inside the board, and ErrEmbedded for one that overlaps
// a solid it interacts with.
func (s *Space) Add(def BodyDef) error {
	if def.ID == 0 {
		return fmt.Errorf("%w: a body needs a nonzero ID", ErrInvalid)
	}
	if _, dup := s.find(def.ID); dup {
		return fmt.Errorf("%w: body %d already exists", ErrInvalid, def.ID)
	}
	if len(s.list) >= MaxBodies {
		return fmt.Errorf("%w: a space holds at most %d bodies", ErrInvalid, MaxBodies)
	}
	if def.Mass != 0 && (def.Mass < minMass || def.Mass > fixed.FineFromInt(maxMass)) {
		return fmt.Errorf("%w: body %d: mass must be 0 or in [1/256, %d]", ErrInvalid, def.ID, maxMass)
	}
	if def.Damping < 0 || def.Damping >= fixed.FineOne || def.Friction < 0 ||
		def.Friction > fixed.FineFromInt(
			maxFriction,
		) || def.Restitution < 0 || def.Restitution > fixed.FineOne {
		return fmt.Errorf(
			"%w: body %d: damping, friction, or restitution out of range",
			ErrInvalid,
			def.ID,
		)
	}
	shape := def.Shape
	shape.ID = def.ID
	fp := shape.Footprint
	b := Body{
		ID:    def.ID,
		Shape: shape,
		Position: fixed.FineVec2{
			X: fixed.Fine((int64(fp.Min.X) + int64(fp.Max.X)) << (fixed.FineFrac - fixed.Frac - 1)),
			Y: fixed.Fine((int64(fp.Min.Y) + int64(fp.Max.Y)) << (fixed.FineFrac - fixed.Frac - 1)),
		},
		Z:           fixed.Fine(shape.Vertical.Bottom) << fixed.FineFrac,
		Height:      shape.Vertical.Top - shape.Vertical.Bottom,
		Velocity:    def.Velocity,
		Damping:     def.Damping,
		Friction:    def.Friction,
		Restitution: def.Restitution,
	}
	if def.Mass != 0 {
		b.InverseMass = fixed.FineOne.Div(def.Mass)
	}
	b.setSize(fp.Size())
	if err := s.admit(&b); err != nil {
		return err
	}
	i, _ := s.find(def.ID)
	s.list = slices.Insert(s.list, i, b)
	return nil
}

func (b *Body) setSize(size fixed.Vec2) {
	b.size = size
	b.half = fixed.FineVec2{X: size.X.Fine() / 2, Y: size.Y.Fine() / 2}
}

// admit checks a body that is about to enter the space and stores its shape.
func (s *Space) admit(b *Body) error {
	if b.Shape.Footprint.Empty() || b.Height < 1 || !wellFormed(b.Shape) {
		return fmt.Errorf("%w: body %d has an empty or malformed shape", ErrInvalid, b.ID)
	}
	b.sync()
	if !s.inside(b) {
		return fmt.Errorf("%w: body %d", ErrOutside, b.ID)
	}
	if s.touchesSolid(b) {
		return fmt.Errorf("%w: body %d", ErrEmbedded, b.ID)
	}
	if err := s.bodies.Set(b.Shape); err != nil {
		return fmt.Errorf("dynamics: %w", err)
	}
	return nil
}

func wellFormed(sh collide.Shape) bool {
	size := sh.Footprint.Size()
	switch sh.Kind {
	case collide.Box:
		return true
	case collide.Circle:
		return size.X == size.Y
	case collide.Capsule:
		return size.X != size.Y
	}
	return false
}

// inside reports whether the body's footprint is in the board.
func (s *Space) inside(b *Body) bool {
	f := b.Shape.Footprint
	return f.Min.X >= 0 && f.Min.Y >= 0 &&
		f.Max.X <= fixed.FromInt(s.width) && f.Max.Y <= fixed.FromInt(s.height)
}

// touchesSolid reports whether the body's shape overlaps a solid it interacts with.
func (s *Space) touchesSolid(b *Body) bool { return s.touchesSolidAs(b.Shape) }

// touchesSolidAs reports whether the shape overlaps a solid it interacts with.
func (s *Space) touchesSolidAs(shape collide.Shape) bool {
	var err error
	s.hits, err = s.world.Query(s.hits[:0], nil, shape)
	if err != nil {
		return true // A malformed shape is refused, so report it as unusable.
	}
	for _, h := range s.hits {
		if h.Source == collide.Solid {
			return true
		}
	}
	return false
}

// Remove deletes a body and wakes the sleeping bodies that rested on it.
func (s *Space) Remove(id uint64) bool {
	i, ok := s.find(id)
	if !ok {
		return false
	}
	b := s.list[i]
	s.list = slices.Delete(s.list, i, i+1)
	s.bodies.Remove(id)
	s.ids = s.bodies.Overlaps(s.ids[:0], b.Shape.Footprint,
		collide.Interval{Bottom: b.Shape.Vertical.Top - 1, Top: 1 << 30})
	for _, other := range s.ids {
		if j, ok := s.find(other); ok && s.list[j].Shape.Vertical.Bottom >= b.Shape.Vertical.Top-1 {
			s.wake(&s.list[j])
		}
	}
	return true
}

func (s *Space) wake(b *Body) {
	b.Asleep, b.Calm = false, 0
	b.restsBelow, b.restsAbove = false, false // A sleeper's flags are stale.
}

// DropThrough makes a body ignore one-way surfaces for the given number of ticks, 1 to
// 65,535, and wakes it.
func (s *Space) DropThrough(id uint64, ticks int) error {
	i, ok := s.find(id)
	if !ok {
		return fmt.Errorf("%w: %d", ErrNotFound, id)
	}
	if ticks < 1 || ticks > 65535 {
		return fmt.Errorf("%w: ticks must be 1–65535", ErrInvalid)
	}
	s.list[i].DropTicks = uint16(ticks) // #nosec G115 -- checked above.
	s.wake(&s.list[i])
	return nil
}

// SetVelocity replaces a body's velocity and wakes it.
func (s *Space) SetVelocity(id uint64, v Vec3) error {
	i, ok := s.find(id)
	if !ok {
		return fmt.Errorf("%w: %d", ErrNotFound, id)
	}
	s.list[i].Velocity = v
	s.wake(&s.list[i])
	return nil
}

// ApplyForce adds a force that lasts for the next Step, and wakes the body. A body of
// infinite mass ignores forces.
func (s *Space) ApplyForce(id uint64, f Vec3) error {
	i, ok := s.find(id)
	if !ok {
		return fmt.Errorf("%w: %d", ErrNotFound, id)
	}
	b := &s.list[i]
	b.Force = b.Force.add(f)
	s.wake(b)
	return nil
}

// ApplyImpulse changes a body's velocity by the impulse divided by its mass, and wakes
// it. A body of infinite mass ignores impulses.
func (s *Space) ApplyImpulse(id uint64, j Vec3) error {
	i, ok := s.find(id)
	if !ok {
		return fmt.Errorf("%w: %d", ErrNotFound, id)
	}
	b := &s.list[i]
	b.Velocity = b.Velocity.add(
		Vec3{j.X.Mul(b.InverseMass), j.Y.Mul(b.InverseMass), j.Z.Mul(b.InverseMass)},
	)
	s.wake(b)
	return nil
}

// SetPosition teleports a body, with its center at p and its bottom at z, and wakes it.
// It returns ErrOutside or ErrEmbedded, and changes nothing, if the body would not fit.
func (s *Space) SetPosition(id uint64, p fixed.FineVec2, z fixed.Fine) error {
	i, ok := s.find(id)
	if !ok {
		return fmt.Errorf("%w: %d", ErrNotFound, id)
	}
	b := &s.list[i]
	old := *b
	b.Position, b.Z = p, z
	b.sync()
	switch {
	case !s.inside(b):
		*b = old
		return fmt.Errorf("%w: body %d", ErrOutside, id)
	case s.touchesSolid(b):
		*b = old
		return fmt.Errorf("%w: body %d", ErrEmbedded, id)
	}
	s.wake(b)
	return s.publish(b)
}

func (s *Space) publish(b *Body) error {
	if err := s.bodies.Set(b.Shape); err != nil {
		return fmt.Errorf("dynamics: body %d: %w", b.ID, err)
	}
	return nil
}
