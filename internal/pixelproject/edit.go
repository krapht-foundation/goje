package pixelproject

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"slices"

	"github.com/krapht-foundation/goje/internal/pixelstroke"
	"github.com/krapht-foundation/goje/internal/spriteformat"
)

const changeBytes = 8 // One 32-bit offset and four straight-alpha channels.

// txn is one undoable step. Its functions move the project between the two states around it.
type txn struct {
	undo, redo func()
	bytes      int
}

type change struct {
	offset uint32
	before pixel
}

// A gesture has one ink, so redo needs one new color for the whole stroke.
type stroke struct {
	clip, frame, layer int
	changes            []change
	ink                pixel
}

// do runs an edit and retains it as one transaction. redo and undo must each leave the project in
// a state that the other can start from; both are followed by the bookkeeping that moves cels.
func (p *Project) do(redo, undo func(), retained int) error {
	if p.active {
		return ErrBusy
	}
	step := txn{
		redo: func() { redo(); p.pix = p.rehash(); p.clamp() },
		undo: func() { undo(); p.pix = p.rehash(); p.clamp() },
	}
	step.bytes = retained
	step.redo()
	p.push(step)
	return nil
}

// push retains a transaction and discards any redo.
func (p *Project) push(step txn) {
	for _, undone := range p.history[p.cursor:] {
		p.historyBytes -= undone.bytes
	}
	clear(p.history[p.cursor:])
	p.history = p.history[:p.cursor]
	p.history = append(p.history, step)
	p.historyBytes += step.bytes
	oldest := 0
	for p.historyBytes > maxHistoryBytes || len(p.history)-oldest > maxEdits {
		if oldest == len(p.history)-1 {
			break // The newest edit is always kept, as the old editor did for a full sheet.
		}
		p.historyBytes -= p.history[oldest].bytes
		oldest++
	}
	if oldest > 0 {
		remaining := copy(p.history, p.history[oldest:])
		clear(p.history[remaining:])
		p.history = p.history[:remaining]
	}
	p.cursor = len(p.history)
}

// CanUndo reports whether a committed edit can be undone now.
func (p *Project) CanUndo() bool { return !p.active && p.cursor > 0 }

// CanRedo reports whether an undone edit can be reapplied now.
func (p *Project) CanRedo() bool { return !p.active && p.cursor < len(p.history) }

// Undo reverses the last committed edit.
func (p *Project) Undo() bool {
	if !p.CanUndo() {
		return false
	}
	p.cursor--
	p.history[p.cursor].undo()
	return true
}

// Redo reapplies the next retained edit.
func (p *Project) Redo() bool {
	if !p.CanRedo() {
		return false
	}
	p.history[p.cursor].redo()
	p.cursor++
	return true
}

// Begin starts a stroke on the active cel at an in-bounds pixel. Any nonzero alpha selects an
// opaque pencil of that color; zero alpha selects a transparent eraser.
func (p *Project) Begin(at image.Point, ink color.NRGBA) bool {
	if p.active || !at.In(image.Rectangle{Max: p.size}) {
		return false
	}
	if p.cel(p.activeClip, p.activeFrame, p.activeLayer) == nil &&
		p.celBytes()+p.size.X*p.size.Y*4 > MaxDecodedBytes {
		return false // A project holds at most as much pixel data as a file may.
	}
	p.pending = stroke{clip: p.activeClip, frame: p.activeFrame, layer: p.activeLayer}
	if ink.A != 0 {
		p.pending.ink = pixel{ink.R, ink.G, ink.B, 255}
	}
	p.active, p.linked, p.last = true, true, at
	p.paint(at)
	return true
}

// Extend paints toward the next point. An out-of-bounds point breaks the line, so a later
// in-bounds sample cannot paint across the gap.
func (p *Project) Extend(at image.Point) {
	if !p.active {
		return
	}
	if !at.In(image.Rectangle{Max: p.size}) {
		p.linked = false
		return
	}
	if p.linked {
		pixelstroke.Line(p.last, at, p.paint)
	} else {
		p.paint(at)
	}
	p.last, p.linked = at, true
}

