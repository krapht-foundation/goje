package desync

import (
	"fmt"
	"strings"

	"github.com/krapht-foundation/goje/engine"
)

// TB is the part of testing.TB that CheckDescriber uses.
type TB interface {
	Helper()
	Fatalf(format string, args ...any)
}

type checked struct {
	tick int
	hash uint64
	dump Dump
}

// CheckDescriber checks that a scene's walker agrees with its hash over a
// scripted run. For each tick from 1 to ticks, scene must advance the run to
// that tick and return the scene. At every tick the dump and the hash are
// compared with those of every earlier tick, and t fails when two states have
// equal hashes and different dumps, or different hashes and equal dumps. The
// scene must implement engine.Describer and engine.Hasher, and it returns an
// engine.Scene because both interfaces are found on a scene, as in Capture. A different state
// with a colliding hash would be reported, and is not expected.
func CheckDescriber(t TB, ticks int, scene func(tick int) engine.Scene) {
	t.Helper()
	checkRun(t, ticks, func(tick int) any { return scene(tick) })
}

// Described is a state that has both a walker and a hash and is not necessarily a
// scene: a simulation that a scene owns.
type Described interface {
	engine.Describer
	engine.Hasher
}

// CheckState is CheckDescriber for a state that is not a scene. It makes the same
// comparisons, so a simulation needs no engine.Scene wrapper to be checked.
func CheckState(t TB, ticks int, state func(tick int) Described) {
	t.Helper()
	checkRun(t, ticks, func(tick int) any { return state(tick) })
}

func checkRun(t TB, ticks int, state func(tick int) any) {
	t.Helper()
	byHash := make(map[uint64]checked)
	byDump := make(map[string]checked)
	for tick := 1; tick <= ticks; tick++ {
		s := state(tick)
		hasher, ok := s.(engine.Hasher)
		if !ok {
			t.Fatalf("tick %d: scene %T is not an engine.Hasher", tick, s)
			return
		}
		describer, ok := s.(engine.Describer)
		if !ok {
			t.Fatalf("tick %d: scene %T is not a usable engine.Describer (error %v)", tick, s, nil)
			return
		}
		dump, err := CaptureDescriber(describer)
		if err != nil {
			t.Fatalf("tick %d: scene %T is not a usable engine.Describer (error %v)", tick, s, err)
			return
		}
		now := checked{tick: tick, hash: hasher.StateHash(), dump: dump}
		key := dumpKey(dump)
		if prev, ok := byHash[now.hash]; ok {
			diffs, _ := Diff(prev.dump, dump, 3)
			if len(diffs) > 0 {
				t.Fatalf("ticks %d and %d have hash %016x and different dumps, such as %+v",
					prev.tick, tick, now.hash, diffs)
				return
			}
		}
		if prev, ok := byDump[key]; ok && prev.hash != now.hash {
			t.Fatalf("ticks %d and %d have equal dumps and hashes %016x and %016x: "+
				"the hash covers state that the walker omits",
				prev.tick, tick, prev.hash, now.hash)
			return
		}
		byHash[now.hash] = now
		byDump[key] = now
	}
}

func dumpKey(d Dump) string {
	var b strings.Builder
	for i, path := range d.Paths {
		fmt.Fprintf(&b, "%s=%x\n", path, d.Values[i])
	}
	return b.String()
}
