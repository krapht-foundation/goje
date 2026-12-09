// Package platform launches a Goje scene on the current graphical host.
// Games use the same entry point on desktop and in a WebAssembly build;
// headless tests can use the engine directly without importing this package.
package platform

import (
	"context"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"log/slog"

	"github.com/krapht-foundation/goje/audio"
	"github.com/krapht-foundation/goje/diagnostics"
	"github.com/krapht-foundation/goje/engine"
	"github.com/krapht-foundation/goje/internal/platform/driver"
	"github.com/krapht-foundation/goje/internal/sound"
)

// Config describes the initial window and logical viewport. Image is optional;
// the host uploads its pixels once, before entering the scene, and keeps the
// texture alive across scene changes. Canvas source regions are relative to the
// image's upper-left pixel. Do not modify the image concurrently with Run.
type Config struct {
	Title         string
	Width, Height int
	Image         image.Image
	// Sounds supplies up to 64 prepared cues, identified by zero-based index.
	// Leave it empty to disable playback. Do not modify it during Run.
	Sounds []audio.Clip
	// Music supplies up to 16 looping tracks for Tick.PlayMusic, identified by
	// zero-based index, usually from audio.RenderScore. Do not modify it during
	// Run. Sound and music are disabled when both are empty.
	Music []audio.Clip
	// Logger receives lifecycle messages; nil disables logging.
	Logger *slog.Logger
	// Diagnostics collects counters and optionally a bounded trace. Nil disables
	// instrumentation. Use a separate value for each concurrently running host.
	Diagnostics *Diagnostics
	// DevOverlay turns on the development overlay. Nil leaves it out of the run completely: the
	// host appends nothing to the launch image and does no overlay work, and every pixel and hash
	// is what they were without the field.
	DevOverlay *DevOverlay
	// Debug returns named values for a test to read in the web build, such as the score or the
	// number of enemies, or nil for none. The browser host calls it only when the page address has
	// ?debug=1, and then each time a script reads window.gojeDebug.values, on the host loop, so it
	// may read the scene's state and must not change it. Values are text. It does nothing on the
	// desktop and without the query, so the game's frames, hashes, and recordings are what they
	// were without the field. See specs/smoke-tool-v1.md.
	Debug func() map[string]string
}

// DevOverlay configures the development overlay that F3 toggles, or four fingers on the screen at
// once. While it is shown, a panel in the upper-left corner, or the corner that Corner names,
// reports the frames per second, the
// number of updates run, the mean and the largest update time and draw time of the last second in
// microseconds, the scene's state hash as "HASH -" when the scene is not an [engine.Hasher], the
// logical size and pixel scale of the view, and the lines of the game. It starts hidden.
//
// The overlay belongs to the host. It reads wall clocks only to print them and never feeds a value
// to a scene, so it cannot change a state hash or a recording, but F3 and the touches still reach
// the scene like any input; a game that uses F3 itself names another key in ToggleKey. The font is
// appended to the launch image below the game's regions, so source rectangles do not move. The
// overlay is skipped when that would make the texture taller than the graphics limit.
type DevOverlay struct {
	// Lines returns extra lines for the panel, such as entity counts, or nil for none. It runs on
	// the host loop once per drawn frame while the panel is shown, so it must be quick and must not
	// change the game's state.
	Lines func() []string
	// Corner is the corner of the view that holds the panel. The zero value is the upper left.
	Corner OverlayCorner
	// ToggleKey is the key that shows and hides the panel, such as engine.KeyFor('`'). The zero
	// value is F3. It must be one key, see [engine.Key.Valid]. Four fingers toggle the panel
	// whatever the key is.
	ToggleKey engine.Key
}

// newOverlay checks the configuration and returns the host's overlay for it.
func (d *DevOverlay) newOverlay() (*driver.Overlay, error) {
	if d.Corner > OverlayBottomRight || d.ToggleKey != (engine.Key{}) && !d.ToggleKey.Valid() {
		return nil, errors.New(
			"dev overlay: Corner must be one of the four corners and ToggleKey one key",
		)
	}
	return &driver.Overlay{Lines: d.Lines, Corner: uint8(d.Corner), Toggle: d.ToggleKey}, nil
}

