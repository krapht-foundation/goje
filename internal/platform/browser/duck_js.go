//go:build wasm

package browser

import (
	"math"
	"syscall/js"
)

// webDuck mirrors the ducking gain of audio.Mixer with a gain node between the
// music tracks and the destination; see specs/audio-ducking-m46.md. A marked
// sound ramps the node down to the rule's amount and schedules the release
// for the sound's end. The browser does not see a voice that the 16-voice ring
// stops early, so it keeps the dip until the scheduled end, unlike the Go
// mixer. scripts/smoke-mixer.mjs mirrors this graph; keep the two in step.
type webDuck struct {
	node    js.Value // undefined without music
	amount  float64  // the rule's gain; 1 does nothing
	attack  float64  // seconds to fall from 1 to amount
	release float64  // seconds to rise from amount to 1
	end     float64  // context time when the latest marked sound ends
	fall    ramp     // the scheduled fall
	rise    ramp     // the scheduled release; unscheduled while it starts at +Inf
}

// ramp is a linear gain ramp over context times.
type ramp struct{ from, to, start, stop float64 }

func (r ramp) at(t float64) float64 {
	switch {
	case t <= r.start:
		return r.from
	case t >= r.stop:
		return r.to
	}
	return r.from + (r.to-r.from)*(t-r.start)/(r.stop-r.start)
}

// newWebDuck creates the node, a gain of 1 until a rule asks for more.
func newWebDuck(context js.Value) webDuck {
	node := context.Call("createGain")
	node.Call("connect", context.Get("destination"))
	return webDuck{
		node: node, amount: 1,
		fall: ramp{from: 1, to: 1}, rise: ramp{from: 1, to: 1, start: math.Inf(1), stop: math.Inf(1)},
	}
}

func (d *webDuck) set(amount, attack, release float64) {
	d.amount, d.attack, d.release = amount, attack, release
}

func (d *webDuck) value(t float64) float64 {
	if t >= d.rise.start {
		return d.rise.at(t)
	}
	return d.fall.at(t)
}

// duck starts or extends a dip for a marked sound of the given length that
// starts at time t. A fall that has not finished when the sound ends releases
// from where it is, over a proportionally shorter time, as the Go mixer does.
func (d *webDuck) duck(t, length float64) {
	if d.node.IsUndefined() || d.amount == 1 {
		return
	}
	end := max(d.end, t+length)
	current := d.value(t)
	if current == d.amount && end == d.end {
		return // Already ducked, and the scheduled release stays valid.
	}
	d.end = end
	d.fall = ramp{current, d.amount, t, t + max(0, d.attack*(current-d.amount)/(1-d.amount))}
	held := d.fall.at(end)
	if d.fall.stop > end {
		d.fall = ramp{current, held, t, end} // The release takes over at the end.
	}
	d.schedule(t, d.fall)
	d.rise = ramp{held, 1, end, end + d.release*(1-held)/(1-d.amount)}
	d.append(d.rise)
}

// free releases the dip from time now, as when the sources stop.
func (d *webDuck) free(now float64) {
	if d.node.IsUndefined() || d.amount == 1 {
		return
	}
	current := d.value(now)
	d.end = now
	d.fall = ramp{current, current, now, now}
	d.rise = ramp{current, 1, now, now + d.release*(1-current)/(1-d.amount)}
	d.schedule(now, d.fall)
	d.append(d.rise)
}

// schedule cancels the automation from time t on and plays r.
func (d *webDuck) schedule(t float64, r ramp) {
	gain := d.node.Get("gain")
	gain.Call("cancelScheduledValues", t)
	gain.Call("setValueAtTime", r.from, t)
	d.ramp(gain, r)
}

// append plays r after the automation already scheduled.
func (d *webDuck) append(r ramp) {
	gain := d.node.Get("gain")
	gain.Call("setValueAtTime", r.from, r.start)
	d.ramp(gain, r)
}

func (d *webDuck) ramp(gain js.Value, r ramp) {
	if r.stop > r.start {
		gain.Call("linearRampToValueAtTime", r.to, r.stop)
	} else if r.to != r.from {
		gain.Call("setValueAtTime", r.to, r.start)
	}
}
