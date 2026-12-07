package rigid

import (
	"errors"
	"math"
	"slices"

	"github.com/krapht-foundation/goje/engine/fixed"
)

// ID names a body. It is the body's slot, so a removed body's ID is reused by a later Add, and an
// ID that the game keeps after Remove may name another body.
type ID int32

// None is the ID that names no body.
const None ID = -1

// MaxBodies is the largest capacity of a World. The solver sweeps along one axis and has no
// broad-phase tree, so it is meant for hundreds of bodies and not for tens of thousands.
const MaxBodies = 4096

// The limits of the world. They keep every product and sum of the solver far below the
// saturation of fixed.Fine, 2³¹ units, and a body that reaches one stops there instead of
// wrapping around. A Def beyond a limit is rejected, and a later change that would exceed one
// saturates at it.
const (
	maxCoord  = fixed.Fine(1) << (fixed.FineFrac + 24) // |Pos.X| and |Pos.Y|, 16,777,216 units.
	maxExtent = fixed.Fine(1) << (fixed.FineFrac + 20) // A radius or a half size.
	minExtent = fixed.Fine(1) << (fixed.FineFrac - 8)  // 1/256 unit.
	maxSpeed  = fixed.Fine(1) << (fixed.FineFrac + 16) // |Vel.X| and |Vel.Y| per tick.
	maxSpin   = fixed.Fine(1) << (fixed.FineFrac + 12) // |Spin| in radians per tick.
	maxMu     = fixed.Fine(1) << (fixed.FineFrac + 10) // Friction.
	// minMass is the smallest mass and moment of inertia (mass times the moment per unit mass)
	// of a dynamic body, 2⁻²⁰. Below it a rounding of one unit is more than 0.02% of the value.
	minMass = fixed.Fine(1) << (fixed.FineFrac - 20)
)

var (
	// ErrFull is returned by Add when the world holds MaxBodies bodies, or the capacity that
	// Config.MaxBodies gave.
	ErrFull = errors.New("rigid: no free body slot")
	// ErrShape is returned by Add for an unknown Shape, or a radius or half size that is
	// below 1/256 or above 2²⁰ units.
	ErrShape = errors.New("rigid: unknown shape, or a size outside 1/256 to 1,048,576 units")
	// ErrDensity is returned by Add for a negative density, and for a dynamic body whose mass
	// or moment of inertia is below 2⁻²⁰ or too large to represent. A zero density is not an
	// error: it makes the body static.
	ErrDensity = errors.New("rigid: density is negative, or gives a mass out of range")
	// ErrRange is returned by Add for a position beyond 2²⁴ units, a speed beyond 2¹⁶ units a
	// tick, a spin beyond 2¹² radians a tick, a friction beyond 2¹⁰, or a restitution outside 0
	// to 1.
	ErrRange = errors.New("rigid: position, velocity, spin, friction or restitution out of range")
	// ErrConfig is returned by CopyFrom for a world made with another Config.
	ErrConfig = errors.New("rigid: CopyFrom needs a world made with the same Config")
)

// Config sizes and tunes a World. A zero or negative field takes its default, and a field above
// its documented largest value is set to that value, because New cannot fail.
type Config struct {
	// MaxBodies is the capacity, and MaxBodies*6 contacts are kept. Default 256, largest
	// MaxBodies.
	MaxBodies int
	// Gravity is the acceleration along Y in length per tick squared. Negative pulls down.
	// Default 0; the magnitude is limited to 65,536.
	Gravity fixed.Fine
	// Substeps is the number of solver substeps in a tick. Default 8, largest 64.
	Substeps int
	// Iterations is the number of solver passes in a substep. Default 4, largest 64.
	Iterations int
	// Slop is the overlap that is left alone. Default 0.4.
	Slop fixed.Fine
	// Margin is how near two bodies must be to make a contact, beyond what their closing speed
	// needs. Default 0.5.
	Margin fixed.Fine
	// PushLimit is the largest speed that the position bias may add to separate an overlap.
	// Default 1.
	PushLimit fixed.Fine
	// RestSpeed is the closing speed below which a contact does not bounce. Default 1.
	RestSpeed fixed.Fine
	// SleepSpeed is the linear speed, and SleepSpin the angular speed times the body's size,
	// below which a body is calm. Default 0.04 and 0.04.
	SleepSpeed, SleepSpin fixed.Fine
	// SleepTicks is the number of calm ticks that put an island to sleep. Default 40.
	SleepTicks int
	// LinearDamping and AngularDamping are the fractions of speed lost in a tick, from 0 to 1.
	// Default 0; an angular damping is the rolling resistance of a ball.
	LinearDamping, AngularDamping fixed.Fine
	// EventFloor is the smallest impact that Events reports, in mass times length per tick. A
	// substep that adds less than EventFloor÷Substeps to a contact is not counted, which keeps
	// the noise of a resting stack out of the events. Default 0.05.
	EventFloor fixed.Fine
}

