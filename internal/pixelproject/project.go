// Package pixelproject owns one layered, animated sprite for the Pixel Art Maker: its canvas,
// palette, layers, and clips of frames, one history for every edit, the project file, and the
// export of a sprite sheet. It follows specs/pixel-art-project-v1.md. The browser owns events and
// drawing; this package owns every rule about the artwork.
package pixelproject

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"io"
	"slices"
	"unicode"
	"unicode/utf8"

	"github.com/krapht-foundation/goje/internal/spriteformat"
)

// The limits of a project.
const (
	MaxAxis     = spriteformat.MaxPNGAxis
	MaxLayers   = 16
	MaxClips    = spriteformat.MaxClips
	MaxFrames   = spriteformat.MaxFrames
	MaxSwatches = 256
	MaxTicks    = 3600
	// MaxFileBytes is the largest project file.
	MaxFileBytes = 8 << 20
	// MaxDecodedBytes is the most pixel data that the cels of an opened file may hold.
	MaxDecodedBytes = 64 << 20

	maxEdits        = 64
	maxHistoryBytes = 8 << 20
	defaultTicks    = 6
)

// ErrBusy is returned by an edit made while a stroke is active.
var ErrBusy = errors.New("finish or cancel the stroke first")

type pixel = [4]byte

type layer struct {
	name    string
	visible bool
}

type frame struct {
	ticks int
	cels  [][]byte // One for each layer: nil for a transparent cel, else width × height × 4 bytes.
	raw   []string // The cels as read from a file, until they are decoded.
}

type clip struct {
	name   string
	frames []frame
}

// Project is a single-owner document created by New, NewFromPNG, or Open. Do not copy it.
type Project struct {
	size    image.Point
	pivot   image.Point
	palette []color.NRGBA
	layers  []layer
	clips   []clip

	// The active cel is view state: it is not saved and not undone.
	activeClip, activeFrame, activeLayer int

	pix   uint64 // Content hash of every pixel, kept up to date as pixels change.
	saved uint64 // The content hash at the last open, creation, or project download.

	pending stroke
	active  bool
	last    image.Point
	linked  bool // Whether the next sample connects to the last.

	history              []txn
	cursor, historyBytes int
}

// New returns a clean project with one transparent layer, clip, and frame. The pivot is the
// bottom center of the canvas.
func New(size image.Point) (*Project, error) {
	if size.X < 1 || size.X > MaxAxis || size.Y < 1 || size.Y > MaxAxis {
		return nil, fmt.Errorf("artwork axes must be 1–%d pixels", MaxAxis)
	}
	p := &Project{
		size:   size,
		pivot:  image.Pt(size.X/2, size.Y),
		layers: []layer{{name: "layer 1", visible: true}},
		clips:  []clip{{name: "main", frames: []frame{{ticks: defaultTicks, cels: make([][]byte, 1)}}}},
	}
	p.saved = p.digest()
	return p, nil
}

// NewFromPNG opens a plain PNG as one layer, one clip, and one frame. A failed read cannot
// change any live project. Pixels use straight 8-bit alpha, whatever the source's bit depth.
func NewFromPNG(r io.Reader) (*Project, error) {
	checked, err := spriteformat.ReadPNG(r)
	if err != nil {
		return nil, err
	}
	decoded, err := checked.Decode()
	if err != nil {
		return nil, err
	}
	p, err := New(checked.Size())
	if err != nil {
		return nil, err
	}
	pixels := image.NewNRGBA(image.Rectangle{Max: p.size})
	draw.Draw(pixels, pixels.Bounds(), decoded, decoded.Bounds().Min, draw.Src)
	p.clips[0].frames[0].cels[0] = pixels.Pix
	p.pix = p.rehash()
	p.saved = p.digest()
	return p, nil
}

// Size returns the width and height of the canvas.
func (p *Project) Size() image.Point { return p.size }

// Pivot returns the pivot that every exported frame has.
func (p *Project) Pivot() image.Point { return p.pivot }

// Palette returns a copy of the swatches.
func (p *Project) Palette() []color.NRGBA { return slices.Clone(p.palette) }

// LayerInfo is what the layer panel shows.
type LayerInfo struct {
	Name    string
	Visible bool
}

// Layers returns the layers from the bottom to the top.
func (p *Project) Layers() []LayerInfo {
	out := make([]LayerInfo, len(p.layers))
	for i, l := range p.layers {
		out[i] = LayerInfo{Name: l.name, Visible: l.visible}
	}
	return out
}

