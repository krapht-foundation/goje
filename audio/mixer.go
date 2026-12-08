package audio

import (
	"encoding/binary"
	"math"
)

// MaxVoices is the number of sound clips a Mixer plays at once. The music
// voice is separate and does not count.
const MaxVoices = 16

// MaxFadeMS bounds a music fade. Longer fades are clamped.
const MaxFadeMS = 10_000

// Mixer is a fixed pool of sound voices, one looping music voice, and one looping
// ambience voice that crossfades its replacements. It mixes clips into interleaved stereo frames at
// SampleRate. Desktop hosts own
// one inside the device callback; see specs/audio-mixer-m15.md. A Mixer is
// not safe for concurrent use, and its zero value is ready. It allocates
// nothing.
type Mixer struct {
	// voices[:playing] are in start order, so voices[0] is the oldest.
	voices  [MaxVoices]voice
	playing int
	music   music
	duck    duck
	// ambience is the second looping voice: a track in cur and, while a replacement crossfades,
	// the track fading out in old. Ducking does not touch it.
	ambience struct{ cur, old music }
}

type voice struct {
	pcm         []byte // the samples not yet mixed
	left, right float32
	ducks       bool // see StartDucking
}

// duck is the ducking gain d = 1 - depth, kept as a depth so that its zero
// value is no ducking. span is 1 - amount, the depth of a full dip, and up and
// down are the depth steps per frame while attacking and releasing.
type duck struct {
	depth, span, up, down float32
}

// music is the looping voice. Its gain moves linearly to target over ramp
// frames. When a ramp to zero ends, a pending track replaces the current one
// and fades in, or a stopping track ends.
type music struct {
	pcm          []byte // the whole track; nil when silent
	pos          int    // byte offset of the next sample
	gain, target float32
	ramp         int
	next         []byte
	nextGain     float32
	nextFade     int
	stopping     bool
}

// Start plays clip from its first sample with a gain from 0 to 1 and a pan
// from -1 (left) to 1 (right). Other values are clamped and NaN is treated as
// 0. When every voice is playing, the oldest one stops to make room. A zero
// Clip is ignored.
func (m *Mixer) Start(clip Clip, gain, pan float32) { m.start(clip, gain, pan, false) }

// StartDucking is Start for a voice that ducks the music while it plays; see
// SetDucking.
func (m *Mixer) StartDucking(clip Clip, gain, pan float32) { m.start(clip, gain, pan, true) }

// SetDucking sets the ducking rule: the music is multiplied by amount, from 0
// to 1 with NaN as 1, while a voice from StartDucking plays. The ducking gain
// takes attackMS to fall to amount and releaseMS to return to 1, each clamped
// to [0, MaxFadeMS]. The rule starts at an amount of 1, which does nothing; see
// specs/audio-ducking-m46.md.
func (m *Mixer) SetDucking(amount float32, attackMS, releaseMS int) {
	if math.IsNaN(float64(amount)) {
		amount = 1
	}
	span := 1 - clampUnit(amount, 0)
	m.duck.span = span
	m.duck.up = span / max(1, float32(fadeFrames(attackMS)))
	m.duck.down = span / max(1, float32(fadeFrames(releaseMS)))
}

func (m *Mixer) start(clip Clip, gain, pan float32, ducks bool) {
	if len(clip.pcm) == 0 {
		return
	}
	if m.playing == MaxVoices {
		copy(m.voices[:], m.voices[1:])
		m.playing--
	}
	// The Web Audio StereoPannerNode applies this equal-power law to a mono
	// input, so both hosts pan alike: center is cos(π/4) ≈ 0.707 per side.
	angle := float64(clampUnit(pan, -1)+1) * math.Pi / 4
	g := float64(clampUnit(gain, 0))
	m.voices[m.playing] = voice{
		pcm:   clip.pcm,
		left:  float32(g * math.Cos(angle)),
		right: float32(g * math.Sin(angle)),
		ducks: ducks,
	}
	m.playing++
}

