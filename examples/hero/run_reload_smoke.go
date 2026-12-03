//go:build goje_hero_reload_smoke && goje_dev && goje_smoke && cgo && (darwin || linux)

package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/krapht-foundation/goje/engine"
	"github.com/krapht-foundation/goje/internal/platform/desktop"
	"github.com/krapht-foundation/goje/platform"
)

// The tomato's body in the shipped art, and the two colors that the smoke repaints it with.
var (
	bodyShipped = color.NRGBA{R: 215, G: 84, B: 73, A: 255}
	bodyBlue    = color.NRGBA{R: 60, G: 120, B: 230, A: 255}
	bodyGreen   = color.NRGBA{R: 120, G: 210, B: 90, A: 255}
)

type reloadStage uint8

const (
	reloadWarm    reloadStage = iota // The shipped art shows.
	reloadRepaint                    // hero.png is repainted blue.
	reloadBroken                     // hero.png is cut short.
	reloadHeal                       // hero.png is repainted green.
	reloadLevel                      // arena.json has a new wall.
	reloadRestart                    // R is pressed.
	reloadDone
)

var reloadNames = [...]string{
	"the shipped art", "a repainted hero", "a truncated hero.png", "a repaint after the failure",
	"a new level while the game runs", "a restart into the new level", "done",
}

// run plays Hero in the native window, edits the assets that GOJE_ASSETS names while the game
// runs, and reads the framebuffer: the hero's body must change color without a restart, a
// truncated PNG must change nothing and be logged once, and a new level must wait for a restart.
func run(config platform.Config, w *world) error {
	dir := os.Getenv("GOJE_ASSETS")
	if dir == "" || w.reloader.watcher == nil {
		return errors.New(
			"the reload smoke needs a goje_dev build and GOJE_ASSETS naming a scratch copy",
		)
	}
	if err := w.forSmoke(); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Second)
	defer cancel()
	desktop.AudioNull = true
	logs := &logRecord{
		next: slog.NewTextHandler(os.Stderr, nil),
	} // Not the default handler, which writes through the logger that this replaces.
	slog.SetDefault(slog.New(logs))
	d := &reloadSmoke{
		w:        w,
		dir:      dir,
		cancel:   cancel,
		logs:     logs,
		deadline: time.Now().Add(10 * time.Second),
	}
	flow := w.newFlow(func(g *gameScreen) { d.screen = g })
	desktop.FrameProbe = func(viewport image.Rectangle) error {
		if d.scan {
			d.scan = false
			d.seen = d.look(viewport)
		}
		return nil
	}
	defer func() { desktop.FrameProbe, desktop.AudioNull = nil, false }()
	factory := func() engine.Scene {
		d.scenes++
		return &reloadScene{Scene: flow(), d: d}
	}
	if err := platform.Run(ctx, config, factory); err != nil {
		return fmt.Errorf("run native hot-reload smoke: %w", err)
	}
	if d.failure != nil {
		return d.failure
	}
	if d.stage != reloadDone {
		return fmt.Errorf("native hot-reload smoke ended at %s", reloadNames[d.stage])
	}
	slog.Info("Native hot-reload smoke passed: a repainted hero without a restart, a truncated PNG " +
		"logged once and ignored, a repaint after it, and a new level only after a restart")
	return nil
}

// logRecord remembers the messages of the records that it passes on.
type logRecord struct {
	next slog.Handler
	mu   sync.Mutex
	msgs []string
}

func (l *logRecord) Enabled(context.Context, slog.Level) bool { return true }

func (l *logRecord) Handle(ctx context.Context, r slog.Record) error {
	l.mu.Lock()
	l.msgs = append(l.msgs, r.Message)
	l.mu.Unlock()
	return l.next.Handle(ctx, r) //nolint:wrapcheck // A handler's error is the handler's.
}

func (l *logRecord) WithAttrs(a []slog.Attr) slog.Handler {
	return &logRecord{next: l.next.WithAttrs(a), msgs: l.msgs}
}