// ClipInfo is what the timeline shows.
type ClipInfo struct {
	Name  string
	Ticks []int // The duration of each frame.
}

// Clips returns the clips in order, with the durations of their frames.
func (p *Project) Clips() []ClipInfo {
	out := make([]ClipInfo, len(p.clips))
	for i, c := range p.clips {
		out[i] = ClipInfo{Name: c.name, Ticks: make([]int, len(c.frames))}
		for j, f := range c.frames {
			out[i].Ticks[j] = f.ticks
		}
	}
	return out
}

// FrameCount returns the number of frames in all clips.
func (p *Project) FrameCount() int {
	n := 0
	for _, c := range p.clips {
		n += len(c.frames)
	}
	return n
}

// Active returns the indexes of the active clip, frame, and layer.
func (p *Project) Active() (clip, frame, layer int) {
	return p.activeClip, p.activeFrame, p.activeLayer
}

// SetActive chooses the cel that strokes paint on, which is view state and not an edit. It is
// refused out of range and during a stroke.
func (p *Project) SetActive(clip, frame, layer int) error {
	switch {
	case p.active:
		return ErrBusy
	case clip < 0 || clip >= len(p.clips) || frame < 0 || frame >= len(p.clips[clip].frames) ||
		layer < 0 || layer >= len(p.layers):
		return errors.New("no such clip, frame, or layer")
	}
	p.activeClip, p.activeFrame, p.activeLayer = clip, frame, layer
	return nil
}

// clamp keeps the active cel inside the project after an edit or an undo.
func (p *Project) clamp() {
	p.activeClip = min(p.activeClip, len(p.clips)-1)
	p.activeFrame = min(p.activeFrame, len(p.clips[p.activeClip].frames)-1)
	p.activeLayer = min(p.activeLayer, len(p.layers)-1)
}

// Dirty reports whether the project differs from its last open, creation, or project download,
// counting a live stroke. Two states with the same content are the same, whatever their history.
func (p *Project) Dirty() bool { return p.digest() != p.saved }

// digest is the content hash of the pixels and of everything else the file holds.
func (p *Project) digest() uint64 {
	h := p.pix
	mixIn := func(v uint64) { h = (h ^ v) * 1099511628211 }
	mixString := func(s string) {
		for i := 0; i < len(s); i++ {
			mixIn(uint64(s[i]))
		}
		mixIn(0x100)
	}
	mixIn(uint64(p.size.X)<<16 | uint64(p.size.Y))   // #nosec G115 -- the axes are 1–512.
	mixIn(uint64(p.pivot.X)<<16 | uint64(p.pivot.Y)) // #nosec G115 -- the pivot is inside the canvas.
	for _, c := range p.palette {
		mixIn(uint64(c.R)<<16 | uint64(c.G)<<8 | uint64(c.B))
	}
	mixIn(0x200)
	for _, l := range p.layers {
		mixString(l.name)
		if l.visible {
			mixIn(1)
		}
	}
	for _, c := range p.clips {
		mixString(c.name)
		for _, f := range c.frames {
			mixIn(uint64(f.ticks)) // #nosec G115 -- ticks are 1–3,600.
		}
		mixIn(0x300)
	}
	return h
}

// MarkSaved records a successful project download. Call it right after the browser accepts the
// bytes from Marshal, before any further edit.
func (p *Project) MarkSaved() {
	if !p.active {
		p.saved = p.digest()
	}
}

// cel returns the pixels of one cel, or nil when it is transparent.
func (p *Project) cel(c, f, l int) []byte { return p.clips[c].frames[f].cels[l] }

// celKey identifies the place of a cel in the pixel hash, so moving a cel changes the hash.
func celKey(c, f, l int) uint64 {
	return uint64((c*MaxFrames+f)*MaxLayers+l) + 1 // #nosec G115 -- the indexes are small.
}

// mix is the share of one pixel in the pixel hash. A transparent black pixel has none, so a cel
// that is nil and one that is all zeros hash alike.
func mix(key uint64, offset int, v pixel) uint64 {
	value := uint64(v[0]) | uint64(v[1])<<8 | uint64(v[2])<<16 | uint64(v[3])<<24
	if value == 0 {
		return 0
	}
	x := key*0x9e3779b97f4a7c15 ^ uint64(offset)<<32 ^ value // #nosec G115 -- offsets are small.
	x ^= x >> 30
	x *= 0xbf58476d1ce4e5b9
	x ^= x >> 27
	x *= 0x94d049bb133111eb
	return x ^ x>>31
}

