package pixelproject

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io"
	"strings"

	"github.com/krapht-foundation/goje/internal/spriteformat"
)

var projectFields = []string{
	"version",
	"width",
	"height",
	"pivotX",
	"pivotY",
	"palette",
	"layers",
	"clips",
}

// Marshal writes the project file. The same project gives the same bytes within one encoder
// build. It fails, and changes nothing, if the file would pass 8 MiB.
func (p *Project) Marshal() ([]byte, error) {
	var out bytes.Buffer
	var strErr error
	str := func(s string) {
		b, err := json.Marshal(s)
		strErr = errors.Join(strErr, err)
		out.Write(b)
	}
	fmt.Fprintf(&out, `{"version":1,"width":%d,"height":%d,"pivotX":%d,"pivotY":%d,"palette":[`,
		p.size.X, p.size.Y, p.pivot.X, p.pivot.Y)
	for i, c := range p.palette {
		if i > 0 {
			out.WriteByte(',')
		}
		fmt.Fprintf(&out, `"#%02x%02x%02x"`, c.R, c.G, c.B)
	}
	out.WriteString(`],"layers":[`)
	for i, l := range p.layers {
		if i > 0 {
			out.WriteByte(',')
		}
		out.WriteString(`{"name":`)
		str(l.name)
		fmt.Fprintf(&out, `,"visible":%t}`, l.visible)
	}
	out.WriteString(`],"clips":[`)
	for i, c := range p.clips {
		if i > 0 {
			out.WriteByte(',')
		}
		out.WriteString(`{"name":`)
		str(c.name)
		out.WriteString(`,"frames":[`)
		for j, f := range c.frames {
			if j > 0 {
				out.WriteByte(',')
			}
			fmt.Fprintf(&out, `{"ticks":%d,"cels":[`, f.ticks)
			for k, cel := range f.cels {
				if k > 0 {
					out.WriteByte(',')
				}
				text, err := p.encodeCel(cel)
				if err != nil {
					return nil, err
				}
				str(text)
			}
			out.WriteString(`]}`)
		}
		out.WriteString(`]}`)
		if out.Len() > MaxFileBytes {
			return nil, fmt.Errorf("the project file would exceed %d bytes", MaxFileBytes)
		}
	}
	out.WriteString(`]}`)
	if strErr != nil {
		return nil, fmt.Errorf("encode project names: %w", strErr)
	}
	if out.Len() > MaxFileBytes {
		return nil, fmt.Errorf("the project file would exceed %d bytes", MaxFileBytes)
	}
	return out.Bytes(), nil
}

// encodeCel returns the base64 PNG of a cel, or "" for a cel with no pixel data.
func (p *Project) encodeCel(cel []byte) (string, error) {
	if cel == nil || !slicesAnyNonzero(cel) {
		return "", nil
	}
	var buf bytes.Buffer
	img := &image.NRGBA{Pix: cel, Stride: p.size.X * 4, Rect: image.Rectangle{Max: p.size}}
	if err := png.Encode(&buf, img); err != nil {
		return "", fmt.Errorf("encode cel PNG: %w", err)
	}
	return base64.StdEncoding.EncodeToString(buf.Bytes()), nil
}

func slicesAnyNonzero(b []byte) bool {
	for _, v := range b {
		if v != 0 {
			return true
		}
	}
	return false
}

// Open reads a project file. A failed read returns no project, so the caller's live project is
// unchanged. See specs/pixel-art-project-v1.md for every rule.
func Open(r io.Reader) (*Project, error) {
	data, err := spriteformat.ReadBounded(r, MaxFileBytes)
	if err != nil {
		return nil, fmt.Errorf("project file: %w", err)
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	p := &Project{}
	var version int
	readErr := spriteformat.ReadObject(d, projectFields, len(projectFields), func(field int) error {
		switch field {
		case 0:
			v, err := spriteformat.ReadInt(d)
			if err != nil {
				return err
			}
			if v != 1 {
				return fmt.Errorf("unsupported version %d", v)
			}
			version = v
			return nil
		case 1, 2:
			v, err := spriteformat.ReadInt(d)
			if err != nil {
				return err
			}
			if v < 1 || v > MaxAxis {
				return fmt.Errorf("must be 1–%d", MaxAxis)
			}
			if field == 1 {
				p.size.X = v
			} else {
				p.size.Y = v
			}
			return nil
		case 3, 4:
			v, err := spriteformat.ReadInt(d)
			if err != nil {
				return err
			}
			if v < 0 {
				return errors.New("must not be negative")
			}
			if field == 3 {
				p.pivot.X = v
			} else {
				p.pivot.Y = v
			}
			return nil
		case 5:
			return readPalette(d, p)
		case 6:
			return readLayers(d, p)
		default:
			return readClips(d, p)
		}
	})
	if readErr != nil {
		return nil, fmt.Errorf("project file: %w", readErr)
	}
	if _, err := d.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("project file: unexpected data after the project")
	}
	if version != 1 {
		return nil, errors.New("project file: unsupported version")
	}
	if p.pivot.X > p.size.X || p.pivot.Y > p.size.Y {
		return nil, errors.New("project file: the pivot is outside the canvas")
	}
	if err := p.decodeAll(); err != nil {
		return nil, fmt.Errorf("project file: %w", err)
	}
	p.pix = p.rehash()
	p.saved = p.digest()
	return p, nil
}

