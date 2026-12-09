package level

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"unicode/utf8"
)

const (
	// MaxPrefabs is the largest number of prefabs in a library.
	MaxPrefabs = 64
	// MaxPrefabSide is the largest width or height of a prefab in cells.
	MaxPrefabSide = 64
	// MaxPrefabObjects is the largest number of placements, zones, or surfaces
	// in one prefab.
	MaxPrefabObjects = 256
)

// Prefab is a named group of placements, zones, and surfaces with positions
// relative to its upper-left cell, as in the prefab library of
// specs/prefab-library-v1.md. Its objects have no IDs.
type Prefab struct {
	Name          string
	Width, Height int
	Placements    []Placement
	Zones         []Zone
	Ground        []Surface
}

// Check reports the first rule the prefab breaks: a valid name, a size of
// 1–MaxPrefabSide, at most MaxPrefabObjects of each kind of object and at least
// one object, every object inside the rectangle with the rules of version 4,
// and no two placements in one cell. Object errors name the object by its
// one-based position in its list, which stands in for the ID.
func (p Prefab) Check() error {
	if !validKind(p.Name) {
		return fmt.Errorf("prefab name %.32q must be 1–32 bytes of [a-z][a-z0-9_]*", p.Name)
	}
	if p.Width < 1 || p.Width > MaxPrefabSide || p.Height < 1 || p.Height > MaxPrefabSide {
		return fmt.Errorf("prefab %q: size must be 1–%d cells on each side", p.Name, MaxPrefabSide)
	}
	if len(p.Placements) > MaxPrefabObjects || len(p.Zones) > MaxPrefabObjects ||
		len(p.Ground) > MaxPrefabObjects {
		return fmt.Errorf("prefab %q: at most %d placements, zones, and surfaces are allowed",
			p.Name, MaxPrefabObjects)
	}
	if len(p.Placements)+len(p.Zones)+len(p.Ground) == 0 {
		return fmt.Errorf("prefab %q: it needs at least one object", p.Name)
	}
	if err := p.checkObjects(); err != nil {
		return fmt.Errorf("prefab %q: %w", p.Name, err)
	}
	return nil
}

func (p Prefab) checkObjects() error {
	layer := func(name string) error {
		if name != "" && !validKind(name) {
			return errors.New("invalid layer name")
		}
		return nil
	}
	occupied := make(map[[2]int]uint32, len(p.Placements))
	for i, pl := range p.Placements {
		pl.ID = uint32(i + 1) // #nosec G115 -- At most MaxPrefabObjects entries.
		if err := errors.Join(pl.Check(p.Width, p.Height), layer(pl.Layer)); err != nil {
			return err
		}
		if pl.Props != (Props{}) {
			return fmt.Errorf("placement ID %d: a prefab does not carry props", pl.ID)
		}
		cell := [2]int{pl.X, pl.Y}
		if first, ok := occupied[cell]; ok {
			return fmt.Errorf(
				"placement ID %d: cell (%d, %d) is occupied by placement ID %d and a cell holds at most one placement",
				pl.ID,
				pl.X,
				pl.Y,
				first,
			)
		}
		occupied[cell] = pl.ID
	}
	for i, z := range p.Zones {
		z.ID = uint32(i + 1) // #nosec G115 -- At most MaxPrefabObjects entries.
		if err := errors.Join(z.Check(p.Width, p.Height), layer(z.Layer)); err != nil {
			return err
		}
	}
	for i, s := range p.Ground {
		s.ID = uint32(i + 1) // #nosec G115 -- At most MaxPrefabObjects entries.
		if err := errors.Join(s.Check(p.Width, p.Height), layer(s.Layer)); err != nil {
			return err
		}
	}
	return nil
}

// CheckPrefabs reports the first rule a library of prefabs breaks: at most
// MaxPrefabs prefabs, each valid, with unique names.
func CheckPrefabs(prefabs []Prefab) error {
	if len(prefabs) > MaxPrefabs {
		return fmt.Errorf("at most %d prefabs are allowed", MaxPrefabs)
	}
	for i, p := range prefabs {
		if err := p.Check(); err != nil {
			return err
		}
		if slices.ContainsFunc(prefabs[:i], func(q Prefab) bool { return q.Name == p.Name }) {
			return fmt.Errorf("duplicate prefab name %q", p.Name)
		}
	}
	return nil
}

