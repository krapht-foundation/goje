package main

import (
	"errors"
	"image"
	"image/color"
	"io/fs"
	"reflect"
	"slices"
	"testing"

	"github.com/krapht-foundation/goje/engine"
	"github.com/krapht-foundation/goje/engine/replay"
	"github.com/krapht-foundation/goje/examples/hero/arena"
)

func newWorld(tb testing.TB) *world {
	tb.Helper()
	root, err := fs.Sub(files, "assets")
	if err != nil {
		tb.Fatal(err)
	}
	w, config, err := load(root)
	if err != nil {
		tb.Fatal(err)
	}
	if len(config.Sounds) != cueCount || config.Image == nil {
		tb.Fatalf("config has %d sounds and image %v, want %d cues and an atlas",
			len(config.Sounds), config.Image, cueCount)
	}
	return w
}

// script is a deterministic input history: the hero circles the arena, swings, and dashes.
func script(ticks int) []engine.Input {
	dirs := [...]engine.Keys{
		engine.KeyD, engine.KeyD | engine.KeyS, engine.KeyS, engine.KeyS | engine.KeyA,
		engine.KeyA, engine.KeyA | engine.KeyW, engine.KeyW, engine.KeyW | engine.KeyD,
	}
	inputs := make([]engine.Input, ticks)
	for i := range inputs {
		in := &inputs[i]
		in.Held = dirs[i/25%len(dirs)]
		if i%20 == 0 {
			in.Pressed |= engine.KeySpace
		}
		if i%75 == 0 {
			in.Pressed |= engine.KeyShift
		}
	}
	return inputs
}

func play(tb testing.TB, factory engine.SceneFactory, inputs []engine.Input) {
	tb.Helper()
	runtime, err := engine.Start(factory)
	if err != nil {
		tb.Fatal(err)
	}
	for _, in := range inputs {
		if err := runtime.Step(in); err != nil {
			tb.Fatal(err)
		}
	}
	if err := runtime.Stop(); err != nil {
		tb.Fatal(err)
	}
}

// goldenHash is the scene's state hash after the script above. The same value on every
// target is the replay guarantee: a change to a rule, to the input mapping, or to the
// arithmetic must change it on purpose.
const goldenHash uint64 = 0xebbf40ea4140148c

func TestRecordedRunReplaysOnEveryTarget(t *testing.T) {
	w := newWorld(t)
	inputs := script(900)
	var last *scene
	factory := func() engine.Scene {
		last = w.newGame()
		return last
	}
	recorder, err := replay.NewRecorder(w.meta, nil, len(inputs))
	if err != nil {
		t.Fatal(err)
	}
	play(t, replay.Record(factory, recorder), inputs)
	if got := last.StateHash(); got != goldenHash {
		t.Errorf("state hash %#x, want %#x", got, goldenHash)
	}
	if last.game.Wave() == 0 || len(last.game.Enemies()) == 0 {
		t.Fatal("the script never reached a wave, so it does not exercise the game")
	}
	data, err := replay.Encode(recorder.Finish())
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := replay.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if err := replay.Verify(factory, decoded, w.meta); err != nil {
		t.Fatalf("the recorded run does not replay: %v", err)
	}
	// One changed input is caught at a checkpoint after the tick where the history differs.
	tampered := *decoded
	tampered.Runs = slices.Clone(decoded.Runs)
	tick := 0
	for i, run := range tampered.Runs {
		if tick >= 300 && run.Input.Held != 0 {
			tampered.Runs[i].Input.Held = 0
			break
		}
		tick += run.Ticks
	}
	var divergence *replay.DivergenceError
	if err := replay.Verify(factory, &tampered, w.meta); !errors.As(err, &divergence) {
		t.Fatalf("a changed input gave %v, want a divergence", err)
	}
}

// canvas counts what a scene draws.
type canvas struct {
	engine.CanvasDefaults
	rects, lines, images int
}

func (*canvas) Clear(color.NRGBA)                           {}
func (c *canvas) Rect(_, _, _, _ float32, _ color.NRGBA)    { c.rects++ }
func (c *canvas) Line(_, _, _, _, _ float32, _ color.NRGBA) { c.lines++ }
func (c *canvas) Image(image.Rectangle, float32, float32, float32, float32) {
	c.images++
}

func (c *canvas) ImageTinted(image.Rectangle, float32, float32, float32, float32, color.NRGBA) {
	c.images++
}

func enter(tb testing.TB) *scene {
	tb.Helper()
	s := newWorld(tb).newScene().(*scene)
	if err := s.Enter(); err != nil {
		tb.Fatal(err)
	}
	return s
}

