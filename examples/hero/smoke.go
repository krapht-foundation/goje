//go:build goje_hero_smoke || goje_hero_reload_smoke

package main

import (
	"image"
	"math"

	"github.com/krapht-foundation/goje/engine"
	"github.com/krapht-foundation/goje/examples/hero/arena"
	"github.com/krapht-foundation/goje/examples/hero/control"
)

// What the native and the browser smoke builds share: the autopilot's input, and a record of
// the sound requests the scene makes.

// stickOrigin is where the autopilot's finger lands on the steering half of the screen.
var stickOrigin = image.Pt(100, 135)

// autopilotInput steers with a touch stick, whose direction is analog, and swings with Space.
// The finger lands on the first tick and moves from then on, so it must stay down: the
// caller passes whether it already is.
func autopilotInput(g *arena.Arena, down bool) engine.Input {
	cmd := g.Autopilot()
	var in engine.Input
	if cmd.Attack {
		in.Pressed = engine.KeySpace
	}
	pos := stickOrigin
	if down {
		// The inverse of control's ground mapping, scaled to a full deflection.
		gx, gy := cmd.Move.X.Float64(), cmd.Move.Y.Float64()
		sx, sy := (gx-gy)/2, (gx+gy)/4
		if n := math.Hypot(sx, sy); n > 0 {
			pos = pos.Add(
				image.Pt(
					int(math.Round(sx/n*control.StickRadius)),
					int(math.Round(sy/n*control.StickRadius)),
				),
			)
		}
	}
	in.Touches[0] = engine.Touch{ID: 2, X: float64(pos.X), Y: float64(pos.Y), Active: true}
	return in
}

// heard records the cues the scene requested and forwards them to the host's output.
type heard struct {
	next engine.SoundOutput
	cues uint32
}

func (h *heard) Play(cue int, gain, pan float32) {
	h.cues |= 1 << cue
	if h.next != nil {
		h.next.Play(cue, gain, pan)
	}
}

func (h *heard) Clear() {
	if h.next != nil {
		h.next.Clear()
	}
}

// missing names the first of cues that was never requested, or returns "".
func (h *heard) missing(cues ...int) string {
	for _, cue := range cues {
		if h.cues&(1<<cue) == 0 {
			return cueNames[cue]
		}
	}
	return ""
}

// forSmoke starts the world a smoke plays from the defaults, in the game and with no store, so that
// a smoke neither reads the settings of the person who runs it nor leaves its own behind.
func (w *world) forSmoke() error {
	binds, err := control.NewBindings(nil)
	if err != nil {
		return err
	}
	w.title, w.store, w.lang, w.binds = false, nil, w.text.Default(), binds
	w.updateMeta()
	return nil
}

// audioRequest is one cue request of the audio script.
type audioRequest struct {
	cue       int
	gain, pan float32
}

// audioSegments is the script of the browser's audio smoke: each of Hero's cues alone through the
// request the game makes, which is full gain and no pan; three cues at one tick, as a swing that
// hits and hurts does, which sum in the mixer and may clip; and one cue at half gain, panned hard
// left, so that both channels and the pan law are compared. Segments are far enough apart in time
// to be told apart by their silence.
var audioSegments = [][]audioRequest{
	{{cueSwing, 1, 0}},
	{{cueDash, 1, 0}},
	{{cueHit, 1, 0}},
	{{cueDefeated, 1, 0}},
	{{cueHurt, 1, 0}},
	{{cueWave, 1, 0}},
	{{cueWin, 1, 0}},
	{{cueLose, 1, 0}},
	{{cueSwing, 1, 0}, {cueHit, 1, 0}, {cueHurt, 1, 0}},
	{{cueWin, 0.5, -1}},
}
