package main

import (
	"cmp"
	"fmt"
	"image/color"
	"slices"

	"github.com/krapht-foundation/goje/engine"
	"github.com/krapht-foundation/goje/engine/collide"
	"github.com/krapht-foundation/goje/engine/dynamics"
	"github.com/krapht-foundation/goje/engine/fixed"
)

// The terrace is the reference scene for RFC 0036. A scout, a dynamics body, walks over
// ground that has height: a ramp that pulls it back when it is not held, a stair of
// steps no taller than the step height, a one-way ledge that it jumps up through and drops
// through, and a lift that carries it. Keys set the scout's planar velocity every tick,
// as a controller does. Space jumps, and Space with Down held drops through a ledge.
const (
	terraceWidth, terraceHeight = 9, 6 // The board, in tiles.
	terraceStepHeight           = 8    // Pixels a body climbs by walking.
	terraceDropTicks            = 30
	terraceScoutID              = 1
	terraceLiftID               = 2
	terraceScoutHeight          = 20 // Pixels.
	// terraceLiftHeight is the lift's thickness in pixels.
	terraceLiftHeight = 12

	terraceSpeed fixed.Fine = fixed.FineOne * 5 / 64 // Tiles per tick on one ground axis.
	// terraceDiagonal is 1/√2 in 1/256, so diagonals are not faster.
	terraceDiagonal fixed.Fine = fixed.FineOne * 181 / 256
	terraceJump     fixed.Fine = 8 * fixed.FineOne // Pixels per tick.
	terraceLiftRate fixed.Fine = fixed.FineOne / 2 // Exact in binary, so the lift returns to the floor.

	// The lift waits at the bottom and at the top, then travels 24 pixels in 48 ticks. The wait is
	// long enough for a scout to walk across the board, jump, and land before it rises.
	terraceLiftWait   = 200
	terraceLiftTravel = 48
	terraceLiftCycle  = 2 * (terraceLiftWait + terraceLiftTravel)

	// The terrace's screen origin: ground (0, 0) at height 0, in logical pixels. A ground
	// point (x, y) in tiles at a height appears at (X + 16 (x − y), Y + 8 (x + y) − height).
	terraceOriginX, terraceOriginY = 136, 44
)

var (
	terraceRampColor    = color.NRGBA{R: 86, G: 168, B: 98, A: 255}
	terraceLandingColor = color.NRGBA{R: 60, G: 120, B: 80, A: 255}
	terraceStairColor   = color.NRGBA{R: 176, G: 128, B: 204, A: 255}
	terraceLedgeColor   = color.NRGBA{R: 235, G: 200, B: 75, A: 255}
	terraceLiftColor    = color.NRGBA{R: 90, G: 160, B: 240, A: 255}
	terraceShadowColor  = color.NRGBA{R: 7, G: 13, B: 22, A: 255}
)

// terraceGround is the ground, with a color for each surface. Heights are in pixels.
var terraceGround = []struct {
	surface collide.Surface
	color   color.NRGBA
}{
	// The ramp rises 24 pixels over three tiles, along +X, to a landing of the same height.
	{collide.Surface{
		ID: 1, Footprint: yardTiles(2, 0, 5, 2), Kind: collide.RampPosX, Low: 0, High: 24,
	}, terraceRampColor},
	{
		collide.Surface{ID: 2, Footprint: yardTiles(5, 0, 6, 2), Low: 24, High: 24},
		terraceLandingColor,
	},
	// Each step of the stair is exactly the step height above the last.
	{collide.Surface{ID: 3, Footprint: yardTiles(2, 3, 3, 5), Low: 8, High: 8}, terraceStairColor},
	{collide.Surface{ID: 4, Footprint: yardTiles(3, 3, 4, 5), Low: 16, High: 16}, terraceStairColor},
	{collide.Surface{ID: 5, Footprint: yardTiles(4, 3, 5, 5), Low: 24, High: 24}, terraceStairColor},
	// The ledge is above the scout's head and one-way: it is jumped up through.
	{collide.Surface{
		ID: 6, Footprint: yardTiles(6, 3, 8, 5), Low: 40, High: 40, OneWay: true,
	}, terraceLedgeColor},
}

// terraceSim is the simulation. It knows nothing about drawing.
type terraceSim struct {
	space *dynamics.Space
}