func update(tb testing.TB, s *scene, in engine.Input) engine.Transition {
	tb.Helper()
	tr, err := s.Update(engine.Tick{Input: in})
	if err != nil {
		tb.Fatal(err)
	}
	return tr
}

func TestDrawingNeverChangesTheGame(t *testing.T) {
	s := enter(t)
	for i, in := range script(600) {
		update(t, s, in)
		if i%100 != 0 {
			continue
		}
		before := s.StateHash()
		var c canvas
		s.Draw(&c)
		if s.StateHash() != before {
			t.Fatalf("tick %d: Draw changed the state hash", i)
		}
		if c.images == 0 || c.rects == 0 {
			t.Fatalf("tick %d: drew %d images and %d rects", i, c.images, c.rects)
		}
	}
}

func TestCameraKeepsTheArenaOnTheScreen(t *testing.T) {
	s := enter(t)
	for _, in := range script(900) {
		update(t, s, in)
		const halfW, halfH = width / zoom / 2, height / zoom / 2
		if s.camX < s.w.minX+halfW || s.camX > s.w.maxX-halfW ||
			s.camY < s.w.minY+halfH || s.camY > s.w.maxY-halfH {
			t.Fatalf("camera at (%.1f, %.1f) shows beyond the arena", s.camX, s.camY)
		}
	}
}