// normalize replaces a missing field by its default and limits the others, so that the solver
// never loops long and never overflows on a hostile Config.
func (c Config) normalize() Config {
	or := func(v, def, limit fine) fine {
		if v <= 0 {
			return def
		}
		return min(v, limit)
	}
	orInt := func(v, def, limit int) int {
		if v <= 0 {
			return def
		}
		return min(v, limit)
	}
	c.MaxBodies = orInt(c.MaxBodies, 256, MaxBodies)
	c.Substeps = orInt(c.Substeps, 8, 64)
	c.Iterations = orInt(c.Iterations, 4, 64)
	c.SleepTicks = orInt(c.SleepTicks, 40, math.MaxInt32)
	c.Gravity = c.Gravity.Clamp(-maxSpeed, maxSpeed)
	c.Slop = or(c.Slop, ratio(4, 10), maxExtent)
	c.Margin = or(c.Margin, ratio(1, 2), maxExtent)
	c.PushLimit = or(c.PushLimit, fixed.FineOne, maxSpeed)
	c.RestSpeed = or(c.RestSpeed, fixed.FineOne, maxSpeed)
	c.SleepSpeed = or(c.SleepSpeed, ratio(4, 100), maxSpeed)
	c.SleepSpin = or(c.SleepSpin, ratio(4, 100), maxSpeed)
	c.EventFloor = or(c.EventFloor, ratio(5, 100), maxSpeed)
	c.LinearDamping = c.LinearDamping.Clamp(0, fixed.FineOne)
	c.AngularDamping = c.AngularDamping.Clamp(0, fixed.FineOne)
	return c
}

// Shape is the outline of a body.
type Shape uint8

// The shapes a body can have.
const (
	// Circle is a disc of Def.Radius.
	Circle Shape = iota
	// Box is a rectangle of Def.Half on each side of its center, turned by Def.Angle.
	Box
)

// Def describes a body to add. Add rejects a Def with an error, and never panics.
type Def struct {
	Shape Shape
	// Radius is the circle's radius, from 1/256 to 1,048,576. Half is the box's half width and
	// half height, in the same range.
	Radius fixed.Fine
	Half   Vec
	// Pos is the center, within 16,777,216 units of the origin on each axis.
	Pos Vec
	// Angle is the rotation in radians, counterclockwise, and may be any value.
	Angle fixed.Fine
	// Vel is the velocity in length per tick, up to 65,536 on each axis, and Spin the angular
	// velocity in radians per tick, up to 4,096. A static body ignores both.
	Vel  Vec
	Spin fixed.Fine
	// Density is mass per unit of area. Zero makes the body static: it never moves and is not
	// pushed. A dynamic body needs a mass and a moment of inertia of at least 2⁻²⁰.
	Density fixed.Fine
	// Friction is the Coulomb coefficient, from 0 to 1,024. A contact uses the geometric mean
	// of its two bodies' values.
	Friction fixed.Fine
	// Restitution is the bounce, from 0 to 1. A contact uses the larger of its two bodies'.
	Restitution fixed.Fine
	// Group keeps bodies that share a nonzero group from colliding with each other.
	Group uint8
	// Tag is the game's own number for the body, returned by State and hashed.
	Tag uint32
	// Asleep starts the body asleep, for a structure that is placed at rest.
	Asleep bool
}

// State is a copy of a body's state. It is the zero value, with Alive false, for an ID that
// names no body.
type State struct {
	Alive, Static, Asleep bool
	Shape                 Shape
	// Radius is the radius of a circle, and zero for a box. Half is the half size of a box, and
	// the radius on both axes for a circle.
	Radius      fixed.Fine
	Half        Vec
	Pos, Vel    Vec
	Angle, Spin fixed.Fine
	// Mass is zero for a static body.
	Mass fixed.Fine
	Tag  uint32
}

// Event is the impact between two bodies in a tick. Impulse is the normal impulse that their
// contact gained over the tick beyond what it carried at the start of it, in mass times length
// per tick, which is the momentum that the two exchanged: a block of mass m that lands at speed v
// reports about m×v. It is zero for a body at rest on another, which is why a game can use it
// as the damage of a hit. A is the lower ID.
type Event struct {
	A, B    ID
	Impulse fixed.Fine
	// Point is the middle of the contact's points when the impact began, in world coordinates.
	Point Vec
}

