package main

import (
	"image"
	"image/color"
	"log/slog"
	"strings"

	"github.com/krapht-foundation/goje/engine"
	"github.com/krapht-foundation/goje/engine/action"
	"github.com/krapht-foundation/goje/engine/flow"
	"github.com/krapht-foundation/goje/examples/hero/arena"
	"github.com/krapht-foundation/goje/ui"
)

// The screens of the hero are scenes in an engine/flow stack: the game is the root, and the title,
// the pause menu, and the options are pushed over it. The game does not update while a screen is on
// top, so a pause costs the game nothing and a recording of the whole session replays.

// newFlow returns the factory of the hero's stack. The game opens on the title screen when the
// world says so. onGame, when it is not nil, is told of each game screen as it is made.
func (w *world) newFlow(onGame func(*gameScreen)) engine.SceneFactory {
	// shown outlives a restart of the stack, which makes a new game screen, so that a restart goes
	// back to the game and not to the title. A replay makes its own flow, and so shows the title
	// again.
	shown := !w.title
	return flow.New(func() flow.Scene {
		g := &gameScreen{w: w, scene: w.newGame(), title: !shown}
		shown = true
		if onGame != nil {
			onGame(g)
		}
		return g
	})
}

// gameScreen is the root of the stack: the game, and the keys that open the pause menu.
type gameScreen struct {
	w     *world
	scene *scene
	// pause is the pause menu this screen last opened, which may have closed.
	pause *pauseScreen
	// title is whether this screen opens the title before its first update.
	title bool
	// start is whether the gamepad's Start button was down at the last update.
	start bool
}

func (g *gameScreen) Enter() error { return g.scene.Enter() }
func (g *gameScreen) Exit()        { g.scene.Exit() }

func (g *gameScreen) Draw(canvas engine.Canvas) { g.scene.Draw(canvas) }

// StateHash is the game's, so the screens above it leave a recording's checkpoints as they were.
func (g *gameScreen) StateHash() uint64 { return g.scene.StateHash() }

func (g *gameScreen) Update(tick engine.Tick) (flow.Result, error) {
	g.poll(tick)
	if g.title {
		g.title = false
		return flow.Push(func() flow.Scene { return newTitle(g.w, g.scene) }), nil
	}
	in := tick.Input
	// Escape and the gamepad's Start button open the pause menu while the game is on.
	startNow := padStart(&in)
	opens := in.Pressed.Has(engine.KeyEscape) || startNow && !g.start
	g.start = startNow
	if opens && g.scene.game.Phase() == arena.Fighting {
		g.pause = newPause(g.w, g.scene)
		return flow.Push(func() flow.Scene { return g.pause }), nil
	}
	transition, err := g.scene.Update(tick)
	if err != nil {
		return flow.Result{}, err
	}
	return flow.Engine(transition), nil
}

// padStart reports whether the first connected gamepad has Start down.
func padStart(in *engine.Input) bool {
	for _, p := range in.Gamepads {
		if p.Connected {
			return p.Buttons.Has(engine.GamepadStart)
		}
	}
	return false
}

// overlay is what the screens over the game share: the language they were worded in, a menu, and
// the
// freezing of the game below.
type overlay struct {
	w    *world
	game *scene
	lang string
	menu ui.Menu
}

// fit words the menu's items and sizes it to hold them, centered in the viewport.
func (o *overlay) fit(style ui.Style, menuWidth int, items ...string) {
	o.lang = o.w.lang
	o.menu.Style, o.menu.Items = style, items
	o.menu.Bounds = image.Rect((width-menuWidth)/2, 0, (width+menuWidth)/2, 10)
	o.menu.Fit(o.w.face)
	o.menu.Bounds = o.menu.Bounds.Add(image.Pt(0, (height-o.menu.Bounds.Dy())/2))
}

func (o *overlay) freeze(on bool) { o.game.frozen = on }

// pauseScreen is the pause menu, drawn over the frozen game.
type pauseScreen struct {
	overlay
	closed bool
}

func newPause(w *world, game *scene) *pauseScreen {
	p := &pauseScreen{}
	p.w, p.game = w, game
	return p
}

func (p *pauseScreen) Enter() error {
	p.freeze(true)
	p.words()
	return nil
}

func (p *pauseScreen) Exit() {
	p.freeze(false)
	p.closed = true
}

func (p *pauseScreen) Transparent() bool { return true }

func (p *pauseScreen) words() {
	p.fit(
		menuStyle,
		menuWidth,
		p.w.tr(
			"menu.resume",
		),
		p.w.tr("menu.language", p.w.tr("lang.name")),
		p.w.tr("menu.options"),
		p.w.tr("menu.restart"),
	)
}

func (p *pauseScreen) Update(tick engine.Tick) (flow.Result, error) {
	if p.lang != p.w.lang {
		p.words()
	}
	item, cancelled := p.menu.Update(tick.Input)
	switch {
	case cancelled || item == 0:
		return flow.Pop(), nil
	case item == 1:
		p.w.nextLanguage()
		p.words()
	case item == 2:
		return flow.Push(func() flow.Scene { return newOptions(p.w, p.game) }), nil
	case item == 3:
		return flow.Engine(engine.Restart()), nil
	}
	return flow.Result{}, nil
}

func (p *pauseScreen) Draw(canvas engine.Canvas) {
	canvas.Rect(0, 0, width, height, color.NRGBA{A: 150})
	p.menu.Draw(canvas, p.w.face)
}

// titleScreen is the first screen of a run.
type titleScreen struct{ overlay }

func newTitle(w *world, game *scene) *titleScreen {
	return &titleScreen{overlay{w: w, game: game}}
}

