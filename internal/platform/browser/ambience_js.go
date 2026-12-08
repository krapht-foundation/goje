//go:build wasm

package browser

import "syscall/js"

// webAmbience mirrors the ambience voice of audio.Mixer: a looping track whose replacement
// crossfades. The new track starts at once and ramps in while the current one ramps out and is
// released when its ramp ends, and a track still fading out when another replacement arrives is
// stopped at once. Both tracks connect to the destination, because no ducking rule touches the
// ambience. webTrack and its ramps are those of webMusic. scripts/smoke-mixer.mjs mirrors this
// graph; keep the two in step.
type webAmbience struct {
	current, old webTrack
	stopping     bool    // current is fading out to a stop
	stopAt       float64 // context time when that stop's fade ends
	oldAt        float64 // context time when old's fade ends
}

func (m *webAmbience) play(context, buffer js.Value, track int, gain, now, fade float64) {
	m.settle(now)
	switch {
	case m.current.source.IsUndefined():
	case m.current.track == track && !m.stopping:
		m.current.ramp(gain, now, fade)
		return
	default:
		m.old.end()
		m.old, m.oldAt = m.current, now+fade
		m.old.ramp(0, now, fade)
	}
	m.stopping = false
	m.current = newTrack(context, context.Get("destination"), buffer, track, gain, now, fade)
}

func (m *webAmbience) stop(now, fade float64) {
	m.settle(now)
	if m.current.source.IsUndefined() {
		return
	}
	m.current.ramp(0, now, fade)
	m.stopping, m.stopAt = true, now+fade
}

func (m *webAmbience) setGain(gain, now, fade float64) {
	m.settle(now)
	if !m.current.source.IsUndefined() && !m.stopping {
		m.current.ramp(gain, now, fade)
	}
}

// settle releases the tracks whose fade out has ended. Until then an ended track loops silently
// at gain zero.
func (m *webAmbience) settle(now float64) {
	if now >= m.oldAt {
		m.old.end()
	}
	if m.stopping && now >= m.stopAt {
		m.current.end()
		m.stopping = false
	}
}
