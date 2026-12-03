package leveleditor

import (
	"fmt"
	"slices"

	"github.com/krapht-foundation/goje/level"
)

// Layers returns a copy of the level's layer names in document order.
func (d *Document) Layers() []string { return slices.Clone(d.layers) }

// checkLayer refuses a layer that the level lacks. The empty layer is none.
func (d *Document) checkLayer(layer string) error {
	if layer != "" && !slices.Contains(d.layers, layer) {
		return fmt.Errorf("layer %q is not in the level's layers", layer)
	}
	return nil
}

// AddLayer appends a layer name as one undoable action. The name must have the
// shape of a kind, be new, and fit within level.MaxLayers.
func (d *Document) AddLayer(name string) error {
	err := d.editObjects("adding a layer", func(o *objects) error {
		o.layers = append(o.layers, name)
		return nil
	})
	if err != nil {
		return fmt.Errorf("add layer: %w", err)
	}
	return nil
}

// RenameLayer renames a layer, and the layer of every placement, zone, and
// surface that names it, as one undoable action.
func (d *Document) RenameLayer(name, to string) error {
	err := d.editObjects("renaming a layer", func(o *objects) error {
		i := slices.Index(o.layers, name)
		if i < 0 {
			return fmt.Errorf("no layer %q", name)
		}
		o.layers[i] = to
		for j := range o.placements {
			if o.placements[j].Layer == name {
				o.placements[j].Layer = to
			}
		}
		for j := range o.zones {
			if o.zones[j].Layer == name {
				o.zones[j].Layer = to
			}
		}
		for j := range o.ground {
			if o.ground[j].Layer == name {
				o.ground[j].Layer = to
			}
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("rename layer: %w", err)
	}
	return nil
}

// RemoveLayer removes a layer as one undoable action. It is refused while a
// placement, zone, or surface names the layer.
func (d *Document) RemoveLayer(name string) error {
	err := d.editObjects("removing a layer", func(o *objects) error {
		i := slices.Index(o.layers, name)
		if i < 0 {
			return fmt.Errorf("no layer %q", name)
		}
		for _, p := range o.placements {
			if p.Layer == name {
				return fmt.Errorf("placement %d names layer %q", p.ID, name)
			}
		}
		for _, z := range o.zones {
			if z.Layer == name {
				return fmt.Errorf("zone %d names layer %q", z.ID, name)
			}
		}
		for _, s := range o.ground {
			if s.Layer == name {
				return fmt.Errorf("surface %d names layer %q", s.ID, name)
			}
		}
		o.layers = slices.Delete(o.layers, i, i+1)
		return nil
	})
	if err != nil {
		return fmt.Errorf("remove layer: %w", err)
	}
	return nil
}

// SetPlacementLayer puts the placement with the given ID on a layer of the
// level, or on none when layer is empty, as one undoable action. Zones and
// surfaces take their layer through EditZone and EditSurface.
func (d *Document) SetPlacementLayer(id uint32, layer string) error {
	err := d.editObjects("changing a placement's layer", func(o *objects) error {
		i := slices.IndexFunc(o.placements, func(p level.Placement) bool { return p.ID == id })
		if i < 0 {
			return fmt.Errorf("no placement %d", id)
		}
		o.placements[i].Layer = layer
		return nil
	})
	if err != nil {
		return fmt.Errorf("set placement layer: %w", err)
	}
	return nil
}
