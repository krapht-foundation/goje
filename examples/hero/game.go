// Command hero is a game-owned, directly controlled 2.5D action game (RFC 0021): steer
// the hero through an isometric arena, swing at enemies, dash away from them, and clear
// three waves.
//
// The rules live in package arena and the input boundary in package control. This
// command loads the assets, turns each tick's input into a command, steps the rules,
// and draws the result. It never reads a clock, and the camera and effects are
// presentation only, so a recording of its input replays to the same state.
package main

import (
	"embed"
	"errors"
	"fmt"
	"image"
	"io/fs"
	"log"

	"github.com/krapht-foundation/goje/audio"
	"github.com/krapht-foundation/goje/engine"
	"github.com/krapht-foundation/goje/engine/action"
	"github.com/krapht-foundation/goje/engine/collide"
	"github.com/krapht-foundation/goje/engine/effects"
	"github.com/krapht-foundation/goje/engine/gmath"
	"github.com/krapht-foundation/goje/engine/replay"
	"github.com/krapht-foundation/goje/examples/hero/arena"
	"github.com/krapht-foundation/goje/examples/hero/control"
	"github.com/krapht-foundation/goje/font"
	"github.com/krapht-foundation/goje/level"
	"github.com/krapht-foundation/goje/locale"
	"github.com/krapht-foundation/goje/platform"
	"github.com/krapht-foundation/goje/project"
	"github.com/krapht-foundation/goje/sprite"
)

//go:embed assets
var files embed.FS

const (
	width, height = 480, 270
	// zoom is the camera's scale. The arena is larger than the viewport at this scale, so
	// the camera follows the hero.
	zoom = 2.0
	// follow is the share of the distance to the hero that the camera closes each tick.
	follow = 0.15
	// restartDelay is how many ticks a finished game ignores the restart buttons, so a
	// press meant for the last enemy does not skip the result.
	restartDelay = 30
	// wallBase is the first ID of the walls in the world item list. Hero and enemy IDs
	// are below it.
	wallBase uint64 = 1 << 48
	// A wall is tallWall pixels high on the screen, except along the two edges that face the
	// viewer, where it is a low curb of lowWall so that it does not hide the arena.
	tallWall, lowWall = 24, 8
)

var projection = engine.Isometric{HalfTileWidth: 16, HalfTileHeight: 8}

// layout places the touch controls in the bottom right, where thumbs rest. The left
// half of the screen steers.
var layout = control.Layout{
	Attack:    control.Rect{X: 394, Y: 178, W: 76, H: 76},
	Dash:      control.Rect{X: 322, Y: 202, W: 60, H: 52},
	StickZone: width / 2,
}

// The sound cues, in the order of cueNames.
const (
	cueSwing = iota
	cueDash
	cueHit
	cueDefeated
	cueHurt
	cueWave
	cueWin
	cueLose
	cueCount
)

// cueNames are the files in assets/sounds, one per cue.
var cueNames = [cueCount]string{
	cueSwing:    "swing",
	cueDash:     "dash",
	cueHit:      "hit",
	cueDefeated: "defeated",
	cueHurt:     "hurt",
	cueWave:     "wave",
	cueWin:      "win",
	cueLose:     "lose",
}

func main() {
	root, err := fs.Sub(files, "assets")
	if err != nil {
		log.Fatal(err)
	}
	w, config, err := load(root)
	if err != nil {
		log.Fatal(err)
	}
	w.title = true
	w.openStore()
	if err := run(config, w); err != nil {
		log.Fatal(err)
	}
}

// world is everything a scene needs that does not change: the level, the art, and
// the sounds. A restart makes a new scene from it without touching the file system.
type world struct {
	board  level.Board
	ground image.Rectangle // Where the ground tile is in the launch image.
	face   font.Face
	// The hero's clips, and the enemies' by name.
	idle, move, dash sprite.Clip
	swingClip        sprite.Clip
	// swing is the rules' swing, which the swing clip gives.
	swing  arena.Swing
	enemy  map[string]sprite.Clip
	walls  []wall
	wallAt []int // For each cell, its index in walls, or -1.
	// minX, maxX, minY, maxY bound the arena in unzoomed projected pixels, walls included.
	minX, maxX, minY, maxY float64
	// levelJSON is the arena's file, which with the bindings makes the content of a recording.
	levelJSON []byte
	meta      replay.Meta
	// binds are the player's bindings. A scene reads a copy, so a rebind takes hold in the next
	// game, and the options screen edits these.
	binds *action.Map
	// store keeps the settings between runs. It is nil when the host has none.
	store platform.Store
	// title is whether a run opens on the title screen.
	title bool
	// text holds the words of the game in every language, and lang is the one in use. Both outlive
	// a restart, so a player's choice of language stays.
	text *locale.Table
	lang string
}

