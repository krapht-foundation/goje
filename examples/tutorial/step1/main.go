// Command tutorial is a Goje game. A tomato walks around a room you can edit in
// the Level Builder: arrow keys or WASD move it, a tap or click walks it toward the
// point, and Space makes a sound. Walls stop it.
package main

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"image"
	"image/color"
	"io/fs"
	"log"

	"github.com/krapht-foundation/goje/audio"
	"github.com/krapht-foundation/goje/engine"
	"github.com/krapht-foundation/goje/level"
	"github.com/krapht-foundation/goje/platform"
	"github.com/krapht-foundation/goje/project"
	"github.com/krapht-foundation/goje/sprite"
)

// The assets directory is part of the program, so one file is all a player needs.
// goje.json names the level and the ground tile; project.Load checks them.
//
//go:embed assets
var files embed.FS

const (
	// cell is the size of a ground cell in logical pixels, and the room's size in
	// cells sets the window's logical size.
	cell = 32
	// halfFoot is half the width of the tomato's feet. Both feet must be on floor.
	halfFoot = 6
	popCue   = 0
)

var (
	background = color.NRGBA{R: 20, G: 28, B: 41, A: 255}
	floor      = color.NRGBA{R: 52, G: 69, B: 87, A: 255}
	wall       = color.NRGBA{R: 99, G: 112, B: 129, A: 255}
)

func main() {
	root, err := fs.Sub(files, "assets")
	if err != nil {
		log.Fatal(err)
	}
	config, factory, err := load(root)
	if err != nil {
		log.Fatal(err)
	}
	if err := platform.Run(context.Background(), config, factory); err != nil {
		log.Fatal(err)
	}
}

// load reads the project and returns the window's settings and a factory for scenes.
func load(root fs.FS) (platform.Config, engine.SceneFactory, error) {
	loaded, err := project.Load(root)
	if err != nil {
		return platform.Config{}, nil, err
	}
	var start level.Placement
	for p := range loaded.Level.Placements() {
		if p.Kind == "tomato" {
			start = p
			break
		}
	}
	if start.Kind == "" {
		return platform.Config{}, nil, errors.New("the room needs a placement of kind tomato")
	}
	sheet, err := decodeSheet(root, "tomato")
	if err != nil {
		return platform.Config{}, nil, err
	}
	idle, idleOK := sheet.Clip("idle")
	move, moveOK := sheet.Clip("move")
	if !idleOK || !moveOK {
		return platform.Config{}, nil, errors.New("tomato.json needs idle and move clips")
	}
	// The ground tile and the sprite sheet share one image, which the platform uploads once.
	atlas, at := platform.Pack(loaded.Ground, sheet.Image())
	idle, move = idle.InAtlas(at[1]), move.InAtlas(at[1])
	tile := image.Rectangle{Min: at[0], Max: at[0].Add(loaded.Ground.Bounds().Size())}
	pop, err := decodeSound(root, "pop.wav")
	if err != nil {
		return platform.Config{}, nil, err
	}
	columns, rows := loaded.Level.Size()
	config := platform.Config{
		Title: "tutorial · Arrows / WASD or tap: move · Space: pop",
		Width: columns * cell, Height: rows * cell, Image: atlas,
		Sounds: []audio.Clip{pop},
	}
	factory := func() engine.Scene {
		return &scene{
			board: loaded.Level, tile: tile, idle: idle, move: move,
			// The tomato stands at the bottom of its cell.
			x: start.X*cell + cell/2, y: (start.Y+1)*cell - 2,
		}
	}
	return config, factory, nil
}

// scene is the whole game: where the tomato is, and where it is walking to.
type scene struct {
	board      level.Board
	tile       image.Rectangle
	idle, move sprite.Clip
	player     sprite.Player
	x, y       int // The tomato's feet, in logical pixels.
	goalX      int // A tapped point, if walking is true.
	goalY      int
	walking    bool
}

