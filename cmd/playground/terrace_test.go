package main

import (
	"image/color"
	"math"
	"testing"

	"github.com/krapht-foundation/goje/engine"
	"github.com/krapht-foundation/goje/engine/collide"
	"github.com/krapht-foundation/goje/engine/fixed"
)

func terraceTick(t *testing.T, sim *terraceSim, in engine.Input) {
	t.Helper()
	if err := sim.step(in); err != nil {
		t.Fatal(err)
	}
}

func newTestTerrace(t *testing.T) *terraceSim {
	t.Helper()
	board, err := loadTerrace(authoredFiles)
	if err != nil {
		t.Fatal(err)
	}
	sim, err := newTerraceSim(board)
	if err != nil {
		t.Fatal(err)
	}
	return sim
}

// walkRoute walks the scout along the route and reports the largest rise in one tick.
func walkRoute(t *testing.T, sim *terraceSim, route [][2]float64) (largestRise float64) {
	t.Helper()
	for _, p := range route {
		for range 600 {
			x, y, z := sim.scout()
			keys, arrived := terraceToward(x, y, p[0], p[1])
			if arrived {
				break
			}
			terraceTick(t, sim, engine.Input{Held: keys})
			_, _, after := sim.scout()
			largestRise = max(largestRise, after-z)
		}
		if x, y, _ := sim.scout(); !func() bool { _, a := terraceToward(x, y, p[0], p[1]); return a }() {
			t.Fatalf("the scout never reached %v: at (%.2f, %.2f)", p, x, y)
		}
	}
	return largestRise
}

func TestTheScoutClimbsTheRampAndIsPulledBack(t *testing.T) {
	t.Parallel()

	sim := newTestTerrace(t)
	walkRoute(t, sim, terraceRampRoute[:])
	if x, _, z := sim.scout(); z != 24 || x < 5.2 {
		t.Fatalf("after the ramp the scout is at x=%.2f, z=%.2f; want the landing at z=24", x, z)
	}
	if b, _ := sim.space.Body(terraceScoutID); !b.Supported {
		t.Error("the scout is not supported on the landing")
	}

	// Halfway up the ramp, an unheld scout is pulled back down by the slope.
	sim = newTestTerrace(t)
	walkRoute(t, sim, [][2]float64{{1, 1}, {4, 1}})
	x0, _, z0 := sim.scout()
	for range 30 {
		terraceTick(t, sim, engine.Input{})
	}
	if x, _, z := sim.scout(); x >= x0 || z >= z0 {
		t.Errorf("the ramp did not pull the scout back: x %.2f to %.2f, z %.2f to %.2f", x0, x, z0, z)
	}
}

func TestTheScoutWalksUpTheStairOneStepAtATime(t *testing.T) {
	t.Parallel()

	sim := newTestTerrace(t)
	rise := walkRoute(t, sim, terraceStairRoute[:])
	if _, _, z := sim.scout(); z != 24 {
		t.Fatalf("after the stair the scout is at z=%.2f, want 24", z)
	}
	if rise > terraceStepHeight {
		t.Errorf("the scout rose %.2f pixels in one tick, more than a step", rise)
	}
}

func TestTheScoutJumpsUpThroughTheLedgeAndDropsThroughIt(t *testing.T) {
	t.Parallel()

	sim := newTestTerrace(t)
	walkRoute(t, sim, terraceLedgeRoute[:])
	if _, _, z := sim.scout(); z != 0 {
		t.Fatalf("the ledge held the scout up beneath it: z=%.2f", z)
	}
	terraceTick(t, sim, engine.Input{Pressed: engine.KeySpace})
	for range 120 {
		terraceTick(t, sim, engine.Input{})
	}
	if b, _ := sim.space.Body(terraceScoutID); b.Z.Float64() != 40 || !b.Supported {
		t.Fatalf("the scout did not land on the ledge: z=%.2f supported=%t", b.Z.Float64(), b.Supported)
	}
	x, y, _ := sim.scout()
	terraceTick(t, sim, engine.Input{Pressed: engine.KeySpace, Held: engine.KeyArrowDown})
	for range 60 {
		terraceTick(t, sim, engine.Input{})
	}
	if x2, y2, z := sim.scout(); z != 0 || math.Abs(x2-x) > 0.1 || math.Abs(y2-y) > 0.1 {
		t.Errorf("the scout did not drop straight through the ledge: (%.2f, %.2f, %.2f)", x2, y2, z)
	}
}

// boardLift walks to the lift's edge, jumps, and steers over it, and lands on it, all in the
// lift's first wait.
func boardLift(t *testing.T, sim *terraceSim) {
	t.Helper()
	walkRoute(t, sim, terraceLiftRoute[:])
	if tick := sim.space.Tick(); tick >= terraceLiftWait-40 {
		t.Fatalf("the scout reached the lift at tick %d, too late to jump before it rises", tick)
	}
	terraceTick(t, sim, engine.Input{Pressed: engine.KeySpace})
	for range 3 {
		terraceTick(t, sim, engine.Input{})
	}
	for _, y, _ := sim.scout(); y > 1.6; _, y, _ = sim.scout() {
		terraceTick(t, sim, engine.Input{Held: terraceKeys(0, -1)})
	}
	for _, _, z := sim.scout(); z != terraceLiftHeight && sim.space.Tick() < terraceLiftWait; _, _, z = sim.scout() {
		terraceTick(t, sim, engine.Input{})
	}
	for range 5 { // The contact settles the scout onto the lift's top.
		terraceTick(t, sim, engine.Input{})
	}
}

