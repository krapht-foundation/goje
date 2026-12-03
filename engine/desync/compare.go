package desync

import (
	"fmt"
	"strings"
)

// Finding is the result of comparing two reports. A is the report with the lower
// slot. Tick is the first tick on which the two windows differ, and 0 when
// Compare could not locate one; Reason then says why. Checkpoint is the first
// tick on which the checkpoint hashes differ, 0 when none does.
type Finding struct {
	Tick                 int
	Reason               string
	SlotA, SlotB         int
	PlatformA, PlatformB string
	Diffs                []FieldDiff
	MoreDiffs            bool
	Checkpoint           int
	CheckpointA          uint64
	CheckpointB          uint64
}

// Located reports whether the finding names a tick.
func (f Finding) Located() bool { return f.Tick != 0 }

// Compare finds the first tick on which two reports of one match differ, with
// the first limit fields that differ then. It refuses reports of another
// version, game, or content. The report with the lower slot is A.
func Compare(a, b Report, limit int) (Finding, error) {
	switch {
	case a.Version != b.Version:
		return Finding{}, fmt.Errorf("reports have versions %d and %d", a.Version, b.Version)
	case a.Game != b.Game:
		return Finding{}, fmt.Errorf("reports are of games %q and %q", a.Game, b.Game)
	case a.Content != b.Content:
		return Finding{}, fmt.Errorf("reports have content %016x and %016x", a.Content, b.Content)
	}
	if b.Slot < a.Slot {
		a, b = b, a
	}
	f := Finding{SlotA: a.Slot, SlotB: b.Slot, PlatformA: a.Platform, PlatformB: b.Platform}
	for _, ca := range a.Checkpoints {
		for _, cb := range b.Checkpoints {
			if ca.Tick == cb.Tick && ca.Hash != cb.Hash {
				f.Checkpoint, f.CheckpointA, f.CheckpointB = ca.Tick, ca.Hash, cb.Hash
				break
			}
		}
		if f.Checkpoint != 0 {
			break
		}
	}
	switch {
	case !a.Reproduced || !b.Reproduced:
		f.Reason = "the re-simulation of a window did not reach the live hash, so no tick can be located"
		return f, nil
	case len(a.Window) == 0 || len(b.Window) == 0:
		f.Reason = "a report has an empty window, so no tick can be located"
		return f, nil
	}
	dumpsA, err := a.Dumps()
	if err != nil {
		return Finding{}, fmt.Errorf("report A: %w", err)
	}
	dumpsB, err := b.Dumps()
	if err != nil {
		return Finding{}, fmt.Errorf("report B: %w", err)
	}
	offset := b.Window[0].Tick
	common := 0
	for i, ea := range a.Window {
		j := ea.Tick - offset
		if j < 0 || j >= len(b.Window) {
			continue
		}
		common++
		if ea.Hash != b.Window[j].Hash {
			f.Tick = ea.Tick
			f.Diffs, f.MoreDiffs = Diff(dumpsA[i], dumpsB[j], limit)
			return f, nil
		}
	}
	if common == 0 {
		f.Reason = "the windows have no tick in common, so no tick can be located"
	} else {
		f.Reason = fmt.Sprintf(
			"every hash in the %d common window ticks agrees, so the divergence is not in the window",
			common,
		)
	}
	return f, nil
}

// String formats the finding as text for a person.
func (f Finding) String() string {
	var b strings.Builder
	if f.Located() {
		fmt.Fprintf(&b, "The reports differ first at tick %d.\n", f.Tick)
	} else {
		fmt.Fprintf(&b, "No tick was located: %s.\n", f.Reason)
	}
	fmt.Fprintf(
		&b,
		"A: slot %d on %s\nB: slot %d on %s\n",
		f.SlotA,
		f.PlatformA,
		f.SlotB,
		f.PlatformB,
	)
	if f.Checkpoint != 0 {
		fmt.Fprintf(&b, "First differing checkpoint: tick %d, A %016x, B %016x.\n",
			f.Checkpoint, f.CheckpointA, f.CheckpointB)
	}
	if f.Located() {
		if len(f.Diffs) == 0 {
			b.WriteString("The hashes differ and the listed fields do not.\n")
		}
		for _, d := range f.Diffs {
			switch d.Missing {
			case Neither:
				fmt.Fprintf(&b, "  %s: A %#x, B %#x\n", d.Path, d.A, d.B)
			case SideA:
				fmt.Fprintf(&b, "  %s: only in B, %#x\n", d.Path, d.B)
			case SideB:
				fmt.Fprintf(&b, "  %s: only in A, %#x\n", d.Path, d.A)
			}
		}
		if f.MoreDiffs {
			b.WriteString("  More fields differ.\n")
		}
	}
	return b.String()
}