// Commit retains a changed stroke as one transaction and discards any redo. It reports whether
// the stroke changed a pixel.
func (p *Project) Commit() bool {
	if !p.active {
		return false
	}
	p.active = false
	s := p.pending
	p.pending = stroke{}
	if len(s.changes) == 0 {
		return false
	}
	set := func(back bool) func() {
		return func() {
			for _, c := range s.changes {
				v := s.ink
				if back {
					v = c.before
				}
				p.setPixel(s.clip, s.frame, s.layer, int(c.offset), v)
			}
		}
	}
	// Budget the backing capacity, not just the entries in use, so that evicted slices release
	// the storage that was actually retained.
	p.push(txn{undo: set(true), redo: set(false), bytes: cap(s.changes) * changeBytes})
	return true
}

// Cancel undoes the live stroke without recording an edit or discarding redo.
func (p *Project) Cancel() {
	if !p.active {
		return
	}
	for _, c := range p.pending.changes {
		p.setPixel(p.pending.clip, p.pending.frame, p.pending.layer, int(c.offset), c.before)
	}
	p.pending, p.active = stroke{}, false
}

func (p *Project) paint(at image.Point) {
	s := &p.pending
	offset := (at.Y*p.size.X + at.X) * 4
	var before pixel
	if cel := p.cel(s.clip, s.frame, s.layer); cel != nil {
		before = pixel(cel[offset:])
	}
	if before == s.ink {
		return // Includes repeated visits during the same stroke.
	}
	//nolint:gosec // G115: the canvas is at most 512 × 512 pixels, so the offset is below 1 MiB.
	s.changes = append(s.changes, change{offset: uint32(offset), before: before})
	p.setPixel(s.clip, s.frame, s.layer, offset, s.ink)
}

// AddLayer puts a new transparent layer on top and makes it active.
func (p *Project) AddLayer(name string) error {
	switch {
	case !validLayerName(name):
		return errors.New("a layer name is 1–32 bytes of text with no control characters")
	case len(p.layers) == MaxLayers:
		return fmt.Errorf("a project has at most %d layers", MaxLayers)
	}
	top := len(p.layers)
	return p.do(func() {
		p.layers = append(p.layers, layer{name: name, visible: true})
		for c := range p.clips {
			for f := range p.clips[c].frames {
				p.clips[c].frames[f].cels = append(p.clips[c].frames[f].cels, nil)
			}
		}
		p.activeLayer = top
	}, func() {
		p.layers = p.layers[:top]
		for c := range p.clips {
			for f := range p.clips[c].frames {
				p.clips[c].frames[f].cels = p.clips[c].frames[f].cels[:top]
			}
		}
	}, 0)
}

// RemoveLayer removes a layer and its cel in every frame. A project keeps at least one layer.
func (p *Project) RemoveLayer(i int) error {
	if i < 0 || i >= len(p.layers) {
		return errors.New("no such layer")
	}
	if len(p.layers) == 1 {
		return errors.New("a project needs a layer")
	}
	gone := p.layers[i]
	column := make([][]byte, 0, p.FrameCount())
	retained := 0
	for _, c := range p.clips {
		for _, f := range c.frames {
			column = append(column, f.cels[i])
			retained += cap(f.cels[i])
		}
	}
	return p.do(func() {
		p.layers = slices.Delete(p.layers, i, i+1)
		for c := range p.clips {
			for f := range p.clips[c].frames {
				p.clips[c].frames[f].cels = slices.Delete(p.clips[c].frames[f].cels, i, i+1)
			}
		}
	}, func() {
		p.layers = slices.Insert(p.layers, i, gone)
		n := 0
		for c := range p.clips {
			for f := range p.clips[c].frames {
				p.clips[c].frames[f].cels = slices.Insert(p.clips[c].frames[f].cels, i, column[n])
				n++
			}
		}
	}, retained)
}