func (l *logRecord) WithGroup(name string) slog.Handler {
	return &logRecord{next: l.next.WithGroup(name), msgs: l.msgs}
}

// count is how many records had a message that contains part.
func (l *logRecord) count(part string) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	n := 0
	for _, m := range l.msgs {
		if strings.Contains(m, part) {
			n++
		}
	}
	return n
}

// bodies counts the tomato's body pixels of each color the smoke paints.
type bodies struct{ shipped, blue, green int }

type reloadSmoke struct {
	w        *world
	dir      string
	cancel   context.CancelFunc
	logs     *logRecord
	screen   *gameScreen
	stage    reloadStage
	deadline time.Time
	failure  error

	scenes, ticks int
	scan          bool
	seen          bodies

	// mark is the tick count when the stage began.
	mark int
	// Stage memory.
	sawBlue, sawOther int
	errorsAtStart     int
	walls             int
	level             []byte
	settled           time.Time
	pristine          []byte // hero.png as shipped, which every repaint starts from.
}

// look counts the body pixels around the hero, whose sprite is 26 by 24 texels at most.
func (d *reloadSmoke) look(viewport image.Rectangle) bodies {
	s := d.screen.scene
	ax, ay := s.screen(s.x, s.y, 0)
	var n bodies
	for y := int(ay) - 25*zoom; y < int(ay); y++ {
		for x := int(ax) - 14*zoom; x < int(ax)+14*zoom; x++ {
			switch desktop.ProbePixel(viewport, image.Pt(width, height), image.Pt(x, y)) {
			case bodyShipped:
				n.shipped++
			case bodyBlue:
				n.blue++
			case bodyGreen:
				n.green++
			}
		}
	}
	return n
}

// reloadScene is the scene of the real flow, seen by the smoke before each update.
type reloadScene struct {
	engine.Scene
	d *reloadSmoke
}

func (r *reloadScene) Update(tick engine.Tick) (engine.Transition, error) {
	d := r.d
	d.ticks++
	d.scan = d.ticks%4 == 0
	if err := d.drive(&tick); err != nil {
		d.failure = fmt.Errorf("native hot-reload smoke at %s: %w", reloadNames[d.stage], err)
		d.cancel()
		return engine.Transition{}, d.failure
	}
	return r.Scene.Update(tick) //nolint:wrapcheck // The flow's error is the game's.
}

func (d *reloadSmoke) advance(to reloadStage) {
	d.stage, d.mark = to, d.ticks
	d.deadline = time.Now().Add(10 * time.Second)
	d.sawBlue, d.sawOther = 0, 0
	d.settled = time.Time{}
}