// wall is a blocked cell and the faces of its block that a viewer can see.
type wall struct {
	id          uint64
	height      float32 // The block's height on the screen, in unzoomed pixels.
	x, y        int
	left, right bool
}

func load(root fs.FS) (*world, platform.Config, error) {
	loaded, err := project.Load(root)
	if err != nil {
		return nil, platform.Config{}, err
	}
	heroSheet, err := decodeSheet(root, "hero")
	if err != nil {
		return nil, platform.Config{}, err
	}
	enemySheet, err := decodeSheet(root, "enemies")
	if err != nil {
		return nil, platform.Config{}, err
	}
	text, err := loadText(root)
	if err != nil {
		return nil, platform.Config{}, err
	}
	cues, err := loadCues(root)
	if err != nil {
		return nil, platform.Config{}, err
	}
	levelJSON, err := fs.ReadFile(root, "arena.json")
	if err != nil {
		return nil, platform.Config{}, fmt.Errorf("read the arena: %w", err)
	}
	// Pack the ground tile, the sheets, and the built-in font into the single launch image.
	face := font.Builtin()
	atlas, at := platform.Pack(loaded.Ground, heroSheet.Image(), enemySheet.Image(), face.Image())
	w := &world{
		board:     loaded.Level,
		ground:    image.Rectangle{Min: at[0], Max: at[0].Add(loaded.Ground.Bounds().Size())},
		face:      face.InAtlas(at[3]),
		enemy:     map[string]sprite.Clip{},
		levelJSON: levelJSON,
		text:      text, lang: text.Default(),
	}
	if w.binds, err = control.NewBindings(nil); err != nil {
		return nil, platform.Config{}, err
	}
	w.updateMeta()
	for name, dst := range map[string]*sprite.Clip{
		"idle": &w.idle, "move": &w.move, "swing": &w.swingClip, "dash": &w.dash,
	} {
		if *dst, err = clip(heroSheet, "hero", name, at[1]); err != nil {
			return nil, platform.Config{}, err
		}
	}
	for _, name := range [...]string{"grunt", "grunt_flash", "runner", "runner_flash"} {
		if w.enemy[name], err = clip(enemySheet, "enemies", name, at[2]); err != nil {
			return nil, platform.Config{}, err
		}
	}
	if w.swing, err = swingOf(w.swingClip); err != nil {
		return nil, platform.Config{}, err
	}
	if _, newErr := arena.NewWithSwing(loaded.Level, w.swing); newErr != nil {
		return nil, platform.Config{}, newErr
	}
	w.measure()
	config := platform.Config{
		Title: "Goje Hero · Arrows / WASD: move · Space: swing · Shift: dash · R: restart",
		Width: width, Height: height, Image: atlas, Sounds: cues,
	}
	return w, config, nil
}

// loadText reads the strings of every language and checks that each has every word.
func loadText(root fs.FS) (*locale.Table, error) {
	file, err := root.Open("strings.json")
	if err != nil {
		return nil, fmt.Errorf("open the strings: %w", err)
	}
	table, decodeErr := locale.Decode(file)
	if err := errors.Join(decodeErr, file.Close()); err != nil {
		return nil, fmt.Errorf("strings: %w", err)
	}
	for _, tag := range table.Locales() {
		if missing := table.Missing(tag); len(missing) > 0 {
			return nil, fmt.Errorf("the %s strings lack %v", tag, missing)
		}
	}
	return table, nil
}

// swingOf reads the rules' swing off the swing clip: the ticks in which its "hit" hitbox shows, and
// the box itself. The art decides how long and how far a swing hits, and the rules check it.
func swingOf(c sprite.Clip) (arena.Swing, error) {
	from, to, ok := c.Window("hit")
	if !ok {
		return arena.Swing{}, errors.New(`the swing clip has no "hit" hitbox`)
	}
	for i := range c.Len() {
		if box, found := c.Frame(i).Hitbox("hit"); found {
			return arena.SwingFromClip(from, to, box.Rect)
		}
	}
	return arena.Swing{}, errors.New(`the swing clip has no "hit" hitbox`)
}

// clip finds a named clip in a sheet and moves it to where the sheet sits in the launch image.
func clip(sheet *sprite.Sheet, sheetName, name string, offset image.Point) (sprite.Clip, error) {
	c, ok := sheet.Clip(name)
	if !ok {
		return sprite.Clip{}, fmt.Errorf("the %s sheet has no %q clip", sheetName, name)
	}
	return c.InAtlas(offset), nil
}

