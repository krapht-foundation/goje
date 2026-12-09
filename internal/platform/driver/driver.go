// Package driver connects the common host policy to the runtime and prepares
// draw batches for OpenGL and WebGL. A host owns the session and GPU resources;
// scenes only see the engine's logical canvas.
package driver

import (
	"context"
	"errors"
	"fmt"
	"image"
	"log/slog"
	"time"

	"github.com/krapht-foundation/goje/diagnostics"
	"github.com/krapht-foundation/goje/engine"
	"github.com/krapht-foundation/goje/internal/platform/loop"
	"github.com/krapht-foundation/goje/internal/sound"
)

// Config describes validated host startup settings. Texture pixels are tightly
// packed from the upper-left corner; even an untextured game has a 1×1 atlas so
// that both graphics APIs can use the same shader and vertex layout.
type Config struct {
	Title         string
	Width, Height int
	Texture       *image.NRGBA
	ImageSize     image.Point
	Logger        *slog.Logger
	Capture       *Capture
	Sound         *sound.Queue
	// Overlay is the development overlay, or nil for none. The host's Texture must already hold its
	// font, which Overlay.Compose appends.
	Overlay *Overlay
	// Debug supplies the named values that the browser's debug hook publishes, or nil for none.
	Debug func() map[string]string
	// MaxTexture is the host's texture size limit, read from its graphics context
	// before Start. SetImage rejects an image wider or taller than it.
	MaxTexture int
}

// Session owns the fixed-step policy, runtime, and reusable frame batch.
// All calls happen on the host loop.
type Session struct {
	Loop    loop.Loop
	runtime *engine.Runtime
	frame   Frame
	capture *Capture
	logger  *slog.Logger
	ctx     context.Context
	sound   *sound.Queue
	overlay *Overlay
	// pending is the image of the latest SetImage that the renderer has not uploaded.
	pending    *image.NRGBA
	maxTexture int
	// ticks counts the updates that ran, which the browser's debug hook reports.
	ticks uint64
}

// Start enters the first scene after the host has initialized its resources.
func Start(ctx context.Context, factory engine.SceneFactory, config Config) (*Session, error) {
	r, err := engine.StartWithLogger(ctx, factory, config.Logger)
	if err != nil {
		return nil, err
	}
	if config.Sound != nil {
		r.SetSoundOutput(config.Sound)
	}
	s := &Session{
		runtime:    r,
		frame:      Frame{imageSize: config.ImageSize},
		capture:    config.Capture,
		logger:     config.Logger,
		ctx:        ctx,
		sound:      config.Sound,
		overlay:    config.Overlay,
		maxTexture: config.MaxTexture,
	}
	if s.overlay != nil {
		s.overlay.logical = image.Pt(config.Width, config.Height)
		s.frame.atlas = config.Texture.Bounds().Size()
	}
	r.SetImageOutput(s)
	return s, nil
}

// SetImage implements engine.ImageOutput. It rejects an image that is nil,
// empty, not contiguous, or larger than the texture limit, and changes nothing
// then. Otherwise the image size applies to the frame at once and the pixels
// wait for TakeImage; a later image replaces an untaken one.
func (s *Session) SetImage(img *image.NRGBA) error {
	if img == nil || img.Rect.Empty() {
		return errors.New("set image: the image must not be empty")
	}
	size := img.Rect.Size()
	if img.Stride != 4*size.X || len(img.Pix) < 4*size.X*size.Y {
		return errors.New("set image: the pixels must be contiguous")
	}
	if size.X > s.maxTexture || size.Y > s.maxTexture {
		return fmt.Errorf("set image: %d×%d exceeds the texture limit %d",
			size.X, size.Y, s.maxTexture)
	}
	if s.overlay != nil {
		img = s.overlay.Compose(img, s.maxTexture)
		s.frame.atlas = img.Bounds().Size()
	}
	s.frame.imageSize, s.pending = size, img
	return nil
}

// TakeImage returns the image that SetImage left to upload, once, and nil when
// there is none. The renderer calls it before it draws a frame.
func (s *Session) TakeImage() *image.NRGBA {
	img := s.pending
	s.pending = nil
	return img
}

// SetPixelScale tells the session how many framebuffer pixels one logical pixel covers, which a
// host updates whenever its viewport changes. The next frame uses it to keep textured quads
// inside their source rectangles by a fixed fraction of a pixel. A scale that is not positive
// counts as 1.
func (s *Session) SetPixelScale(scale float64) { s.frame.SetPixelScale(scale) }

// SetActive applies focus and visibility changes, logging only on a transition.
func (s *Session) SetActive(active bool) {
	if !s.Loop.SetActive(active) {
		return
	}
	if !active && s.sound != nil {
		s.sound.Clear()
	}
	if s.logger == nil {
		return
	}
	if active {
		s.logger.InfoContext(s.ctx, "runtime resumed")
	} else {
		s.logger.InfoContext(s.ctx, "runtime suspended")
	}
}