// repaint writes hero.png from the shipped file with the body color replaced, through a rename so
// that the
// watcher never reads half a file. A cut file is written in place, which is what a broken save is.
func (d *reloadSmoke) repaint(to color.NRGBA, cut bool) error {
	if d.pristine == nil {
		var err error
		if d.pristine, err = os.ReadFile(filepath.Join(d.dir, "hero.png")); err != nil {
			return fmt.Errorf("read hero.png: %w", err)
		}
	}
	img, err := png.Decode(bytes.NewReader(d.pristine))
	if err != nil {
		return fmt.Errorf("decode hero.png: %w", err)
	}
	out := image.NewNRGBA(img.Bounds())
	for y := out.Bounds().Min.Y; y < out.Bounds().Max.Y; y++ {
		for x := out.Bounds().Min.X; x < out.Bounds().Max.X; x++ {
			c := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA) //nolint:forcetypeassert // The model returns this type.
			if c == bodyShipped {
				c = to
			}
			out.SetNRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err = png.Encode(&buf, out); err != nil {
		return fmt.Errorf("encode hero.png: %w", err)
	}
	return d.write("hero.png", buf.Bytes(), cut)
}

func (d *reloadSmoke) write(name string, data []byte, cut bool) error {
	path := filepath.Join(d.dir, name)
	if cut {
		return os.WriteFile(path, data[:len(data)/2], 0o600) //nolint:wrapcheck,gosec // A scratch file.
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return fmt.Errorf("write %s: %w", name, err)
	}
	if err := os.Rename(tmp, path); err != nil {
		return fmt.Errorf("replace %s: %w", name, err)
	}
	return nil
}

// drive moves the smoke on by one tick and may add a key to the tick's input.
func (d *reloadSmoke) drive(tick *engine.Tick) error {
	if time.Now().After(d.deadline) {
		return fmt.Errorf("timed out; the body pixels were %+v", d.seen)
	}
	switch d.stage {
	case reloadWarm:
		if d.seen.shipped > 0 {
			d.advance(reloadRepaint)
			return d.repaint(bodyBlue, false)
		}
	case reloadRepaint:
		if d.seen.blue > 0 && d.seen.shipped == 0 {
			if d.scenes != 1 || d.ticks <= d.mark {
				return fmt.Errorf(
					"the game restarted: %d scenes made, %d ticks since the edit",
					d.scenes,
					d.ticks-d.mark,
				)
			}
			d.errorsAtStart = d.logs.count("did not reload")
			d.advance(reloadBroken)
			return d.repaint(bodyGreen, true)
		}
	case reloadBroken:
		d.sawBlue += min(d.seen.blue, 1)
		d.sawOther += min(d.seen.green+d.seen.shipped, 1)
		if d.logs.count("did not reload") > d.errorsAtStart && d.settled.IsZero() {
			d.settled = time.Now().Add(1500 * time.Millisecond) // Several polls more.
		}
		if !d.settled.IsZero() && time.Now().After(d.settled) {
			switch {
			case d.logs.count("did not reload") != d.errorsAtStart+1:
				return errors.New("the failure was not logged exactly once")
			case d.sawBlue == 0 || d.sawOther != 0 || d.scenes != 1:
				return fmt.Errorf(
					"the picture changed: blue %d, other %d, scenes %d",
					d.sawBlue,
					d.sawOther,
					d.scenes,
				)
			}
			d.advance(reloadHeal)
			return d.repaint(bodyGreen, false)
		}
	case reloadHeal:
		if d.seen.green > 0 && d.seen.blue == 0 {
			if d.scenes != 1 || d.ticks <= d.mark {
				return errors.New("the game restarted")
			}
			d.walls, d.level = len(d.w.walls), d.w.levelJSON
			data, err := fs.ReadFile(os.DirFS(d.dir), "arena.json")
			if err != nil {
				return fmt.Errorf("read arena.json: %w", err)
			}
			d.advance(reloadLevel)
			return d.write(
				"arena.json",
				[]byte(strings.Replace(string(data), `"#..#...#..#"`, `"#.##...#..#"`, 1)),
				false,
			)
		}
	case reloadLevel:
		if d.w.next == nil {
			return nil
		}
		if d.settled.IsZero() {
			d.settled = time.Now().Add(500 * time.Millisecond)
		}
		if bytes.Equal(d.w.levelJSON, d.level) && len(d.w.walls) == d.walls &&
			time.Now().After(d.settled) {
			d.advance(reloadRestart)
		} else if !bytes.Equal(d.w.levelJSON, d.level) ||
			len(d.w.walls) != d.walls {
			return errors.New("the level changed before a restart")
		}
	case reloadRestart:
		if d.scenes == 1 {
			tick.Input.Pressed |= engine.KeyR
			return nil
		}
		if len(d.w.walls) != d.walls+1 || bytes.Equal(d.w.levelJSON, d.level) || d.w.next != nil {
			return fmt.Errorf(
				"the restart did not take up the level: %d walls, want %d",
				len(d.w.walls),
				d.walls+1,
			)
		}
		d.stage = reloadDone
		d.cancel()
	case reloadDone:
	}
	return nil
}
