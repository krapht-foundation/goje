// Package arena is the reference action-game simulation for RFC 0021: one to four heroes,
// steered directly each tick, fight waves of chasing enemies in a collision
// world. It owns game rules, not engine contracts: Goje supplies exact
// arithmetic, collision, and routing, and this package decides what a swing, a
// dash, and a wave mean. It draws nothing and reads no clock, so one level and
// one command history give one result on every target.
//
// An Arena is for one goroutine. Call Step, or StepAll for several heroes, once per tick.
package arena

import (
	"errors"
	"fmt"
	"image"
	"slices"

	"github.com/krapht-foundation/goje/engine/collide"
	"github.com/krapht-foundation/goje/engine/fixed"
	"github.com/krapht-foundation/goje/engine/grid"
	"github.com/krapht-foundation/goje/level"
)

const (
	// BodySize is every body's footprint side, 3/8 tile, in 1/256 tile.
	BodySize fixed.Num = 96
	// BodyTop is the height of a body in projected pixels.
	BodyTop = 20
	// WallTop is the height of walls in projected pixels.
	WallTop = 32

	// HeroHP is the hero's health at the start.
	HeroHP = 5
	// SwingTicks is how long a swing commits the hero.
	SwingTicks = 18
	// PixelsPerTile is how many sprite pixels a tile is across, for a hitbox drawn on a sprite.
	PixelsPerTile = 32
	// DashCooldown is the ticks from the start of one dash until the next may start.
	DashCooldown = 60
	// MaxEnemies is the most enemies alive at once. A wave waits for room.
	MaxEnemies = 32
	// MaxHeroes is the most heroes in one arena.
	MaxHeroes = 4

	// Distances are in 1/256 tile per tick and durations in ticks.
	heroSpeed    fixed.Num = 24
	swingSlow              = 2 // The hero walks at 1/swingSlow of its speed while swinging.
	dashTicks              = 8
	dashSpeed    fixed.Num = 44
	hurtTicks              = 45 // The hero ignores damage this long after being hurt.
	touch        fixed.Num = 16 // How close an enemy must be to the hero to hurt it.
	knockStun              = 8  // A struck enemy is pushed, not steered, this long.
	knockSpeed   fixed.Num = 20
	repathPeriod           = 16
	spawnGap               = 6  // Ticks between spawns within a wave.
	waveDelay              = 90 // Ticks from a cleared wave to the next.

	enemyBase uint64 = 1 << 32 // Enemy IDs count up from here, above any placement ID.
	// enemyLayer is the collision layer of enemies. The hero and the walls stay on the default
	// layer, so the swing's query, which masks for this layer alone, finds only enemies.
	enemyLayer uint32 = 1 << 1
)

// Swing is the swing's hit window and hitbox. The window is the ticks of a swing, counted from its
// start, in which the hitbox is live: from From until before To. The hitbox is a square, Half from
// its center on each side, with its center Reach from the hero's center along the facing, in 1/256
// tile.
type Swing struct {
	From, To    int
	Reach, Half fixed.Num
}

// DefaultSwing is the swing of the shipped hero clip. It is what the hero's clip gives, and the
// rules use it when a level is played with no clip.
var DefaultSwing = Swing{From: 4, To: 10, Reach: 160, Half: 96}

// SwingFromClip makes a swing from the ticks in which a clip's hit frames show and the hitbox
// drawn on them, in sprite pixels relative to the hero's pivot, with +x along the facing. The box
// is read as a square of its longer side, whose center is the box's center, at PixelsPerTile
// pixels to a tile. It fails when the window is not inside the swing or the box has no reach.
func SwingFromClip(from, to int, box image.Rectangle) (Swing, error) {
	if from < 0 || to <= from || to > SwingTicks {
		return Swing{}, fmt.Errorf(
			"arena: the hit window [%d, %d) is not inside the %d tick swing",
			from,
			to,
			SwingTicks,
		)
	}
	const limit = 1 << 14 // A box this far out is not a sprite's, and keeps the fixed-point numbers in range.
	if box.Empty() || box.Min.X+box.Max.X <= 0 || box.Dx() > limit || box.Dy() > limit ||
		box.Max.X > limit || box.Min.X < -limit {
		return Swing{}, fmt.Errorf("arena: the hitbox %v has no reach in front of the hero", box)
	}
	const perPixel = 256 / PixelsPerTile // 1/256 tile in a pixel.
	return Swing{
		From: from, To: to,
		Reach: fixed.Num((box.Min.X + box.Max.X) * perPixel / 2), // #nosec G115 -- bounded by limit.
		Half:  fixed.Num(max(box.Dx(), box.Dy()) * perPixel / 2), // #nosec G115 -- bounded by limit.
	}, nil
}

