package skirmish

import (
	"testing"

	"github.com/krapht-foundation/goje/engine"
	"github.com/krapht-foundation/goje/engine/desync"
)

// described gives a Sim the Hasher and Describer interfaces that CheckDescriber
// wants. The Sim's hash is its trace.
type described struct {
	engine.Scene
	s *Sim
}

func (d described) StateHash() uint64 { return d.s.Trace() }

func (d described) StateFields(visit func(string, uint64)) { d.s.StateFields(visit) }

func TestStateFieldsAgreeWithTheTrace(t *testing.T) {
	for _, h := range []orderHistory{
		newOrderHistory(1),
		func() orderHistory { h := newOrderHistory(2); h.radius = 3; return h }(),
		func() orderHistory { h := newOrderHistory(3); h.radius, h.versus, h.tactics = 3, true, true; return h }(),
	} {
		s := h.build(t)
		desync.CheckDescriber(t, 900, func(tick int) engine.Scene {
			h.run(t, s, tick-1, tick)
			return described{s: s}
		})
	}
}

func TestStateFieldsListTheTraceLast(t *testing.T) {
	s := newOrderHistory(1).build(t)
	step(t, s, 3)
	var paths []string
	var trace uint64
	s.StateFields(func(path string, value uint64) { paths, trace = append(paths, path), value })
	if got := paths[len(paths)-1]; got != "trace" || trace != s.Trace() {
		t.Fatalf("last field = %q with value %d, want the trace %d", got, trace, s.Trace())
	}
}
