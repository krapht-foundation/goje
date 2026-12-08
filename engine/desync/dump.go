// Package desync names the fields of a game's state, compares them, and builds
// and compares the reports that two players of a desynchronized match can
// exchange. See specs/desync-m49.md.
package desync

import (
	"fmt"

	"github.com/krapht-foundation/goje/engine"
)

// MaxFields is the largest number of fields that one dump holds.
const MaxFields = 8192

const maxPathBytes = 64

// Dump is the state of a scene as named 64-bit values, in the order that the
// scene's walker visited them.
type Dump struct {
	Paths  []string
	Values []uint64
}

// Len returns the number of fields.
func (d Dump) Len() int { return len(d.Paths) }

// Capture returns the fields of scene. It reports false when the scene is not
// an engine.Describer.
//
// It takes an engine.Scene because Goje finds the optional Describer and Hasher
// interfaces by asserting them on the scene that the runtime runs, and Capture
// is that assertion. A simulation that is not a scene calls CaptureDescriber
// instead. It returns an error for a walker that visits more than MaxFields
// fields, repeats a path, or passes a path that is not valid.
func Capture(scene engine.Scene) (Dump, bool, error) {
	describer, ok := scene.(engine.Describer)
	if !ok {
		return Dump{}, false, nil
	}
	dump, err := CaptureDescriber(describer)
	return dump, true, err
}

// CaptureDescriber returns the fields of a state that is not a scene, such as a
// lockstep simulation inside the scene that owns the window. It returns the same
// errors as Capture and, with them, a zero Dump.
func CaptureDescriber(describer engine.Describer) (Dump, error) {
	var dump Dump
	var err error
	seen := make(map[string]struct{})
	describer.StateFields(func(path string, value uint64) {
		if err != nil {
			return
		}
		if _, dup := seen[path]; dup {
			err = fmt.Errorf("describe state: path %.64q is visited twice", path)
			return
		}
		switch {
		case len(dump.Paths) == MaxFields:
			err = fmt.Errorf("describe state: more than %d fields", MaxFields)
		case !validPath(path):
			err = fmt.Errorf("describe state: path %.64q is not valid", path)
		default:
			seen[path] = struct{}{}
			dump.Paths = append(dump.Paths, path)
			dump.Values = append(dump.Values, value)
		}
	})
	if err != nil {
		return Dump{}, err
	}
	return dump, nil
}

func validPath(path string) bool {
	if path == "" || len(path) > maxPathBytes {
		return false
	}
	for i := range len(path) {
		c := path[i]
		if c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '_' || c == '.' || c == '[' ||
			c == ']' {
			continue
		}
		return false
	}
	return true
}

// Side names one of the two dumps that Diff compares.
type Side uint8

const (
	// Neither means that both dumps have the field.
	Neither Side = iota
	// SideA means that the first dump lacks the field.
	SideA
	// SideB means that the second dump lacks the field.
	SideB
)

// FieldDiff is one field that differs between two dumps. A and B are the
// values, and are 0 on the side that lacks the field, which Missing names.
type FieldDiff struct {
	Path    string
	A, B    uint64
	Missing Side
}

// Diff returns the fields that differ between a and b, at most limit, and
// whether it stopped at the limit with more differences left. It walks a in
// order and compares each path with the value that b has for it, then lists
// the paths that only b has, in b's order.
func Diff(a, b Dump, limit int) ([]FieldDiff, bool) {
	index := make(map[string]int, b.Len())
	for i, path := range b.Paths {
		index[path] = i
	}
	seen := make([]bool, b.Len())
	var out []FieldDiff
	add := func(d FieldDiff) bool {
		if len(out) >= limit {
			return false
		}
		out = append(out, d)
		return true
	}
	for i, path := range a.Paths {
		j, ok := index[path]
		switch {
		case !ok:
			if !add(FieldDiff{Path: path, A: a.Values[i], Missing: SideB}) {
				return out, true
			}
		default:
			seen[j] = true
			if a.Values[i] != b.Values[j] &&
				!add(FieldDiff{Path: path, A: a.Values[i], B: b.Values[j]}) {
				return out, true
			}
		}
	}
	for j, path := range b.Paths {
		if !seen[j] && !add(FieldDiff{Path: path, B: b.Values[j], Missing: SideA}) {
			return out, true
		}
	}
	return out, false
}
