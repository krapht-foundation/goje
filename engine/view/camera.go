package view

import (
	"errors"
	"image"
	"math"

	"github.com/krapht-foundation/goje/engine"
	"github.com/krapht-foundation/goje/engine/fixed"
)

// Limits of a camera.
const (
	// MaxViewport is the largest width or height of a view, in logical pixels.
	MaxViewport = 1 << 16
	// MaxCoord is the largest distance of a world boundary from the origin, in pixels. It keeps
	// every product of the camera far from the saturation of [fixed.Fine], whose range is 2³¹.
	MaxCoord = 1 << 24
)

// Zoom limits. A zoom outside them is refused, so that a division by the zoom stays accurate.
const (
	MinZoom = fixed.Fine(1) << (fixed.FineFrac - 4) // 1/16.
	MaxZoom = fixed.Fine(16) << fixed.FineFrac      // 16.
)

// Errors returned by [New], [Camera.SetBounds], and [Camera.SetZoom].
var (
	ErrViewport = errors.New("view: the viewport width and height must be from 1 to MaxViewport")
	ErrBounds   = errors.New("view: world bounds must lie within MaxCoord of the origin")
	ErrZoom     = errors.New("view: the zoom must be from MinZoom to MaxZoom")
	ErrSmooth   = errors.New("view: the smoothing must be from 0 to 1")
	ErrDeadZone = errors.New("view: the dead zone must not be negative")
)

// Config describes a [Camera]. Only Width and Height are required.
type Config struct {
	// Width and Height are the size of the viewport in logical pixels.
	Width, Height int
	// Bounds is the world in pixels that the view may not leave. An empty rectangle, the zero
	// value, means no bounds. A world smaller than the view on an axis is centered on it.
	Bounds image.Rectangle
	// Zoom is the scale of the world on the screen, from [MinZoom] to [MaxZoom]. Zero means 1.
	Zoom fixed.Fine
	// Smooth is the share of the remaining distance that [Camera.Follow] covers in one tick,
	// from 0 to 1. Zero means 1, which puts the camera on its target at once. 1/8 is a gentle
	// ease, and the three games that the package comes from used it.
	Smooth fixed.Fine
	// DeadZone is half the size of the region around the center, in world pixels, in which the
	// target moves and the camera stays still. Zero on an axis means no dead zone there.
	DeadZone image.Point
}

// Camera is a view of a flat pixel space whose Y runs down, as the canvas does. It keeps the
// world pixel at the middle of the viewport in [fixed.Fine], follows a target, and clamps the
// view to the world. It has no shake: shake the canvas by moving the result of [Camera.Engine]
// with engine.Camera.Shift, so that the shake never moves the camera or a replay.
//
// A Camera is not safe for concurrent use. Create it with [New]. Its methods never allocate.
type Camera struct {
	// Center is the world pixel at the middle of the viewport. Set it through [Camera.Snap] or
	// [Camera.Follow], which clamp it to the bounds. Writing it directly skips the clamp until
	// the next call that makes one.
	Center fixed.FineVec2

	width, height int
	zoom          fixed.Fine
	bounds        image.Rectangle
	smooth        fixed.Fine
	dead          image.Point
}

// New returns a camera at the middle of the bounds, or at the origin without bounds. It returns
// [ErrViewport], [ErrBounds], [ErrZoom], [ErrSmooth], or [ErrDeadZone] for a configuration
// outside the limits that the constants and the fields of [Config] state.
func New(cfg Config) (*Camera, error) {
	if cfg.Width < 1 || cfg.Height < 1 || cfg.Width > MaxViewport || cfg.Height > MaxViewport {
		return nil, ErrViewport
	}
	c := &Camera{width: cfg.Width, height: cfg.Height, zoom: fixed.FineOne, smooth: fixed.FineOne}
	if cfg.Zoom != 0 {
		if err := c.SetZoom(cfg.Zoom); err != nil {
			return nil, err
		}
	}
	if cfg.Smooth != 0 {
		if cfg.Smooth < 0 || cfg.Smooth > fixed.FineOne {
			return nil, ErrSmooth
		}
		c.smooth = cfg.Smooth
	}
	if cfg.DeadZone.X < 0 || cfg.DeadZone.Y < 0 || cfg.DeadZone.X > MaxCoord ||
		cfg.DeadZone.Y > MaxCoord {
		return nil, ErrDeadZone
	}
	c.dead = cfg.DeadZone
	if err := c.SetBounds(cfg.Bounds); err != nil {
		return nil, err
	}
	if !c.bounds.Empty() {
		c.Center = fixed.FineVec2{
			X: fixed.FineFromInt(c.bounds.Min.X + c.bounds.Max.X).Div(fixed.FineFromInt(2)),
			Y: fixed.FineFromInt(c.bounds.Min.Y + c.bounds.Max.Y).Div(fixed.FineFromInt(2)),
		}
		c.clamp()
	}
	return c, nil
}