// measure lists the walls and bounds the arena on the screen.
func (w *world) measure() {
	cols, rows := w.board.Size()
	w.wallAt = make([]int, cols*rows)
	for y := range rows {
		for x := range cols {
			w.wallAt[y*cols+x] = -1
			if !w.board.Walkable(x, y) {
				height := float32(tallWall)
				if x == cols-1 || y == rows-1 {
					height = lowWall
				}
				w.wallAt[y*cols+x] = len(w.walls)
				w.walls = append(w.walls, wall{
					id: wallBase + uint64(y*cols+x), // #nosec G115 -- a cell index is small.
					x:  x, y: y, height: height,
					left:  y+1 < rows && w.board.Walkable(x, y+1),
					right: x+1 < cols && w.board.Walkable(x+1, y),
				})
			}
		}
	}
	w.minX, w.maxX = -float64(rows)*projection.HalfTileWidth, float64(cols)*projection.HalfTileWidth
	w.minY = -tallWall
	w.maxY = float64(cols+rows) * projection.HalfTileHeight
}

func decodeSheet(root fs.FS, name string) (_ *sprite.Sheet, err error) {
	pixels, err := root.Open(name + ".png")
	if err != nil {
		return nil, fmt.Errorf("open the %s sheet: %w", name, err)
	}
	defer func() { err = errors.Join(err, pixels.Close()) }()
	clips, err := root.Open(name + ".json")
	if err != nil {
		return nil, fmt.Errorf("open the %s clips: %w", name, err)
	}
	defer func() { err = errors.Join(err, clips.Close()) }()
	sheet, err := sprite.Decode(pixels, clips)
	if err != nil {
		return nil, fmt.Errorf("the %s sheet: %w", name, err)
	}
	return sheet, nil
}

func loadCues(root fs.FS) ([]audio.Clip, error) {
	clips := make([]audio.Clip, 0, cueCount)
	for _, name := range cueNames {
		file, err := root.Open("sounds/" + name + ".wav")
		if err != nil {
			return nil, fmt.Errorf("open sound %s: %w", name, err)
		}
		clip, decodeErr := audio.DecodeWAV(file)
		if err := errors.Join(decodeErr, file.Close()); err != nil {
			return nil, fmt.Errorf("sound %s: %w", name, err)
		}
		clips = append(clips, clip)
	}
	return clips, nil
}

// scene is one game, from the first tick to a restart.
type scene struct {
	w        *world
	game     *arena.Arena
	controls *control.Controls
	over     int // Ticks since the game ended.

	// Presentation, which never feeds back into the rules.
	camX, camY float64
	anim       *sprite.Machine
	foes       []sprite.Player // One for each enemy ever spawned.
	x, y       float64         // The hero's ground position at the last update.
	trail      [3]gmath.Vec2   // Where the hero was a few ticks ago, for the dash afterimage.
	flash      []int           // Ticks of hit flash left for each enemy.
	items      []engine.WorldItem
	shown      []engine.WorldItem // The items near the screen, which Draw reuses.
	fx         fx
	// frozen is set while a screen is over the game, so that Draw does not move between two updates
	// that are not coming.
	frozen bool
	// What the scene drew from before the last update, so that Draw can move between the two
	// updates by the host's Alpha. An enemy that spawned this tick has no entry and is not moved.
	prev    map[uint64]gmath.Vec2
	prevCam gmath.Vec2
	view    gmath.Vec2 // The camera of the frame being drawn.
	moving  bool
}

func (w *world) newScene() engine.Scene { return w.newGame() }

// newGame makes a game that reads its own copy of the bindings, so a rebind takes hold in the next
// game.
func (w *world) newGame() *scene {
	return &scene{w: w, controls: control.NewWith(layout, w.binds.Clone())}
}

func (s *scene) Enter() error {
	var err error
	if s.game, err = arena.NewWithSwing(s.w.board, s.w.swing); err != nil {
		return err
	}
	s.fx.particles = effects.NewParticles(effectCap, 1)
	s.x, s.y = ground(s.game.Hero().Body)
	here := gmath.Vec2{X: s.x, Y: s.y}
	s.trail = [3]gmath.Vec2{here, here, here}
	s.camX, s.camY = projection.Project(s.x, s.y, 0)
	s.anim = s.newAnimation()
	s.anim.Step()
	s.follow()
	s.prevCam = gmath.Vec2{X: s.camX, Y: s.camY}
	s.prev = make(map[uint64]gmath.Vec2)
	s.sort()
	return nil
}

func (*scene) Exit() {}

func (s *scene) Update(tick engine.Tick) (engine.Transition, error) {
	in := tick.Input
	cmd := s.controls.Command(in)
	ended := s.game.Phase() != arena.Fighting
	confirm := cmd.Attack || cmd.Dash || in.Pressed.Has(engine.KeyEnter) || in.PrimaryPress.Valid
	if in.Pressed.Has(engine.KeyR) || ended && s.over >= restartDelay && confirm {
		return engine.Restart(), nil
	}
	if ended {
		s.over++
	}
	s.remember()
	if err := s.game.Step(cmd); err != nil {
		return engine.Transition{}, err
	}
	s.react(tick)
	s.animate()
	s.follow()
	s.sort()
	return engine.Transition{}, nil
}