// Kind is an enemy's type.
type Kind uint8

const (
	// Grunt is slow and takes two hits.
	Grunt Kind = iota + 1
	// Runner is fast and takes one hit.
	Runner
)

type stats struct {
	hp    int
	speed fixed.Num
}

var kinds = [...]stats{Grunt: {2, 12}, Runner: {1, 20}}

// waves lists the enemies of each wave, spawned in this order.
var waves = [][]Kind{
	{Grunt, Grunt, Grunt},
	{Grunt, Grunt, Grunt, Grunt, Runner, Runner},
	{Grunt, Grunt, Grunt, Grunt, Grunt, Grunt, Grunt, Grunt, Runner, Runner, Runner, Runner},
}

// Waves returns the number of waves in a game.
func Waves() int { return len(waves) }

// Phase says how the game stands.
type Phase uint8

const (
	// Fighting is the phase until the last wave is cleared or the hero falls.
	Fighting Phase = iota
	// Won means every wave is cleared.
	Won
	// Lost means the hero's health reached zero.
	Lost
)

// Command is the hero's input for one tick, after the input boundary has
// translated devices. Move has components in [-1, 1] tiles per tick of
// intent; Step clamps its length to one. Attack and Dash start a swing or a
// dash if the hero is free; they are ignored otherwise.
type Command struct {
	Move         fixed.Vec2
	Attack, Dash bool
}

// EventKind names something that happened during a tick, for sound and effects.
type EventKind uint8

const (
	// Swung is reported when the hero starts a swing.
	Swung EventKind = iota + 1
	// Dashed is reported when the hero starts a dash.
	Dashed
	// Struck is reported for each enemy a swing hits. ID is the enemy's.
	Struck
	// Defeated is reported when an enemy's health reaches zero. ID is the enemy's.
	Defeated
	// Hurt is reported when the hero takes damage.
	Hurt
	// WaveStarted is reported when a wave begins. ID is its zero-based number.
	WaveStarted
	// GameWon is reported once, when the last wave is cleared.
	GameWon
	// GameLost is reported once, when the hero falls.
	GameLost
)

// Event is one thing that happened during the last Step. Hero is the index of the hero that
// swung, dashed, struck, or was hurt, and is 0 for every other event.
type Event struct {
	Kind EventKind
	ID   uint64
	Hero int
}

// Hero is the player's character. Callers read it; only the Arena changes it.
type Hero struct {
	Body   collide.Shape
	HP     int
	Facing fixed.Vec2 // A nonzero vector the swing and a standing dash follow.

	swing, swingSeq   int // Ticks left in the swing, and a counter that tells swings apart.
	dashLeft, cooling int // Ticks left in the dash and in the dash's cooldown.
	dashDir           fixed.Vec2
	hurt              int // Ticks left of damage immunity.
}

// SwingElapsed returns how many ticks of the swing have passed, or -1 when the hero is
// not swinging.
func (h *Hero) SwingElapsed() int {
	if h.swing == 0 {
		return -1
	}
	return SwingTicks - h.swing
}

// Swinging reports whether a swing is in progress.
func (h *Hero) Swinging() bool { return h.swing > 0 }

// Cooling returns the ticks left until the next dash may start, from DashCooldown down to 0.
func (h *Hero) Cooling() int { return h.cooling }

// Dashing reports whether a dash is in progress.
func (h *Hero) Dashing() bool { return h.dashLeft > 0 }

// Invulnerable reports whether damage is ignored: during a dash and after a hit.
func (h *Hero) Invulnerable() bool { return h.dashLeft > 0 || h.hurt > 0 }

// down reports whether the hero has no health left.
func (h *Hero) down() bool { return h.HP <= 0 }