func (s *scene) Enter() error {
	s.player.Step(s.idle)
	return nil
}

func (*scene) Exit() {}

// Update runs once per tick, 60 times a second, with the input of that tick.
func (s *scene) Update(tick engine.Tick) (engine.Transition, error) {
	in := tick.Input
	if in.Pressed.Has(engine.KeySpace) {
		tick.PlaySound(popCue)
	}
	dx := axis(in.Held, engine.KeyArrowLeft|engine.KeyA, engine.KeyArrowRight|engine.KeyD)
	dy := axis(in.Held, engine.KeyArrowUp|engine.KeyW, engine.KeyArrowDown|engine.KeyS)
	if press := in.PrimaryPress; press.Valid {
		s.goalX, s.goalY, s.walking = int(press.X), int(press.Y), true
	}
	if dx != 0 || dy != 0 {
		s.walking = false // The keyboard wins over an old tap.
	} else if s.walking {
		dx, dy = step(s.goalX-s.x), step(s.goalY-s.y)
		s.walking = dx != 0 || dy != 0
	}
	moved := s.walk(dx, 0)
	moved = s.walk(0, dy) || moved
	if moved {
		s.player.Step(s.move)
	} else {
		s.player.Step(s.idle)
	}
	return engine.Transition{}, nil
}

// walk moves the tomato one pixel along one axis unless a wall is in the way, and
// reports whether it moved. Moving one axis at a time lets it slide along a wall.
func (s *scene) walk(dx, dy int) bool {
	x, y := s.x+dx, s.y+dy
	if (dx == 0 && dy == 0) || !s.standable(x-halfFoot, y) || !s.standable(x+halfFoot, y) {
		return false
	}
	s.x, s.y = x, y
	return true
}

// standable reports whether a point is on floor. Pixels above the room are not.
func (s *scene) standable(x, y int) bool {
	return x >= 0 && y >= 0 && s.board.Walkable(x/cell, y/cell)
}

// Draw records the frame. It never changes the game.
func (s *scene) Draw(canvas engine.Canvas) {
	canvas.Clear(background)
	columns, rows := s.board.Size()
	for row := range rows {
		for column := range columns {
			x, y := float32(column*cell), float32(row*cell)
			if s.board.Walkable(column, row) {
				canvas.Rect(x, y, cell-1, cell-1, floor)
				canvas.Image(s.tile, x, y, cell, cell)
			} else {
				canvas.Rect(x, y, cell-1, cell-1, wall)
			}
		}
	}
	if frame, ok := s.player.Frame(); ok {
		x, y, w, h := frame.Destination(float32(s.x), float32(s.y), 1)
		canvas.Image(frame.Source, x, y, w, h)
	}
}

// axis is -1, 0, or 1 for the keys held on one axis.
func axis(held, negative, positive engine.Keys) int {
	n := 0
	if held&negative != 0 {
		n--
	}
	if held&positive != 0 {
		n++
	}
	return n
}

// step is the sign of d, or zero within one pixel, so a walking tomato stops at its goal.
func step(d int) int {
	switch {
	case d > 1:
		return 1
	case d < -1:
		return -1
	}
	return 0
}

func decodeSheet(root fs.FS, name string) (_ *sprite.Sheet, err error) {
	pixels, err := root.Open(name + ".png")
	if err != nil {
		return nil, fmt.Errorf("open %s.png: %w", name, err)
	}
	defer func() { err = errors.Join(err, pixels.Close()) }()
	clips, err := root.Open(name + ".json")
	if err != nil {
		return nil, fmt.Errorf("open %s.json: %w", name, err)
	}
	defer func() { err = errors.Join(err, clips.Close()) }()
	return sprite.Decode(pixels, clips)
}

func decodeSound(root fs.FS, name string) (_ audio.Clip, err error) {
	file, err := root.Open(name)
	if err != nil {
		return audio.Clip{}, fmt.Errorf("open %s: %w", name, err)
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	return audio.DecodeWAV(file)
}