func TestTheLiftCarriesTheScout(t *testing.T) {
	t.Parallel()

	sim := newTestTerrace(t)
	boardLift(t, sim)
	lx, ly, lz := sim.lift()
	sx, sy, sz := sim.scout()
	if lz != 0 || sz != terraceLiftHeight {
		t.Fatalf("the scout is not on the resting lift: lift z=%.2f, scout z=%.2f", lz, sz)
	}
	// Ride the lift up and watch the scout stay on it at the same place on its top.
	for sim.space.Tick() < terraceLiftWait+terraceLiftTravel+2 {
		terraceTick(t, sim, engine.Input{})
		x, y, z := sim.scout()
		px, py, pz := sim.lift()
		if x-px != sx-lx || y-py != sy-ly || z != pz+terraceLiftHeight {
			t.Fatalf("tick %d: the scout is at (%.3f, %.3f, %.3f) on a lift at (%.3f, %.3f, %.3f)",
				sim.space.Tick(), x, y, z, px, py, pz)
		}
	}
	if _, _, z := sim.scout(); z != 24+terraceLiftHeight {
		t.Errorf("the lift carried the scout to z=%.2f, want %d", z, 24+terraceLiftHeight)
	}
}

func TestTheTerraceRunsTheSameTwice(t *testing.T) {
	t.Parallel()

	var hashes [2]uint64
	for i := range hashes {
		sim := newTestTerrace(t)
		boardLift(t, sim)
		hashes[i] = sim.space.Hash()
	}
	if hashes[0] != hashes[1] {
		t.Errorf("the same inputs gave hashes %d and %d", hashes[0], hashes[1])
	}
}

func TestTerraceRestartRestoresTheSpawn(t *testing.T) {
	t.Parallel()

	var scene *terraceScene
	runtime, err := engine.Start(func() engine.Scene {
		scene = newTerraceScene().(*terraceScene)
		return scene
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := runtime.Stop(); err != nil {
			t.Error(err)
		}
	})
	spawn := scene.sim.space.Hash()
	for range 20 {
		if err := runtime.Step(engine.Input{Held: terraceKeys(1, 0)}); err != nil {
			t.Fatal(err)
		}
	}
	moved, previous := scene.sim.space.Hash(), scene
	if moved == spawn {
		t.Fatal("the scout did not move")
	}
	if err := runtime.Step(engine.Input{Pressed: engine.KeyR, Held: terraceKeys(1, 0)}); err != nil {
		t.Fatal(err)
	}
	if scene == previous || scene.sim.space.Hash() != spawn {
		t.Error("restart did not restore the spawn")
	}
	if previous.sim.space.Hash() != moved {
		t.Error("the restart tick moved the previous scene")
	}
}

// terraceConstants is the ground that the terrace was built from before it read
// levels/terrace.json.
func terraceConstants() []collide.Surface {
	return []collide.Surface{
		{ID: 1, Footprint: yardTiles(2, 0, 5, 2), Kind: collide.RampPosX, Low: 0, High: 24},
		{ID: 2, Footprint: yardTiles(5, 0, 6, 2), Low: 24, High: 24},
		{ID: 3, Footprint: yardTiles(2, 3, 3, 5), Low: 8, High: 8},
		{ID: 4, Footprint: yardTiles(3, 3, 4, 5), Low: 16, High: 16},
		{ID: 5, Footprint: yardTiles(4, 3, 5, 5), Low: 24, High: 24},
		{ID: 6, Footprint: yardTiles(6, 3, 8, 5), Low: 40, High: 40, OneWay: true},
	}
}

func TestTheLevelGroundEqualsTheOriginalConstants(t *testing.T) {
	t.Parallel()

	board, err := loadTerrace(authoredFiles)
	if err != nil {
		t.Fatal(err)
	}
	fromLevel, err := collide.LevelGround(board)
	if err != nil {
		t.Fatal(err)
	}
	want, err := collide.NewGround(terraceWidth, terraceHeight, terraceConstants())
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range terraceConstants() {
		if got, ok := fromLevel.Surface(s.ID); !ok || got != s {
			t.Errorf("surface %d: level has %+v (found %t), constants have %+v", s.ID, got, ok, s)
		}
	}
	// Probe quarter-tile rectangles at heights around every surface.
	for y := range terraceHeight * 4 {
		for x := range terraceWidth * 4 {
			lo := fixed.Vec2{X: fixed.FromInt(x) / 4, Y: fixed.FromInt(y) / 4}
			rect := fixed.Rect{
				Min: lo,
				Max: fixed.Vec2{X: lo.X + fixed.FromInt(1)/4, Y: lo.Y + fixed.FromInt(1)/4},
			}
			for _, z := range []fixed.Fine{0, 8 * fixed.FineOne, 24 * fixed.FineOne, 41 * fixed.FineOne} {
				for _, skip := range []bool{false, true} {
					a, aok := fromLevel.Support(rect, z, skip)
					b, bok := want.Support(rect, z, skip)
					if a != b || aok != bok {
						t.Fatalf("support at %v z=%v skip=%t: level %+v, constants %+v", rect, z, skip, a, b)
					}
				}
			}
		}
	}
}

func TestTheLevelColorsEverySurfaceByItsLayer(t *testing.T) {
	t.Parallel()

	board, err := loadTerrace(authoredFiles)
	if err != nil {
		t.Fatal(err)
	}
	for _, tile := range terraceTiles(board) {
		if tile.color == (color.NRGBA{}) {
			t.Errorf("the tile at (%.1f, %.1f) has no color", tile.x, tile.y)
		}
	}
}
