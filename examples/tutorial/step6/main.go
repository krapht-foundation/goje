// Command tutorial is a Goje game. A tomato walks around a room you can edit in
// the Level Builder: arrow keys or WASD move it, and a tap or click walks it toward
// the point. Walls stop it. It collects the tokens that the level places, and a
// chaser that patrols the room sends it back to the start. A score counts the tokens,
// and a message says when the level is cleared. A sound plays for each token, and the
// chaser walks with the same animated sprite as the tomato. A title screen opens the
// game, a restart goes back to the level, and the best score is saved between runs.
//
// To tell players about new versions, see update.Check and docs/building.md.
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
	"log/slog"
	"slices"

	"github.com/krapht-foundation/goje/audio"
	"github.com/krapht-foundation/goje/engine"
	"github.com/krapht-foundation/goje/engine/collide"
	"github.com/krapht-foundation/goje/engine/fixed"
	"github.com/krapht-foundation/goje/engine/flow"
	"github.com/krapht-foundation/goje/engine/replay"
	"github.com/krapht-foundation/goje/font"
	"github.com/krapht-foundation/goje/level"
	"github.com/krapht-foundation/goje/platform"
	"github.com/krapht-foundation/goje/project"
	"github.com/krapht-foundation/goje/sprite"
	"github.com/krapht-foundation/goje/ui"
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
	// pixel is one logical pixel in the fixed-point unit of the ground plane, where a
	// whole cell is fixed.One.
	pixel fixed.Num = fixed.One / cell
	// speed is how far the tomato walks in one tick along each axis.
	speed = 2 * pixel
	// chaserSpeed is how far the chaser walks in one tick along each axis.
	chaserSpeed = pixel
	// popCue is the number of the token sound in platform.Config.Sounds.
	popCue = 0
	// gameName names the game to the store and to saved files. Its letters are limited by
	// platform.NewStore.
	gameName = "tutorial"
	// bestKey is where the best score lives in the store.
	bestKey = "best"
)

var (
	background = color.NRGBA{R: 20, G: 28, B: 41, A: 255}
	floor      = color.NRGBA{R: 52, G: 69, B: 87, A: 255}
	wall       = color.NRGBA{R: 99, G: 112, B: 129, A: 255}
	tokenColor = color.NRGBA{R: 80, G: 200, B: 220, A: 255}
	chaserTint = color.NRGBA{R: 200, G: 60, B: 200, A: 255}
	gold       = color.NRGBA{R: 250, G: 204, B: 21, A: 255}
	titleColor = color.NRGBA{R: 180, G: 160, B: 255, A: 255}

	// tokenHalf and chaserHalf are how far a token and the chaser reach from their middles.
	tokenHalf  = fixed.Vec2{X: 5 * pixel, Y: 5 * pixel}
	chaserHalf = fixed.Vec2{X: 8 * pixel, Y: 8 * pixel}
	// half is how far the tomato's footprint reaches from its middle, the part of it that hits walls.
	half = fixed.Vec2{X: 6 * pixel, Y: 4 * pixel}
	// wallHeight and bodyHeight are vertical extents. A body is blocked only by a
	// solid whose extent overlaps its own.
	wallHeight = collide.Interval{Bottom: 0, Top: 32}
	bodyHeight = collide.Interval{Bottom: 0, Top: 16}

	// panel is the look of the score bar and the message: gold text on a dark panel.
	panel = func() ui.Style {
		style := ui.DefaultStyle()
		style.Text, style.TextScale, style.Padding = gold, 2, 8
		return style
	}()
)

func main() {
	root, err := fs.Sub(files, "assets")
	if err != nil {
		log.Fatal(err)
	}
	// A game that cannot open a store plays without saving.
	store, err := platform.NewStore(gameName)
	if err != nil {
		slog.Warn("tutorial: the best score will not be saved", "error", err)
	}
	config, factory, err := load(root, store)
	if err != nil {
		log.Fatal(err)
	}
	if err := platform.Run(context.Background(), config, factory); err != nil {
		log.Fatal(err)
	}
}

