package leveleditor

import (
	"errors"
	"fmt"
	"io"
	"math"
	"slices"

	"github.com/krapht-foundation/goje/level"
)

// libraryState is the session's prefab library with its own dirty state. Its
// generation changes when a file replaces it, so that the undo of a capture
// leaves a library the capture never touched alone.
type libraryState struct {
	prefabs                 []level.Prefab
	gen, revision, exported uint64
}

type prefabEdit struct {
	gen    uint64
	prefab level.Prefab
}

// OpenLibrary replaces the prefab library with a decoded file. It leaves the
// library intact on failure, and the caller owns the discard prompt.
func (d *Document) OpenLibrary(r io.Reader) error {
	prefabs, err := level.DecodePrefabs(r)
	if err != nil {
		return fmt.Errorf("open prefab library: %w", err)
	}
	d.library.prefabs = prefabs
	d.library.gen++
	d.library.exported = d.library.revision
	return nil
}

// Prefabs returns the library's prefabs in file order. The caller must not
// modify the slices inside them.
func (d *Document) Prefabs() []level.Prefab { return slices.Clone(d.library.prefabs) }

// LibraryDirty reports changes since the library was opened or exported.
func (d *Document) LibraryDirty() bool { return d.library.revision != d.library.exported }

// ExportLibrary encodes the library without marking it as exported.
func (d *Document) ExportLibrary() ([]byte, error) {
	data, err := level.EncodePrefabs(d.library.prefabs)
	if err != nil {
		return nil, fmt.Errorf("export prefab library: %w", err)
	}
	return data, nil
}

// MarkLibraryExported marks the library clean after its bytes are handed off.
func (d *Document) MarkLibraryExported() { d.library.exported = d.library.revision }

// RemovePrefab removes a prefab from the library. It does not touch the level
// or its history.
func (d *Document) RemovePrefab(name string) error {
	i := slices.IndexFunc(d.library.prefabs, func(p level.Prefab) bool { return p.Name == name })
	if i < 0 {
		return fmt.Errorf("remove prefab %q: no such prefab", name)
	}
	d.library.prefabs = slices.Delete(d.library.prefabs, i, i+1)
	d.library.revision++
	return nil
}

func (d *Document) applyPrefab(edit *prefabEdit, forward bool) {
	l := &d.library
	if edit.gen != l.gen {
		return
	}
	i := slices.IndexFunc(l.prefabs, func(p level.Prefab) bool { return p.Name == edit.prefab.Name })
	switch {
	case forward && i < 0:
		l.prefabs = append(l.prefabs, edit.prefab)
	case !forward && i >= 0:
		l.prefabs = slices.Delete(l.prefabs, i, i+1)
	default:
		return
	}
	l.revision++
}

// Capture adds a prefab with a new name to the library from the rectangle of w
// × h cells with its upper-left cell at (x, y), as one undoable action. It takes
// the placements whose cell is inside and the zones and surfaces that lie wholly
// inside, with their layers. A prefab does not carry placement props. The rectangle must lie on the
// board, be at most
// level.MaxPrefabSide cells on each side, and hold an object.
func (d *Document) Capture(name string, x, y, w, h int) error {
	if d.width == 0 || d.brush != 0 {
		return errors.New("capture requires an open level with no active stroke")
	}
	if w < 1 || h < 1 || x < 0 || y < 0 || x+w > d.width || y+h > d.height {
		return fmt.Errorf("capture %q: the rectangle must lie on the board", name)
	}
	if slices.ContainsFunc(d.library.prefabs, func(p level.Prefab) bool { return p.Name == name }) {
		return fmt.Errorf("capture %q: the library already has that name", name)
	}
	if len(d.library.prefabs) >= level.MaxPrefabs {
		return fmt.Errorf("capture %q: a library holds at most %d prefabs", name, level.MaxPrefabs)
	}
	inside := func(ox, oy, ow, oh int) bool { return ox >= x && oy >= y && ox+ow <= x+w && oy+oh <= y+h }
	p := level.Prefab{Name: name, Width: w, Height: h}
	for _, e := range d.placements {
		if inside(e.X, e.Y, 1, 1) {
			e.ID, e.X, e.Y, e.Props = 0, e.X-x, e.Y-y, level.Props{} // A prefab keeps no props.
			p.Placements = append(p.Placements, e)
		}
	}
	for _, e := range d.zones {
		if inside(e.X, e.Y, e.W, e.H) {
			e.ID, e.X, e.Y = 0, e.X-x, e.Y-y
			p.Zones = append(p.Zones, e)
		}
	}
	for _, e := range d.ground {
		if inside(e.X, e.Y, e.W, e.H) {
			e.ID, e.X, e.Y = 0, e.X-x, e.Y-y
			p.Ground = append(p.Ground, e)
		}
	}
	if err := p.Check(); err != nil {
		return fmt.Errorf("capture: %w", err)
	}
	tx := transaction{prefab: &prefabEdit{gen: d.library.gen, prefab: p}}
	d.apply(tx, true)
	d.record(tx)
	return nil
}

// Stamp adds the objects of a prefab to the level with its upper-left cell at
// (x, y), as one undoable action that adds every object or none. New objects
// take IDs above the largest of their kind, in the prefab's order, and a layer
// the level lacks is added after the existing ones. A stamp that breaks a rule
// a reader applies to the result is refused with that rule.
func (d *Document) Stamp(name string, x, y int) error {
	i := slices.IndexFunc(d.library.prefabs, func(p level.Prefab) bool { return p.Name == name })
	if i < 0 {
		return fmt.Errorf("stamp %q: no such prefab", name)
	}
	p := d.library.prefabs[i]
	err := d.editObjects("stamping a prefab", func(o *objects) error {
		layer := func(name string) {
			if name != "" && !slices.Contains(o.layers, name) {
				o.layers = append(o.layers, name)
			}
		}
		next := func(largest uint32) (uint32, error) {
			if largest == math.MaxUint32 {
				return 0, errors.New("no ID is available")
			}
			return largest + 1, nil
		}
		var err error
		var id uint32
		for _, e := range p.Placements {
			if id, err = next(
				maxID(o.placements, func(e level.Placement) uint32 { return e.ID }),
			); err != nil {
				return err
			}
			e.ID, e.X, e.Y = id, e.X+x, e.Y+y
			layer(e.Layer)
			o.placements = append(o.placements, e)
		}
		for _, e := range p.Zones {
			if id, err = next(maxID(o.zones, func(e level.Zone) uint32 { return e.ID })); err != nil {
				return err
			}
			e.ID, e.X, e.Y = id, e.X+x, e.Y+y
			layer(e.Layer)
			o.zones = append(o.zones, e)
		}
		for _, e := range p.Ground {
			if id, err = next(maxID(o.ground, func(e level.Surface) uint32 { return e.ID })); err != nil {
				return err
			}
			e.ID, e.X, e.Y = id, e.X+x, e.Y+y
			layer(e.Layer)
			o.ground = append(o.ground, e)
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("stamp %q at (%d, %d): %w", name, x, y, err)
	}
	return nil
}

func maxID[T any](list []T, id func(T) uint32) uint32 {
	var largest uint32
	for _, e := range list {
		largest = max(largest, id(e))
	}
	return largest
}
