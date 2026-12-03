package main

import (
	"image/color"

	"github.com/krapht-foundation/goje/engine"
	"github.com/krapht-foundation/goje/internal/navbench"
)

// The crowd is the reference scene for RFC 0040. Two crowds of 48 agents cross a wall through
// a two-tile door in opposite directions, following a flow field and steering around each
// other. Space toggles the door, S turns steering off and on so that its effect shows, and R
// restarts. The scene steps once per tick and draws the board top-down, six pixels a tile.
const (
	crowdWidth, crowdHeight = 40, 24 // The board, in tiles.
	crowdDoor               = 2      // The door's width in tiles.
	crowdEach               = 48     // Agents in each crowd.
	crowdTile               = 6      // Pixels per tile.
	// The board's upper-left corner in logical pixels, which centers it in the 320 × 200 viewport.
	crowdOriginX, crowdOriginY = 40, 28
)

var (
	crowdFloorColor       = color.NRGBA{R: 30, G: 40, B: 56, A: 255}
	crowdWallColor        = color.NRGBA{R: 120, G: 132, B: 150, A: 255}
	crowdDoorColor        = color.NRGBA{R: 60, G: 150, B: 90, A: 255}
	crowdEastColor        = color.NRGBA{R: 90, G: 160, B: 240, A: 255}
	crowdWestColor        = color.NRGBA{R: 235, G: 120, B: 75, A: 255}
	crowdEastCrossedColor = color.NRGBA{R: 175, G: 225, B: 255, A: 255}
	crowdWestCrossedColor = color.NRGBA{R: 255, G: 220, B: 150, A: 255}
)

// crowdSim is the simulation and the controls. It knows nothing about drawing.
type crowdSim struct {
	door     *navbench.Doorway
	wantOpen bool // The door state the player asked for; a close waits for the doorway to clear.
	steering bool
}

func newCrowdSim() (*crowdSim, error) {
	door, err := navbench.NewDoorway(crowdWidth, crowdHeight, crowdDoor, crowdEach, crowdEach)
	if err != nil {
		return nil, err
	}
	return &crowdSim{door: door, wantOpen: true, steering: true}, nil
}

// step applies one tick of input and steps the crowd. A refused close is retried every tick
// until nobody stands in the door.
func (s *crowdSim) step(in engine.Input) error {
	if in.Pressed.Has(engine.KeySpace) {
		s.wantOpen = !s.wantOpen
	}
	if in.Pressed.Has(engine.KeyS) {
		s.steering = !s.steering
		s.door.SetSteering(s.steering)
	}
	if s.wantOpen != s.door.DoorOpen() {
		if _, err := s.door.SetDoor(s.wantOpen); err != nil {
			return err
		}
	}
	return s.door.Step()
}

// crowdScene draws the crowd and runs its simulation one tick per Update.
type crowdScene struct {
	sim *crowdSim
}

func newCrowdScene() engine.Scene { return &crowdScene{} }

func (s *crowdScene) Enter() error {
	sim, err := newCrowdSim()
	if err != nil {
		return err
	}
	s.sim = sim
	return nil
}

func (*crowdScene) Exit() {}

func (s *crowdScene) Update(tick engine.Tick) (engine.Transition, error) {
	if tick.Input.Pressed.Has(engine.KeyR) {
		return engine.Restart(), nil
	}
	return engine.Transition{}, s.sim.step(tick.Input)
}

// crowdCell returns the upper-left logical pixel of a board cell.
func crowdCell(x, y int) (px, py float32) {
	return float32(crowdOriginX + x*crowdTile), float32(crowdOriginY + y*crowdTile)
}

// crowdAgentColor is the agent's crowd color, lighter once it has crossed.
func crowdAgentColor(east, crossed bool) color.NRGBA {
	switch {
	case east && crossed:
		return crowdEastCrossedColor
	case east:
		return crowdEastColor
	case crossed:
		return crowdWestCrossedColor
	}
	return crowdWestColor
}

func (s *crowdScene) Draw(canvas engine.Canvas) {
	d := s.sim.door
	canvas.Clear(color.NRGBA{R: 14, G: 19, B: 28, A: 255})
	px, py := crowdCell(0, 0)
	canvas.Rect(px, py, crowdWidth*crowdTile, crowdHeight*crowdTile, crowdFloorColor)
	top, rows := d.DoorRows()
	for y := range d.Height() {
		for x := range d.Width() {
			if !d.Wall(x, y) {
				continue
			}
			px, py = crowdCell(x, y)
			canvas.Rect(px, py, crowdTile, crowdTile, crowdWallColor)
		}
	}
	if d.DoorOpen() {
		px, py = crowdCell(d.WallColumn(), top)
		canvas.Rect(px, py, crowdTile, float32(rows*crowdTile), crowdDoorColor)
	}
	for i, a := range d.Agents() {
		r := a.Footprint
		canvas.Rect(
			float32(crowdOriginX)+float32(r.Min.X.Float64()*crowdTile),
			float32(crowdOriginY)+float32(r.Min.Y.Float64()*crowdTile),
			float32((r.Max.X-r.Min.X).Float64()*crowdTile),
			float32((r.Max.Y-r.Min.Y).Float64()*crowdTile),
			crowdAgentColor(i < crowdEach, d.Crossed(i)),
		)
	}
}
