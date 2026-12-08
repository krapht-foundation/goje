//go:build wasm

package browser

import (
	"slices"
	"strings"
	"syscall/js"
	"testing"
)

// fakeContext is an object with the few Web Audio calls that webAmbience makes. It writes each
// call to a log, so the test reads the schedule that the host would give a real context.
func fakeContext() (context js.Value, log func() []string) {
	fake := js.Global().Get("Function").New(`
		const log = [];
		let ids = 0;
		const param = id => ({
			cancelScheduledValues: t => log.push(id + " cancel " + t),
			setValueAtTime: (v, t) => log.push(id + " set " + v + " " + t),
			linearRampToValueAtTime: (v, t) => log.push(id + " ramp " + v + " " + t),
		});
		const context = {
			destination: { id: "destination" },
			createBufferSource() {
				const id = "source" + ids++;
				return {
					id,
					connect: to => log.push(id + " to " + to.id),
					start: t => log.push(id + " start " + t),
					stop: () => log.push(id + " stop"),
				};
			},
			createGain() {
				const id = "gain" + ids++;
				return {
					id,
					gain: param(id),
					connect: to => log.push(id + " to " + to.id),
					disconnect: () => log.push(id + " disconnect"),
				};
			},
		};
		return { context, log };
	`).Invoke()
	return fake.Get("context"), func() []string {
		entries := fake.Get("log")
		out := make([]string, entries.Length())
		for i := range out {
			out[i] = entries.Index(i).String()
		}
		return out
	}
}

// TestWebAmbienceCrossfades pins the Web Audio calls of a script that scripts/smoke-mixer.mjs
// mirrors: a new track starts at once and ramps in while the old one ramps out and is released
// when its ramp ends, the playing track only ramps, and no ducking node sits between the tracks
// and the destination. The log also shows that a request that arrives while a track is stopping
// crossfades from it, and that a gain change of 0 ms cuts a ramp in flight at its value.
func TestWebAmbienceCrossfades(t *testing.T) {
	context, log := fakeContext()
	buffer := js.Global().Get("Object").New()
	var a webAmbience
	a.play(context, buffer, 0, 0.5, 0, 0.25)
	a.play(context, buffer, 0, 0.75, 0.5, 0.25) // The playing track: gain only.
	a.play(context, buffer, 1, 1, 1, 0.5)       // A crossfade.
	a.settle(1.25)                              // The old track's fade out has not ended.
	a.setGain(0.5, 1.25, 0)
	a.settle(1.5) // It has.
	a.stop(2, 0.5)
	a.settle(2.25)
	a.play(context, buffer, 1, 1, 2.25, 0) // Not stopped yet: the stopping track is the old one.
	a.settle(3)

	want := []string{
		"gain1 cancel 0",
		"gain1 set 0 0",
		"gain1 ramp 0.5 0.25",
		"source0 to gain1",
		"gain1 to destination",
		"source0 start 0",
		"gain1 cancel 0.5",
		"gain1 set 0.5 0.5",
		"gain1 ramp 0.75 0.75",
		"gain1 cancel 1",
		"gain1 set 0.75 1",
		"gain1 ramp 0 1.5",
		"gain3 cancel 1",
		"gain3 set 0 1",
		"gain3 ramp 1 1.5",
		"source2 to gain3",
		"gain3 to destination",
		"source2 start 1",
		"gain3 cancel 1.25",
		"gain3 set 0.5 1.25",
		"source0 stop",
		"gain1 disconnect",
		"gain3 cancel 2",
		"gain3 set 0.5 2",
		"gain3 ramp 0 2.5",
		"gain3 cancel 2.25",
		"gain3 set 0 2.25",
		"gain5 cancel 2.25",
		"gain5 set 1 2.25",
		"source4 to gain5",
		"gain5 to destination",
		"source4 start 2.25",
		"source2 stop",
		"gain3 disconnect",
	}
	if got := log(); !slices.Equal(got, want) {
		t.Fatalf("schedule:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}