type body struct {
	live, static, asleep bool
	shape                Shape
	group                uint8
	tag                  uint32
	hx, hy               fine // The circle's radius is hx.
	pos, vel             Vec
	angle, spin          fine
	r                    rot // Only a box needs it.
	invM, invI, mass     fine
	mu, e                fine
	calm                 int32
	minX, maxX           fine // Bounds for the sweep, grown by the motion of a substep.
	minY, maxY           fine
}

type point struct {
	pos, rA, rB Vec
	sep         fine
	id          uint32 // The feature that makes the point, to carry its impulses to the next substep.
	pn, pt      fine
	base, vn0   fine // base is the impulse that the contact carried in at the start of the tick.
	massN       fine
	massT       fine
	target      fine
}

type contact struct {
	key   uint64
	a, b  int32
	n     Vec
	mu, e fine
	np    int
	p     [2]point
}

// World is a set of bodies. The zero value is unusable; make one with New. A World is not safe
// for concurrent use.
type World struct {
	cfg        Config
	dt, invDt  fine
	bodies     []body
	order      []int32   // Live bodies by minX.
	pairs      []uint64  // Overlapping pairs of the substep, sorted.
	cur, next  []contact // The contacts of the last substep, sorted by key, and the scratch for the next.
	frozen     []contact // Contacts of bodies that sleep, sorted by key.
	events     []Event
	uf         []int32
	islandCalm []int32
	dropped    int
	gate       fine
}

// New makes an empty world and allocates everything that Step will use.
func New(cfg Config) *World {
	cfg = cfg.normalize()
	n := cfg.MaxBodies
	return &World{
		cfg:        cfg,
		gate:       cfg.EventFloor / fixed.Fine(cfg.Substeps),
		dt:         ratio(1, int64(cfg.Substeps)),
		invDt:      fixed.FineFromInt(cfg.Substeps),
		bodies:     make([]body, n),
		order:      make([]int32, 0, n),
		pairs:      make([]uint64, 0, n*8),
		cur:        make([]contact, 0, n*6),
		next:       make([]contact, 0, n*6),
		frozen:     make([]contact, 0, n*6),
		events:     make([]Event, 0, n*6),
		uf:         make([]int32, n),
		islandCalm: make([]int32, n),
	}
}

// newBody validates a Def and builds the body for it.
func newBody(d Def) (body, error) {
	b := body{
		live: true, shape: d.Shape, group: d.Group, tag: d.Tag, pos: d.Pos, vel: d.Vel,
		spin: d.Spin, mu: d.Friction, e: d.Restitution, asleep: d.Asleep,
	}
	switch d.Shape {
	case Circle:
		b.hx, b.hy = d.Radius, d.Radius
	case Box:
		b.hx, b.hy = d.Half.X, d.Half.Y
	default:
		return body{}, ErrShape
	}
	if b.hx < minExtent || b.hx > maxExtent || b.hy < minExtent || b.hy > maxExtent {
		return body{}, ErrShape
	}
	if d.Density < 0 {
		return body{}, ErrDensity
	}
	if b.mu < 0 || b.mu > maxMu || b.e < 0 || b.e > fixed.FineOne ||
		b.pos.X.Abs() > maxCoord || b.pos.Y.Abs() > maxCoord ||
		b.vel.X.Abs() > maxSpeed || b.vel.Y.Abs() > maxSpeed || b.spin.Abs() > maxSpin {
		return body{}, ErrRange
	}
	b.angle = d.Angle.Wrap(-fixed.FinePi, fixed.FinePi)
	b.r = rotation(b.angle)
	if d.Density == 0 {
		b.static, b.asleep, b.vel, b.spin = true, true, Vec{}, 0
		return b, nil
	}
	var area, inertia fine // The inertia is per unit of mass.
	if d.Shape == Circle {
		area = fixed.FinePi.Mul(b.hx).Mul(b.hx)
		inertia = b.hx.Mul(b.hx) / 2
	} else {
		area = b.hx.Add(b.hx).Mul(b.hy.Add(b.hy))
		inertia = b.hx.Mul(b.hx).Add(b.hy.Mul(b.hy)) / 3
	}
	b.mass = d.Density.Mul(area)
	moment := b.mass.Mul(inertia)
	if b.mass < minMass || moment < minMass || area == math.MaxInt64 || inertia == math.MaxInt64 ||
		b.mass == math.MaxInt64 || moment == math.MaxInt64 {
		return body{}, ErrDensity
	}
	b.invM, b.invI = fixed.FineOne.Div(b.mass), fixed.FineOne.Div(moment)
	if b.asleep {
		b.vel, b.spin = Vec{}, 0
	}
	return b, nil
}