// remember keeps where everything moving was before this update, for Draw to move from.
func (s *scene) remember() {
	s.prevCam = gmath.Vec2{X: s.camX, Y: s.camY}
	clear(s.prev)
	for i := range s.items {
		if it := &s.items[i]; it.ID < wallBase {
			s.prev[it.ID] = gmath.Vec2{X: it.GroundX, Y: it.GroundY}
		}
	}
}

// react turns what the last step reported into sound and hit flashes. Sound and
// flashes only read the rules, so a replay plays and sounds the same.
func (s *scene) react(tick engine.Tick) {
	enemies := s.game.Enemies()
	for len(s.flash) < len(enemies) {
		s.flash = append(s.flash, 0)
	}
	for i := range s.flash {
		s.flash[i] = max(s.flash[i]-1, 0)
	}
	s.stepEffects()
	for _, ev := range s.game.Events() {
		s.effect(ev)
		switch ev.Kind {
		case arena.Swung:
			tick.PlaySound(cueSwing)
		case arena.Dashed:
			tick.PlaySound(cueDash)
		case arena.Struck:
			tick.PlaySound(cueHit)
			for i := range enemies {
				if enemies[i].ID == ev.ID {
					s.flash[i] = 6
				}
			}
		case arena.Defeated:
			tick.PlaySound(cueDefeated)
		case arena.Hurt:
			tick.PlaySound(cueHurt)
		case arena.WaveStarted:
			tick.PlaySound(cueWave)
		case arena.GameWon:
			tick.PlaySound(cueWin)
		case arena.GameLost:
			tick.PlaySound(cueLose)
		}
	}
}

// animate picks the hero's clip and keeps the afterimage positions.
func (s *scene) animate() {
	x, y := ground(s.game.Hero().Body)
	s.moving = x != s.x || y != s.y
	s.anim.Step()
	s.footfalls()
	enemies := s.game.Enemies()
	for len(s.foes) < len(enemies) {
		s.foes = append(s.foes, sprite.Player{})
	}
	for i := range enemies {
		name := "grunt"
		if enemies[i].Kind == arena.Runner {
			name = "runner"
		}
		if s.flash[i] > 0 {
			name += "_flash"
		}
		s.foes[i].Step(s.w.enemy[name])
	}
	s.trail = [3]gmath.Vec2{{X: s.x, Y: s.y}, s.trail[0], s.trail[1]}
	s.x, s.y = x, y
}

// follow moves the camera toward the hero and keeps the arena on the screen.
func (s *scene) follow() {
	tx, ty := projection.Project(s.x, s.y, 0)
	s.camX += (tx - s.camX) * follow
	s.camY += (ty - s.camY) * follow
	s.camX = clampAxis(s.camX, s.w.minX, s.w.maxX, width/zoom)
	s.camY = clampAxis(s.camY, s.w.minY, s.w.maxY, height/zoom)
}

// clampAxis keeps a view of the given size inside [low, high], or centers it when the
// range is smaller than the view.
func clampAxis(center, low, high, size float64) float64 {
	if high-low <= size {
		return (low + high) / 2
	}
	return gmath.Clamp(center, low+size/2, high-size/2)
}

// sort lists the walls, the enemies that are alive, and the hero back to front.
func (s *scene) sort() {
	s.items = s.items[:0]
	for _, wl := range s.w.walls {
		s.items = append(s.items, engine.WorldItem{
			ID: wl.id, GroundX: float64(wl.x) + 0.5,
			GroundY: float64(wl.y) + 0.5,
		})
	}
	for _, e := range s.game.Enemies() {
		if e.Alive {
			x, y := ground(e.Body)
			s.items = append(s.items, engine.WorldItem{ID: e.ID, GroundX: x, GroundY: y})
		}
	}
	h := s.game.Hero()
	s.items = append(s.items, engine.WorldItem{ID: h.Body.ID, GroundX: s.x, GroundY: s.y})
	engine.SortWorldItems(s.items)
}

// StateHash digests the rules and the input state, so a replay checkpoint catches the
// first tick at which two runs differ. Presentation is left out: nothing in it feeds
// back into a later update.
func (s *scene) StateHash() uint64 {
	h := (s.game.Trace() ^ s.controls.Digest()) * 1099511628211
	return (h ^ uint64(s.over)) * 1099511628211 // #nosec G115 -- over is never negative.
}

// ground returns the center of a body in ground tiles, for drawing.
func ground(b collide.Shape) (x, y float64) {
	c := b.Footprint
	return (c.Min.X.Float64() + c.Max.X.Float64()) / 2, (c.Min.Y.Float64() + c.Max.Y.Float64()) / 2
}
