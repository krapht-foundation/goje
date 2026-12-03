package navbench_test

import (
	"testing"

	"github.com/krapht-foundation/goje/engine/fixed"
	"github.com/krapht-foundation/goje/engine/grid"
	"github.com/krapht-foundation/goje/internal/navbench"
)

// cross runs the doorway until every agent has crossed or the ticks run out, and
// checks at every tick that no two agents overlap.
func cross(t *testing.T, door, east, west, ticks int) *navbench.Doorway {
	t.Helper()
	d, err := navbench.NewDoorway(40, 24, door, east, west)
	if err != nil {
		t.Fatal(err)
	}
	for d.Arrived() < east+west && int(d.Tick()) < ticks {
		if err := d.Step(); err != nil {
			t.Fatal(err)
		}
		bodies := d.Agents()
		for i := range bodies {
			for j := i + 1; j < len(bodies); j++ {
				a, b := bodies[i].Footprint, bodies[j].Footprint
				if a.Min.X < b.Max.X && b.Min.X < a.Max.X && a.Min.Y < b.Max.Y && b.Min.Y < a.Max.Y {
					t.Fatalf("tick %d: agents %d and %d overlap", d.Tick(), bodies[i].ID, bodies[j].ID)
				}
			}
		}
	}
	return d
}

func TestACrowdCrossesADoor(t *testing.T) {
	t.Parallel()
	// Ticks and stall are measured, with room; a one-way crowd of 128 and two
	// crowds of 64 that meet in the door, each through a door of one tile and two.
	for _, c := range []struct {
		door, east, west, ticks, stall int
	}{
		{1, 128, 0, 1500, 1000},
		{2, 128, 0, 900, 500},
		{1, 64, 64, 4000, 3000},
		{2, 64, 64, 2500, 2000},
	} {
		d := cross(t, c.door, c.east, c.west, 6000)
		t.Logf("door %d, %d east and %d west: arrived %d in %d ticks, longest stall %d",
			c.door, c.east, c.west, d.Arrived(), d.Tick(), d.MaxStall())
		if d.Arrived() != c.east+c.west || int(d.Tick()) > c.ticks || d.MaxStall() > c.stall {
			t.Errorf("door %d, %d east and %d west: arrived %d, ticks %d, stall %d",
				c.door, c.east, c.west, d.Arrived(), d.Tick(), d.MaxStall())
		}
	}
}

func TestADoorThatClosesStopsTheCrowdAndOpeningLetsItThrough(t *testing.T) {
	t.Parallel()
	d, err := navbench.NewDoorway(40, 24, 2, 32, 0)
	if err != nil {
		t.Fatal(err)
	}
	for range 40 {
		if err := d.Step(); err != nil {
			t.Fatal(err)
		}
	}
	closed := false
	for range 400 {
		ok, err := d.SetDoor(false)
		if err != nil {
			t.Fatal(err)
		}
		if closed = ok; closed {
			break
		}
		if err := d.Step(); err != nil {
			t.Fatal(err)
		}
	}
	if !closed {
		t.Fatal("the door never cleared enough to close")
	}
	if _, ok := d.Field().Distance(grid.Cell{X: d.WallColumn() - 2, Y: d.Height() / 2}); ok {
		t.Fatal("the field reaches the far side through a closed door")
	}
	for range 200 {
		if err := d.Step(); err != nil {
			t.Fatal(err)
		}
	}
	for _, a := range d.Agents() {
		if a.Footprint.Min.X >= fixed.FromInt(d.WallColumn()) &&
			a.Footprint.Min.X < fixed.FromInt(d.WallColumn()+1) {
			t.Fatalf("agent %d is in the wall column", a.ID)
		}
	}
	if _, err := d.SetDoor(true); err != nil {
		t.Fatal(err)
	}
	for d.Arrived() < 32 && d.Tick() < 3000 {
		if err := d.Step(); err != nil {
			t.Fatal(err)
		}
	}
	if d.Arrived() != 32 {
		t.Fatalf("%d of 32 arrived after the door opened", d.Arrived())
	}
}

func TestTheSceneIsDeterministic(t *testing.T) {
	t.Parallel()
	a, b := cross(t, 2, 32, 32, 400), cross(t, 2, 32, 32, 400)
	if a.Hash() != b.Hash() || a.Tick() != b.Tick() {
		t.Fatalf("hashes %d and %d", a.Hash(), b.Hash())
	}
}

func TestTwoCrowdsDeadlockInTheDoorWithoutSteering(t *testing.T) {
	t.Parallel()
	d, err := navbench.NewDoorway(40, 24, 2, 64, 64)
	if err != nil {
		t.Fatal(err)
	}
	d.SetSteering(false)
	for range 3000 {
		if err := d.Step(); err != nil {
			t.Fatal(err)
		}
	}
	if d.Arrived() > 16 {
		t.Fatalf("%d of 128 crossed without steering", d.Arrived())
	}
}
