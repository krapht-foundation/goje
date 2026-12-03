package main

import (
	"bytes"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"runtime"
	"strconv"

	"github.com/krapht-foundation/goje/engine"
	"github.com/krapht-foundation/goje/engine/desync"
	"github.com/krapht-foundation/goje/engine/lockstep"
	"github.com/krapht-foundation/goje/engine/matchlog"
	"github.com/krapht-foundation/goje/examples/skirmish"
)

var _ engine.Describer = (*outpostSession)(nil)

// StateFields lists what StateHash covers, the simulation first. It skips the
// drag's coordinates while no drag is active, as the hash does. See
// specs/desync-m49.md.
func (s *outpostSession) StateFields(visit func(path string, value uint64)) {
	s.sim.StateFields(visit)
	visit("selection.len", uint64(len(s.selection)))
	for i, id := range s.selection {
		visit("selection["+strconv.Itoa(i)+"]", id)
	}
	for g, ids := range s.groups {
		p := "group[" + strconv.Itoa(g) + "]"
		visit(p+".len", uint64(len(ids)))
		for i, id := range ids {
			visit(p+"["+strconv.Itoa(i)+"]", id)
		}
	}
	c := &s.controls
	visit("mode", uint64(s.mode))
	visit("controls.cursorx", math.Float64bits(c.cursorX))
	visit("controls.cursory", math.Float64bits(c.cursorY))
	visit("controls.pointerx", math.Float64bits(c.lastPointer.X))
	visit("controls.pointery", math.Float64bits(c.lastPointer.Y))
	visit("controls.pad", uint64(c.prevPad))
	visit("controls.inside", uint64(boolByte(c.lastPointer.Inside)))
	visit("controls.padactive", uint64(boolByte(c.padActive)))
	visit("controls.touchui", uint64(boolByte(c.touchUI)))
	visit("controls.padgroup", uint64(c.padGroup)) // #nosec G115 -- padGroup is below outpostGroups.
	visit("zoom", uint64(s.zoomLevel))             // #nosec G115 -- the zoom level is a small index.
	visit("camera.x", math.Float64bits(s.camera.CenterX))
	visit("camera.y", math.Float64bits(s.camera.CenterY))
	visit("drag.active", uint64(boolByte(s.drag.active)))
	if s.drag.active {
		visit("drag.additive", uint64(boolByte(s.drag.additive)))
		visit("drag.startx", math.Float64bits(s.drag.startX))
		visit("drag.starty", math.Float64bits(s.drag.startY))
		visit("drag.currentx", math.Float64bits(s.drag.currentX))
		visit("drag.currenty", math.Float64bits(s.drag.currentY))
	}
}

// onlineStateFault lets a smoke build change the simulation's own state before a
// tick runs, to prove that a desync report locates the tick and the field. It is
// nil outside such builds. Both the live match and the re-simulation of a report
// call it, after the tick's commands and before the step, so the change is
// reproduced.
var onlineStateFault func(sim *skirmish.Sim)

// lowerOneUnitAt returns a state fault that takes one point of health from the
// first living unit that has more than one, before tick runs.
func lowerOneUnitAt(tick uint64) func(sim *skirmish.Sim) {
	return func(sim *skirmish.Sim) {
		if sim.Ticks()+1 != tick {
			return
		}
		for _, u := range sim.Units() {
			// Only a fault of a smoke or a test changes health from outside the simulation.
			if p, _ := sim.Unit(u.ID); p.Alive && p.HP > 1 {
				p.HP--
				return
			}
		}
	}
}

// reportReplay plays a log segment into a scratch session for a report. Unlike
// matchWatch it does not stop at a checkpoint that differs: the report records
// whether the hashes agree.
type reportReplay struct {
	matchWatch
	fault func(sim *skirmish.Sim)
}

func (r *reportReplay) before(s *outpostSession) (bool, error) {
	run, err := r.matchWatch.before(s)
	if run && r.fault != nil {
		r.fault(s.sim)
	}
	return run, err
}

func (*reportReplay) after(uint64) error { return nil }