func readPalette(d *json.Decoder, p *Project) error {
	if err := spriteformat.ReadDelimiter(d, '['); err != nil {
		return err
	}
	seen := map[color.NRGBA]bool{}
	for d.More() {
		s, err := spriteformat.ReadString(d)
		if err != nil {
			return err
		}
		c, ok := parseHex(s)
		if !ok {
			return fmt.Errorf("swatch %q is not #rrggbb in lowercase", s)
		}
		if seen[c] {
			return fmt.Errorf("swatch %q is repeated", s)
		}
		if len(p.palette) == MaxSwatches {
			return fmt.Errorf("more than %d swatches", MaxSwatches)
		}
		seen[c] = true
		p.palette = append(p.palette, c)
	}
	return spriteformat.ReadDelimiter(d, ']')
}

func parseHex(s string) (color.NRGBA, bool) {
	if len(s) != 7 || s[0] != '#' {
		return color.NRGBA{}, false
	}
	var v [3]byte
	for i := range 3 {
		hi, ok1 := hexDigit(s[1+2*i])
		lo, ok2 := hexDigit(s[2+2*i])
		if !ok1 || !ok2 {
			return color.NRGBA{}, false
		}
		v[i] = hi<<4 | lo
	}
	return color.NRGBA{R: v[0], G: v[1], B: v[2], A: 255}, true
}

func hexDigit(c byte) (byte, bool) {
	switch {
	case c >= '0' && c <= '9':
		return c - '0', true
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10, true
	}
	return 0, false
}

func readLayers(d *json.Decoder, p *Project) error {
	if err := spriteformat.ReadDelimiter(d, '['); err != nil {
		return err
	}
	for d.More() {
		if len(p.layers) == MaxLayers {
			return fmt.Errorf("more than %d layers", MaxLayers)
		}
		var l layer
		err := spriteformat.ReadObject(d, []string{"name", "visible"}, 2, func(field int) error {
			var err error
			if field == 0 {
				l.name, err = spriteformat.ReadString(d)
				if err == nil && !validLayerName(l.name) {
					err = errors.New("a layer name is 1–32 bytes of text with no control characters")
				}
			} else {
				l.visible, err = spriteformat.ReadBool(d)
			}
			return err
		})
		if err != nil {
			return err
		}
		p.layers = append(p.layers, l)
	}
	if err := spriteformat.ReadDelimiter(d, ']'); err != nil {
		return err
	}
	if len(p.layers) == 0 {
		return errors.New("needs at least one layer")
	}
	return nil
}

func readClips(d *json.Decoder, p *Project) error {
	if err := spriteformat.ReadDelimiter(d, '['); err != nil {
		return err
	}
	frames := 0
	for d.More() {
		if len(p.clips) == MaxClips {
			return fmt.Errorf("more than %d clips", MaxClips)
		}
		var c clip
		err := spriteformat.ReadObject(d, []string{"name", "frames"}, 2, func(field int) error {
			if field == 0 {
				name, err := spriteformat.ReadString(d)
				if err != nil {
					return err
				}
				if !spriteformat.ValidName(name) {
					return fmt.Errorf("invalid clip name %q", name)
				}
				for _, other := range p.clips {
					if other.name == name {
						return fmt.Errorf("clip %q is repeated", name)
					}
				}
				c.name = name
				return nil
			}
			return readFrames(d, &c, &frames)
		})
		if err != nil {
			return fmt.Errorf("clip %d: %w", len(p.clips)+1, err)
		}
		if len(c.frames) == 0 {
			return fmt.Errorf("clip %q needs a frame", c.name)
		}
		p.clips = append(p.clips, c)
	}
	if err := spriteformat.ReadDelimiter(d, ']'); err != nil {
		return err
	}
	if len(p.clips) == 0 {
		return errors.New("needs at least one clip")
	}
	return nil
}