// Add puts a body in the lowest free slot and returns its ID. It returns ErrFull, ErrShape,
// ErrDensity, or ErrRange, and changes nothing, when it cannot. An awake dynamic body wakes the
// sleeping bodies that it reaches; a static body and a body added with Def.Asleep wake none.
func (w *World) Add(d Def) (ID, error) {
	b, err := newBody(d)
	if err != nil {
		return None, err
	}
	i := slices.IndexFunc(w.bodies, func(o body) bool { return !o.live })
	if i < 0 {
		return None, ErrFull
	}
	w.bounds(&b)
	// A body that is added at rest, or never moves, disturbs nothing. An awake dynamic body wakes
	// the sleepers it reaches, and so does the pair search of the next Step for any it touches.
	if !b.static && !b.asleep {
		w.wakeNear(&b)
	}
	w.bodies[i] = b
	w.order = append(w.order, int32(i)) // #nosec G115 -- The index is below MaxBodies.
	return ID(i), nil                   // #nosec G115 -- The index is below MaxBodies.
}

// Remove deletes a body, and wakes every sleeping body near it so that what rested on it falls.
// An ID that names no body is ignored. Read Events before Remove if the game needs the removed
// body's impacts, because Remove does not erase them and a later Add may reuse the ID.
func (w *World) Remove(id ID) {
	b := w.live(id)
	if b == nil {
		return
	}
	i, old := int32(id), *b
	w.bodies[i] = body{}
	w.order = slices.DeleteFunc(w.order, func(o int32) bool { return o == i })
	touches := func(c contact) bool { return c.a == i || c.b == i }
	w.cur = slices.DeleteFunc(w.cur, touches)
	w.frozen = slices.DeleteFunc(w.frozen, touches)
	w.wakeNear(&old)
}

// live returns the body of an ID, or nil when the ID names no body.
func (w *World) live(id ID) *body {
	if id < 0 || int(id) >= len(w.bodies) || !w.bodies[id].live {
		return nil
	}
	return &w.bodies[id]
}

// wakeNear wakes the sleeping bodies whose sweep box meets that of b.
func (w *World) wakeNear(b *body) {
	for _, j := range w.order {
		if o := &w.bodies[j]; o.asleep && !o.static && o != b &&
			o.minX <= b.maxX && o.maxX >= b.minX && o.minY <= b.maxY && o.maxY >= b.minY {
			w.wake(j)
		}
	}
}

// State returns a copy of a body's state.
func (w *World) State(id ID) State {
	b := w.live(id)
	if b == nil {
		return State{}
	}
	s := State{
		Alive: true, Static: b.static, Asleep: b.asleep, Shape: b.shape, Pos: b.pos, Vel: b.vel,
		Angle: b.angle, Spin: b.spin, Mass: b.mass, Tag: b.tag, Half: Vec{X: b.hx, Y: b.hy},
	}
	if b.shape == Circle {
		s.Radius = b.hx
	}
	return s
}

// SetVelocity replaces a dynamic body's velocity, limited to 65,536 on each axis, and wakes it
// and what is asleep against it. It ignores an ID that names no body and a static body.
func (w *World) SetVelocity(id ID, v Vec) {
	b := w.live(id)
	if b == nil || b.static {
		return
	}
	b.vel = clampVec(v, maxSpeed)
	w.wake(int32(id))
}

// SetPosition moves a body to p, limited to 16,777,216 units on each axis, without changing its
// velocity, and wakes it and every sleeping body near its old and new places. It is for placing
// a body, such as a piece that the player drops. It does not push anything: the solver separates
// an overlap at no more than Config.PushLimit, so a teleport into another body is resolved
// gently. A static body can be moved too. It ignores an ID that names no body.
func (w *World) SetPosition(id ID, p Vec) {
	b := w.live(id)
	if b == nil {
		return
	}
	w.wakeNear(b)
	w.wake(int32(id))
	b.pos = clampVec(p, maxCoord)
	w.bounds(b)
	w.wakeNear(b)
}