// Advance runs the scheduled updates, then records one frame for presentation.
// The returned frame is valid until the next call to Advance.
func (s *Session) Advance(now time.Duration) (*Frame, error) {
	budget := s.Loop.Frame(now)
	BenchDropped(budget.Dropped)
	// Select the uninstrumented loop before any per-tick timing or counting.
	if s.capture != nil {
		return s.advanceWithCapture(now, budget)
	}
	for range budget.Updates {
		start := benchTickStart()
		err := s.step(s.Loop.NextInput())
		benchTickEnd(start)
		if err != nil {
			return nil, err
		}
	}
	if err := s.recordFrame(now); err != nil {
		return nil, err
	}
	return &s.frame, nil
}

func (s *Session) advanceWithCapture(now time.Duration, budget loop.Budget) (*Frame, error) {
	c := s.capture
	c.frame++
	if budget.Dropped > 0 {
		c.report.DroppedTicks += uint64(budget.Dropped)
	}
	for range budget.Updates {
		measured := benchTickStart()
		input := s.Loop.NextInput()
		start := c.phaseStart()
		err := s.step(input)
		c.phaseFinish(start, diagnostics.Update, c.report.Ticks+1)
		if err == nil {
			c.report.Ticks++
		}
		benchTickEnd(measured)
		if err != nil {
			return nil, err
		}
	}
	start := c.phaseStart()
	err := s.recordFrame(now)
	c.phaseFinish(start, diagnostics.Draw, 0)
	if err != nil {
		return nil, err
	}
	return &s.frame, nil
}

// step runs one update. It lets the overlay see the input and, while the overlay is visible, time
// the update.
func (s *Session) step(in engine.Input) error {
	s.ticks++
	o := s.overlay
	if o == nil {
		return s.runtime.Step(in)
	}
	o.Observe(in)
	if !o.visible {
		return s.runtime.Step(in)
	}
	start := time.Now()
	err := s.runtime.Step(in)
	o.recordUpdate(time.Since(start))
	return err
}

func (s *Session) recordFrame(now time.Duration) error {
	s.frame.reset()
	s.frame.setAlpha(s.Loop.Alpha())
	o := s.overlay
	if o == nil || !o.visible {
		err := s.runtime.Draw(&s.frame)
		s.frame.finish()
		return err
	}
	start := time.Now()
	err := s.runtime.Draw(&s.frame)
	o.recordFrame(now, time.Since(start))
	if err == nil && o.ready {
		o.hash, o.hashed = s.runtime.StateHash()
		o.scale = s.frame.pixelScale
		o.sceneLines = s.runtime.DevLines()
		s.frame.drawOverlay(o)
	}
	s.frame.finish()
	return err
}

// StartSubmission starts the CPU submission phase for the frame from Advance.
func (s *Session) StartSubmission() time.Time {
	if s.capture != nil {
		return s.capture.phaseStart()
	}
	return time.Time{}
}

// FinishSubmission completes an attempted CPU submission, even if it failed.
func (s *Session) FinishSubmission(start time.Time) {
	if s.capture != nil {
		s.capture.phaseFinish(start, diagnostics.Submit, 0)
	}
}

// Presented counts a frame after the host successfully submits or swaps it.
func (s *Session) Presented() {
	if s.capture != nil {
		s.capture.report.Frames++
	}
}

// Ticks is the number of updates that the session has started, counting one that failed.
func (s *Session) Ticks() uint64 { return s.ticks }

// StateHash is the runtime's state hash, and false when the scene has none.
func (s *Session) StateHash() (uint64, bool) { return s.runtime.StateHash() }

// Stop exits the scene before the host deletes textures or closes its context.
func (s *Session) Stop() error { return s.runtime.Stop() }

// Viewport centers the logical surface inside a physical framebuffer. A caller
// supplies positive logical dimensions. The rectangle uses GL's bottom origin.
func Viewport(w, h, logicalW, logicalH int) image.Rectangle {
	if w <= 0 || h <= 0 {
		return image.Rectangle{}
	}
	vw, vh := w, h
	if int64(w)*int64(logicalH) > int64(h)*int64(logicalW) {
		vw = max(1, int(int64(h)*int64(logicalW)/int64(logicalH)))
	} else {
		vh = max(1, int(int64(w)*int64(logicalH)/int64(logicalW)))
	}
	x, y := (w-vw)/2, (h-vh)/2
	return image.Rect(x, y, x+vw, y+vh)
}

// LogicalPointer maps a top-origin window or canvas point through a bottom-origin
// framebuffer viewport. Source dimensions are in the same units as x and y.
// Scale each axis using the actual framebuffer size, not a nominal DPI ratio.
func LogicalPointer(
	x, y, sourceW, sourceH float64,
	framebuffer, logical image.Point,
	viewport image.Rectangle,
) (
	logicalX, logicalY float64, ok bool,
) {
	if sourceW <= 0 || sourceH <= 0 || framebuffer.X <= 0 || framebuffer.Y <= 0 || viewport.Empty() {
		return 0, 0, false
	}
	frameX := x * float64(framebuffer.X) / sourceW
	frameY := y * float64(framebuffer.Y) / sourceH
	top := framebuffer.Y - viewport.Max.Y
	left := float64(viewport.Min.X)
	if !(frameX >= left && frameX < float64(viewport.Max.X) &&
		frameY >= float64(top) && frameY < float64(framebuffer.Y-viewport.Min.Y)) {
		return 0, 0, false
	}
	return (frameX - left) * float64(logical.X) / float64(viewport.Dx()),
		(frameY - float64(top)) * float64(logical.Y) / float64(viewport.Dy()), true
}