// Enemy is one chasing body.
type Enemy struct {
	ID    uint64
	Kind  Kind
	Body  collide.Shape
	HP    int
	Alive bool

	stun     int
	push     fixed.Vec2
	hitBy    [MaxHeroes]int // The swing of each hero that last struck this enemy.
	way      fixed.Vec2
	hasWay   bool
	repathAt uint64
}

// Arena is the whole simulation. Create it with New.
type Arena struct {
	width, height int
	world         *collide.World
	bodies        *collide.Bodies
	router        *grid.Router
	solid         []bool
	walk          func(x, y int) bool

	heroes  []Hero
	hero    *Hero // The first of heroes.
	enemies []Enemy
	spawns  []fixed.Vec2
	seq     int // Enemies spawned, which turns the spawn points.

	swing     Swing
	phase     Phase
	wave      int // Waves started so far.
	pending   []Kind
	spawnWait int
	waveWait  int
	tick      uint64
	trace     uint64

	events  []Event
	hits    []uint64
	struck  []collide.Hit // What the swing's query found, reused every tick.
	scratch []grid.Cell
	one     [1]Command // Step's command, as the slice StepAll takes.
}

// New builds an arena from a decoded level. Exactly one placement of kind
// "hero" is the hero's start, and at least one of kind "spawn" is a place an
// enemy can appear. Any other placement kind is an error, as is a placement
// inside a wall. A solid zone blocks bodies whose height overlaps its own.
func New(board level.Board) (*Arena, error) { return NewWithHeroes(board, DefaultSwing, 1) }

// NewWithSwing is New with the swing a hero clip gives. See SwingFromClip.
func NewWithSwing(board level.Board, swing Swing) (*Arena, error) {
	return NewWithHeroes(board, swing, 1)
}

// NewWithHeroes builds an arena with n heroes, from 1 to MaxHeroes. Hero 0 starts on the hero
// placement and each other hero on the nearest walkable cell, by distance and then in row
// order, that no hero starts on.
func NewWithHeroes(board level.Board, swing Swing, n int) (*Arena, error) {
	if n < 1 || n > MaxHeroes {
		return nil, fmt.Errorf("arena: %d heroes, want 1 to %d", n, MaxHeroes)
	}
	w, h := board.Size()
	if w == 0 {
		return nil, errors.New("arena: the level is empty")
	}
	solids, triggers, err := collide.LevelShapes(board, collide.Interval{Bottom: 0, Top: WallTop})
	if err != nil {
		return nil, fmt.Errorf("arena: %w", err)
	}
	a := &Arena{
		width: w, height: h, solid: make([]bool, w*h), trace: 14695981039346656037,
		enemies: make([]Enemy, 0, 64), pending: make([]Kind, 0, 16),
		events: make([]Event, 0, 32), hits: make([]uint64, 0, 8), heroes: make([]Hero, n),
		scratch: make([]grid.Cell, 0, w*h), waveWait: waveDelay, swing: swing,
	}
	a.hero = &a.heroes[0]
	a.walk = func(x, y int) bool { return !a.solid[y*a.width+x] }
	for _, s := range solids {
		if s.Vertical.Overlaps(collide.Interval{Bottom: 0, Top: BodyTop}) {
			markCells(a.solid, w, s.Footprint)
		}
	}
	if a.world, err = collide.New(w, h, solids, triggers); err != nil {
		return nil, fmt.Errorf("arena: %w", err)
	}
	if a.bodies, err = collide.NewBodies(w, h); err != nil {
		return nil, fmt.Errorf("arena: %w", err)
	}
	if a.router, err = grid.NewRouter(w, h); err != nil {
		return nil, fmt.Errorf("arena: %w", err)
	}
	if err := a.place(board); err != nil {
		return nil, err
	}
	return a, nil
}