// OverlayCorner is a corner of the view, where the development overlay draws its panel.
type OverlayCorner uint8

// The corners of the view for [DevOverlay.Corner].
const (
	OverlayTopLeft OverlayCorner = iota
	OverlayTopRight
	OverlayBottomLeft
	OverlayBottomRight
)

// Diagnostics configures local capture and receives the result after Run returns.
// Do not access or modify it while Run is active. It is safe to retain an old
// Result across sequential runs; each run owns a fresh capture.
type Diagnostics struct {
	// TraceCapacity is the maximum number of retained records (0 through
	// 1,048,576). Zero collects counters without reading a profiling clock.
	TraceCapacity int
	// Result holds counters and the finished trace, including on a runtime error.
	Result diagnostics.Report
}

// Run opens the host and enters the scene. Call it from the main goroutine.
// Closing the window or cancelling ctx ends the loop and exits the active scene
// before releasing host resources. In a browser, provide a canvas with ID goje.
func Run(ctx context.Context, config Config, scene engine.SceneFactory) error {
	if config.Diagnostics != nil {
		config.Diagnostics.Result = diagnostics.Report{}
	}
	select {
	case <-ctx.Done():
		return nil
	default:
	}
	// Logical dimensions are also doubled for the initial desktop window size.
	if config.Width <= 0 || config.Height <= 0 || config.Width > 1<<30-1 || config.Height > 1<<30-1 {
		return errors.New("logical viewport dimensions must be positive and fit in the initial window")
	}
	if scene == nil {
		return errors.New("initial scene factory must not be nil")
	}
	texture, err := packTexture(config.Image)
	if err != nil {
		return err
	}
	if done, serr := shoot(config, texture, scene); done {
		return serr
	}
	soundQueue, err := sound.New(config.Sounds, config.Music)
	if err != nil {
		return err
	}
	var imageSize image.Point
	if config.Image != nil {
		imageSize = texture.Bounds().Size()
	}
	var overlay *driver.Overlay
	if config.DevOverlay != nil {
		if overlay, err = config.DevOverlay.newOverlay(); err != nil {
			return err
		}
		// shortcut: the first texture is not checked against the graphics limit, because the host
		// reads the limit after this; a launch image within 72 rows of it has no overlay font on
		// upload and fails like any too-large image. Revisit if a game's atlas gets that large.
		texture = overlay.Compose(texture, 0)
	}
	var capture *driver.Capture
	if config.Diagnostics != nil {
		capture, err = driver.NewCapture(config.Diagnostics.TraceCapacity)
		if err != nil {
			return err
		}
		defer func() { config.Diagnostics.Result = capture.Report() }()
	}
	if config.Logger != nil {
		config.Logger.InfoContext(ctx, "Goje host starting")
		defer config.Logger.InfoContext(ctx, "Goje host stopped")
	}
	return run(ctx, driver.Config{
		Title:     config.Title,
		Width:     config.Width,
		Height:    config.Height,
		Texture:   texture,
		ImageSize: imageSize,
		Logger:    config.Logger,
		Capture:   capture,
		Sound:     soundQueue,
		Overlay:   overlay,
		Debug:     config.Debug,
	}, scene)
}

func packTexture(source image.Image) (*image.NRGBA, error) {
	if source == nil {
		texture := image.NewNRGBA(image.Rect(0, 0, 1, 1))
		texture.SetNRGBA(0, 0, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
		return texture, nil
	}
	bounds := source.Bounds()
	if bounds.Empty() {
		return nil, errors.New("launch image must not be empty")
	}
	// Uploads need contiguous, straight-alpha bytes. Reuse an already packed
	// NRGBA image rather than normalizing it through a second full-size buffer.
	if packed, ok := source.(*image.NRGBA); ok && packed.Stride == 4*bounds.Dx() {
		return packed, nil
	}
	texture := image.NewNRGBA(image.Rect(0, 0, bounds.Dx(), bounds.Dy()))
	draw.Draw(texture, texture.Bounds(), source, bounds.Min, draw.Src)
	return texture, nil
}