// ApplyImpulse gives a dynamic body the impulse at the world point, in mass times length per
// tick: its velocity changes by impulse÷mass and its spin by the moment of the impulse about
// the center, which is zero for a point on the line through the center. A force held for one
// tick is an impulse of the same size, and a force held for k ticks is k times that. It wakes
// the body, saturates the resulting speed at the limits of Def, and ignores an ID that names no
// body and a static body.
func (w *World) ApplyImpulse(id ID, impulse, at Vec) {
	b := w.live(id)
	if b == nil || b.static {
		return
	}
	w.wake(int32(id))
	b.vel = clampVec(b.vel.Add(impulse.Scale(b.invM)), maxSpeed)
	b.spin = b.spin.Add(b.invI.Mul(at.Sub(b.pos).Cross(impulse))).Clamp(-maxSpin, maxSpin)
	w.bounds(b)
}

// Wake wakes a body and every body asleep against it. It ignores an ID that names no body.
func (w *World) Wake(id ID) {
	if w.live(id) != nil {
		w.wake(int32(id))
	}
}

// PointQuery returns the body that contains the point, for picking with a pointer, or None. A
// dynamic body is preferred to a static one, so that a block that rests on the ground is picked
// and not the ground, and among bodies of the same kind the lowest ID wins. The test is made in
// the fixed-point arithmetic of the solver, so it gives the same answer on every target; a
// point within a few units of 2⁻³² of the outline can fall on either side. It allocates
// nothing and takes time in proportion to the number of bodies.
func (w *World) PointQuery(p Vec) ID {
	hit := None
	for i := range w.bodies {
		b := &w.bodies[i]
		if !b.live || !b.contains(p) {
			continue
		}
		if !b.static {
			return ID(i)
		}
		if hit == None {
			hit = ID(i)
		}
	}
	return hit
}

func (b *body) contains(p Vec) bool {
	d := p.Sub(b.pos)
	if b.shape == Circle {
		return d.Length() <= b.hx
	}
	l := b.r.applyInv(d)
	return l.X.Abs() <= b.hx && l.Y.Abs() <= b.hy
}

// Awake is the number of dynamic bodies that are not asleep.
func (w *World) Awake() int {
	n := 0
	for _, i := range w.order {
		if b := &w.bodies[i]; !b.static && !b.asleep {
			n++
		}
	}
	return n
}

// Events lists the impacts of the last Step that reach Config.EventFloor: one per pair, in the
// order that the pairs first met an impact, which is the substep and then the pair's IDs. The
// slice is reused by the next Step and CopyFrom. It holds up to Config.MaxBodies×6 pairs; an impact
// beyond that is dropped and counted by Dropped.
func (w *World) Events() []Event { return w.events }

// Contacts is the number of contact manifolds, awake and asleep.
func (w *World) Contacts() int { return len(w.cur) + len(w.frozen) }

// Dropped counts the pairs and contacts that did not fit in the world's tables and were left
// out, since New. It is zero in a world of the size that the game planned for.
func (w *World) Dropped() int { return w.dropped }

// CopyFrom makes w the same world as src, with no allocation, so that a game can run a what-if,
// such as a preview of a flight, on a copy that it made once. It returns ErrConfig, and changes
// nothing, when the two were made with a different Config.
func (w *World) CopyFrom(src *World) error {
	if w.cfg != src.cfg {
		return ErrConfig
	}
	copy(w.bodies, src.bodies)
	w.order = append(w.order[:0], src.order...)
	w.cur = append(w.cur[:0], src.cur...)
	w.frozen = append(w.frozen[:0], src.frozen...)
	w.events = append(w.events[:0], src.events...)
	w.dropped = src.dropped
	return nil
}

// bounds sets the sweep box of a body: its shape box grown by the margin and by the motion of
// one substep, so that a fast body overlaps what it is about to reach. The sums cannot wrap: a
// position is at most 2²⁴, an extent 2²¹, the margin 2²⁰, and a substep's motion 2¹⁶.
func (w *World) bounds(b *body) {
	ex, ey := b.hx, b.hy
	if b.shape == Box {
		c, s := b.r.c.Abs(), b.r.s.Abs()
		ex, ey = c.Mul(b.hx)+s.Mul(b.hy), s.Mul(b.hx)+c.Mul(b.hy)
	}
	m := w.cfg.Margin
	dx, dy := b.vel.X.Mul(w.dt), b.vel.Y.Mul(w.dt)
	b.minX, b.maxX = b.pos.X-ex-m+min(dx, 0), b.pos.X+ex+m+max(dx, 0)
	b.minY, b.maxY = b.pos.Y-ey-m+min(dy, 0), b.pos.Y+ey+m+max(dy, 0)
}
