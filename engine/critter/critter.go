// Package critter is a small state machine for animals and other ambient characters:
// each state lasts a random number of ticks and then moves to a successor chosen by
// weight. A cow that idles, grazes, wanders, and rests is one table of four rules.
//
// Every number comes from the engine/rng generator that the caller passes, so a game
// that keeps that generator's state in its hash and snapshot replays a machine
// exactly. The machine holds no clock and no position: the game reads Machine.State
// to decide what the animal does during the tick, and overrides the table by calling
// Enter, for example when a cow notices hay. The contract is specs/critter-v1.md.
package critter

import (
	"errors"
	"fmt"
	"math"

	"github.com/krapht-foundation/goje/engine/rng"
)

// MaxStates is the most states a table holds, which is what a uint8 State can name.
const MaxStates = 256

// ErrTable means a table that Validate refuses.
var ErrTable = errors.New("critter: invalid table")

// ErrState means a machine whose state or ticks left no play could produce, such as
// one read from a damaged save.
var ErrState = errors.New("critter: invalid machine state")

// Choice is a successor state and its relative weight. A choice of weight 0 is never taken.
type Choice struct {
	To     uint8
	Weight uint16
}

// Rule says how long a state lasts, from Min to Max ticks inclusive, and where it goes
// next. A rule with no choice of positive weight stays in its state, and starts it again.
type Rule struct {
	Min, Max int32
	Next     []Choice
}

// Table holds one Rule for each state, indexed by state number. Check a table that came
// from data with Validate; Enter and Step panic on one that is not valid.
type Table []Rule

// Validate reports why the table cannot drive a machine: it has no states or more than
// MaxStates, a duration below 1 tick or a Max below its Min, or a successor that is not a
// state of the table.
func (t Table) Validate() error {
	if len(t) == 0 || len(t) > MaxStates {
		return fmt.Errorf("%w: %d states, want 1 to %d", ErrTable, len(t), MaxStates)
	}
	for s, r := range t {
		if r.Min < 1 || r.Max < r.Min || r.Max == math.MaxInt32 {
			return fmt.Errorf("%w: state %d lasts %d to %d ticks", ErrTable, s, r.Min, r.Max)
		}
		for _, c := range r.Next {
			if int(c.To) >= len(t) {
				return fmt.Errorf("%w: state %d goes to missing state %d", ErrTable, s, c.To)
			}
		}
	}
	return nil
}

// Machine is the current state and the ticks it has left. Its fields are plain data, so
// a game can hash and save them, and nothing else about the animal lives here.
type Machine struct {
	State uint8
	Left  int32
}

// Check reports ErrState when the machine cannot be one that the table produced: its
// state is not in the table, or its ticks left are not from 1 to the state's Max. Call it
// after restoring a machine from a snapshot, and before Step.
func (m Machine) Check(t Table) error {
	if int(m.State) >= len(t) || m.Left < 1 || m.Left > t[m.State].Max {
		return fmt.Errorf("%w: state %d with %d ticks left", ErrState, m.State, m.Left)
	}
	return nil
}

// Enter switches to state s and draws how long it lasts. It draws once.
func (m *Machine) Enter(t Table, s uint8, r *rng.Rand) {
	m.State = s
	m.Left = int32(
		r.Range(int(t[s].Min), int(t[s].Max)+1),
	) // #nosec G115 -- Validate bounds Max below MaxInt32.
}

// Step spends one tick and reports whether the state changed. When the ticks run out it
// draws the successor, if the rule has any positive weight, and then the new duration, so
// an animal that stays in its state still draws a fresh duration and Step returns false.
// A zero Machine has no ticks left, so its first Step picks a successor of state 0; call
// Enter to start in a chosen state.
func (m *Machine) Step(t Table, r *rng.Rand) bool {
	m.Left--
	if m.Left > 0 {
		return false
	}
	next := t[m.State].Next
	total := 0
	for _, c := range next {
		total += int(c.Weight)
	}
	to := m.State
	if total > 0 {
		pick := r.IntN(total)
		for _, c := range next {
			if pick -= int(c.Weight); pick < 0 {
				to = c.To
				break
			}
		}
	}
	old := m.State
	m.Enter(t, to, r)
	return to != old
}