func (t *titleScreen) Enter() error {
	t.freeze(true)
	t.words()
	return nil
}

func (t *titleScreen) Exit() { t.freeze(false) }

func (t *titleScreen) words() {
	t.fit(menuStyle, menuWidth, t.w.tr("menu.play"), t.w.tr("menu.options"))
	t.menu.Bounds = t.menu.Bounds.Add(image.Pt(0, 40))
}

func (t *titleScreen) Update(tick engine.Tick) (flow.Result, error) {
	if t.lang != t.w.lang {
		t.words()
	}
	// Escape does nothing here: there is nothing behind the title to go back to.
	item, _ := t.menu.Update(tick.Input)
	switch item {
	case 0:
		return flow.Pop(), nil
	case 1:
		return flow.Push(func() flow.Scene { return newOptions(t.w, t.game) }), nil
	}
	return flow.Result{}, nil
}

func (t *titleScreen) Draw(canvas engine.Canvas) {
	canvas.Clear(color.NRGBA{R: 10, G: 16, B: 26, A: 255})
	title := t.w.tr("title.name")
	tw, _ := t.w.face.Measure(title, 4)
	t.w.face.Draw(canvas, title, float32((width-tw)/2), 40, 4, white)
	t.menu.Draw(canvas, t.w.face)
}

// optionsStyle is the menu of the options screen, at the smallest text so that a binding's sources
// fit on one line.
var optionsStyle = ui.Style{
	Fill:        menuStyle.Fill,
	Hot:         menuStyle.Hot,
	Border:      menuStyle.Border,
	Text:        menuStyle.Text,
	BorderWidth: 2,
	TextScale:   1,
	Wrap:        true,
	Padding:     6,
}

// optionsWidth is the options menu's width in logical pixels.
const optionsWidth = 440

// optionsScreen holds the language and the bindings of the actions that can be rebound.
type optionsScreen struct {
	overlay
	actions []string // The button actions, in the order of their items.
	// capturing is the index of the action waiting for a press, or -1.
	capturing int
	capture   action.Capture
}

func newOptions(w *world, game *scene) *optionsScreen {
	o := &optionsScreen{actions: w.binds.Buttons(), capturing: -1}
	o.w, o.game = w, game
	return o
}

func (o *optionsScreen) Enter() error {
	o.freeze(true)
	o.words()
	return nil
}

// Exit leaves the game frozen when there is a screen under this one, which then unfreezes it.
func (o *optionsScreen) Exit() {}

// words lists the language, one item for each action with its sources, the reset, and the way back.
func (o *optionsScreen) words() {
	items := make([]string, 0, len(o.actions)+3)
	items = append(items, o.w.tr("menu.language", o.w.tr("lang.name")))
	for i, name := range o.actions {
		sources := o.w.binds.Sources(name)
		labels := make([]string, len(sources))
		for j, s := range sources {
			labels[j] = strings.ToUpper(s.Label())
			if len(o.w.binds.Conflicts(s)) > 1 {
				labels[j] += "!"
			}
		}
		list := o.w.tr("opt.none")
		if len(labels) > 0 {
			list = strings.Join(labels, ", ")
		}
		if i == o.capturing {
			list = o.w.tr("opt.press")
		}
		items = append(items, o.w.tr("act."+name)+": "+list)
	}
	items = append(items, o.w.tr("opt.reset"), o.w.tr("opt.back"))
	selected := o.menu.Selected
	o.fit(optionsStyle, optionsWidth, items...)
	o.menu.Selected = selected
}

func (o *optionsScreen) Update(tick engine.Tick) (flow.Result, error) {
	in := tick.Input
	if o.capturing >= 0 {
		source, state := o.capture.Update(in)
		switch state {
		case action.Waiting:
			return flow.Result{}, nil
		case action.Captured:
			o.rebind(o.actions[o.capturing], source)
		case action.Cancelled:
		}
		o.capturing = -1
		o.words()
		return flow.Result{}, nil
	}
	if o.lang != o.w.lang {
		o.words()
	}
	item, cancelled := o.menu.Update(in)
	switch {
	case cancelled || item == len(o.actions)+2:
		return flow.Pop(), nil
	case item == 0:
		o.w.nextLanguage()
		o.words()
	case item >= 1 && item <= len(o.actions):
		o.capturing, o.capture = item-1, action.Capture{}
		o.words()
	case item == len(o.actions)+1:
		o.w.binds.ResetAll()
		o.apply()
		o.words()
	}
	return flow.Result{}, nil
}

// rebind gives the action the source in place of its first source from the same device, or adds it.
func (o *optionsScreen) rebind(name string, source action.Source) {
	slot := len(o.w.binds.Sources(name))
	for i, s := range o.w.binds.Sources(name) {
		if s.Kind() == source.Kind() {
			slot = i
			break
		}
	}
	// A full action has a source of every device it can hold, or Bind refuses and nothing changes.
	if err := o.w.binds.Bind(name, slot, source); err == nil {
		o.apply()
	}
}

// apply saves the bindings and puts them to work in the game that is paused, so that a rebind
// counts at once.
func (o *optionsScreen) apply() {
	o.w.changed()
	if err := o.game.controls.Rebind(o.w.binds); err != nil {
		slog.Warn("hero: the game could not take the new bindings", "error", err)
	}
}

func (o *optionsScreen) Draw(canvas engine.Canvas) {
	canvas.Clear(color.NRGBA{R: 10, G: 16, B: 26, A: 255})
	title := o.w.tr("opt.title")
	tw, _ := o.w.face.Measure(title, 2)
	o.w.face.Draw(canvas, title, float32((width-tw)/2), 8, 2, white)
	o.menu.Draw(canvas, o.w.face)
}