// load reads the project and returns the window's settings and a factory for scenes. The
// store keeps the best score, and may be nil.
func load(root fs.FS, store platform.Store) (platform.Config, engine.SceneFactory, error) {
	loaded, err := project.Load(root)
	if err != nil {
		return platform.Config{}, nil, err
	}
	meta, err := metaOf(root)
	if err != nil {
		return platform.Config{}, nil, err
	}
	// The level says where things are, and the game decides what each kind of placement means.
	var (
		start    level.Placement
		tokens   []level.Placement
		route    []fixed.Vec2
		triggers []collide.Shape
	)
	for p := range loaded.Level.Placements() {
		switch p.Kind {
		case "tomato":
			start = p
		case "token":
			tokens = append(tokens, p)
			triggers = append(triggers, collide.Shape{
				ID: uint64(p.ID), Footprint: box(centre(p), tokenHalf), Vertical: bodyHeight,
			})
		case "waypoint":
			route = append(route, centre(p))
		}
	}
	if start.Kind == "" {
		return platform.Config{}, nil, errors.New("the room needs a placement of kind tomato")
	}
	if len(route) < 2 {
		return platform.Config{}, nil, errors.New("the room needs two or more waypoints")
	}
	// The world holds one solid for each wall cell of the level and one trigger for each
	// token. It never changes, so collecting a token does not remove its trigger.
	solids, _, err := collide.LevelShapes(loaded.Level, wallHeight)
	if err != nil {
		return platform.Config{}, nil, fmt.Errorf("read the walls: %w", err)
	}
	columns, rows := loaded.Level.Size()
	world, err := collide.New(columns, rows, solids, triggers)
	if err != nil {
		return platform.Config{}, nil, fmt.Errorf("build the world: %w", err)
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
	// The built-in font is a sheet too, and it goes into the same image.
	face := font.Builtin()
	atlas, at := platform.Pack(loaded.Ground, sheet.Image(), face.Image())
	idle, move, face = idle.InAtlas(at[1]), move.InAtlas(at[1]), face.InAtlas(at[2])
	tile := image.Rectangle{Min: at[0], Max: at[0].Add(loaded.Ground.Bounds().Size())}
	pop, err := decodeSound(root, "pop.wav")
	if err != nil {
		return platform.Config{}, nil, err
	}
	config := platform.Config{
		Title: "tutorial · Enter or tap: start · Arrows / WASD or tap: move",
		Width: columns * cell, Height: rows * cell, Image: atlas,
		Sounds: []audio.Clip{pop},
	}
	// The best score outlives every level, so the screens share one session. The title
	// and the level start each other, and so they name each other's factories.
	best := newSession(store, meta)
	var menu, play flow.Factory
	menu = func() flow.Scene {
		return &title{session: best, face: face, size: image.Pt(columns*cell, rows*cell), play: play}
	}
	play = func() flow.Scene {
		return &scene{
			board: loaded.Level, world: world, tile: tile, idle: idle, move: move, face: face,
			pos:     centre(start),
			tracker: collide.NewTracker(world),
			// Collecting removes tokens, so each scene needs its own list.
			tokens:  slices.Clone(tokens),
			chaser:  chaser{pos: route[0], route: route, next: 1},
			session: best, menu: menu, retry: play,
		}
	}
	// The stack of screens is one scene to the runtime. The title is at the bottom.
	return config, flow.New(menu), nil
}

// scene is the level: the tomato, the tokens left to collect, the chaser, and the score.
type scene struct {
	board       level.Board
	world       *collide.World
	tile        image.Rectangle
	idle, move  sprite.Clip
	face        font.Face
	player      sprite.Player
	pos         fixed.Vec2 // The middle of the tomato's footprint, in cells.
	goal        fixed.Vec2 // A tapped point, if walking is true.
	walking     bool
	tracker     *collide.Tracker
	events      []collide.Event
	tokens      []level.Placement // The tokens not yet collected.
	chaser      chaser
	score       int
	session     *session
	menu, retry flow.Factory // The title, and this level again.
}

// chaser patrols a list of waypoints, one after the other and then from the first again.
// It walks straight lines and does not look at walls, so a level has to put its waypoints
// where the way between them is open.
type chaser struct {
	pos    fixed.Vec2
	route  []fixed.Vec2
	next   int // The index of the waypoint that it walks to.
	player sprite.Player
}

// update walks one tick toward the next waypoint and turns to the one after it on arrival.
func (c *chaser) update() {
	goal := c.route[c.next]
	c.pos = c.pos.Add(fixed.Vec2{
		X: (goal.X - c.pos.X).Clamp(-chaserSpeed, chaserSpeed),
		Y: (goal.Y - c.pos.Y).Clamp(-chaserSpeed, chaserSpeed),
	})
	if c.pos == goal {
		c.next = (c.next + 1) % len(c.route)
	}
}

func (s *scene) Enter() error {
	s.player.Step(s.idle)
	s.chaser.player.Step(s.move)
	return nil
}

func (*scene) Exit() {}

// Update runs once per tick, 60 times a second, with the input of that tick.
func (s *scene) Update(tick engine.Tick) (flow.Result, error) {
	in := tick.Input
	dx := axis(in.Held, engine.KeyArrowLeft|engine.KeyA, engine.KeyArrowRight|engine.KeyD)
	dy := axis(in.Held, engine.KeyArrowUp|engine.KeyW, engine.KeyArrowDown|engine.KeyS)
	if press := in.PrimaryPress; press.Valid {
		s.goal = fixed.Vec2{X: fixed.Num(press.X) * pixel, Y: fixed.Num(press.Y) * pixel}
		s.walking = true
	}
	if dx != 0 || dy != 0 {
		s.walking = false // The keyboard wins over an old tap.
	} else if s.walking {
		dx, dy = step(s.goal.X-s.pos.X), step(s.goal.Y-s.pos.Y)
		s.walking = dx != 0 || dy != 0
	}
	// Move stops the body flush against a wall and reports how far it really went.
	result, err := s.world.Move(s.body(), dx*speed, dy*speed)
	if err != nil {
		return flow.Result{}, fmt.Errorf("move the tomato: %w", err)
	}
	s.pos = s.pos.Add(result.Moved)
	if result.Moved != (fixed.Vec2{}) {
		s.player.Step(s.move)
	} else {
		s.player.Step(s.idle)
	}
	// The tracker reports each token that the tomato has just started to overlap, once.
	s.events = s.tracker.Update(s.events[:0], []collide.Shape{s.body()})
	for _, event := range s.events {
		if event.Enter {
			if s.collect(event.Trigger) {
				tick.PlaySound(popCue)
			}
		}
	}
	s.chaser.update()
	s.chaser.player.Step(s.move)
	// A cleared level is over: the chaser no longer matters, and the player leaves it.
	if s.cleared() {
		s.session.finish(s.score)
		if confirmed(in) {
			return flow.Replace(s.menu), nil
		}
		return flow.Result{}, nil
	}
	// Touching the chaser ends the try, and the level starts again with a fresh scene.
	chaserBody := collide.Shape{Footprint: box(s.chaser.pos, chaserHalf)}
	if _, _, touching := collide.Separation(s.body(), chaserBody); touching {
		s.session.finish(s.score)
		return flow.Replace(s.retry), nil
	}
	return flow.Result{}, nil
}

// StateHash digests every piece of state that later updates read, so that a recording can
// check that a replay goes the same way. The runtime finds it through engine.Hasher.
func (s *scene) StateHash() uint64 {
	state := fmt.Appendf(nil, "%v %v %t %v %v %d %v %v",
		s.pos, s.goal, s.walking, s.chaser.pos, s.chaser.next, s.score, s.tokens,
		s.tracker.AppendOverlaps(nil))
	return replay.ContentHash(state)
}

// collect removes the token with the given ID from the game and scores it. It reports
// whether the game had that token.
func (s *scene) collect(id uint64) bool {
	before := len(s.tokens)
	s.tokens = slices.DeleteFunc(s.tokens, func(p level.Placement) bool { return uint64(p.ID) == id })
	s.score += before - len(s.tokens)
	return len(s.tokens) < before
}

// cleared reports whether every token has been collected.
func (s *scene) cleared() bool { return len(s.tokens) == 0 }

// body is the tomato's footprint as a collision shape.
func (s *scene) body() collide.Shape {
	return collide.Shape{ID: 1, Footprint: box(s.pos, half), Vertical: bodyHeight}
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
	for _, p := range s.tokens {
		fill(canvas, centre(p), tokenHalf, tokenColor)
	}
	// Both characters stand at the bottom of their footprints. The chaser is the same sprite
	// in another color.
	if frame, ok := s.chaser.player.Frame(); ok {
		x, y, w, h := frame.Destination(px(s.chaser.pos.X), px(s.chaser.pos.Y+chaserHalf.Y), 1)
		canvas.ImageTinted(frame.Source, x, y, w, h, chaserTint)
	}
	if frame, ok := s.player.Frame(); ok {
		x, y, w, h := frame.Destination(px(s.pos.X), px(s.pos.Y+half.Y), 1)
		canvas.Image(frame.Source, x, y, w, h)
	}
	// The score bar covers the top row of the room, which is wall.
	columns, _ = s.board.Size()
	bar := image.Rect(0, 0, columns*cell, cell)
	(&ui.Panel{Bounds: bar, Style: panel}).Draw(canvas)
	text := fmt.Sprintf("Score %d   Best %d", s.score, max(s.score, s.session.best))
	(&ui.Label{Bounds: bar, Text: text, Style: panel}).Draw(canvas, s.face)
	if s.cleared() {
		s.banner(canvas, "Level cleared! Press Enter")
	}
}

// banner shows a message in a panel across the middle of the room.
func (s *scene) banner(canvas engine.Canvas, text string) {
	columns, rows := s.board.Size()
	bounds := image.Rect(0, (rows-2)*cell/2, columns*cell, (rows+2)*cell/2)
	(&ui.Panel{Bounds: bounds, Style: panel}).Draw(canvas)
	(&ui.Label{Bounds: bounds, Text: text, Style: panel}).Draw(canvas, s.face)
}

// centre is the middle of the cell that a placement names.
func centre(p level.Placement) fixed.Vec2 {
	return fixed.Vec2{X: fixed.FromInt(p.X) + fixed.One/2, Y: fixed.FromInt(p.Y) + fixed.One/2}
}

// box is the rectangle around a middle point, reaching out by radius in each direction.
func box(middle, radius fixed.Vec2) fixed.Rect {
	return fixed.Rect{Min: middle.Sub(radius), Max: middle.Add(radius)}
}

// fill draws a box around a middle point.
func fill(canvas engine.Canvas, middle, radius fixed.Vec2, tint color.NRGBA) {
	canvas.Rect(px(middle.X-radius.X), px(middle.Y-radius.Y), px(2*radius.X), px(2*radius.Y), tint)
}

// px converts a distance on the ground plane to logical pixels for drawing. This is
// the one place where the tutorial leaves fixed-point numbers.
func px(n fixed.Num) float32 { return float32(n.Float64() * cell) }

// axis is -1, 0, or 1 for the keys held on one axis.
func axis(held, negative, positive engine.Keys) fixed.Num {
	var n fixed.Num
	if held&negative != 0 {
		n--
	}
	if held&positive != 0 {
		n++
	}
	return n
}

// step is the sign of d, or zero within one pixel, so a walking tomato stops at its goal.
func step(d fixed.Num) fixed.Num {
	switch {
	case d > pixel:
		return 1
	case d < -pixel:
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