// MoveLayer moves the layer at index from to index to, shifting the layers between, and makes it
// the active layer, as moving a frame or a clip makes it active.
func (p *Project) MoveLayer(from, to int) error {
	if from < 0 || from >= len(p.layers) || to < 0 || to >= len(p.layers) {
		return errors.New("no such layer")
	}
	if from == to {
		return nil
	}
	move := func(a, b int) func() {
		return func() {
			layerMove(p.layers, a, b)
			for c := range p.clips {
				for f := range p.clips[c].frames {
					layerMove(p.clips[c].frames[f].cels, a, b)
				}
			}
		}
	}
	return p.do(func() { move(from, to)(); p.activeLayer = to }, move(to, from), 0)
}

// layerMove moves s[from] to index to, shifting the elements between.
func layerMove[T any](s []T, from, to int) {
	v := s[from]
	if from < to {
		copy(s[from:to], s[from+1:to+1])
	} else {
		copy(s[to+1:from+1], s[to:from])
	}
	s[to] = v
}

// RenameLayer changes a layer's name.
func (p *Project) RenameLayer(i int, name string) error {
	if i < 0 || i >= len(p.layers) {
		return errors.New("no such layer")
	}
	if !validLayerName(name) {
		return errors.New("a layer name is 1–32 bytes of text with no control characters")
	}
	if old := p.layers[i].name; old != name {
		return p.do(func() { p.layers[i].name = name }, func() { p.layers[i].name = old }, 0)
	}
	return nil
}

// SetLayerVisible shows or hides a layer, in the view and in an export.
func (p *Project) SetLayerVisible(i int, visible bool) error {
	if i < 0 || i >= len(p.layers) {
		return errors.New("no such layer")
	}
	if old := p.layers[i].visible; old != visible {
		return p.do(func() { p.layers[i].visible = visible }, func() { p.layers[i].visible = old }, 0)
	}
	return nil
}

func (p *Project) frameOK(c, f int) error {
	if c < 0 || c >= len(p.clips) || f < 0 || f >= len(p.clips[c].frames) {
		return errors.New("no such frame")
	}
	return nil
}

func (p *Project) framesLeft() error {
	if p.FrameCount() >= MaxFrames {
		return fmt.Errorf("a project has at most %d frames", MaxFrames)
	}
	return nil
}

// AddFrame appends a transparent frame to a clip, with the duration of the clip's last frame, and
// makes it active.
func (p *Project) AddFrame(c int) error {
	if err := p.frameOK(c, 0); err != nil {
		return err
	}
	if err := p.framesLeft(); err != nil {
		return err
	}
	last := len(p.clips[c].frames)
	fresh := frame{ticks: p.clips[c].frames[last-1].ticks, cels: make([][]byte, len(p.layers))}
	return p.do(func() {
		p.clips[c].frames = append(p.clips[c].frames, fresh)
		p.activeClip, p.activeFrame = c, last
	}, func() { p.clips[c].frames = p.clips[c].frames[:last] }, 0)
}

// CopyFrame inserts a copy of a frame, every cel included, after it, and makes the copy active.
func (p *Project) CopyFrame(c, f int) error {
	if err := p.frameOK(c, f); err != nil {
		return err
	}
	if err := p.framesLeft(); err != nil {
		return err
	}
	src := p.clips[c].frames[f]
	if p.celBytes()+bytesIn(src) > MaxDecodedBytes {
		return errors.New("the project would hold more than 64 MiB of pixels")
	}
	dup := frame{ticks: src.ticks, cels: make([][]byte, len(src.cels))}
	for i, cel := range src.cels {
		dup.cels[i] = slices.Clone(cel)
	}
	return p.do(func() {
		p.clips[c].frames = slices.Insert(p.clips[c].frames, f+1, dup)
		p.activeClip, p.activeFrame = c, f+1
	}, func() { p.clips[c].frames = slices.Delete(p.clips[c].frames, f+1, f+2) }, 0)
}

// RemoveFrame removes a frame. A clip keeps at least one frame.
func (p *Project) RemoveFrame(c, f int) error {
	if err := p.frameOK(c, f); err != nil {
		return err
	}
	if len(p.clips[c].frames) == 1 {
		return errors.New("a clip needs a frame")
	}
	gone := p.clips[c].frames[f]
	return p.do(func() {
		p.clips[c].frames = slices.Delete(p.clips[c].frames, f, f+1)
	}, func() { p.clips[c].frames = slices.Insert(p.clips[c].frames, f, gone) }, bytesIn(gone))
}