// SetBounds replaces the world the view may not leave, as when a game enters another map. An
// empty rectangle removes the bounds. It returns [ErrBounds] and changes nothing when a side is
// farther than [MaxCoord] from the origin. The center is clamped to the new bounds.
func (c *Camera) SetBounds(r image.Rectangle) error {
	if !r.Empty() &&
		(r.Min.X < -MaxCoord || r.Min.Y < -MaxCoord || r.Max.X > MaxCoord || r.Max.Y > MaxCoord) {
		return ErrBounds
	}
	c.bounds = r
	c.clamp()
	return nil
}

// SetZoom changes the scale of the world on the screen and clamps the center. It returns
// [ErrZoom] and changes nothing for a zoom outside [MinZoom] to [MaxZoom].
func (c *Camera) SetZoom(z fixed.Fine) error {
	if z < MinZoom || z > MaxZoom {
		return ErrZoom
	}
	c.zoom = z
	c.clamp()
	return nil
}

// Zoom returns the scale of the world on the screen.
func (c *Camera) Zoom() fixed.Fine { return c.zoom }

// Snap puts the center on target at once, as after a door or a load, within the bounds.
func (c *Camera) Snap(target fixed.FineVec2) {
	c.Center = target
	c.clamp()
}

// Follow moves the center toward target by one tick. When a dead zone is set, the target may
// move inside it without moving the camera, and one that leaves it pulls the camera so that the
// target stays on the zone's edge. The camera then covers [Config.Smooth] of the way to that
// place, and is clamped to the bounds. Call it once per simulation tick: the number of calls
// decides the speed. The target is clamped first, so that the ease never aims at a place the
// camera cannot reach.
func (c *Camera) Follow(target fixed.FineVec2) {
	t := c.clampedCenter(target)
	want := fixed.FineVec2{X: pull(c.Center.X, t.X, c.dead.X), Y: pull(c.Center.Y, t.Y, c.dead.Y)}
	c.Center.X = ease(c.Center.X, want.X, c.smooth)
	c.Center.Y = ease(c.Center.Y, want.Y, c.smooth)
	c.clamp()
}

// ease moves from toward to by the share k of the distance. A step that rounds to nothing is
// one unit of 2⁻³² instead, so that the camera reaches its target exactly and never stalls a
// few units short of it, which a plain product would do.
func ease(from, to, k fixed.Fine) fixed.Fine {
	d := to.Sub(from)
	step := d.Mul(k)
	if step == 0 {
		step = fixed.Fine(d.Sign())
	}
	return from.Add(step)
}

// pull returns the center that keeps the target within dead pixels of it, moving the center no
// more than needed.
func pull(center, target fixed.Fine, dead int) fixed.Fine {
	d := fixed.FineFromInt(dead)
	switch {
	case target > center.Add(d):
		return target.Sub(d)
	case target < center.Sub(d):
		return target.Add(d)
	}
	return center
}

// halfView is half the viewport in world pixels.
func (c *Camera) halfView() fixed.FineVec2 {
	return fixed.FineVec2{
		X: (fixed.FineFromInt(c.width) / 2).Div(c.zoom),
		Y: (fixed.FineFromInt(c.height) / 2).Div(c.zoom),
	}
}

func (c *Camera) clamp() { c.Center = c.clampedCenter(c.Center) }

// clampedCenter keeps the view inside the bounds, and centers it on a world smaller than the view.
func (c *Camera) clampedCenter(p fixed.FineVec2) fixed.FineVec2 {
	if c.bounds.Empty() {
		return p
	}
	h := c.halfView()
	return fixed.FineVec2{
		X: clampAxis(p.X, h.X, c.bounds.Min.X, c.bounds.Max.X),
		Y: clampAxis(p.Y, h.Y, c.bounds.Min.Y, c.bounds.Max.Y),
	}
}

