// Package effects holds presentation effects: particles, screen shake, and a screen flash.
//
// An effect is drawn, and nothing else. It has its own random numbers, its own clock, and no
// way to read or change a simulation, so a game that draws effects and one that does not run
// the same simulation and hash the same state. That is a rule of the package and also of the
// import graph: the simulation packages must not import it, and a test in engine/fixed fails
// if one does. Drive an effect from what a simulation reports, such as its events, in a
// scene's Update, and draw it in the scene's Draw. Do not feed anything an effect computes,
// such as a particle's position, back into a rule.
//
// Effects use float64, the standard library's math, and the engine's float coordinates,
// which is what drawing uses. Positions are in unzoomed projected pixels, so an effect
// follows the camera; Draw converts them to logical pixels.
package effects

import (
	"image/color"
	"math"

	"github.com/krapht-foundation/goje/engine"
	"github.com/krapht-foundation/goje/engine/gmath"
	"github.com/krapht-foundation/goje/engine/rng"
)

// Burst describes a group of particles that Emit starts together. A range is [low, high], and
// each particle takes a value in it from the effect's own random numbers.
type Burst struct {
	// Count is how many particles to start. Particles beyond the pool's capacity are not started.
	Count int
	// Life is how long a particle lasts, in seconds.
	Life [2]float64
	// Speed is a particle's starting speed, in projected pixels a second.
	Speed [2]float64
	// Direction is the angle in radians of the middle of the fan, with 0 along +x and the angle
	// growing toward +y, which is down the screen. Spread is the fan's whole width, so 2π
	// sends particles every way.
	Direction, Spread float64
	// Gravity is an acceleration in projected pixels a second squared, and +y is down.
	Gravity gmath.Vec2
	// Drag is how fast a particle slows. 0 keeps its speed. With a drag of 1 it keeps about a
	// third of its speed after a second, and a drag of 60 or more stops it within a tick.
	Drag float64
	// Size is a particle's side in projected pixels, at its start and its end.
	Size [2]float64
	// From and To are a particle's color at its start and its end, blended in premultiplied
	// alpha. An end color with no alpha fades the particle out.
	From, To color.NRGBA
}

// particle is one live particle. It keeps what it needs from its burst, so that a pool holds
// bursts of every kind.
type particle struct {
	pos, prev, vel gmath.Vec2
	age, life      float64
	gravity        gmath.Vec2
	drag           float64
	size           [2]float64
	from, to       color.NRGBA
}

// Particles is a fixed-size pool. Emit, Step, and Draw allocate nothing once the pool exists.
// The zero value is an empty pool that holds nothing. A pool must not be used by several
// goroutines at once.
type Particles struct {
	live []particle
	rand rng.Rand
}

// NewParticles returns a pool that holds up to capacity particles, with random numbers from
// the seed. A pool with the same seed and the same calls draws the same picture.
func NewParticles(capacity int, seed uint64) *Particles {
	return &Particles{live: make([]particle, 0, max(capacity, 0)), rand: rng.New(seed)}
}

// Len is how many particles are alive.
func (p *Particles) Len() int { return len(p.live) }

// unit is a uniform number in [0, 1).
func (p *Particles) unit() float64 { return float64(p.rand.Uint32()) / (1 << 32) }

func (p *Particles) between(r [2]float64) float64 { return r[0] + (r[1]-r[0])*p.unit() }

// Emit starts the burst's particles at a position in projected pixels. A pool that is full
// drops the rest, so a burst cannot grow a frame's cost without bound. A burst whose Count
// is not positive, whose Life is not positive, or whose values are not finite starts nothing.
func (p *Particles) Emit(b Burst, at gmath.Vec2) {
	if b.Life[1] <= 0 || !finite(b, at) {
		return
	}
	for range min(b.Count, cap(p.live)-len(p.live)) {
		direction := b.Direction + (p.unit()-0.5)*b.Spread
		velocity := gmath.FromAngle(direction).Mul(p.between(b.Speed))
		p.live = append(p.live, particle{
			pos: at, prev: at, vel: velocity, life: max(p.between(b.Life), 1e-6),
			gravity: b.Gravity, drag: b.Drag, size: b.Size, from: b.From, to: b.To,
		})
	}
}

func finite(b Burst, at gmath.Vec2) bool {
	for _, v := range [...]float64{
		b.Life[0], b.Life[1], b.Speed[0], b.Speed[1], b.Direction, b.Spread, b.Gravity.X, b.Gravity.Y,
		b.Drag, b.Size[0], b.Size[1], at.X, at.Y,
	} {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return false
		}
	}
	return true
}

