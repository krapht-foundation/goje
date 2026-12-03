package main

import (
	"reflect"
	"testing"

	"github.com/krapht-foundation/goje/engine"
)

const crowdBound = 3000 // The navbench bound for a two-way crowd.

func newTestCrowd(t *testing.T) *crowdSim {
	t.Helper()
	sim, err := newCrowdSim()
	if err != nil {
		t.Fatal(err)
	}
	return sim
}

func crowdTick(t *testing.T, sim *crowdSim, pressed engine.Keys) {
	t.Helper()
	if err := sim.step(engine.Input{Pressed: pressed}); err != nil {
		t.Fatal(err)
	}
}

// crowdRun steps until the condition holds, failing after the bound.
func crowdRun(t *testing.T, sim *crowdSim, until func() bool) {
	t.Helper()
	for start := sim.door.Tick(); !until(); {
		if sim.door.Tick()-start > crowdBound {
			t.Fatalf("condition not reached; %d of %d crossed", sim.door.Arrived(), 2*crowdEach)
		}
		crowdTick(t, sim, 0)
	}
}

func TestTheCrowdCrossesTheDoor(t *testing.T) {
	sim := newTestCrowd(t)
	crowdRun(t, sim, func() bool { return sim.door.Arrived() == 2*crowdEach })
}

func TestTheClosedDoorStopsTheCrowdAndReopeningLetsItFinish(t *testing.T) {
	sim := newTestCrowd(t)
	for range 100 {
		crowdTick(t, sim, 0)
	}
	crowdTick(t, sim, engine.KeySpace)
	if sim.door.DoorOpen() {
		t.Fatal("the door stayed open with nobody in it")
	}
	// The open crowd starts to cross at about tick 250 and is done by about tick 900.
	for range 600 {
		crowdTick(t, sim, 0)
	}
	if got := sim.door.Arrived(); got != 0 {
		t.Fatalf("%d agents crossed a closed door", got)
	}
	crowdTick(t, sim, engine.KeySpace)
	crowdRun(t, sim, func() bool { return sim.door.Arrived() == 2*crowdEach })
}

func TestACloseWaitsForAnAgentInTheDoor(t *testing.T) {
	sim := newTestCrowd(t)
	for range 500 {
		crowdTick(t, sim, 0)
	}
	crowdTick(t, sim, engine.KeySpace)
	if !sim.door.DoorOpen() {
		t.Fatal("the door closed on agents in it")
	}
	crowdRun(t, sim, func() bool { return !sim.door.DoorOpen() })
}

func TestRestartRestoresTheCrowd(t *testing.T) {
	scene := newCrowdScene()
	if err := scene.Enter(); err != nil {
		t.Fatal(err)
	}
	first := scene.(*crowdScene).sim.door.Hash()
	for range 100 {
		if _, err := scene.Update(engine.Tick{}); err != nil {
			t.Fatal(err)
		}
	}
	tr, err := scene.Update(engine.Tick{Input: engine.Input{Pressed: engine.KeyR}})
	if err != nil || !reflect.DeepEqual(tr, engine.Restart()) {
		t.Fatalf("R gave %v, %v; want a restart", tr, err)
	}
	// The runtime enters a fresh scene on a restart.
	again := newCrowdScene()
	if err := again.Enter(); err != nil {
		t.Fatal(err)
	}
	if got := again.(*crowdScene).sim.door.Hash(); got != first {
		t.Fatalf("restart hash %x, want %x", got, first)
	}
}

func TestTheCrowdRunsTheSameTwice(t *testing.T) {
	a, b := newTestCrowd(t), newTestCrowd(t)
	for range 200 {
		crowdTick(t, a, 0)
		crowdTick(t, b, 0)
	}
	if a.door.Hash() != b.door.Hash() {
		t.Fatal("two runs of the same inputs differ")
	}
}

func TestTheCrowdNeedsSteering(t *testing.T) {
	sim := newTestCrowd(t)
	crowdTick(t, sim, engine.KeyS)
	for range 1500 {
		crowdTick(t, sim, 0)
	}
	if got := sim.door.Arrived(); got > crowdEach {
		t.Fatalf("%d of %d crossed without steering", got, 2*crowdEach)
	}
}