func readFrames(d *json.Decoder, c *clip, frames *int) error {
	if err := spriteformat.ReadDelimiter(d, '['); err != nil {
		return err
	}
	for d.More() {
		if *frames == MaxFrames {
			return fmt.Errorf("more than %d frames", MaxFrames)
		}
		*frames++
		f := frame{}
		err := spriteformat.ReadObject(d, []string{"ticks", "cels"}, 2, func(field int) error {
			if field == 0 {
				v, err := spriteformat.ReadInt(d)
				if err != nil {
					return err
				}
				if v < 1 || v > MaxTicks {
					return fmt.Errorf("a duration is 1–%d ticks", MaxTicks)
				}
				f.ticks = v
				return nil
			}
			return readCels(d, &f)
		})
		if err != nil {
			return fmt.Errorf("frame %d: %w", len(c.frames)+1, err)
		}
		c.frames = append(c.frames, f)
	}
	return spriteformat.ReadDelimiter(d, ']')
}

// readCels reads the cel strings of a frame. They are decoded after the whole object is read,
// because the fields may come in any order and the size and layers are needed to check them.
func readCels(d *json.Decoder, f *frame) error {
	if err := spriteformat.ReadDelimiter(d, '['); err != nil {
		return err
	}
	for d.More() {
		text, err := spriteformat.ReadString(d)
		if err != nil {
			return err
		}
		f.raw = append(f.raw, text)
	}
	return spriteformat.ReadDelimiter(d, ']')
}

// decodeAll decodes every frame's cels, checking their count and size.
func (p *Project) decodeAll() error {
	budget := 0
	for ci := range p.clips {
		for fi := range p.clips[ci].frames {
			f := &p.clips[ci].frames[fi]
			if len(f.raw) != len(p.layers) {
				return fmt.Errorf(
					"clip %q frame %d: %d cels for %d layers",
					p.clips[ci].name,
					fi+1,
					len(f.raw),
					len(p.layers),
				)
			}
			f.cels = make([][]byte, len(f.raw))
			for i, text := range f.raw {
				cel, err := decodeCel(text, p.size, &budget)
				if err != nil {
					return fmt.Errorf("clip %q frame %d cel %d: %w", p.clips[ci].name, fi+1, i+1, err)
				}
				f.cels[i] = cel
			}
			f.raw = nil
		}
	}
	return nil
}

// decodeCel reads one cel. The decoded size is added to the budget from the PNG header, before
// any pixel is allocated, so a small file cannot ask for a large allocation.
func decodeCel(text string, size image.Point, budget *int) ([]byte, error) {
	if text == "" {
		return nil, nil
	}
	if strings.ContainsAny(text, "\r\n") {
		return nil, errors.New("base64 must have no line breaks")
	}
	raw, err := base64.StdEncoding.Strict().DecodeString(text)
	if err != nil {
		return nil, fmt.Errorf("base64: %w", err)
	}
	checked, err := spriteformat.ReadPNG(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	if checked.Size() != size {
		return nil, fmt.Errorf("a cel is %d × %d, but the canvas is %d × %d",
			checked.Size().X, checked.Size().Y, size.X, size.Y)
	}
	if *budget += size.X * size.Y * 4; *budget > MaxDecodedBytes {
		return nil, fmt.Errorf("the cels hold more than %d bytes of pixels", MaxDecodedBytes)
	}
	source := bytes.NewReader(raw)
	decoded, err := png.Decode(source)
	if err != nil {
		return nil, fmt.Errorf("decode cel PNG: %w", err)
	}
	if source.Len() != 0 {
		return nil, errors.New("unexpected data after the cel PNG")
	}
	pixels := image.NewNRGBA(image.Rectangle{Max: size})
	draw.Draw(pixels, pixels.Bounds(), decoded, decoded.Bounds().Min, draw.Src)
	return pixels.Pix, nil
}