func (a *Arena) place(board level.Board) error {
	n := len(a.heroes)
	var start image.Point
	heroes := 0
	for p := range board.Placements() {
		if a.solid[p.Y*a.width+p.X] {
			return fmt.Errorf("arena: placement ID %d is inside a wall", p.ID)
		}
		c := fixed.Vec2{
			X: fixed.FromInt(p.X) + fixed.One/2,
			Y: fixed.FromInt(p.Y) + fixed.One/2,
		}
		switch p.Kind {
		case "hero":
			heroes++
			start = image.Pt(p.X, p.Y)
			// The other heroes take the IDs just below enemyBase, which no placement ID reaches
			// unless it is this close to the limit.
			if int64(p.ID)+int64(n) > int64(enemyBase) {
				return fmt.Errorf("arena: placement ID %d is too large for %d heroes", p.ID, n)
			}
			a.heroes[0] = a.newHero(uint64(p.ID), c)
		case "spawn":
			a.spawns = append(a.spawns, c)
		default:
			return fmt.Errorf("arena: placement ID %d: unknown kind %q", p.ID, p.Kind)
		}
	}
	if heroes != 1 || len(a.spawns) == 0 {
		return errors.New("arena: the level needs one hero placement and at least one spawn placement")
	}
	cells := make([]image.Point, 1, n)
	cells[0] = start
	for i := 1; i < n; i++ {
		best, bestDist := image.Point{}, -1
		for y := range a.height {
			for x := range a.width {
				at := image.Pt(x, y)
				if a.solid[y*a.width+x] || slices.Contains(cells, at) {
					continue
				}
				if d := (x-start.X)*(x-start.X) + (y-start.Y)*(y-start.Y); bestDist < 0 || d < bestDist {
					best, bestDist = at, d
				}
			}
		}
		if bestDist < 0 {
			return fmt.Errorf("arena: no free cell for hero %d", i)
		}
		cells = append(cells, best)
		a.heroes[i] = a.newHero(enemyBase-uint64(i), fixed.Vec2{
			X: fixed.FromInt(best.X) + fixed.One/2,
			Y: fixed.FromInt(best.Y) + fixed.One/2,
		})
	}
	for i := range a.heroes {
		if err := a.bodies.Set(a.heroes[i].Body); err != nil {
			return fmt.Errorf("arena: hero %d: %w", i, err)
		}
	}
	return nil
}

func (a *Arena) newHero(id uint64, c fixed.Vec2) Hero {
	return Hero{
		Body: collide.Shape{
			ID: id, Footprint: bodyAt(c),
			Vertical: collide.Interval{Bottom: 0, Top: BodyTop},
		},
		HP: HeroHP, Facing: fixed.Vec2{Y: fixed.One},
	}
}

// Heroes returns the heroes. It is valid until the next Step and must not be modified.
func (a *Arena) Heroes() []Hero { return a.heroes }

// Hero returns the first hero. It is valid until the next Step.
func (a *Arena) Hero() *Hero { return a.hero }

// Enemies returns every enemy ever spawned, dead ones included, in spawn order.
// The slice is valid until the next Step and must not be modified.
func (a *Arena) Enemies() []Enemy { return a.enemies }

// Events returns what happened during the last Step. It is valid until the next one.
func (a *Arena) Events() []Event { return a.events }

// Phase returns how the game stands.
func (a *Arena) Phase() Phase { return a.phase }

// Wave returns the number of waves started so far, from 0 to Waves.
func (a *Arena) Wave() int { return a.wave }

// Ticks returns the number of Step calls that ran the game.
func (a *Arena) Ticks() uint64 { return a.tick }

// Trace is a hash of the hero and every enemy after each tick so far. It depends
// on the whole history, so a single differing step on any target changes it.
func (a *Arena) Trace() uint64 { return a.trace }

// Step advances the game one tick for a one-hero arena: the hero acts, a swing hits, enemies
// move, touching enemies hurt, waves spawn, and timers run down. Once the game is won or
// lost, Step does nothing. An error means a rule was broken, such as two bodies
// overlapping, and the arena must be discarded.
func (a *Arena) Step(cmd Command) error {
	a.one[0] = cmd
	return a.StepAll(a.one[:])
}

// StepAll is Step with one command for each hero, in the order of Heroes. A hero that is down
// ignores its command.
func (a *Arena) StepAll(cmds []Command) error {
	if len(cmds) != len(a.heroes) {
		return fmt.Errorf("arena: %d commands for %d heroes", len(cmds), len(a.heroes))
	}
	a.events = a.events[:0]
	if a.phase != Fighting {
		return nil
	}
	a.tick++
	for i := range a.heroes {
		if a.heroes[i].down() {
			continue
		}
		a.command(i, cmds[i])
		if err := a.moveHero(i, cmds[i].Move); err != nil {
			return err
		}
	}
	for i := range a.heroes {
		if err := a.strike(i); err != nil {
			return err
		}
	}
	for i := range a.enemies {
		if e := &a.enemies[i]; e.Alive {
			if err := a.walkEnemy(e); err != nil {
				return err
			}
		}
	}
	a.hurtHeroes()
	if err := a.advanceWaves(); err != nil {
		return err
	}
	for i := range a.heroes {
		h := &a.heroes[i]
		h.swing = max(h.swing-1, 0)
		h.dashLeft = max(h.dashLeft-1, 0)
		h.cooling = max(h.cooling-1, 0)
		h.hurt = max(h.hurt-1, 0)
	}
	a.fold()
	return nil
}

