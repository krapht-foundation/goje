package desync

import (
	"errors"
	"fmt"
	"math"

	"github.com/krapht-foundation/goje/engine/replay"
)

// Limits of a report.
const (
	MaxReportBytes = 4 << 20
	MaxWindow      = 120
	MaxCheckpoints = 32
	MaxNames       = 65536
)

const (
	maxTick  = math.MaxInt32
	maxSlot  = 3
	maxField = 16 // hexadecimal digits of a 64-bit value
)

// Reason is the desync error that the report's player saw.
type Reason struct {
	Tick          int
	Local, Remote uint64
	Player        int
}

// Checkpoint is a tick and the hash that this player had for it.
type Checkpoint struct {
	Tick int
	Hash uint64
}

// Field is one entry of a window entry's field list: the index of a name and
// its new value, or Removed when the field stopped existing.
type Field struct {
	Index   int
	Value   uint64
	Removed bool
}

// WindowEntry is one tick of a report's window. The first entry lists every
// field of its tick, and each later one only the fields that changed, that are
// new, or that stopped existing since the tick before.
type WindowEntry struct {
	Tick   int
	Hash   uint64
	Fields []Field
}

// Report is the diagnostic report of one player. Content is the match content
// value and Platform is the text GOOS/GOARCH of the build. It holds game state
// and no identifier of the player.
type Report struct {
	Version     int
	Game        string
	Content     uint64
	Slot        int
	Platform    string
	Reason      Reason
	Checkpoints []Checkpoint
	Reproduced  bool
	Names       []string
	Window      []WindowEntry
}

// NewWindow encodes states, which must be consecutive ticks, as the names and
// the window of a report. Names are interned in order of first appearance.
func NewWindow(states []TickState) ([]string, []WindowEntry, error) {
	if len(states) > MaxWindow {
		return nil, nil, fmt.Errorf("window of %d ticks exceeds %d", len(states), MaxWindow)
	}
	var names []string
	index := make(map[string]int)
	entries := make([]WindowEntry, 0, len(states))
	var prev map[int]uint64
	var prevOrder []int
	for _, state := range states {
		entry := WindowEntry{Tick: state.Tick, Hash: state.Hash}
		cur := make(map[int]uint64, state.Dump.Len())
		order := make([]int, 0, state.Dump.Len())
		for i, path := range state.Dump.Paths {
			n, ok := index[path]
			if !ok {
				if len(names) == MaxNames {
					return nil, nil, fmt.Errorf("more than %d distinct names", MaxNames)
				}
				n = len(names)
				index[path] = n
				names = append(names, path)
			}
			value := state.Dump.Values[i]
			cur[n] = value
			order = append(order, n)
			if old, ok := prev[n]; prev == nil || !ok || old != value {
				entry.Fields = append(entry.Fields, Field{Index: n, Value: value})
			}
		}
		for _, n := range prevOrder {
			if _, ok := cur[n]; !ok {
				entry.Fields = append(entry.Fields, Field{Index: n, Removed: true})
			}
		}
		entries = append(entries, entry)
		prev, prevOrder = cur, order
	}
	return names, entries, nil
}

// Dumps rebuilds the dump of every tick of the window from its first entry and
// the changes. The fields of a dump are in the order of Names. It returns an
// error for an index that is not in Names, a repeated index in one entry, a
// first entry that is empty, and a removal of a field that does not exist.
func (r Report) Dumps() ([]Dump, error) {
	values := make([]uint64, len(r.Names))
	present := make([]bool, len(r.Names))
	seen := make([]int, len(r.Names)) // 1 + the window index that last listed the name
	dumps := make([]Dump, 0, len(r.Window))
	for i, entry := range r.Window {
		if i == 0 && len(entry.Fields) == 0 {
			return nil, errors.New("the first window entry lists no field")
		}
		for _, f := range entry.Fields {
			if f.Index < 0 || f.Index >= len(r.Names) {
				return nil, fmt.Errorf("window tick %d: name index %d is not in names", entry.Tick, f.Index)
			}
			if seen[f.Index] == i+1 {
				return nil, fmt.Errorf("window tick %d: name index %d is repeated", entry.Tick, f.Index)
			}
			seen[f.Index] = i + 1
			if f.Removed {
				if !present[f.Index] {
					return nil, fmt.Errorf(
						"window tick %d: %q is removed but does not exist", entry.Tick, r.Names[f.Index])
				}
				present[f.Index] = false
				continue
			}
			values[f.Index], present[f.Index] = f.Value, true
		}
		var d Dump
		for n, ok := range present {
			if ok {
				d.Paths = append(d.Paths, r.Names[n])
				d.Values = append(d.Values, values[n])
			}
		}
		dumps = append(dumps, d)
	}
	return dumps, nil
}

