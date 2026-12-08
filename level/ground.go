package level

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
)

const (
	// MaxSurfaces is the largest number of ground surfaces in a level.
	MaxSurfaces = 1024
	// MaxLayers is the largest number of layers in a level.
	MaxLayers = 16
	// MaxSurfaceHeight is the largest surface height in whole projected pixels,
	// the limit of engine/collide.
	MaxSurfaceHeight = 32767
)

// SurfaceKind is the shape of a ground surface, as in engine/collide.
type SurfaceKind string

const (
	// SurfaceFlat has one height, Low, which must equal High.
	SurfaceFlat SurfaceKind = "flat"
	// SurfaceRampPosX rises from Low at its first column to High at its last.
	SurfaceRampPosX SurfaceKind = "ramp_pos_x"
	// SurfaceRampNegX rises from Low at its last column to High at its first.
	SurfaceRampNegX SurfaceKind = "ramp_neg_x"
	// SurfaceRampPosY rises from Low at its first row to High at its last.
	SurfaceRampPosY SurfaceKind = "ramp_pos_y"
	// SurfaceRampNegY rises from Low at its last row to High at its first.
	SurfaceRampNegY SurfaceKind = "ramp_neg_y"
)

// Ramp reports whether the kind is one of the four ramps.
func (k SurfaceKind) Ramp() bool {
	return k == SurfaceRampPosX || k == SurfaceRampNegX ||
		k == SurfaceRampPosY || k == SurfaceRampNegY
}

func (k SurfaceKind) valid() bool { return k == SurfaceFlat || k.Ramp() }

// Surface is a rectangle of whole cells, [X, X+W) × [Y, Y+H), with a height in
// whole projected pixels. A level only states it: engine/collide gives it
// meaning through collide.LevelGround.
type Surface struct {
	Kind       SurfaceKind
	ID         uint32
	X, Y, W, H int
	Low, High  int
	OneWay     bool
	Layer      string // A name from the level's layers; empty means none.
}

// Check reports whether the surface is valid on a board of width × height
// cells: a positive ID, a known kind, a rectangle inside the board, and heights
// that suit the kind. It does not check that the ID is unique or the layer exists.
func (s Surface) Check(width, height int) error {
	if s.ID == 0 {
		return errors.New("surface ID must be positive")
	}
	if !s.Kind.valid() {
		return fmt.Errorf("surface ID %d: unknown kind %.32q", s.ID, s.Kind)
	}
	if s.W < 1 || s.H < 1 || s.X < 0 || s.Y < 0 || s.X+s.W > width || s.Y+s.H > height {
		return fmt.Errorf("surface ID %d: cells (%d, %d) to (%d, %d) are not inside the %d × %d board",
			s.ID, s.X, s.Y, s.X+s.W-1, s.Y+s.H-1, width, height)
	}
	if s.Low < 0 || s.High > MaxSurfaceHeight {
		return fmt.Errorf("surface ID %d: heights must be 0–%d", s.ID, MaxSurfaceHeight)
	}
	if s.Kind == SurfaceFlat && s.High != s.Low {
		return fmt.Errorf("surface ID %d: a flat surface needs high equal to low", s.ID)
	}
	if s.Kind.Ramp() && s.High <= s.Low {
		return fmt.Errorf("surface ID %d: a ramp needs high above low", s.ID)
	}
	return nil
}

func readGround(d *json.Decoder) ([]Surface, error) {
	if err := delimiter(d, '['); err != nil {
		return nil, err
	}
	var ground []Surface
	for d.More() {
		if len(ground) == MaxSurfaces {
			return nil, fmt.Errorf("at most %d surfaces are allowed", MaxSurfaces)
		}
		s, err := readSurface(d)
		if err != nil {
			return nil, fmt.Errorf("surface %d: %w", len(ground), err)
		}
		ground = append(ground, s)
	}
	return ground, delimiter(d, ']')
}