func clampAxis(v, half fixed.Fine, lo, hi int) fixed.Fine {
	low, high := fixed.FineFromInt(lo), fixed.FineFromInt(hi)
	if 2*half >= high-low {
		return (low + high) / 2
	}
	return v.Clamp(low+half, high-half)
}

// Offset is where the world origin lands in the viewport, in whole logical pixels: a point
// of the world at (x, y) is drawn at (x*zoom + offsetX, y*zoom + offsetY). Rounding the offset
// to a whole pixel keeps pixel art from swimming while the camera eases. [Camera.Engine],
// [Camera.VisibleRect], and [Camera.ToScreen] all use it, so what is drawn, culled, and picked
// agree.
func (c *Camera) Offset() (x, y int) {
	return roundInt((fixed.FineFromInt(c.width) / 2).Sub(c.Center.X.Mul(c.zoom))),
		roundInt((fixed.FineFromInt(c.height) / 2).Sub(c.Center.Y.Mul(c.zoom)))
}

// Engine returns the camera as an engine.Camera, snapped to a whole pixel by [Camera.Offset],
// for Canvas.Push with its Affine, for engine.RepeatImage, Cull, Parallax, and Sees, and for
// the effects package. Shake the view with its Shift method. The float fields are for drawing
// and must not feed back into the rules.
func (c *Camera) Engine() engine.Camera {
	ox, oy := c.Offset()
	z := c.zoom.Float64()
	return engine.Camera{
		CenterX: (float64(c.width)/2 - float64(ox)) / z,
		CenterY: (float64(c.height)/2 - float64(oy)) / z,
		Width:   float64(c.width),
		Height:  float64(c.height),
		Zoom:    z,
	}
}

// VisibleRect returns the smallest rectangle of whole world pixels that covers the viewport as
// [Camera.Engine] draws it. Use it to cull what lies outside the view, with a margin for art
// that reaches beyond its anchor. At a zoom other than 1 it can be one pixel larger than the
// view on a side, never smaller.
func (c *Camera) VisibleRect() image.Rectangle {
	ox, oy := c.Offset()
	return image.Rect(
		floorInt(fixed.FineFromInt(-ox).Div(c.zoom)),
		floorInt(fixed.FineFromInt(-oy).Div(c.zoom)),
		ceilInt(
			fixed.FineFromInt(c.width-ox).Div(c.zoom),
		),
		ceilInt(fixed.FineFromInt(c.height-oy).Div(c.zoom)),
	)
}

// ToScreen returns the logical viewport pixel at which a world point is drawn, before the
// rounding of a pixel: the exact counterpart of [Camera.ToWorld].
func (c *Camera) ToScreen(p fixed.FineVec2) (x, y fixed.Fine) {
	ox, oy := c.Offset()
	return p.X.Mul(c.zoom).Add(fixed.FineFromInt(ox)), p.Y.Mul(c.zoom).Add(fixed.FineFromInt(oy))
}

// ToWorld returns the world point under a viewport pixel, as a pointer press asks. Convert the
// pointer's float with [Pixels]. The result is exact in fixed point, so it is the same on every
// target.
func (c *Camera) ToWorld(x, y fixed.Fine) fixed.FineVec2 {
	ox, oy := c.Offset()
	return fixed.FineVec2{
		X: x.Sub(fixed.FineFromInt(ox)).Div(c.zoom),
		Y: y.Sub(fixed.FineFromInt(oy)).Div(c.zoom),
	}
}

// Pixels converts a pointer coordinate from the host's float to fixed point, rounded to
// 1/16 pixel so that the host's float noise is gone. NaN gives 0 and a value beyond ±2²⁴ is
// limited to it.
func Pixels(v float64) fixed.Fine {
	if v != v {
		return 0
	}
	v = math.Max(-MaxCoord, math.Min(MaxCoord, v))
	return fixed.FineFromRatio(int64(math.Round(v*16)), 16)
}

func floorInt(f fixed.Fine) int { return int(f >> fixed.FineFrac) }

func ceilInt(f fixed.Fine) int { return floorInt(f.Add(fixed.FineOne - 1)) }

func roundInt(f fixed.Fine) int { return floorInt(f.Add(fixed.FineOne / 2)) }
