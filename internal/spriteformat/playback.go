package spriteformat

// Playback is the fixed-tick frame cursor shared by the game runtime and the
// editor preview. Its zero value is idle with no frame selected.
type Playback struct {
	frames  []Frame
	index   int
	elapsed int
	// entered is whether the last Step started a frame, and loops counts the times the
	// sequence has wrapped to its first frame since it was selected.
	entered bool
	loops   int
}

// Entered reports whether the last Step started a frame: it selected a new sequence, or its
// tick began the next frame, including the first again after a wrap.
func (p *Playback) Entered() bool { return p.entered }

// Loops is how many times the current sequence has played through since it was selected.
func (p *Playback) Loops() int { return p.loops }

// Playing reports whether frames is the current non-empty sequence. Sequences
// share immutable storage, so identity rather than contents decides.
func (p *Playback) Playing(frames []Frame) bool {
	return len(frames) != 0 && len(p.frames) == len(frames) && &p.frames[0] == &frames[0]
}

// Step selects frames for one tick. A new sequence starts on frame zero
// without consuming any of its duration; the current one consumes one tick and
// loops after its last frame. An empty sequence clears playback.
func (p *Playback) Step(frames []Frame) {
	if !p.Playing(frames) {
		*p = Playback{frames: frames, entered: len(frames) != 0}
		return
	}
	p.entered = false
	p.elapsed++
	if p.elapsed == frames[p.index].Ticks {
		p.elapsed = 0
		p.index++
		p.entered = true
		if p.index == len(frames) {
			p.index = 0
			p.loops++
		}
	}
}

// Frame returns the current frame and its index without advancing playback.
// It returns false when no sequence is selected.
func (p *Playback) Frame() (Frame, int, bool) {
	if len(p.frames) == 0 {
		return Frame{}, 0, false
	}
	return p.frames[p.index], p.index, true
}