// Render overwrites dst with the next len(dst)/2 interleaved stereo frames,
// left first, and advances every voice. A sound voice ends after its last
// sample; the music voice loops. The mixed sum is clamped to [-1, 1]. An odd
// final element is set to 0.
func (m *Mixer) Render(dst []float32) {
	clear(dst)
	frames := len(dst) / 2
	kept, ducked := 0, 0
	for _, v := range m.voices[:m.playing] {
		n := min(frames, len(v.pcm)/2)
		if v.ducks {
			ducked = max(ducked, n)
		}
		for i := range n {
			//nolint:gosec // G115: Reinterpret the signed PCM bit pattern.
			s := float32(int16(binary.LittleEndian.Uint16(v.pcm[2*i:]))) / 32768
			dst[2*i] += s * v.left
			dst[2*i+1] += s * v.right
		}
		if v.pcm = v.pcm[2*n:]; len(v.pcm) > 0 {
			m.voices[kept] = v
			kept++
		}
	}
	clear(m.voices[kept:m.playing]) // Drop clip references of ended voices.
	m.playing = kept
	m.music.render(dst[:2*frames], &m.duck, ducked)
	m.ambience.cur.renderAmbience(dst[:2*frames])
	m.ambience.old.renderAmbience(dst[:2*frames])
	for i, s := range dst {
		dst[i] = max(-1, min(1, s))
	}
}

// Reset stops every sound voice. The music and ambience voices keep playing; StopMusic and
// StopAmbience stop them.
func (m *Mixer) Reset() {
	clear(m.voices[:m.playing])
	m.playing = 0
}

// PlayMusic loops clip, centered, at a gain from 0 to 1, clamped like Start's.
// fadeMS is clamped to [0, MaxFadeMS]. With no track playing, clip starts at
// once and fades in from 0. When clip is the playing track and it is not
// stopping, only its gain moves. Otherwise the current track fades out, then
// clip starts from its first sample and fades in. A zero Clip is ignored.
func (m *Mixer) PlayMusic(clip Clip, gain float32, fadeMS int) {
	if len(clip.pcm) == 0 {
		return
	}
	g, f := clampUnit(gain, 0), fadeFrames(fadeMS)
	mu := &m.music
	switch {
	case mu.pcm == nil:
		*mu = music{pcm: clip.pcm}
		mu.rampTo(g, f)
	case sameTrack(mu.pcm, clip.pcm) && !mu.stopping:
		mu.next = nil
		mu.rampTo(g, f)
	default:
		mu.next, mu.nextGain, mu.nextFade, mu.stopping = clip.pcm, g, f, false
		mu.rampTo(0, f)
	}
}

// StopMusic fades the music out over fadeMS and then stops it, dropping a
// track that was waiting to replace it.
func (m *Mixer) StopMusic(fadeMS int) {
	mu := &m.music
	if mu.pcm == nil {
		return
	}
	mu.next, mu.stopping = nil, true
	mu.rampTo(0, fadeFrames(fadeMS))
}

// SetMusicGain moves the music's gain linearly to gain over fadeMS. During a
// replacement it sets the gain the next track fades in to. It does nothing
// while the music is silent or stopping.
func (m *Mixer) SetMusicGain(gain float32, fadeMS int) {
	mu := &m.music
	switch g := clampUnit(gain, 0); {
	case mu.pcm == nil || mu.stopping:
	case mu.next != nil:
		mu.nextGain = g
	default:
		mu.rampTo(g, fadeFrames(fadeMS))
	}
}

// PlayAmbience loops clip, centered, at a gain from 0 to 1, on the ambience voice, which plays
// beside the music voice and is not ducked. fadeMS is clamped to [0, MaxFadeMS]. With nothing
// playing, clip starts at once and fades in from 0. When clip is the playing track and it is not
// stopping, only its gain moves. Otherwise the playing track fades out while clip starts from
// its first sample and fades in over the same time: a crossfade, so day can give way to night
// without a gap. A track still fading out from an earlier replacement stops at once. A zero Clip
// is ignored.
func (m *Mixer) PlayAmbience(clip Clip, gain float32, fadeMS int) {
	if len(clip.pcm) == 0 {
		return
	}
	g, f := clampUnit(gain, 0), fadeFrames(fadeMS)
	a := &m.ambience
	switch {
	case a.cur.pcm == nil:
	case sameTrack(a.cur.pcm, clip.pcm) && !a.cur.stopping:
		a.cur.rampTo(g, f)
		return
	default:
		a.old = a.cur
		a.old.stopping = true
		a.old.rampTo(0, f)
	}
	a.cur = music{pcm: clip.pcm}
	a.cur.rampTo(g, f)
}

