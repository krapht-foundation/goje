// Package spriteformat owns the internal sprite sheet v1 codec shared by
// the runtime and the clip editor.
package spriteformat

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"io"
	"slices"
	"strconv"
	"unicode/utf8"
)

const (
	MaxJSONBytes = 64 << 10
	MaxClips     = 32
	MaxFrames    = 256
	maxTicks     = 3600
	// MaxFrameEvents and MaxFrameHitboxes bound what one frame may carry.
	MaxFrameEvents   = 8
	MaxFrameHitboxes = 8
	// maxBox bounds a hitbox's offsets and sizes, in sheet pixels.
	maxBox = 4096
)

// DecodeClips visits validated clips in file order. Callers must discard all
// visited clips if the returned error is non-nil.
func DecodeClips(r io.Reader, size image.Point, visit func(Clip)) error {
	data, readErr := readBounded(r, MaxJSONBytes)
	if readErr != nil {
		return readErr
	}
	if !utf8.Valid(data) {
		return errors.New("metadata must be UTF-8")
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	version, usesV2 := 0, false
	parseErr := readObject(d, []string{"version", "clips"}, 2, func(field int) error {
		if field == 0 {
			var err error
			if version, err = readInt(d); err != nil {
				return err
			}
			if version != 1 && version != 2 {
				return fmt.Errorf("unsupported version %d", version)
			}
			return nil
		}
		return readClips(d, size, &usesV2, visit)
	})
	if parseErr != nil {
		return parseErr
	}
	// The fields may come in any order, so a frame's version 2 data is judged after the parse.
	if version == 1 && usesV2 {
		return errors.New("frame events and hitboxes need version 2")
	}
	if _, err := d.Token(); !errors.Is(err, io.EOF) {
		return errors.New("unexpected data after sprite metadata")
	}
	return nil
}

func readClips(d *json.Decoder, size image.Point, usesV2 *bool, visit func(Clip)) error {
	if err := delimiter(d, '['); err != nil {
		return err
	}
	var names [MaxClips]string
	count := 0
	frameCount := 0
	for d.More() {
		if count == MaxClips {
			return fmt.Errorf("asset exceeds %d clips", MaxClips)
		}
		var name string
		var frames []Frame
		err := readObject(d, []string{"name", "frames"}, 2, func(field int) error {
			if field == 0 {
				token, err := d.Token()
				if err != nil {
					return fmt.Errorf("read name: %w", err)
				}
				var ok bool
				name, ok = token.(string)
				if !ok || !validName(name) {
					return errors.New("invalid clip name")
				}
				if slices.Contains(names[:count], name) {
					return fmt.Errorf("duplicate clip %q", name)
				}
				return nil
			}
			var err error
			frames, err = readFrames(d, size, MaxFrames-frameCount, usesV2)
			return err
		})
		if err != nil {
			return fmt.Errorf("clip %d: %w", count+1, err)
		}
		visit(Clip{Name: name, Frames: frames})
		names[count] = name
		count++
		frameCount += len(frames)
	}
	if count == 0 {
		return errors.New("asset must contain a clip")
	}
	return delimiter(d, ']')
}

func readFrames(d *json.Decoder, size image.Point, remaining int, usesV2 *bool) ([]Frame, error) {
	if err := delimiter(d, '['); err != nil {
		return nil, err
	}
	var frames []Frame
	for d.More() {
		if len(frames) == remaining {
			return nil, fmt.Errorf("asset exceeds %d frame entries", MaxFrames)
		}
		frame, err := readFrame(d, size, usesV2)
		if err != nil {
			return nil, fmt.Errorf("frame %d: %w", len(frames)+1, err)
		}
		frames = append(frames, frame)
	}
	if len(frames) == 0 {
		return nil, errors.New("clip must contain a frame")
	}
	if err := delimiter(d, ']'); err != nil {
		return nil, err
	}
	return frames, nil
}

func readFrame(d *json.Decoder, size image.Point, usesV2 *bool) (Frame, error) {
	var values [7]int
	var events []string
	var boxes []Hitbox
	// The last two fields are new in version 2 and optional there.
	fields := []string{"x", "y", "width", "height", "pivotX", "pivotY", "ticks", "events", "hitboxes"}
	err := readObject(d, fields, 7, func(field int) error {
		var err error
		switch field {
		case 7:
			*usesV2 = true
			events, err = readEvents(d)
		case 8:
			*usesV2 = true
			boxes, err = readHitboxes(d)
		default:
			values[field], err = readInt(d)
		}
		return err
	})
	if err != nil {
		return Frame{}, err
	}
	x, y, w, h := values[0], values[1], values[2], values[3]
	// Subtract dimensions only after checking the origin, before adding endpoints.
	if x < 0 || x >= size.X || y < 0 || y >= size.Y || w < 1 || w > size.X-x || h < 1 ||
		h > size.Y-y {
		return Frame{}, errors.New("source rectangle is outside the sprite sheet or empty")
	}
	frame := Frame{
		Source: image.Rect(x, y, x+w, y+h),
		Pivot:  image.Pt(values[4], values[5]),
		Ticks:  values[6],
		Events: events, Hitboxes: boxes,
	}
	if err := frame.validatePose(w, h); err != nil {
		return Frame{}, err
	}
	return frame, nil
}

func (f Frame) validatePose(width, height int) error {
	if f.Pivot.X < 0 || f.Pivot.X > width || f.Pivot.Y < 0 || f.Pivot.Y > height {
		return errors.New("pivot is outside frame edges")
	}
	if f.Ticks < 1 || f.Ticks > maxTicks {
		return fmt.Errorf("ticks must be 1–%d", maxTicks)
	}
	return f.validateData()
}

// validateData checks the events and hitboxes a frame carries.
func (f Frame) validateData() error {
	if len(f.Events) > MaxFrameEvents {
		return fmt.Errorf("a frame has at most %d events", MaxFrameEvents)
	}
	for _, name := range f.Events {
		if !validName(name) {
			return fmt.Errorf(
				"invalid event name %q: use 1–32 lowercase letters, digits, or underscores, starting with a letter",
				name,
			)
		}
	}
	if len(f.Hitboxes) > MaxFrameHitboxes {
		return fmt.Errorf("a frame has at most %d hitboxes", MaxFrameHitboxes)
	}
	for _, box := range f.Hitboxes {
		r := box.Rect
		if !validName(box.Name) {
			return fmt.Errorf(
				"invalid hitbox name %q: use 1–32 lowercase letters, digits, or underscores, starting with a letter",
				box.Name,
			)
		}
		if r.Empty() || r.Dx() > maxBox || r.Dy() > maxBox ||
			r.Min.X < -maxBox || r.Min.X > maxBox || r.Min.Y < -maxBox || r.Min.Y > maxBox {
			return fmt.Errorf(
				"hitbox %q needs a width and height of 1–%d and x and y within ±%[2]d",
				box.Name,
				maxBox,
			)
		}
	}
	return nil
}

func readEvents(d *json.Decoder) ([]string, error) {
	if err := delimiter(d, '['); err != nil {
		return nil, err
	}
	var events []string
	for d.More() {
		token, err := d.Token()
		if err != nil {
			return nil, fmt.Errorf("read event: %w", err)
		}
		name, ok := token.(string)
		if !ok || !validName(name) {
			return nil, errors.New("invalid event name")
		}
		if len(events) == MaxFrameEvents {
			return nil, fmt.Errorf("a frame has at most %d events", MaxFrameEvents)
		}
		events = append(events, name)
	}
	return events, delimiter(d, ']')
}

func readHitboxes(d *json.Decoder) ([]Hitbox, error) {
	if err := delimiter(d, '['); err != nil {
		return nil, err
	}
	var boxes []Hitbox
	for d.More() {
		if len(boxes) == MaxFrameHitboxes {
			return nil, fmt.Errorf("a frame has at most %d hitboxes", MaxFrameHitboxes)
		}
		var name string
		var v [4]int
		err := readObject(d, []string{"name", "x", "y", "width", "height"}, 5, func(field int) error {
			if field == 0 {
				token, err := d.Token()
				if err != nil {
					return fmt.Errorf("read name: %w", err)
				}
				var ok bool
				if name, ok = token.(string); !ok || !validName(name) {
					return errors.New("invalid hitbox name")
				}
				return nil
			}
			var err error
			v[field-1], err = readInt(d)
			return err
		})
		if err != nil {
			return nil, fmt.Errorf("hitbox %d: %w", len(boxes)+1, err)
		}
		if v[2] < 1 || v[3] < 1 || v[2] > maxBox || v[3] > maxBox || v[0] < -maxBox || v[0] > maxBox ||
			v[1] < -maxBox || v[1] > maxBox {
			return nil, fmt.Errorf("hitbox %q is empty or outside ±%d pixels", name, maxBox)
		}
		boxes = append(boxes, Hitbox{Name: name, Rect: image.Rect(v[0], v[1], v[0]+v[2], v[1]+v[3])})
	}
	return boxes, delimiter(d, ']')
}

// Read only schema-shaped tokens. The first required fields must appear, and the rest may.
//
//	An unknown key cannot introduce a subtree,
//
// and the field mask rejects duplicates before they can overwrite data.
func readObject(d *json.Decoder, fields []string, required int, readField func(int) error) error {
	if err := delimiter(d, '{'); err != nil {
		return err
	}
	var seen uint
	for d.More() {
		token, err := d.Token()
		if err != nil {
			return fmt.Errorf("read field name: %w", err)
		}
		name, ok := token.(string)
		if !ok {
			return errors.New("expected field name")
		}
		field := slices.Index(fields, name)
		if field < 0 {
			return fmt.Errorf("unknown field %q", name)
		}
		if seen&(1<<field) != 0 {
			return fmt.Errorf("duplicate field %q", name)
		}
		seen |= 1 << field
		if err := readField(field); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
	}
	if err := delimiter(d, '}'); err != nil {
		return err
	}
	for i, name := range fields[:required] {
		if seen&(1<<i) == 0 {
			return fmt.Errorf("missing field %q", name)
		}
	}
	return nil
}

func delimiter(d *json.Decoder, want json.Delim) error {
	token, err := d.Token()
	if err != nil {
		return fmt.Errorf("read %q: %w", want, err)
	}
	if token != want {
		return fmt.Errorf("expected %q", want)
	}
	return nil
}

func readInt(d *json.Decoder) (int, error) {
	token, err := d.Token()
	if err != nil {
		return 0, fmt.Errorf("read integer: %w", err)
	}
	number, ok := token.(json.Number)
	if !ok {
		return 0, errors.New("expected integer")
	}
	value, err := strconv.Atoi(string(number))
	if err != nil {
		return 0, errors.New("expected integer in range")
	}
	return value, nil
}

func validName(name string) bool {
	if name == "" || len(name) > 32 || name[0] < 'a' || name[0] > 'z' {
		return false
	}
	for i := 1; i < len(name); i++ {
		c := name[i]
		if (c < 'a' || c > 'z') && (c < '0' || c > '9') && c != '_' {
			return false
		}
	}
	return true
}