func newTerraceSim() (*terraceSim, error) {
	world, err := collide.New(terraceWidth, terraceHeight, nil, nil)
	if err != nil {
		return nil, fmt.Errorf("build terrace world: %w", err)
	}
	surfaces := make([]collide.Surface, len(terraceGround))
	for i, g := range terraceGround {
		surfaces[i] = g.surface
	}
	ground, err := collide.NewGround(terraceWidth, terraceHeight, surfaces)
	if err != nil {
		return nil, fmt.Errorf("build terrace ground: %w", err)
	}
	space, err := dynamics.NewSpace(world, ground, dynamics.Config{
		Gravity: -fixed.FineOne / 2, StepHeight: terraceStepHeight, SleepTicks: 65535,
	})
	if err != nil {
		return nil, fmt.Errorf("build terrace space: %w", err)
	}
	// The scout is half a tile wide and starts in the lane between the ramp and the stair.
	const spawnX, spawnY = fixed.One, fixed.One * 5 / 2
	scout := dynamics.BodyDef{
		ID: terraceScoutID,
		Shape: collide.Shape{
			Footprint: fixed.Rect{
				Min: fixed.Vec2{X: spawnX - fixed.One/4, Y: spawnY - fixed.One/4},
				Max: fixed.Vec2{X: spawnX + fixed.One/4, Y: spawnY + fixed.One/4},
			},
			Vertical: collide.Interval{Bottom: 0, Top: terraceScoutHeight},
		},
		Mass: fixed.FineOne, // Friction is zero, so a ramp pulls a scout that is not held.
	}
	// A zero mass is an infinite one: the game moves the lift, and it carries what stands on it.
	lift := dynamics.BodyDef{
		ID: terraceLiftID,
		Shape: collide.Shape{
			Footprint: yardTiles(6, 0, 8, 2),
			Vertical:  collide.Interval{Bottom: 0, Top: terraceLiftHeight},
		},
	}
	for _, def := range [...]dynamics.BodyDef{scout, lift} {
		if err := space.Add(def); err != nil {
			return nil, fmt.Errorf("add terrace body %d: %w", def.ID, err)
		}
	}
	return &terraceSim{space: space}, nil
}

// terraceKeys returns the keys that walk along the ground axes gx and gy, each −1, 0, or 1.
// Keys are relative to the screen, as in the yard, so each ground axis takes two keys.
func terraceKeys(gx, gy int) (keys engine.Keys) {
	switch cmp.Compare(gx-gy, 0) {
	case 1:
		keys |= engine.KeyArrowRight
	case -1:
		keys |= engine.KeyArrowLeft
	}
	switch cmp.Compare(gx+gy, 0) {
	case 1:
		keys |= engine.KeyArrowDown
	case -1:
		keys |= engine.KeyArrowUp
	}
	return keys
}

// Routes from the spawn, in ground tiles, that the tests and the smokes walk to reach each
// feature. A route's last point is where the scout stands to climb, jump, or board.
var (
	terraceRampRoute  = [...][2]float64{{1, 1}, {5.5, 1}}
	terraceStairRoute = [...][2]float64{{1, 4}, {4.5, 4}}
	terraceLedgeRoute = [...][2]float64{{7, 2.5}, {7, 4}}
	terraceLiftRoute  = [...][2]float64{{7, 2.4}} // Beside the lift's south edge.
)

// terraceToward returns the keys that walk the scout from (x, y) toward (tx, ty), and
// whether it is within a step of it.
func terraceToward(x, y, tx, ty float64) (keys engine.Keys, arrived bool) {
	towards := func(d float64) int {
		const tolerance = 0.08 // Just over one tick's walk, so the scout never oscillates.
		switch {
		case d > tolerance:
			return 1
		case d < -tolerance:
			return -1
		}
		return 0
	}
	gx, gy := towards(tx-x), towards(ty-y)
	return terraceKeys(gx, gy), gx == 0 && gy == 0
}

// step applies one tick of input to the scout and the lift, and steps the space.
func (s *terraceSim) step(in engine.Input) error {
	scout, _ := s.space.Body(terraceScoutID)
	h := axis(in.Held, engine.KeyArrowLeft|engine.KeyA, engine.KeyArrowRight|engine.KeyD)
	v := axis(in.Held, engine.KeyArrowUp|engine.KeyW, engine.KeyArrowDown|engine.KeyS)
	gx, gy := min(1, max(-1, h+v)), min(1, max(-1, v-h))
	speed := terraceSpeed
	if gx != 0 && gy != 0 {
		speed = speed.Mul(terraceDiagonal)
	}
	// The controller owns the planar velocity and leaves the vertical one to gravity.
	velocity := dynamics.Vec3{
		X: speed * fixed.Fine(gx),
		Y: speed * fixed.Fine(gy),
		Z: scout.Velocity.Z,
	}
	if in.Pressed.Has(engine.KeySpace) && scout.Supported {
		if in.Held&(engine.KeyArrowDown|engine.KeyS) != 0 {
			if err := s.space.DropThrough(terraceScoutID, terraceDropTicks); err != nil {
				return fmt.Errorf("drop scout: %w", err)
			}
		} else {
			velocity.Z = terraceJump
		}
	}
	if err := s.space.SetVelocity(terraceScoutID, velocity); err != nil {
		return fmt.Errorf("move scout: %w", err)
	}
	var lift dynamics.Vec3
	switch phase := int(s.space.Tick() % terraceLiftCycle); {
	case phase >= terraceLiftWait && phase < terraceLiftWait+terraceLiftTravel:
		lift.Z = terraceLiftRate
	case phase >= terraceLiftCycle-terraceLiftTravel:
		lift.Z = -terraceLiftRate
	}
	if err := s.space.SetVelocity(terraceLiftID, lift); err != nil {
		return fmt.Errorf("move lift: %w", err)
	}
	if err := s.space.Step(); err != nil {
		return fmt.Errorf("step terrace: %w", err)
	}
	return nil
}