// command starts a dash or a swing and turns the hero toward its movement.
func (a *Arena) command(i int, cmd Command) {
	h := &a.heroes[i]
	move := clampMove(cmd.Move)
	if move != (fixed.Vec2{}) && !h.Swinging() && !h.Dashing() {
		h.Facing = move
	}
	switch {
	case cmd.Dash && h.cooling == 0 && !h.Swinging() && !h.Dashing():
		h.dashDir, h.dashLeft, h.cooling = h.Facing, dashTicks, DashCooldown
		a.events = append(a.events, Event{Kind: Dashed, Hero: i})
	case cmd.Attack && !h.Swinging() && !h.Dashing():
		h.swing, h.swingSeq = SwingTicks, h.swingSeq+1
		a.events = append(a.events, Event{Kind: Swung, Hero: i})
	}
}

func (a *Arena) moveHero(i int, move fixed.Vec2) error {
	h := &a.heroes[i]
	var step fixed.Vec2
	switch {
	case h.Dashing():
		step = h.dashDir.WithLength(dashSpeed)
	case h.Swinging():
		step = clampMove(move).Scale(heroSpeed / swingSlow)
	default:
		step = clampMove(move).Scale(heroSpeed)
	}
	if step == (fixed.Vec2{}) {
		return nil
	}
	return a.moveBody(&h.Body, step)
}

// moveBody moves a body among the world and the other bodies, and stores it.
func (a *Arena) moveBody(body *collide.Shape, step fixed.Vec2) error {
	result, err := a.world.MoveAmong(a.bodies, *body, step.X, step.Y)
	if err != nil {
		return fmt.Errorf("arena: move body %d: %w", body.ID, err)
	}
	*body = result.Body
	if err := a.bodies.Set(*body); err != nil {
		return fmt.Errorf("arena: store body %d: %w", body.ID, err)
	}
	return nil
}

// strike tests the swing's hitbox of hero i while it is live. Each enemy takes one hit
// per swing of each hero, however many ticks the hitbox is live.
func (a *Arena) strike(i int) error {
	h := &a.heroes[i]
	elapsed := SwingTicks - h.swing
	if h.down() || !h.Swinging() || elapsed < a.swing.From || elapsed >= a.swing.To {
		return nil
	}
	c := center(h.Body.Footprint).Add(h.Facing.WithLength(a.swing.Reach))
	box := fixed.Rect{
		Min: fixed.Vec2{X: c.X.Sub(a.swing.Half), Y: c.Y.Sub(a.swing.Half)},
		Max: fixed.Vec2{X: c.X.Add(a.swing.Half), Y: c.Y.Add(a.swing.Half)},
	}
	var err error
	a.struck, err = a.world.Query(a.struck[:0], a.bodies, collide.Shape{
		Footprint: box, Vertical: h.Body.Vertical, Mask: enemyLayer,
	})
	if err != nil {
		return fmt.Errorf("arena: swing query: %w", err)
	}
	for _, hit := range a.struck {
		id := hit.ID
		e := a.Enemy(id)
		if e == nil || !e.Alive || e.hitBy[i] == h.swingSeq {
			continue
		}
		e.hitBy[i], e.HP = h.swingSeq, e.HP-1
		a.events = append(a.events, Event{Kind: Struck, ID: id, Hero: i})
		if e.HP <= 0 {
			e.Alive = false
			a.bodies.Remove(id)
			a.events = append(a.events, Event{Kind: Defeated, ID: id, Hero: i})
			continue
		}
		e.stun, e.push = knockStun, h.Facing.WithLength(knockSpeed)
	}
	return nil
}

// Swing is the swing the arena was made with.
func (a *Arena) Swing() Swing { return a.swing }

