package dynamicsbench

import (
	"fmt"
	"math/rand/v2"

	"github.com/krapht-foundation/goje/engine/collide"
	"github.com/krapht-foundation/goje/engine/dynamics"
	"github.com/krapht-foundation/goje/engine/fixed"
)

const (
	// Platforms is the number of moving platforms in the terrain scene.
	Platforms = 16

	platformSpeed = fixed.FineOne / 20 // Tiles per tick.
	platformLeg   = 40                 // Ticks per side of a platform's square path.
	stepHeight    = 8                  // Pixels.
	terrainIDBase = 1 << 20            // Platform IDs start above every body's.
)

// Terrain is the benchmark scene with ground: ramps and stairs that bodies walk over, and
// moving platforms that carry the bodies that land on them.
type Terrain struct {
	space *dynamics.Space
}

// NewTerrain builds the terrain scene from a fixed seed. The pillars of New stand in it
// too, with ramps whose rise is within the step height so that no body is stopped by one,
// stairs of steps of the step height, and sixteen platforms of three tiles.
func NewTerrain() (*Terrain, error) {
	// A fixed seed makes the scene repeatable; this is not a security use.
	rng := rand.New(rand.NewPCG(2026, 36)) //nolint:gosec // see above
	var solids []collide.Shape
	blocked := make([]bool, Side*Side)
	block := func(x0, y0, x1, y1 int) {
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				blocked[y*Side+x] = true
			}
		}
	}
	rect := func(x0, y0, x1, y1 int) fixed.Rect {
		return fixed.Rect{
			Min: fixed.Vec2{X: fixed.FromInt(x0), Y: fixed.FromInt(y0)},
			Max: fixed.Vec2{X: fixed.FromInt(x1), Y: fixed.FromInt(y1)},
		}
	}
	// Ramps in eight bands of the board, one of each direction twice, and stairs beside them.
	kinds := []collide.SurfaceKind{
		collide.RampPosX,
		collide.RampNegX,
		collide.RampPosY,
		collide.RampNegY,
	}
	surfaces := make([]collide.Surface, 0, 8)
	for i := range 8 {
		x, y := 4+(i%4)*15, 4+(i/4)*30
		surfaces = append(surfaces, collide.Surface{
			ID: uint64(
				i + 1,
			),
			Footprint: rect(x, y, x+8, y+6),
			Kind:      kinds[i%4],
			Low:       0,
			High:      stepHeight,
		})
		block(x, y, x+8, y+6)
		for k := range 3 {
			sx := x + k
			solids = append(solids, collide.Shape{
				ID: uint64(1000 + i*3 + k), Footprint: rect(sx, y+7, sx+1, y+8),
				Vertical: collide.Interval{Bottom: 0, Top: int32(k+1) * stepHeight},
			})
		}
		block(x, y+7, x+3, y+8)
	}
	platforms := make([][2]int, 0, Platforms)
	for len(platforms) < Platforms {
		x, y := 2+rng.IntN(Side-10), 2+rng.IntN(Side-10)
		free := true
		for dy := -1; dy < 5 && free; dy++ {
			for dx := -1; dx < 5 && free; dx++ {
				free = !blocked[(y+dy)*Side+x+dx]
			}
		}
		if free {
			platforms = append(platforms, [2]int{x, y})
			block(x-1, y-1, x+5, y+5)
		}
	}
	for cell := range blocked {
		if blocked[cell] || rng.IntN(pillarEvery) != 0 {
			continue
		}
		blocked[cell] = true
		x, y := cell%Side, cell/Side
		solids = append(solids, collide.Shape{
			ID: uint64(
				cell,
			) + 10000,
			Footprint: rect(x, y, x+1, y+1),
			Vertical:  collide.Interval{Bottom: 0, Top: 32},
		})
	}
	world, err := collide.New(Side, Side, solids, nil)
	if err != nil {
		return nil, fmt.Errorf("build terrain world: %w", err)
	}
	ground, err := collide.NewGround(Side, Side, surfaces)
	if err != nil {
		return nil, fmt.Errorf("build terrain ground: %w", err)
	}
	space, err := dynamics.NewSpace(
		world,
		ground,
		dynamics.Config{Gravity: -fixed.FineOne / 2, StepHeight: stepHeight},
	)
	if err != nil {
		return nil, fmt.Errorf("build terrain space: %w", err)
	}
	for i, p := range platforms {
		err := space.Add(dynamics.BodyDef{
			ID: terrainIDBase + uint64(i),
			Shape: collide.Shape{
				Footprint: rect(
					p[0],
					p[1],
					p[0]+3,
					p[1]+3,
				),
				Vertical: collide.Interval{Bottom: 0, Top: stepHeight},
			},
		})
		if err != nil {
			return nil, fmt.Errorf("add platform %d: %w", i, err)
		}
	}
	const unit = fixed.FineOne / 256
	for id := uint64(1); id <= Bodies; {
		cell := rng.IntN(Side * Side)
		if blocked[cell] {
			continue
		}
		x := fixed.FromInt(cell%Side) + (fixed.One-bodySize)/2
		y := fixed.FromInt(cell/Side) + (fixed.One-bodySize)/2
		err := space.Add(dynamics.BodyDef{
			ID: id,
			Shape: collide.Shape{
				Footprint: fixed.Rect{
					Min: fixed.Vec2{X: x, Y: y}, Max: fixed.Vec2{X: x + bodySize, Y: y + bodySize},
				},
				Vertical: collide.Interval{Bottom: 0, Top: 20},
			},
			Velocity: dynamics.Vec3{
				X: fixed.Fine(rng.Int32N(2*maxSpeed+1)-maxSpeed) * unit,
				Y: fixed.Fine(rng.Int32N(2*maxSpeed+1)-maxSpeed) * unit,
			},
			Mass: fixed.FineOne, Restitution: fixed.FineOne,
		})
		if err != nil {
			return nil, fmt.Errorf("add body %d: %w", id, err)
		}
		id++
	}
	return &Terrain{space: space}, nil
}

// Space returns the scene's space.
func (t *Terrain) Space() *dynamics.Space { return t.space }

// Step drives every platform one leg of its square path, and steps the space.
func (t *Terrain) Step() error {
	v := [4]dynamics.Vec3{
		{X: platformSpeed}, {Y: platformSpeed}, {X: -platformSpeed}, {Y: -platformSpeed},
	}
	leg := v[t.space.Tick()/platformLeg%4]
	for i := range Platforms {
		if err := t.space.SetVelocity(terrainIDBase+uint64(i), leg); err != nil {
			return err
		}
	}
	return t.space.Step()
}