// scout returns the scout's ground position in tiles and the height of its bottom in pixels.
func (s *terraceSim) scout() (x, y, z float64) { return s.pose(terraceScoutID) }

// lift returns the lift's center in tiles and the height of its bottom in pixels.
func (s *terraceSim) lift() (x, y, z float64) { return s.pose(terraceLiftID) }

func (s *terraceSim) pose(id uint64) (x, y, z float64) {
	b, _ := s.space.Body(id)
	return b.Position.X.Float64(), b.Position.Y.Float64(), b.Z.Float64()
}

// terraceScreen converts a ground position in tiles and a height in pixels to logical
// viewport pixels.
func terraceScreen(x, y, z float64) (screenX, screenY float64) {
	return terraceOriginX + 16*(x-y), terraceOriginY + 8*(x+y) - z
}

// terraceTile is one tile of a surface, drawn as a flat diamond-sized rectangle.
type terraceTile struct {
	x, y, z float64 // Center in tiles and top height in pixels.
	color   color.NRGBA
}

// terraceTiles lists each tile of the ground, far to near. Ramps are drawn from the height
// at each tile's center, and rise along +X, as the terrace's only ramp does.
func terraceTiles() []terraceTile {
	var tiles []terraceTile
	for _, g := range terraceGround {
		s := g.surface
		for y := s.Footprint.Min.Y.Floor(); y < s.Footprint.Max.Y.Floor(); y++ {
			for x := s.Footprint.Min.X.Floor(); x < s.Footprint.Max.X.Floor(); x++ {
				z := float64(s.Low)
				if s.Kind == collide.RampPosX {
					run := float64(s.Footprint.Max.X.Floor() - s.Footprint.Min.X.Floor())
					z += float64(s.High-s.Low) * (float64(x-s.Footprint.Min.X.Floor()) + 0.5) / run
				}
				tiles = append(tiles, terraceTile{float64(x) + 0.5, float64(y) + 0.5, z, g.color})
			}
		}
	}
	slices.SortStableFunc(tiles, func(a, b terraceTile) int {
		return cmp.Compare(a.x+a.y, b.x+b.y)
	})
	return tiles
}

// terraceScene draws the terrace and runs its simulation one tick per Update.
type terraceScene struct {
	sim   *terraceSim
	tiles []terraceTile
}

func newTerraceScene() engine.Scene { return &terraceScene{} }

func (s *terraceScene) Enter() error {
	sim, err := newTerraceSim()
	if err != nil {
		return err
	}
	s.sim, s.tiles = sim, terraceTiles()
	return nil
}

func (*terraceScene) Exit() {}

func (s *terraceScene) Update(tick engine.Tick) (engine.Transition, error) {
	if tick.Input.Pressed.Has(engine.KeyR) {
		return engine.Restart(), nil
	}
	return engine.Transition{}, s.sim.step(tick.Input)
}

func tileRect(canvas engine.Canvas, x, y, z float64, fill color.NRGBA) {
	sx, sy := terraceScreen(x, y, z)
	canvas.Rect(float32(sx)-16, float32(sy)-8, 32, 16, fill)
}

func (s *terraceScene) Draw(canvas engine.Canvas) {
	canvas.Clear(color.NRGBA{R: 20, G: 28, B: 41, A: 255})
	grid := color.NRGBA{R: 63, G: 84, B: 108, A: 255}
	for i := range terraceWidth + 1 {
		x1, y1 := terraceScreen(float64(i), 0, 0)
		x2, y2 := terraceScreen(float64(i), terraceHeight, 0)
		canvas.Line(float32(x1), float32(y1), float32(x2), float32(y2), 1, grid)
	}
	for i := range terraceHeight + 1 {
		x1, y1 := terraceScreen(0, float64(i), 0)
		x2, y2 := terraceScreen(terraceWidth, float64(i), 0)
		canvas.Line(float32(x1), float32(y1), float32(x2), float32(y2), 1, grid)
	}
	for _, t := range s.tiles {
		tileRect(canvas, t.x, t.y, t.z, t.color)
	}
	lx, ly, lz := s.sim.lift()
	for _, o := range [4][2]float64{{-0.5, -0.5}, {0.5, -0.5}, {-0.5, 0.5}, {0.5, 0.5}} {
		tileRect(canvas, lx+o[0], ly+o[1], lz+terraceLiftHeight, terraceLiftColor)
	}
	// The shadow stays on the floor, so the gap between it and the scout is its height.
	x, y, z := s.sim.scout()
	fx, fy := terraceScreen(x, y, 0)
	canvas.Rect(float32(fx)-7, float32(fy)-2, 14, 4, terraceShadowColor)
	sx, sy := terraceScreen(x, y, z)
	canvas.Rect(float32(sx)-5, float32(sy)-14, 10, 14, markerColor)
}
