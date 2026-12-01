package spriteformat

import (
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"slices"
)

// Frame holds sheet coordinates, a frame-local pivot, and fixed-tick duration.
type Frame struct {
	Source image.Rectangle
	Pivot  image.Point
	Ticks  int
	// Events are names reported when playback enters the frame. They are new in version 2.
	Events []string
	// Hitboxes are rectangles in sheet pixels relative to the pivot. They are new in version 2.
	Hitboxes []Hitbox
}

// Hitbox is a named rectangle of a frame, relative to the frame's pivot, with +x to the right and
// +y down, as the art is drawn. What it means is up to the game.
type Hitbox struct {
	Name string
	Rect image.Rectangle
}

// Place maps the hitbox to logical pixels for a frame whose pivot is at the anchor. The scale is
// logical pixels per sheet pixel, as in sprite.Frame.Destination. A mirrored frame, which a game
// draws flipped about its pivot, passes flip.
func (h Hitbox) Place(anchorX, anchorY, scale float32, flip bool) (x, y, width, height float32) {
	x, y = anchorX+float32(h.Rect.Min.X)*scale, anchorY+float32(h.Rect.Min.Y)*scale
	width, height = float32(h.Rect.Dx())*scale, float32(h.Rect.Dy())*scale
	if flip {
		x = 2*anchorX - x - width
	}
	return x, y, width, height
}

// Equal reports whether two frames have the same source, pivot, duration, events, and hitboxes.
func (f Frame) Equal(g Frame) bool {
	return f.Source == g.Source && f.Pivot == g.Pivot && f.Ticks == g.Ticks &&
		slices.Equal(f.Events, g.Events) && slices.Equal(f.Hitboxes, g.Hitboxes)
}

// Clip is a named frame sequence in authored order.
type Clip struct {
	Name   string
	Frames []Frame
}

// Validate checks typed authoring data. An empty draft is valid here, but not on disk.
func Validate(size image.Point, clips []Clip) error {
	if len(clips) > MaxClips {
		return fmt.Errorf("asset exceeds %d clips", MaxClips)
	}
	var names [MaxClips]string
	remaining := MaxFrames
	for i, clip := range clips {
		if !validName(clip.Name) {
			return fmt.Errorf("clip %d: invalid clip name", i+1)
		}
		if slices.Contains(names[:i], clip.Name) {
			return fmt.Errorf("duplicate clip %q", clip.Name)
		}
		names[i] = clip.Name
		if len(clip.Frames) == 0 {
			return fmt.Errorf("clip %q must contain a frame", clip.Name)
		}
		if len(clip.Frames) > remaining {
			return fmt.Errorf("asset exceeds %d frame entries", MaxFrames)
		}
		remaining -= len(clip.Frames)
		for j, frame := range clip.Frames {
			if err := frame.validate(size); err != nil {
				return fmt.Errorf("clip %q frame %d: %w", clip.Name, j+1, err)
			}
		}
	}
	return nil
}

func (f Frame) validate(size image.Point) error {
	r := f.Source
	if r.Min.X < 0 || r.Min.Y < 0 || r.Max.X > size.X || r.Max.Y > size.Y || r.Empty() {
		return errors.New("source rectangle is outside the sprite sheet or empty")
	}
	return f.validatePose(r.Dx(), r.Dy())
}

type wireClip struct {
	Name   string      `json:"name"`
	Frames []wireFrame `json:"frames"`
}

type wireFrame struct {
	X      int `json:"x"`
	Y      int `json:"y"`
	Width  int `json:"width"`
	Height int `json:"height"`
	PivotX int `json:"pivotX"`
	PivotY int `json:"pivotY"`
	Ticks  int `json:"ticks"`
	// Version 2 data, left out when a frame has none, so that a version 1 file stays one.
	Events   []string     `json:"events,omitempty"`
	Hitboxes []wireHitbox `json:"hitboxes,omitempty"`
}

type wireHitbox struct {
	Name   string `json:"name"`
	X      int    `json:"x"`
	Y      int    `json:"y"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

// Encode writes the ordered v1 fields deterministically without touching the PNG.
func Encode(size image.Point, clips []Clip) ([]byte, error) {
	if len(clips) == 0 {
		return nil, errors.New("asset must contain a clip")
	}
	if err := Validate(size, clips); err != nil {
		return nil, err
	}
	count, version := 0, 1
	for _, clip := range clips {
		count += len(clip.Frames)
		for _, f := range clip.Frames {
			if len(f.Events) > 0 || len(f.Hitboxes) > 0 {
				version = 2 // The lowest version that holds the data, so old files keep their bytes.
			}
		}
	}
	frames := make([]wireFrame, 0, count)
	ordered := make([]wireClip, len(clips))
	for i, clip := range clips {
		start := len(frames)
		for _, f := range clip.Frames {
			wf := wireFrame{
				X: f.Source.Min.X, Y: f.Source.Min.Y, Width: f.Source.Dx(), Height: f.Source.Dy(),
				PivotX: f.Pivot.X, PivotY: f.Pivot.Y, Ticks: f.Ticks, Events: f.Events,
			}
			for _, b := range f.Hitboxes {
				wf.Hitboxes = append(wf.Hitboxes, wireHitbox{
					Name: b.Name, X: b.Rect.Min.X, Y: b.Rect.Min.Y, Width: b.Rect.Dx(), Height: b.Rect.Dy(),
				})
			}
			frames = append(frames, wf)
		}
		ordered[i] = wireClip{Name: clip.Name, Frames: frames[start:]}
	}
	data, err := json.Marshal(struct {
		Version int        `json:"version"`
		Clips   []wireClip `json:"clips"`
	}{Version: version, Clips: ordered})
	if err != nil {
		return nil, fmt.Errorf("encode sprite clips: %w", err)
	}
	return data, nil
}