// Enemy returns the enemy with the given ID, or nil for the hero and unknown IDs.
func (a *Arena) Enemy(id uint64) *Enemy {
	if id < enemyBase || id-enemyBase >= uint64(len(a.enemies)) {
		return nil
	}
	return &a.enemies[id-enemyBase]
}

// walkEnemy moves a struck enemy by its push, and any other enemy toward the nearest hero.
func (a *Arena) walkEnemy(e *Enemy) error {
	if e.stun > 0 {
		e.stun--
		return a.moveBody(&e.Body, e.push)
	}
	c := center(e.Body.Footprint)
	if !e.hasWay || a.tick >= e.repathAt || c == e.way {
		a.aim(e, c, a.nearestHero(c))
	}
	d := e.way.Sub(c)
	step := d.WithLength(kinds[e.Kind].speed)
	// Never walk past the waypoint, which would make the enemy wobble around it.
	step.X = clampTo(step.X, d.X)
	step.Y = clampTo(step.Y, d.Y)
	if step == (fixed.Vec2{}) {
		return nil
	}
	return a.moveBody(&e.Body, step)
}

// nearestHero returns the center of the hero that is not down and nearest to c, by squared
// distance and then by index. When every hero is down it returns the first.
func (a *Arena) nearestHero(c fixed.Vec2) fixed.Vec2 {
	best, nearest := center(a.hero.Body.Footprint), fixed.Num(-1)
	for i := range a.heroes {
		h := &a.heroes[i]
		if h.down() {
			continue
		}
		hc := center(h.Body.Footprint)
		if d := hc.Sub(c).LengthSq(); nearest < 0 || d < nearest {
			best, nearest = hc, d
		}
	}
	return best
}

// aim picks the enemy's next waypoint: the middle of the next cell on the
// shortest route to the hero, or the hero itself when it is in reach.
func (a *Arena) aim(e *Enemy, c, hc fixed.Vec2) {
	e.hasWay, e.repathAt = true, a.tick+repathPeriod+e.ID%repathPeriod
	e.way = hc
	start, goal := grid.Cell{
		X: c.X.Floor(),
		Y: c.Y.Floor(),
	}, grid.Cell{
		X: hc.X.Floor(),
		Y: hc.Y.Floor(),
	}
	route, ok := a.router.AppendRoute(a.scratch[:0], start, goal, a.walk)
	if ok && len(route) > 1 {
		e.way = fixed.Vec2{
			X: fixed.FromInt(route[0].X) + fixed.One/2,
			Y: fixed.FromInt(route[0].Y) + fixed.One/2,
		}
	}
}

// hurtHeroes costs each hero that is not down or immune one health for the first enemy that
// touches it. A hero that falls stops blocking bodies, and the game is lost when all have fallen.
func (a *Arena) hurtHeroes() {
	left := 0
	for i := range a.heroes {
		h := &a.heroes[i]
		if h.down() {
			continue
		}
		if !h.Invulnerable() {
			for j := range a.enemies {
				e := &a.enemies[j]
				if !e.Alive || e.stun > 0 || !e.Body.Footprint.Expand(touch).Overlaps(h.Body.Footprint) {
					continue
				}
				h.HP--
				h.hurt = hurtTicks
				a.events = append(a.events, Event{Kind: Hurt, ID: e.ID, Hero: i})
				break
			}
		}
		if h.down() {
			a.bodies.Remove(h.Body.ID)
		} else {
			left++
		}
	}
	if left == 0 {
		a.phase = Lost
		a.events = append(a.events, Event{Kind: GameLost})
	}
}

// advanceWaves spawns the pending enemies of the current wave and starts the next
// wave a little after the last enemy falls.
func (a *Arena) advanceWaves() error {
	if a.phase != Fighting {
		return nil
	}
	if len(a.pending) > 0 {
		a.spawnWait--
		if a.spawnWait <= 0 {
			return a.spawn()
		}
		return nil
	}
	for i := range a.enemies {
		if a.enemies[i].Alive {
			return nil
		}
	}
	if a.wave == len(waves) {
		a.phase = Won
		a.events = append(a.events, Event{Kind: GameWon})
		return nil
	}
	a.waveWait--
	if a.waveWait <= 0 {
		a.pending = append(a.pending, waves[a.wave]...)
		a.events = append(
			a.events,
			Event{Kind: WaveStarted, ID: uint64(a.wave)},
		) // #nosec G115 -- a.wave is never negative.
		a.wave++
		a.waveWait, a.spawnWait = waveDelay, 0
	}
	return nil
}