// rehash recomputes the pixel hash from every cel, after an edit that moves cels.
func (p *Project) rehash() uint64 {
	var sum uint64
	for c := range p.clips {
		for f := range p.clips[c].frames {
			for l, cel := range p.clips[c].frames[f].cels {
				key := celKey(c, f, l)
				for off := 0; off+4 <= len(cel); off += 4 {
					sum += mix(key, off, pixel(cel[off:]))
				}
			}
		}
	}
	return sum
}

// setPixel writes one pixel of a cel, allocating the cel on its first nonzero pixel.
func (p *Project) setPixel(c, f, l, offset int, v pixel) {
	fr := &p.clips[c].frames[f]
	if fr.cels[l] == nil {
		fr.cels[l] = make([]byte, p.size.X*p.size.Y*4)
	}
	cel := fr.cels[l]
	key := celKey(c, f, l)
	p.pix += mix(key, offset, v) - mix(key, offset, pixel(cel[offset:]))
	copy(cel[offset:], v[:])
}

func validLayerName(name string) bool {
	if name == "" || len(name) > 32 || !utf8.ValidString(name) {
		return false
	}
	return !slices.ContainsFunc([]rune(name), unicode.IsControl)
}

// Composite flattens one frame: the visible layers drawn bottom to top with the "over"
// operator on straight-alpha 8-bit pixels. It returns width × height × 4 new bytes.
func (p *Project) Composite(clipIndex, frameIndex int) ([]byte, error) {
	if clipIndex < 0 || clipIndex >= len(p.clips) || frameIndex < 0 ||
		frameIndex >= len(p.clips[clipIndex].frames) {
		return nil, errors.New("no such frame")
	}
	out := make([]byte, p.size.X*p.size.Y*4)
	for l, cel := range p.clips[clipIndex].frames[frameIndex].cels {
		if cel != nil && p.layers[l].visible {
			over(out, cel)
		}
	}
	return out, nil
}

// over draws src on dst, both straight-alpha RGBA, rounding to nearest.
func over(dst, src []byte) {
	for i := 0; i+4 <= len(src); i += 4 {
		sa := uint32(src[i+3])
		if sa == 0 {
			continue
		}
		da := uint32(dst[i+3])
		if sa == 255 || da == 0 {
			copy(dst[i:i+4], src[i:i+4])
			continue
		}
		// With alpha as a fraction of 255: out = sa + da(1-sa), and each color is the
		// alpha-weighted mean of the two.
		weight := da * (255 - sa) // Out of 255 × 255.
		outA := (sa*255 + weight + 127) / 255
		total := sa*255 + weight
		for c := range 3 {
			// The weighted mean of two bytes is a byte.
			dst[i+c] = byte(
				(uint32(src[i+c])*sa*255 + uint32(dst[i+c])*weight + total/2) / total,
			) // #nosec G115 -- a mean of two bytes.
		}
		dst[i+3] = byte(outA) // #nosec G115 -- at most 255.
	}
}

// OnionFrame names a neighbor of the active frame that the view may draw faintly.
type OnionFrame struct {
	Clip, Frame int
	// Offset is how far it is from the active frame: negative before it, positive after it.
	Offset int
}

// Onion lists up to count frames before and after the active frame, in the active clip, nearest
// first on each side. The first frame has none before it and the last none after it.
func (p *Project) Onion(count int) []OnionFrame {
	var out []OnionFrame
	frames := len(p.clips[p.activeClip].frames)
	for k := 1; k <= min(count, 3); k++ {
		if f := p.activeFrame - k; f >= 0 {
			out = append(out, OnionFrame{Clip: p.activeClip, Frame: f, Offset: -k})
		}
		if f := p.activeFrame + k; f < frames {
			out = append(out, OnionFrame{Clip: p.activeClip, Frame: f, Offset: k})
		}
	}
	return out
}

// bytesIn reports the bytes the allocated cels of frames hold.
func bytesIn(frames ...frame) int {
	n := 0
	for _, f := range frames {
		for _, cel := range f.cels {
			n += cap(cel)
		}
	}
	return n
}

// celBytes reports the bytes that the allocated cels hold.
func (p *Project) celBytes() int {
	n := 0
	for _, c := range p.clips {
		n += bytesIn(c.frames...)
	}
	return n
}