// Step moves every particle forward by dt seconds, which is one tick of the simulation's
// clock, and removes the ones that have lasted their life. The order of the particles is not
// kept, which does not matter to a picture of squares.
func (p *Particles) Step(dt float64) {
	for i := 0; i < len(p.live); {
		q := &p.live[i]
		q.age += dt
		if q.age >= q.life {
			last := len(p.live) - 1
			p.live[i] = p.live[last]
			p.live = p.live[:last]
			continue
		}
		q.prev = q.pos
		q.vel = q.vel.Add(q.gravity.Mul(dt)).Mul(max(0, 1-q.drag*dt))
		q.pos = q.pos.Add(q.vel.Mul(dt))
		i++
	}
}

// Draw paints each particle as a square. It places a particle between its last two positions
// by the canvas's Alpha, so that particles move smoothly on a display that refreshes faster
// than the game ticks. Particles outside the camera's view are skipped.
func (p *Particles) Draw(c engine.Canvas, cam engine.Camera) {
	alpha := c.Alpha()
	for i := range p.live {
		q := &p.live[i]
		t := q.age / q.life
		size := float32(gmath.Lerp(q.size[0], q.size[1], t) * cam.Zoom)
		if size <= 0 {
			continue
		}
		at := q.prev.Lerp(q.pos, alpha)
		x, y := cam.ToLogical(at.X, at.Y)
		if cam.Sees(x, y, float64(size)) {
			c.Rect(float32(x)-size/2, float32(y)-size/2, size, size, gmath.LerpColor(q.from, q.to, t))
		}
	}
}

// Shake is a camera shake. Add trauma when something hits, Step it each tick, and shift the
// camera by Offset when drawing. The shake grows with the square of the trauma, so a small hit
// is a tremor and a big one a lurch, and it decays on its own.
type Shake struct {
	trauma, clock float64
}

// shakeDecay is how much trauma a shake loses each second.
const shakeDecay = 1.5

// Add raises the trauma by amount, up to 1. A negative or non-finite amount does nothing.
func (s *Shake) Add(amount float64) {
	if amount > 0 && !math.IsInf(amount, 0) {
		s.trauma = min(s.trauma+amount, 1)
	}
}

// Step advances the shake by dt seconds.
func (s *Shake) Step(dt float64) {
	s.clock += dt
	s.trauma = max(0, s.trauma-shakeDecay*dt)
}

// Trauma is the shake's strength, from 0 to 1.
func (s *Shake) Trauma() float64 { return s.trauma }

// Offset is the shift for the camera, in projected pixels, at most limit on each axis. It is
// a smooth wobble that depends only on the trauma and the time Step has accumulated, so
// drawing the same state twice gives the same picture.
func (s *Shake) Offset(limit float64) gmath.Vec2 {
	m := s.trauma * s.trauma * limit
	return gmath.Vec2{
		X: m * (math.Sin(s.clock*47) + math.Sin(s.clock*71+1)) / 2,
		Y: m * (math.Sin(s.clock*53+2) + math.Sin(s.clock*89+3)) / 2,
	}
}

// Flash covers the screen with a color that fades out, as a hit or a pickup does.
type Flash struct {
	tint        color.NRGBA
	left, total float64
}

// Trigger starts a flash of the color, fading over the given seconds. A flash that is already
// on is replaced. A duration that is not positive and finite does nothing.
func (f *Flash) Trigger(tint color.NRGBA, seconds float64) {
	if seconds > 0 && !math.IsInf(seconds, 0) {
		f.tint, f.left, f.total = tint, seconds, seconds
	}
}

// Step advances the flash by dt seconds.
func (f *Flash) Step(dt float64) { f.left = max(0, f.left-dt) }

// Active reports whether the flash is still showing.
func (f *Flash) Active() bool { return f.left > 0 }

// Draw covers the camera's viewport with the flash's color, scaled by how much of it is left.
// Draw it after everything it should cover, such as last, so that it paints on top.
func (f *Flash) Draw(c engine.Canvas, cam engine.Camera) {
	if !f.Active() {
		return
	}
	tint := f.tint
	tint.A = uint8(
		float64(tint.A)*f.left/f.total + 0.5,
	) // #nosec G115 -- left <= total, so it is at most 255.
	c.Rect(0, 0, float32(cam.Width), float32(cam.Height), tint)
}