// validate checks every rule of a report.
func (r Report) validate() error {
	if r.Version != 1 {
		return fmt.Errorf("unsupported report version %d (want 1)", r.Version)
	}
	if err := (replay.Meta{Game: r.Game}).Validate(); err != nil {
		return err
	}
	if r.Slot < 0 || r.Slot > maxSlot {
		return fmt.Errorf("slot %d is not 0 to %d", r.Slot, maxSlot)
	}
	if !validPlatform(r.Platform) {
		return fmt.Errorf("platform %.64q is not GOOS/GOARCH", r.Platform)
	}
	if r.Reason.Tick < 1 || r.Reason.Tick > maxTick {
		return fmt.Errorf("reason tick %d is not 1 to %d", r.Reason.Tick, maxTick)
	}
	if r.Reason.Player < 0 || r.Reason.Player > maxSlot {
		return fmt.Errorf("reason player %d is not 0 to %d", r.Reason.Player, maxSlot)
	}
	if len(r.Checkpoints) > MaxCheckpoints {
		return fmt.Errorf("%d checkpoints exceed %d", len(r.Checkpoints), MaxCheckpoints)
	}
	last := 0
	for _, c := range r.Checkpoints {
		if c.Tick <= last || c.Tick > maxTick {
			return fmt.Errorf("checkpoint tick %d is not increasing and at most %d", c.Tick, maxTick)
		}
		last = c.Tick
	}
	if !r.Reproduced && (len(r.Names) != 0 || len(r.Window) != 0) {
		return errors.New("a report that was not reproduced has names or a window")
	}
	if len(r.Names) > MaxNames {
		return fmt.Errorf("%d names exceed %d", len(r.Names), MaxNames)
	}
	seen := make(map[string]struct{}, len(r.Names))
	for _, name := range r.Names {
		if !validPath(name) {
			return fmt.Errorf("name %.64q is not a valid path", name)
		}
		if _, dup := seen[name]; dup {
			return fmt.Errorf("name %q is repeated", name)
		}
		seen[name] = struct{}{}
	}
	if len(r.Window) > MaxWindow {
		return fmt.Errorf("window of %d entries exceeds %d", len(r.Window), MaxWindow)
	}
	for i, entry := range r.Window {
		if entry.Tick < 1 || i > 0 && entry.Tick != r.Window[i-1].Tick+1 {
			return fmt.Errorf("window tick %d does not follow the tick before", entry.Tick)
		}
	}
	if n := len(r.Window); n > 0 && r.Window[n-1].Tick > r.Reason.Tick {
		return fmt.Errorf(
			"window ends at tick %d, after the desync tick %d: "+
				"drop the states after Reason.Tick (a lockstep.DesyncError's Tick) before NewWindow",
			r.Window[n-1].Tick,
			r.Reason.Tick,
		)
	}
	_, err := r.Dumps()
	return err
}

func validPlatform(s string) bool {
	slash := -1
	for i := range len(s) {
		c := s[i]
		switch {
		case c == '/' && slash < 0 && i > 0:
			slash = i
		case c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '_':
		default:
			return false
		}
	}
	return len(s) <= 32 && slash > 0 && slash < len(s)-1
}
