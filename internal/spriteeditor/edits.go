package spriteeditor

import (
	"errors"
	"image"
	"slices"

	"github.com/krapht-foundation/goje/internal/spriteformat"
)

// AddClip appends a named clip with one frame.
func (d *Document) AddClip(name string, first spriteformat.Frame) error {
	clips := slices.Clip(d.Clips())
	return d.apply(append(clips, spriteformat.Clip{Name: name, Frames: []spriteformat.Frame{first}}))
}

// RenameClip changes a clip's name without changing its position or frames.
func (d *Document) RenameClip(index int, name string) error {
	clips, err := d.editClip(index)
	if err != nil {
		return err
	}
	clips[index].Name = name
	return d.apply(clips)
}

// DeleteClip removes a clip, including all of its frames.
func (d *Document) DeleteClip(index int) error {
	clips, err := d.editClip(index)
	if err != nil {
		return err
	}
	return d.apply(slices.Delete(clips, index, index+1))
}

// AddFrame appends a frame to the selected clip.
func (d *Document) AddFrame(clip int, frame spriteformat.Frame) error {
	clips, err := d.editClip(clip)
	if err != nil {
		return err
	}
	clips[clip].Frames = append(slices.Clip(clips[clip].Frames), frame)
	return d.apply(clips)
}

// SetFrame replaces a frame's rectangle, pivot, and duration as one edit. The frame's events and
// hitboxes stay as they were; the event and hitbox edits change them.
func (d *Document) SetFrame(clip, index int, frame spriteformat.Frame) error {
	clips, err := d.editFrames(clip, index)
	if err != nil {
		return err
	}
	old := clips[clip].Frames[index]
	frame.Events, frame.Hitboxes = old.Events, old.Hitboxes
	clips[clip].Frames[index] = frame
	return d.apply(clips)
}

// DuplicateFrame inserts a copy immediately after the selected frame.
func (d *Document) DuplicateFrame(clip, index int) error {
	clips, err := d.editClip(clip)
	if err != nil {
		return err
	}
	frames := clips[clip].Frames
	if index < 0 || index >= len(frames) {
		return errors.New("frame index is outside the clip")
	}
	// Clamp capacity so insertion cannot overwrite a prior revision's backing array.
	clips[clip].Frames = slices.Insert(slices.Clip(frames), index+1, frames[index])
	return d.apply(clips)
}

// DeleteFrame removes the selected frame. Use DeleteClip for the last frame.
func (d *Document) DeleteFrame(clip, index int) error {
	clips, err := d.editFrames(clip, index)
	if err != nil {
		return err
	}
	clips[clip].Frames = slices.Delete(clips[clip].Frames, index, index+1)
	return d.apply(clips)
}

// MoveFrame moves an existing frame to another index within its clip.
func (d *Document) MoveFrame(clip, from, to int) error {
	clips, err := d.editFrames(clip, from)
	if err != nil {
		return err
	}
	frames := clips[clip].Frames
	if to < 0 || to >= len(frames) {
		return errors.New("frame destination is outside the clip")
	}
	frame := frames[from]
	if from < to {
		copy(frames[from:to], frames[from+1:to+1])
	} else {
		copy(frames[to+1:from+1], frames[to:from])
	}
	frames[to] = frame
	return d.apply(clips)
}

func (d *Document) editClip(index int) ([]spriteformat.Clip, error) {
	clips := d.Clips()
	if index < 0 || index >= len(clips) {
		return nil, errors.New("clip index is outside the document")
	}
	return slices.Clone(clips), nil
}

func (d *Document) editFrames(clip, index int) ([]spriteformat.Clip, error) {
	clips, err := d.editClip(clip)
	if err != nil {
		return nil, err
	}
	frames := clips[clip].Frames
	if index < 0 || index >= len(frames) {
		return nil, errors.New("frame index is outside the clip")
	}
	clips[clip].Frames = slices.Clone(frames)
	return clips, nil
}

// AddEvent appends an event to a frame. The name and the frame's event limit are validated as in
// the sprite sheet format.
func (d *Document) AddEvent(clip, frame int, name string) error {
	return d.editFrame(clip, frame, func(f *spriteformat.Frame) error {
		f.Events = append(slices.Clip(f.Events), name)
		return nil
	})
}

// RenameEvent changes the name of one of a frame's events.
func (d *Document) RenameEvent(clip, frame, index int, name string) error {
	return d.editFrame(clip, frame, func(f *spriteformat.Frame) error {
		if index < 0 || index >= len(f.Events) {
			return errors.New("event index is outside the frame")
		}
		f.Events = slices.Clone(f.Events)
		f.Events[index] = name
		return nil
	})
}

// RemoveEvent deletes one of a frame's events.
func (d *Document) RemoveEvent(clip, frame, index int) error {
	return d.editFrame(clip, frame, func(f *spriteformat.Frame) error {
		if index < 0 || index >= len(f.Events) {
			return errors.New("event index is outside the frame")
		}
		f.Events = slices.Delete(slices.Clone(f.Events), index, index+1)
		return nil
	})
}

// MoveEvent moves one of a frame's events to another position in its list.
func (d *Document) MoveEvent(clip, frame, from, to int) error {
	return d.editFrame(clip, frame, func(f *spriteformat.Frame) error {
		if from < 0 || from >= len(f.Events) || to < 0 || to >= len(f.Events) {
			return errors.New("event position is outside the frame")
		}
		events := slices.Clone(f.Events)
		f.Events = slices.Insert(slices.Delete(events, from, from+1), to, f.Events[from])
		return nil
	})
}

// AddHitbox appends a hitbox to a frame. The rectangle is in sheet pixels relative to the pivot.
func (d *Document) AddHitbox(clip, frame int, name string, rect image.Rectangle) error {
	return d.editFrame(clip, frame, func(f *spriteformat.Frame) error {
		f.Hitboxes = append(slices.Clip(f.Hitboxes), spriteformat.Hitbox{Name: name, Rect: rect})
		return nil
	})
}

// SetHitbox replaces the name and rectangle of one of a frame's hitboxes.
func (d *Document) SetHitbox(clip, frame, index int, name string, rect image.Rectangle) error {
	return d.editFrame(clip, frame, func(f *spriteformat.Frame) error {
		if index < 0 || index >= len(f.Hitboxes) {
			return errors.New("hitbox index is outside the frame")
		}
		f.Hitboxes = slices.Clone(f.Hitboxes)
		f.Hitboxes[index] = spriteformat.Hitbox{Name: name, Rect: rect}
		return nil
	})
}

// RemoveHitbox deletes one of a frame's hitboxes.
func (d *Document) RemoveHitbox(clip, frame, index int) error {
	return d.editFrame(clip, frame, func(f *spriteformat.Frame) error {
		if index < 0 || index >= len(f.Hitboxes) {
			return errors.New("hitbox index is outside the frame")
		}
		f.Hitboxes = slices.Delete(slices.Clone(f.Hitboxes), index, index+1)
		return nil
	})
}

// editFrame applies change to a copy of one frame as a single edit. The change must clone any
// event or hitbox slice it modifies, since the copy shares them with earlier revisions.
func (d *Document) editFrame(clip, frame int, change func(*spriteformat.Frame) error) error {
	clips, err := d.editFrames(clip, frame)
	if err != nil {
		return err
	}
	if changeErr := change(&clips[clip].Frames[frame]); changeErr != nil {
		return changeErr
	}
	return d.apply(clips)
}
