package leveleditor

import (
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/krapht-foundation/goje/level"
)

// objects is everything an edit of surfaces, layers, or a stamp can change.
// A copy never shares a backing array with the document.
type objects struct {
	placements []level.Placement
	zones      []level.Zone
	ground     []level.Surface
	layers     []string
}

func (o objects) count() int { return len(o.placements) + len(o.zones) + len(o.ground) }

// objectEdit is the state before and after one action, for the edits whose
// reach is too wide for the per-object records of zones and placements.
type objectEdit struct{ before, after objects }

func (d *Document) objects() objects {
	return objects{
		placements: slices.Clone(d.placements), zones: slices.Clone(d.zones),
		ground: slices.Clone(d.ground), layers: slices.Clone(d.layers),
	}
}

// setObjects installs a copy of o and rebuilds the placement occupancy.
func (d *Document) setObjects(o objects) {
	d.placements, d.zones = slices.Clone(o.placements), slices.Clone(o.zones)
	d.ground, d.layers = slices.Clone(o.ground), slices.Clone(o.layers)
	clear(d.occupancy)
	for i, p := range d.placements {
		d.occupancy[p.Y*d.width+p.X] = i + 1
	}
}

// editObjects runs change on a copy of the objects, applies every rule of
// reading to the result, and records it as one action. A change that breaks a
// rule leaves the document and its history as they were, and returns the rule.
// A change that leaves the objects as they were enters no history.
func (d *Document) editObjects(what string, change func(*objects) error) error {
	if d.width == 0 {
		return fmt.Errorf("%s requires an open level", what)
	}
	if d.brush != 0 {
		return fmt.Errorf("finish the current terrain stroke before %s", what)
	}
	before, after := d.objects(), d.objects()
	if err := change(&after); err != nil {
		return err
	}
	if slices.Equal(before.placements, after.placements) && slices.Equal(before.zones, after.zones) &&
		slices.Equal(before.ground, after.ground) && slices.Equal(before.layers, after.layers) {
		return nil
	}
	doc := d.document()
	doc.Placements, doc.Zones, doc.Ground, doc.Layers = after.placements, after.zones, after.ground, after.layers
	if err := doc.Check(); err != nil {
		return err
	}
	tx := transaction{objects: &objectEdit{before: before, after: after}}
	d.apply(tx, true)
	d.record(tx)
	return nil
}

// Surfaces returns a copy of the level's ground surfaces in document order.
func (d *Document) Surfaces() []level.Surface { return slices.Clone(d.ground) }

// AddSurface appends a surface as one undoable action and returns the ID it was
// given. The ID in s is ignored: the new surface gets one more than the largest
// existing surface ID. The surface must pass level.Surface.Check, name a layer
// of the level or none, and a level holds at most level.MaxSurfaces surfaces.
func (d *Document) AddSurface(s level.Surface) (uint32, error) {
	err := d.editObjects("adding a surface", func(o *objects) error {
		var largest uint32
		for _, existing := range o.ground {
			largest = max(largest, existing.ID)
		}
		if largest == math.MaxUint32 {
			return errors.New("no surface ID is available")
		}
		s.ID = largest + 1
		o.ground = append(o.ground, s)
		return nil
	})
	if err != nil {
		return 0, fmt.Errorf("add surface: %w", err)
	}
	return s.ID, nil
}

// EditSurface replaces the surface that has s's ID, keeping its place in the
// document order, as one undoable action. Replacing a surface with an identical
// one does nothing and enters no history.
func (d *Document) EditSurface(s level.Surface) error {
	err := d.editObjects("editing a surface", func(o *objects) error {
		i := slices.IndexFunc(o.ground, func(e level.Surface) bool { return e.ID == s.ID })
		if i < 0 {
			return fmt.Errorf("no surface %d", s.ID)
		}
		o.ground[i] = s
		return nil
	})
	if err != nil {
		return fmt.Errorf("edit surface: %w", err)
	}
	return nil
}

// DeleteSurface removes the surface with the given ID as one undoable action.
func (d *Document) DeleteSurface(id uint32) error {
	err := d.editObjects("deleting a surface", func(o *objects) error {
		i := slices.IndexFunc(o.ground, func(e level.Surface) bool { return e.ID == id })
		if i < 0 {
			return fmt.Errorf("no surface %d", id)
		}
		o.ground = slices.Delete(o.ground, i, i+1)
		return nil
	})
	if err != nil {
		return fmt.Errorf("delete surface: %w", err)
	}
	return nil
}