func readSurface(d *json.Decoder) (Surface, error) {
	var s Surface
	fields := []string{"id", "kind", "x", "y", "w", "h", "low", "high", "one_way", "layer"}
	err := readObject(d, fields, len(fields)-1, func(field string) error {
		switch field {
		case "kind":
			text, err := readString(d)
			s.Kind = SurfaceKind(text)
			return err
		case "layer":
			layer, err := readLayerName(d)
			s.Layer = layer
			return err
		case "one_way":
			token, err := d.Token()
			if err != nil {
				return fmt.Errorf("read boolean: %w", err)
			}
			value, ok := token.(bool)
			if !ok {
				return errors.New("expected true or false")
			}
			s.OneWay = value
			return nil
		}
		// Each width is just enough for the largest valid value of its field.
		bits := 15
		switch field {
		case "id":
			bits = 32
		case "x", "y":
			bits = 7
		case "w", "h":
			bits = 8
		}
		n, err := readUint(d, bits)
		if err != nil {
			return err
		}
		// #nosec G115 -- readUint enforced the width above, and every width fits an int.
		v := int(n)
		switch field {
		case "id":
			s.ID = uint32(n) // #nosec G115 -- readUint enforced 32 bits for ID.
		case "x":
			s.X = v
		case "y":
			s.Y = v
		case "w":
			s.W = v
		case "h":
			s.H = v
		case "low":
			s.Low = v
		case "high":
			s.High = v
		}
		return nil
	})
	return s, err
}

func readLayers(d *json.Decoder) ([]string, error) {
	if err := delimiter(d, '['); err != nil {
		return nil, err
	}
	var layers []string
	for d.More() {
		if len(layers) == MaxLayers {
			return nil, fmt.Errorf("at most %d layers are allowed", MaxLayers)
		}
		name, err := readLayerName(d)
		if err != nil {
			return nil, fmt.Errorf("layer %d: %w", len(layers), err)
		}
		layers = append(layers, name)
	}
	return layers, delimiter(d, ']')
}

// readLayerName reads a string and rejects an empty or malformed name, so that
// the empty string always means "no layer".
func readLayerName(d *json.Decoder) (string, error) {
	name, err := readString(d)
	if err != nil {
		return "", err
	}
	if !validKind(name) {
		return "", errors.New("invalid layer name")
	}
	return name, nil
}

func (b Board) hasLayerField() bool {
	for _, p := range b.placements {
		if p.Layer != "" {
			return true
		}
	}
	for _, z := range b.zones {
		if z.Layer != "" {
			return true
		}
	}
	for _, s := range b.ground {
		if s.Layer != "" {
			return true
		}
	}
	return false
}

// check applies every rule of reading to a board.
func (b Board) check() error {
	if err := b.checkPlacements(); err != nil {
		return err
	}
	if err := b.checkZones(); err != nil {
		return err
	}
	if err := b.checkGround(); err != nil {
		return err
	}
	if err := b.checkLayers(); err != nil {
		return err
	}
	return b.checkTiles()
}

func (b Board) checkGround() error {
	if len(b.ground) > MaxSurfaces {
		return fmt.Errorf("at most %d surfaces are allowed", MaxSurfaces)
	}
	width, height := b.Size()
	ids := make(map[uint32]struct{}, len(b.ground))
	for _, s := range b.ground {
		if err := s.Check(width, height); err != nil {
			return err
		}
		if _, ok := ids[s.ID]; ok {
			return fmt.Errorf("duplicate surface ID %d", s.ID)
		}
		ids[s.ID] = struct{}{}
	}
	return nil
}

func (b Board) checkLayers() error {
	if len(b.layers) > MaxLayers {
		return fmt.Errorf("at most %d layers are allowed", MaxLayers)
	}
	for i, name := range b.layers {
		if !validKind(name) {
			return fmt.Errorf("layer %d: invalid layer name", i)
		}
		if slices.Contains(b.layers[:i], name) {
			return fmt.Errorf("duplicate layer %q", name)
		}
	}
	check := func(kind string, id uint32, layer string) error {
		if layer != "" && !slices.Contains(b.layers, layer) {
			return fmt.Errorf("%s ID %d: layer %q is not in the level's layers", kind, id, layer)
		}
		return nil
	}
	for _, p := range b.placements {
		if err := check("placement", p.ID, p.Layer); err != nil {
			return err
		}
	}
	for _, z := range b.zones {
		if err := check("zone", z.ID, z.Layer); err != nil {
			return err
		}
	}
	for _, s := range b.ground {
		if err := check("surface", s.ID, s.Layer); err != nil {
			return err
		}
	}
	return nil
}
