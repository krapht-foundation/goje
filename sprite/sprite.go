// Package sprite loads game-owned PNG sheets and clip metadata and plays clips
// on fixed simulation ticks without owning a filesystem, clock, or renderer.
package sprite

import (
	"fmt"
	"image"
	"io"
	"slices"

	"github.com/krapht-foundation/goje/internal/spriteformat"
)

// Frame describes a source region in sheet pixels, its frame-relative pivot,
// and how many fixed simulation ticks to display it.
type Frame struct {
	Source image.Rectangle
	Pivot  image.Point
	Ticks  int
	// Events are names reported when playback enters the frame. See Player.Events.
	Events []string
	// Hitboxes are the frame's named rectangles. See Hitbox.
	Hitboxes []Hitbox
}

// Hitbox returns the frame's first hitbox with the name.
func (f Frame) Hitbox(name string) (Hitbox, bool) {
	for _, box := range f.Hitboxes {
		if box.Name == name {
			return box, true
		}
	}
	return Hitbox{}, false
}

// Equal reports whether two frames have the same source, pivot, duration, events, and hitboxes.
func (f Frame) Equal(g Frame) bool { return spriteformat.Frame(f).Equal(spriteformat.Frame(g)) }

// Hitbox is a named rectangle of a frame in sheet pixels, relative to the frame's pivot, with +x
// to the right and +y down as the art is drawn. The names and the meaning are the game's.
type Hitbox = spriteformat.Hitbox

// Destination aligns the frame-relative pivot with a logical pixel anchor.
// Scale must be finite and positive and is logical pixels per sheet pixel.
// Use 1 for unscaled sprites or the camera zoom for projected sprites.
func (f Frame) Destination(anchorX, anchorY, scale float32) (x, y, width, height float32) {
	return anchorX - float32(f.Pivot.X)*scale, anchorY - float32(f.Pivot.Y)*scale,
		float32(f.Source.Dx()) * scale, float32(f.Source.Dy()) * scale
}

// Clip is a read-only sequence of frames in authored order.
type Clip struct {
	frames []spriteformat.Frame
}

// Len returns the number of frames.
func (c Clip) Len() int { return len(c.frames) }

// Frame returns the frame at i. The caller must pass an index in [0, Len()).
func (c Clip) Frame(i int) Frame { return Frame(c.frames[i]) }

// Window returns the ticks of one pass of the clip during which a frame has a hitbox with the
// name: from the start of the first such frame to the end of the last, as the half-open range
// [from, to) of ticks since the clip started. A game takes an attack's active ticks from it.
// ok is false when no frame has the hitbox.
func (c Clip) Window(name string) (from, to int, ok bool) {
	elapsed := 0
	for _, f := range c.frames {
		if slices.ContainsFunc(f.Hitboxes, func(b Hitbox) bool { return b.Name == name }) {
			if !ok {
				from, ok = elapsed, true
			}
			to = elapsed + f.Ticks
		}
		elapsed += f.Ticks
	}
	return from, to, ok
}

// InAtlas translates the clip's source rectangles to the sheet's position in
// a launch image. Prepare and reuse the result across actors at startup.
// A nonzero offset makes a separate clip and leaves the original unchanged.
func (c Clip) InAtlas(offset image.Point) Clip {
	if offset == (image.Point{}) || len(c.frames) == 0 {
		return c
	}
	frames := make([]spriteformat.Frame, len(c.frames))
	for i, frame := range c.frames {
		frame.Source = frame.Source.Add(offset)
		frames[i] = frame
	}
	return Clip{frames: frames}
}

// Sheet holds decoded pixels and named clips that may be shared across scenes.
type Sheet struct {
	pixels image.Image
	clips  map[string]Clip
}

// Image returns the sheet pixels. Callers must treat them as read-only.
func (s *Sheet) Image() image.Image { return s.pixels }

// Clip looks up a case-sensitive name. Resolve names during scene setup, not per tick.
func (s *Sheet) Clip(name string) (Clip, bool) {
	clip, ok := s.clips[name]
	return clip, ok
}

// Decode reads one sprite sheet v1 asset. It does not close the input readers.
// It returns a nil sheet if either input is invalid.
func Decode(sheetPNG, clipsJSON io.Reader) (*Sheet, error) {
	png, err := spriteformat.ReadPNG(sheetPNG)
	if err != nil {
		return nil, err
	}
	clips := make(map[string]Clip)
	if decodeErr := spriteformat.DecodeClips(clipsJSON, png.Size(), func(clip spriteformat.Clip) {
		clips[clip.Name] = Clip{frames: clip.Frames}
	}); decodeErr != nil {
		return nil, fmt.Errorf("sprite clips: %w", decodeErr)
	}
	pixels, err := png.Decode()
	if err != nil {
		return nil, err
	}
	return &Sheet{pixels: pixels, clips: clips}, nil
}