// MoveFrame moves a frame within its clip.
func (p *Project) MoveFrame(c, from, to int) error {
	if err := p.frameOK(c, from); err != nil {
		return err
	}
	if to < 0 || to >= len(p.clips[c].frames) {
		return errors.New("no such frame")
	}
	if from == to {
		return nil
	}
	return p.do(func() { layerMove(p.clips[c].frames, from, to); p.activeFrame = to },
		func() { layerMove(p.clips[c].frames, to, from) }, 0)
}

// SetTicks changes the duration of a frame, in ticks of 1/60 second.
func (p *Project) SetTicks(c, f, ticks int) error {
	if err := p.frameOK(c, f); err != nil {
		return err
	}
	if ticks < 1 || ticks > MaxTicks {
		return fmt.Errorf("a duration is 1–%d ticks", MaxTicks)
	}
	if old := p.clips[c].frames[f].ticks; old != ticks {
		return p.do(
			func() { p.clips[c].frames[f].ticks = ticks },
			func() { p.clips[c].frames[f].ticks = old },
			0,
		)
	}
	return nil
}

func (p *Project) clipNameOK(name string, except int) error {
	if !spriteformat.ValidName(name) {
		return errors.New(
			"a clip name is 1–32 bytes: a lowercase letter, then lowercase letters, digits, and underscores",
		)
	}
	for i, c := range p.clips {
		if i != except && c.name == name {
			return fmt.Errorf("there is already a clip named %q", name)
		}
	}
	return nil
}

// AddClip appends a clip with one transparent frame and makes it active.
func (p *Project) AddClip(name string) error {
	if err := p.clipNameOK(name, -1); err != nil {
		return err
	}
	if len(p.clips) == MaxClips {
		return fmt.Errorf("a project has at most %d clips", MaxClips)
	}
	if err := p.framesLeft(); err != nil {
		return err
	}
	last := len(p.clips)
	fresh := clip{
		name:   name,
		frames: []frame{{ticks: defaultTicks, cels: make([][]byte, len(p.layers))}},
	}
	return p.do(func() {
		p.clips = append(p.clips, fresh)
		p.activeClip, p.activeFrame = last, 0
	}, func() { p.clips = p.clips[:last] }, 0)
}

// RenameClip changes a clip's name.
func (p *Project) RenameClip(i int, name string) error {
	if i < 0 || i >= len(p.clips) {
		return errors.New("no such clip")
	}
	if err := p.clipNameOK(name, i); err != nil {
		return err
	}
	if old := p.clips[i].name; old != name {
		return p.do(func() { p.clips[i].name = name }, func() { p.clips[i].name = old }, 0)
	}
	return nil
}

// RemoveClip removes a clip and its frames. A project keeps at least one clip.
func (p *Project) RemoveClip(i int) error {
	if i < 0 || i >= len(p.clips) {
		return errors.New("no such clip")
	}
	if len(p.clips) == 1 {
		return errors.New("a project needs a clip")
	}
	gone := p.clips[i]
	return p.do(func() { p.clips = slices.Delete(p.clips, i, i+1) },
		func() { p.clips = slices.Insert(p.clips, i, gone) }, bytesIn(gone.frames...))
}

// MoveClip moves a clip, which changes the order of the export.
func (p *Project) MoveClip(from, to int) error {
	if from < 0 || from >= len(p.clips) || to < 0 || to >= len(p.clips) {
		return errors.New("no such clip")
	}
	if from == to {
		return nil
	}
	return p.do(func() { layerMove(p.clips, from, to); p.activeClip = to },
		func() { layerMove(p.clips, to, from) }, 0)
}

// SetPivot sets the pivot of every exported frame: 0 to the width, and 0 to the height.
func (p *Project) SetPivot(at image.Point) error {
	if at.X < 0 || at.X > p.size.X || at.Y < 0 || at.Y > p.size.Y {
		return errors.New("the pivot must be inside the canvas")
	}
	if old := p.pivot; old != at {
		return p.do(func() { p.pivot = at }, func() { p.pivot = old }, 0)
	}
	return nil
}