// DecodePrefabs reads exactly one version 1 prefab library, including trailing
// whitespace, and returns its prefabs in file order. It does not close r. On
// error it returns no prefabs.
func DecodePrefabs(r io.Reader) ([]Prefab, error) {
	data, err := io.ReadAll(io.LimitReader(r, MaxBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read prefab library: %w", err)
	}
	if len(data) > MaxBytes {
		return nil, fmt.Errorf("prefab library exceeds %d bytes", MaxBytes)
	}
	if !utf8.Valid(data) {
		return nil, errors.New("prefab library must be UTF-8")
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	var prefabs []Prefab
	if err := readObject(d, []string{"version", "prefabs"}, 2, func(field string) error {
		if field == "version" {
			if n, err := readUint(d, 32); err != nil || n != 1 {
				return errors.New("unsupported prefab library version (want 1)")
			}
			return nil
		}
		var err error
		prefabs, err = readPrefabs(d)
		return err
	}); err != nil {
		return nil, fmt.Errorf("prefab library: %w", err)
	}
	if _, err := d.Token(); !errors.Is(err, io.EOF) {
		if err != nil {
			return nil, fmt.Errorf("prefab library trailing data: %w", err)
		}
		return nil, errors.New("prefab library has a second JSON value")
	}
	if err := CheckPrefabs(prefabs); err != nil {
		return nil, err
	}
	return prefabs, nil
}

func readPrefabs(d *json.Decoder) ([]Prefab, error) {
	if err := delimiter(d, '['); err != nil {
		return nil, err
	}
	var prefabs []Prefab
	for d.More() {
		if len(prefabs) == MaxPrefabs {
			return nil, fmt.Errorf("at most %d prefabs are allowed", MaxPrefabs)
		}
		p, err := readPrefab(d)
		if err != nil {
			return nil, fmt.Errorf("prefab %d: %w", len(prefabs), err)
		}
		prefabs = append(prefabs, p)
	}
	return prefabs, delimiter(d, ']')
}

func readPrefab(d *json.Decoder) (Prefab, error) {
	var p Prefab
	err := readObject(
		d,
		[]string{"name", "width", "height", "placements", "zones", "ground"},
		6,
		func(field string) error {
			var err error
			switch field {
			case "name":
				p.Name, err = readString(d)
			case "width", "height":
				var n uint64
				n, err = readUint(d, 8)
				if field == "width" {
					p.Width = int(n) // #nosec G115 -- readUint enforced eight bits.
				} else {
					p.Height = int(n) // #nosec G115 -- readUint enforced eight bits.
				}
			case "placements":
				p.Placements, err = readPrefabList(d, placementFields, 3, func(o prefabObject) Placement {
					return Placement{Kind: o.Kind, X: o.X, Y: o.Y, Layer: o.Layer}
				})
			case "zones":
				p.Zones, err = readPrefabList(d, zoneFields, 8, func(o prefabObject) Zone {
					return Zone{
						Kind: o.Kind, Role: Role(o.Role), X: o.X, Y: o.Y, W: o.W, H: o.H,
						Bottom: o.Bottom, Top: o.Top, Layer: o.Layer,
					}
				})
			case "ground":
				p.Ground, err = readPrefabList(d, surfaceFields, 8, func(o prefabObject) Surface {
					return Surface{
						Kind: SurfaceKind(o.Kind), X: o.X, Y: o.Y, W: o.W, H: o.H,
						Low: o.Low, High: o.High, OneWay: o.OneWay, Layer: o.Layer,
					}
				})
			}
			return err
		},
	)
	return p, err
}

// The field lists put the required fields first, as readObject wants.
var (
	placementFields = []string{"kind", "x", "y", "layer"}
	zoneFields      = []string{"kind", "role", "x", "y", "w", "h", "bottom", "top", "layer"}
	surfaceFields   = []string{"kind", "x", "y", "w", "h", "low", "high", "one_way", "layer"}
)

// prefabObject holds any field of a prefab placement, zone, or surface.
type prefabObject struct {
	Kind, Role, Layer       string
	X, Y, W, H, Bottom, Top int
	Low, High               int
	OneWay                  bool
}

func readPrefabList[T any](
	d *json.Decoder,
	fields []string,
	required int,
	convert func(prefabObject) T,
) ([]T, error) {
	if err := delimiter(d, '['); err != nil {
		return nil, err
	}
	list := []T{}
	for d.More() {
		if len(list) == MaxPrefabObjects {
			return nil, fmt.Errorf("at most %d objects are allowed", MaxPrefabObjects)
		}
		var o prefabObject
		ints := map[string]*int{
			"x": &o.X, "y": &o.Y, "w": &o.W, "h": &o.H,
			"bottom": &o.Bottom, "top": &o.Top, "low": &o.Low, "high": &o.High,
		}
		err := readObject(d, fields, required, func(field string) error {
			var err error
			switch field {
			case "kind":
				o.Kind, err = readString(d)
			case "role":
				o.Role, err = readString(d)
			case "layer":
				o.Layer, err = readLayerName(d)
			case "one_way":
				var token json.Token
				if token, err = d.Token(); err != nil {
					return fmt.Errorf("read boolean: %w", err)
				}
				value, ok := token.(bool)
				if !ok {
					return errors.New("expected true or false")
				}
				o.OneWay = value
			default:
				var n uint64
				if n, err = readUint(d, 15); err == nil {
					*ints[field] = int(n) // #nosec G115 -- readUint enforced 15 bits.
				}
			}
			return err
		})
		if err != nil {
			return nil, fmt.Errorf("object %d: %w", len(list), err)
		}
		list = append(list, convert(o))
	}
	return list, delimiter(d, ']')
}

// EncodePrefabs validates the library and returns UTF-8 JSON in a stable field
// order, so equal content gives equal bytes. It returns no bytes on a
// validation failure. The caller owns the returned bytes.
func EncodePrefabs(prefabs []Prefab) ([]byte, error) {
	if err := CheckPrefabs(prefabs); err != nil {
		return nil, err
	}
	data := []byte("{\n  \"version\": 1,\n  \"prefabs\": [")
	for i, p := range prefabs {
		if i != 0 {
			data = append(data, ',')
		}
		data = append(data, "\n    {\n      \"name\": \""...)
		data = append(data, p.Name...)
		data = append(data, "\",\n      \"width\": "...)
		data = strconv.AppendInt(data, int64(p.Width), 10)
		data = append(data, ",\n      \"height\": "...)
		data = strconv.AppendInt(data, int64(p.Height), 10)
		data = append(data, ",\n      \"placements\": ["...)
		for j, pl := range p.Placements {
			data = openObject(data, j)
			data = append(data, "\"kind\": \""...)
			data = append(data, pl.Kind...)
			data = append(data, '"')
			data = appendInts(data, []field{{"x", pl.X}, {"y", pl.Y}})
			data = appendLayer(data, pl.Layer)
			data = append(data, '}')
		}
		data = closeList(data, len(p.Placements))
		data = append(data, ",\n      \"zones\": ["...)
		for j, z := range p.Zones {
			data = openObject(data, j)
			data = append(data, "\"kind\": \""...)
			data = append(data, z.Kind...)
			data = append(data, "\", \"role\": \""...)
			data = append(data, z.Role...)
			data = append(data, '"')
			data = appendInts(data, []field{
				{"x", z.X}, {"y", z.Y}, {"w", z.W}, {"h", z.H}, {"bottom", z.Bottom}, {"top", z.Top},
			})
			data = appendLayer(data, z.Layer)
			data = append(data, '}')
		}
		data = closeList(data, len(p.Zones))
		data = append(data, ",\n      \"ground\": ["...)
		for j, s := range p.Ground {
			data = openObject(data, j)
			data = append(data, "\"kind\": \""...)
			data = append(data, s.Kind...)
			data = append(data, '"')
			data = appendInts(data, []field{
				{"x", s.X}, {"y", s.Y}, {"w", s.W}, {"h", s.H}, {"low", s.Low}, {"high", s.High},
			})
			data = append(data, ", \"one_way\": "...)
			data = strconv.AppendBool(data, s.OneWay)
			data = appendLayer(data, s.Layer)
			data = append(data, '}')
		}
		data = closeList(data, len(p.Ground))
		data = append(data, "\n    }"...)
	}
	if len(prefabs) != 0 {
		data = append(data, "\n  "...)
	}
	data = append(data, "]\n}\n"...)
	if len(data) > MaxBytes {
		return nil, errors.New("encoded prefab library exceeds the byte limit")
	}
	return data, nil
}

func openObject(data []byte, index int) []byte {
	if index != 0 {
		data = append(data, ',')
	}
	return append(data, "\n        {"...)
}

func closeList(data []byte, n int) []byte {
	if n != 0 {
		data = append(data, "\n      "...)
	}
	return append(data, ']')
}