// StopAmbience fades the ambience out over fadeMS and then stops it. A track that is already
// fading out after a crossfade keeps fading.
func (m *Mixer) StopAmbience(fadeMS int) {
	if cur := &m.ambience.cur; cur.pcm != nil {
		cur.stopping = true
		cur.rampTo(0, fadeFrames(fadeMS))
	}
}

// SetAmbienceGain moves the gain of the playing ambience track linearly to gain over fadeMS. It
// does nothing while the ambience is silent or stopping.
func (m *Mixer) SetAmbienceGain(gain float32, fadeMS int) {
	if cur := &m.ambience.cur; cur.pcm != nil && !cur.stopping {
		cur.rampTo(clampUnit(gain, 0), fadeFrames(fadeMS))
	}
}

// renderAmbience adds an ambience track, which no ducking rule touches.
func (mu *music) renderAmbience(dst []float32) {
	if mu.pcm != nil {
		var none duck
		mu.render(dst, &none, 0)
	}
}

// render adds the looping track, the same on both channels, and advances its
// gain one frame at a time. The first ducked frames are ducked; the ducking
// gain steps every frame, whether or not a track plays.
func (mu *music) render(dst []float32, dk *duck, ducked int) {
	for i := 0; i+1 < len(dst); i += 2 {
		d := dk.step(i/2 < ducked)
		if mu.pcm == nil {
			continue
		}
		//nolint:gosec // G115: Reinterpret the signed PCM bit pattern.
		s := float32(int16(binary.LittleEndian.Uint16(mu.pcm[mu.pos:]))) / 32768 * mu.gain * d
		dst[i] += s
		dst[i+1] += s
		if mu.pos += 2; mu.pos == len(mu.pcm) {
			mu.pos = 0
		}
		if mu.ramp > 0 {
			mu.gain += (mu.target - mu.gain) / float32(mu.ramp)
			mu.ramp--
			if mu.ramp == 0 {
				mu.settle()
			}
		}
	}
}

// step moves the ducking gain one frame toward its target and returns it.
func (dk *duck) step(ducked bool) float32 {
	if dk.depth == 0 && (!ducked || dk.span == 0) {
		return 1
	}
	target := float32(0)
	if ducked {
		target = dk.span
	}
	if dk.depth < target {
		dk.depth = min(dk.depth+dk.up, target)
	} else {
		dk.depth = max(dk.depth-dk.down, target)
	}
	return 1 - dk.depth
}

func (mu *music) rampTo(target float32, frames int) {
	mu.target, mu.ramp = target, frames
	if frames == 0 {
		mu.settle()
	}
}

// settle ends a ramp exactly on its target and applies a pending replacement
// or stop once the gain is zero.
func (mu *music) settle() {
	mu.gain = mu.target
	switch {
	case mu.target != 0:
	case mu.next != nil:
		next, gain, fade := mu.next, mu.nextGain, mu.nextFade
		*mu = music{pcm: next}
		mu.rampTo(gain, fade)
	case mu.stopping:
		*mu = music{}
	}
}

func fadeFrames(ms int) int { return max(0, min(ms, MaxFadeMS)) * (SampleRate / 1000) }

func sameTrack(a, b []byte) bool { return len(a) == len(b) && &a[0] == &b[0] }

// clampUnit limits v to [low, 1] and maps NaN to 0.
func clampUnit(v, low float32) float32 {
	if math.IsNaN(float64(v)) {
		return 0
	}
	return max(low, min(1, v))
}