func TestFinishedGameRestartsOnlyAfterTheDelay(t *testing.T) {
	w := newWorld(t)
	made, current := 0, (*scene)(nil)
	runtime, err := engine.Start(func() engine.Scene {
		made++
		current = w.newGame()
		return current
	})
	if err != nil {
		t.Fatal(err)
	}
	step := func(in engine.Input) {
		t.Helper()
		if err := runtime.Step(in); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; current.game.Phase() == arena.Fighting; i++ {
		if i == 20000 {
			t.Fatal("a hero that never moves was never defeated")
		}
		step(engine.Input{})
	}
	press := engine.Input{Pressed: engine.KeySpace}
	step(press)
	if made != 1 {
		t.Fatal("a press on the tick the game ended restarted it")
	}
	for range restartDelay {
		step(engine.Input{})
	}
	step(press)
	if made != 2 || current.game.Phase() != arena.Fighting {
		t.Fatalf("a press after the delay left %d scenes made and phase %d, want a new game",
			made, current.game.Phase())
	}
	step(engine.Input{Pressed: engine.KeyR})
	if made != 3 {
		t.Fatal("R did not restart a game in progress")
	}
}

func TestItemsAreSortedBackToFront(t *testing.T) {
	s := enter(t)
	for _, in := range script(300) {
		update(t, s, in)
		for i := 1; i < len(s.items); i++ {
			a, b := s.items[i-1], s.items[i]
			if a.GroundX+a.GroundY > b.GroundX+b.GroundY {
				t.Fatalf("item %d is drawn after item %d but is farther back", a.ID, b.ID)
			}
		}
	}
}

// The scripted run hits enemies and takes hits, so the effects must have started particles, a
// shake, and a flash. The state hash of the same run is pinned by goldenHash, which the effects
// do not touch.
func TestHitsStartEffects(t *testing.T) {
	s := enter(t)
	var peak int
	var shook, flashed bool
	for _, in := range script(900) {
		update(t, s, in)
		peak = max(peak, s.fx.particles.Len())
		shook = shook || s.fx.shake.Trauma() > 0
		flashed = flashed || s.fx.flash.Active()
	}
	if peak == 0 || !shook || !flashed {
		t.Errorf(
			"peak %d particles, shake %v, flash %v; the run should have all three",
			peak,
			shook,
			flashed,
		)
	}
}

// The rules' swing is read off the swing clip's "hit" frame and hitbox, so the art and the rules
// cannot disagree. The shipped art gives the numbers the rules always had, which is why the
// state hash above did not change when the swing moved into the clip.
func TestSwingIsReadFromTheClip(t *testing.T) {
	w := newWorld(t)
	if w.swing != arena.DefaultSwing {
		t.Errorf("the clip gives swing %+v, want %+v", w.swing, arena.DefaultSwing)
	}
	if _, err := swingOf(w.idle); err == nil {
		t.Error("a clip with no hit hitbox gave a swing")
	}
}

// Walking plays the move clip, whose first frame carries a "step" event, so dust rises as the hero
// walks.
func TestFootfallsRaiseDust(t *testing.T) {
	s := enter(t)
	walk := engine.Input{Held: engine.KeyD}
	var seen int
	for range 90 {
		update(t, s, walk)
		seen = max(seen, s.fx.particles.Len())
	}
	if seen == 0 {
		t.Error("walking for 1.5 seconds raised no dust")
	}
}

// words records the tinted glyphs of one color, which is how the pause menu's text is found.
type words struct {
	canvas
	glyphs [][4]float32
}

func (w *words) ImageTinted(_ image.Rectangle, x, y, gw, gh float32, tint color.NRGBA) {
	if tint == menuStyle.Text {
		w.glyphs = append(w.glyphs, [4]float32{x, y, gw, gh})
	}
}

// flowed is a stack made from the world, with the game screen that is its root.
type flowed struct {
	engine.Scene
	game *gameScreen
}

func (f *flowed) step(tb testing.TB, in engine.Input) engine.Transition {
	tb.Helper()
	tr, err := f.Update(engine.Tick{Input: in})
	if err != nil {
		tb.Fatal(err)
	}
	return tr
}

func (f *flowed) pressed(tb testing.TB, k engine.Keys) {
	tb.Helper()
	f.step(tb, engine.Input{Pressed: k})
}

// pauseOpen reports whether a pause menu is on the stack.
func (f *flowed) pauseOpen() bool { return f.game.pause != nil && !f.game.pause.closed }

func newFlowed(tb testing.TB, w *world) *flowed {
	tb.Helper()
	f := &flowed{}
	f.Scene = w.newFlow(func(g *gameScreen) { f.game = g })()
	if err := f.Enter(); err != nil {
		tb.Fatal(err)
	}
	return f
}

func TestPauseMenuStopsTheGameAndSwitchesLanguage(t *testing.T) {
	w := newWorld(t)
	f := newFlowed(t, w)
	s := f.game.scene
	for range 30 {
		f.step(t, engine.Input{})
	}
	f.pressed(t, engine.KeyEscape)
	if !f.pauseOpen() {
		t.Fatal("Escape did not pause")
	}
	before, ticks := s.StateHash(), s.game.Ticks()
	for range 20 {
		f.step(t, engine.Input{Held: engine.KeyD})
	}
	if s.StateHash() != before || s.game.Ticks() != ticks {
		t.Fatal("the game moved while paused")
	}
	menuText := func() [][4]float32 {
		g := &words{}
		f.Draw(g)
		return g.glyphs
	}
	englishGlyphs := menuText()
	f.pressed(t, engine.KeyArrowDown)
	f.pressed(t, engine.KeyEnter) // The language item.
	if w.lang != "id" {
		t.Fatalf("language = %q after choosing it, want id", w.lang)
	}
	indonesian := menuText()
	if len(indonesian) == len(englishGlyphs) {
		t.Error("the menu text did not change with the language")
	}
	// The longest Indonesian item wraps instead of running off the panel.
	menu := &f.game.pause.menu
	b := menu.Bounds
	for _, g := range indonesian {
		if g[0] < float32(b.Min.X) || g[0]+g[2] > float32(b.Max.X) || g[1] < float32(b.Min.Y) ||
			g[1]+g[3] > float32(b.Max.Y) {
			t.Fatalf("glyph %v is outside the menu %v", g, b)
		}
	}
	if rows := menu.Bounds.Dy() / len(menu.Items); rows <= 2*8*2+8 {
		t.Errorf("rows are %d pixels, so the long strings did not make them taller", rows)
	}
	f.pressed(t, engine.KeyEscape)
	if f.pauseOpen() {
		t.Fatal("Escape did not close the menu")
	}
	f.step(t, engine.Input{})
	if s.game.Ticks() != ticks+1 {
		t.Errorf("the game did not resume: tick %d, want %d", s.game.Ticks(), ticks+1)
	}
	w.lang = w.text.Default() // The world is shared with the other tests' scenes.
}

func TestPauseMenuRestartsAndEveryLanguageHasEveryWord(t *testing.T) {
	f := newFlowed(t, newWorld(t))
	s := f.game.scene
	f.pressed(t, engine.KeyEscape)
	f.pressed(t, engine.KeyArrowUp) // Wraps to the last item.
	if tr := f.step(
		t,
		engine.Input{Pressed: engine.KeyEnter},
	); !reflect.DeepEqual(
		tr,
		engine.Restart(),
	) {
		t.Errorf("the restart item gave %+v, want a restart", tr)
	}
	for _, tag := range s.w.text.Locales() {
		if missing := s.w.text.Missing(tag); len(missing) != 0 {
			t.Errorf("%s lacks %v", tag, missing)
		}
	}
}