// desyncReport builds the encoded report of a match that ended in d. It restores
// the last saved snapshot before the desync tick into a scratch simulation and
// applies the recorded payloads up to that tick, so the match pays nothing until
// it ends in a desync. A report whose window cannot be built is still returned,
// with Reproduced false and no names or window.
func (w *outpostWorld) desyncReport(o *onlineSync, d *lockstep.DesyncError) ([]byte, error) {
	if !o.keeping() {
		return nil, errors.New("the match history is incomplete")
	}
	if d.Tick == 0 || d.Tick > math.MaxInt32 || d.Player < 0 || d.Player > 3 {
		return nil, errors.New("the desync names an invalid tick or player")
	}
	tick := int(d.Tick) // #nosec G115 -- checked above.
	header := w.matchHeader(o.setup)
	r := desync.Report{
		Version:  1,
		Game:     header.Game,
		Content:  header.Content,
		Slot:     o.local,
		Platform: runtime.GOOS + "/" + runtime.GOARCH,
		Reason:   desync.Reason{Tick: tick, Local: d.Local, Remote: d.Remote, Player: d.Player},
	}
	for t := max(matchlog.Interval, tick-(desync.MaxCheckpoints-1)*matchlog.Interval); t <= tick; t += matchlog.Interval {
		// The recorder's hashes are the ones this player computed. The hash fault
		// of a smoke build alters only the hash that is sent, so the recorder's
		// hash is the state's own.
		if hash, ok := o.recorder.Checkpoint(t); ok {
			r.Checkpoints = append(r.Checkpoints, desync.Checkpoint{Tick: t, Hash: hash})
		}
	}
	saved := o.snapshotBefore(tick)
	// Compare with the recorder's hash, not d.Local, which the hash fault may have
	// changed: Reproduced says whether the state can be rebuilt, and a state
	// that is rebuilt exactly is reproduced whatever was sent.
	live, ok := o.recorder.Checkpoint(tick)
	if ok && tick-saved.tick <= matchlog.Interval {
		states, err := w.resimulate(o, saved, tick)
		if err != nil {
			return nil, err
		}
		if last := states[len(states)-1]; last.Tick == tick && last.Hash == live {
			r.Reproduced = true
			if r.Names, r.Window, err = desync.NewWindow(states); err != nil {
				return nil, fmt.Errorf("build the window: %w", err)
			}
		}
	}
	var out bytes.Buffer
	if err := desync.EncodeReport(&out, r); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// resimulate restores saved into a scratch session, or starts from the level
// when saved is empty, and plays the recorded ticks after it up to to. It returns
// the sim's hash, the live match's hash function, and the dump after each tick.
func (w *outpostWorld) resimulate(
	o *onlineSync,
	saved recoverySnapshot,
	to int,
) (states []desync.TickState, err error) {
	data, ok := o.recorder.Segment(saved.tick, to)
	if !ok {
		return nil, errors.New("could not read the match history")
	}
	log, err := matchlog.Decode(data)
	if err != nil {
		return nil, fmt.Errorf("read the match history: %w", err)
	}
	play := &reportReplay{
		reader: log.Reader(), cmds: newMatchCommands(), ticks: log.Ticks(), base: saved.tick,
		fault: o.stateFault,
	}
	var session *outpostSession
	match, err := engine.Start(func() engine.Scene {
		session = w.onlineSession(o.setup, o.local)
		session.sync = play
		return session
	})
	if err != nil {
		return nil, fmt.Errorf("start the re-simulation: %w", err)
	}
	defer func() {
		if stopErr := match.Stop(); err == nil && stopErr != nil {
			err = fmt.Errorf("stop the re-simulation: %w", stopErr)
		}
	}()
	if saved.data != nil {
		if err := session.sim.Restore(saved.data); err != nil {
			return nil, fmt.Errorf("restore the saved checkpoint: %w", err)
		}
	}
	return desync.Window(saved.tick+1, to, func(tick int) (uint64, desync.Dump, error) {
		if err := match.Step(engine.Input{}); err != nil {
			return 0, desync.Dump{}, err
		}
		if session.sim.Ticks() != uint64(tick) { // #nosec G115 -- tick is positive.
			return 0, desync.Dump{}, errors.New("the history ended early")
		}
		dump, _, err := desync.Capture(session)
		return session.sim.Trace(), dump, err
	})
}

// buildReport keeps the report of a match that ended in a desync for the end
// screen, or the line that says why there is none. It must run before the match
// is stopped, which discards the recorder.
func (a *outpostApp) buildReport(err error) {
	d, ok := errors.AsType[*lockstep.DesyncError](err)
	if !ok || a.osync == nil {
		return
	}
	a.reportSlot = a.osync.local
	data, err := a.world.desyncReport(a.osync, d)
	if err != nil {
		slog.Error("Desync report failed", slog.String("reason", err.Error()))
		a.reportLine = clipLine("No report: " + err.Error())
		return
	}
	a.report = data
}

// saveReport writes or downloads the report and says where it went.
func (a *outpostApp) saveReport() {
	where, err := storeReport(a.reportSlot, a.report)
	if err != nil {
		slog.Error("Desync report not saved", slog.String("reason", err.Error()))
		a.reportLine = clipLine("Not saved: " + err.Error())
		return
	}
	slog.Info("Desync report saved", slog.String("where", where))
	a.reportLine = clipLine("Saved " + where)
}
