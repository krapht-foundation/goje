package critter_test

import (
	"errors"
	"math"
	"testing"

	"github.com/krapht-foundation/goje/engine/critter"
	"github.com/krapht-foundation/goje/engine/rng"
)

var cow = critter.Table{
	{Min: 5, Max: 8, Next: []critter.Choice{{To: 1, Weight: 3}, {To: 2, Weight: 1}}},
	{Min: 2, Max: 2, Next: []critter.Choice{{To: 0, Weight: 1}}},
	{Min: 4, Max: 4}, // A dead end stays put.
}

func TestTableIsValid(t *testing.T) {
	if err := cow.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestValidateRefuses(t *testing.T) {
	one := func(r critter.Rule) critter.Table { return critter.Table{r} }
	cases := map[string]critter.Table{
		"empty":            nil,
		"too many states":  make(critter.Table, critter.MaxStates+1),
		"zero minimum":     one(critter.Rule{Min: 0, Max: 3}),
		"negative minimum": one(critter.Rule{Min: -4, Max: 3}),
		"max below min":    one(critter.Rule{Min: 5, Max: 4}),
		"max overflows":    one(critter.Rule{Min: 1, Max: math.MaxInt32}),
		"missing state": one(
			critter.Rule{Min: 1, Max: 1, Next: []critter.Choice{{To: 1, Weight: 1}}},
		),
	}
	for name, table := range cases {
		if err := table.Validate(); !errors.Is(err, critter.ErrTable) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
	full := make(critter.Table, critter.MaxStates)
	for i := range full {
		full[i] = critter.Rule{Min: 1, Max: 1, Next: []critter.Choice{{To: 255, Weight: 1}}}
	}
	if err := full.Validate(); err != nil {
		t.Fatalf("a table of %d states: %v", critter.MaxStates, err)
	}
}

func TestCheckRefusesMachinesNoPlayMakes(t *testing.T) {
	for _, m := range []critter.Machine{{State: 3, Left: 1}, {State: 0, Left: 0}, {State: 0, Left: -1}, {State: 0, Left: 9}, {State: 1, Left: 3}} {
		if err := m.Check(cow); !errors.Is(err, critter.ErrState) {
			t.Errorf("%+v: err = %v", m, err)
		}
	}
	if err := (critter.Machine{State: 0, Left: 8}).Check(cow); err != nil {
		t.Fatal(err)
	}
}

func TestDurationsWeightsAndInvariant(t *testing.T) {
	r := rng.New(1)
	var m critter.Machine
	m.Enter(cow, 0, &r)
	counts := [3]int{}
	for range 20000 {
		was := m.State
		changed := m.Step(cow, &r)
		if changed != (was != m.State) {
			t.Fatal("Step misreported the change")
		}
		if changed {
			counts[m.State]++
		}
		if err := m.Check(cow); err != nil {
			t.Fatal(err)
		}
		if was == 2 && changed {
			t.Fatal("a dead end moved")
		}
	}
	// State 2 is a sink, so after it is reached only it remains: the sweep is one-sided by design.
	if counts[1] == 0 || counts[2] != 1 {
		t.Fatalf("counts = %v", counts)
	}
}

func TestWeightsAreProportional(t *testing.T) {
	table := critter.Table{
		{
			Min:  1,
			Max:  1,
			Next: []critter.Choice{{To: 1, Weight: 3}, {To: 2, Weight: 1}, {To: 3, Weight: 0}},
		},
		{Min: 1, Max: 1, Next: []critter.Choice{{To: 0, Weight: 1}}},
		{Min: 1, Max: 1, Next: []critter.Choice{{To: 0, Weight: 1}}},
		{Min: 1, Max: 1},
	}
	r := rng.New(7)
	counts := [4]int{}
	for range 40000 {
		m := critter.Machine{State: 0, Left: 1}
		m.Step(table, &r)
		counts[m.State]++
	}
	if counts[3] != 0 || counts[1] < 29000 || counts[1] > 31000 {
		t.Fatalf("weights 3:1:0 gave %v", counts)
	}
}

func TestZeroWeightsStayAndRedraw(t *testing.T) {
	table := critter.Table{{Min: 2, Max: 9, Next: []critter.Choice{{To: 0, Weight: 0}}}}
	r := rng.New(3)
	m := critter.Machine{State: 0, Left: 1}
	seen := map[int32]bool{}
	for range 500 {
		redrawn := m.Left == 1
		if m.Step(table, &r) {
			t.Fatal("changed state")
		}
		if redrawn {
			seen[m.Left] = true
		}
	}
	if len(seen) != 8 { // Durations 2 through 9 all occur, and none other.
		t.Fatalf("durations seen: %v", seen)
	}
}

func TestDeterministicGolden(t *testing.T) {
	r := rng.New(9)
	var m critter.Machine
	m.Enter(cow, 0, &r)
	sum := uint64(14695981039346656037)
	for range 5000 {
		m.Step(cow, &r)
		sum = (sum ^ uint64(m.State)<<32 ^ uint64(m.Left)) * 1099511628211
	}
	sum ^= r.State()
	const want uint64 = 0x8ab057b9a4869125
	if sum != want {
		t.Fatalf("sweep = %#x, want %#x", sum, want)
	}
}

func TestStepAllocatesNothing(t *testing.T) {
	r := rng.New(1)
	m := critter.Machine{State: 0, Left: 1}
	if n := testing.AllocsPerRun(1000, func() { m.Step(cow, &r) }); n != 0 {
		t.Fatalf("%v allocations", n)
	}
}

func BenchmarkStep(b *testing.B) {
	r := rng.New(1)
	var m critter.Machine
	m.Enter(cow, 0, &r)
	b.ReportAllocs()
	for b.Loop() {
		m.Step(cow, &r)
	}
}