// spawn puts the next pending enemy at the first spawn point, taken in turn, whose
// footprint is free. If none is free the enemy waits for the next tick.
func (a *Arena) spawn() error {
	alive := 0
	for i := range a.enemies {
		if a.enemies[i].Alive {
			alive++
		}
	}
	if alive >= MaxEnemies {
		return nil
	}
	for i := range a.spawns {
		at := a.spawns[(a.seq+i)%len(a.spawns)]
		foot := bodyAt(at)
		vertical := collide.Interval{Bottom: 0, Top: BodyTop}
		if len(a.bodies.Overlaps(a.hits[:0], foot, vertical)) > 0 {
			continue
		}
		kind := a.pending[0]
		a.pending = a.pending[:copy(a.pending, a.pending[1:])]
		e := Enemy{
			ID: enemyBase + uint64(len(a.enemies)), Kind: kind, HP: kinds[kind].hp, Alive: true,
		}
		e.Body = collide.Shape{ID: e.ID, Footprint: foot, Vertical: vertical, Layer: enemyLayer}
		if err := a.bodies.Set(e.Body); err != nil {
			return fmt.Errorf("arena: spawn enemy %d: %w", e.ID, err)
		}
		a.enemies = append(a.enemies, e)
		a.seq++
		a.spawnWait = spawnGap
		return nil
	}
	return nil
}

func (a *Arena) fold() {
	h := a.hero
	t := mix(a.trace, a.tick)
	t = mixInts(t, int64(h.Body.Footprint.Min.X), int64(h.Body.Footprint.Min.Y), int64(h.HP),
		int64(h.swing), int64(h.dashLeft), int64(h.cooling), int64(h.hurt))
	for i := 1; i < len(a.heroes); i++ {
		h := &a.heroes[i]
		t = mixInts(t, int64(h.Body.Footprint.Min.X), int64(h.Body.Footprint.Min.Y), int64(h.HP),
			int64(h.swing), int64(h.dashLeft), int64(h.cooling), int64(h.hurt))
	}
	for i := range a.enemies {
		e := &a.enemies[i]
		t = mix(t, e.ID)
		if e.Alive {
			t = mixInts(t, int64(e.Body.Footprint.Min.X), int64(e.Body.Footprint.Min.Y),
				int64(e.HP), int64(e.stun))
		}
	}
	a.trace = mixInts(t, int64(a.phase), int64(a.wave))
}

// mix folds one value into an FNV-1a style hash by its bit pattern.
func mix(h, v uint64) uint64 { return (h ^ v) * 1099511628211 }

func mixInts(h uint64, values ...int64) uint64 {
	for _, v := range values {
		h = mix(h, uint64(v)) // #nosec G115 -- only the bit pattern matters.
	}
	return h
}

func center(r fixed.Rect) fixed.Vec2 {
	return fixed.Vec2{X: r.Min.X.Add(BodySize / 2), Y: r.Min.Y.Add(BodySize / 2)}
}

func bodyAt(c fixed.Vec2) fixed.Rect {
	half := BodySize / 2
	return fixed.Rect{
		Min: fixed.Vec2{X: c.X.Sub(half), Y: c.Y.Sub(half)},
		Max: fixed.Vec2{X: c.X.Add(half), Y: c.Y.Add(half)},
	}
}

// clampMove keeps a vector of intent inside the unit disc, so a diagonal is no faster.
func clampMove(v fixed.Vec2) fixed.Vec2 {
	if v.Length() > fixed.One {
		return v.WithLength(fixed.One)
	}
	return v
}

// clampTo limits a step to the distance left on its axis, keeping its sign.
func clampTo(step, left fixed.Num) fixed.Num {
	if step.Abs() > left.Abs() {
		return left
	}
	return step
}

func markCells(cells []bool, width int, r fixed.Rect) {
	x0, y0 := r.Min.X.Floor(), r.Min.Y.Floor()
	x1, y1 := r.Max.X.Sub(1).Floor(), r.Max.Y.Sub(1).Floor()
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			cells[y*width+x] = true
		}
	}
}
