package level

import (
	"errors"
	"fmt"
	"strconv"
)

// Document is the typed content of a level. EncodeDocument writes it, and Check
// applies every rule of reading to it, so an editor can refuse what a reader would.
type Document struct {
	Rows       []string
	Placements []Placement // A placement with Props makes the level version 6.
	Zones      []Zone
	Sight      int // Sight radius in cells; zero means the level sets none.
	Ground     []Surface
	Layers     []string
	Tiles      []TileLayer // Named per-cell integer grids; each is as large as Rows.
	Anywhere   []string    // Placement kinds allowed on any cell, walls included.
	Props      Props       // The level's own properties; any make the level version 7.
}

// Check reports the first rule that a reader would reject the document for.
func (doc Document) Check() error {
	if len(doc.Rows) == 0 || len(doc.Rows) > maxSide {
		return fmt.Errorf("board must have 1–%d rows", maxSide)
	}
	if len(doc.Placements) > maxPlacements {
		return fmt.Errorf("at most %d placements are allowed", maxPlacements)
	}
	if len(doc.Zones) > maxZones {
		return fmt.Errorf("at most %d zones are allowed", maxZones)
	}
	if len(doc.Ground) > MaxSurfaces {
		return fmt.Errorf("at most %d surfaces are allowed", MaxSurfaces)
	}
	width := len(doc.Rows[0])
	for y, row := range doc.Rows {
		if err := checkRow(row, y, width); err != nil {
			return err
		}
	}
	if doc.Sight != 0 {
		if err := checkSight(doc.Sight); err != nil {
			return err
		}
	}
	return doc.board().check()
}

func (doc Document) board() Board {
	return Board{
		rows: doc.Rows, placements: doc.Placements, zones: doc.Zones, sight: doc.Sight,
		ground: doc.Ground, layers: doc.Layers, tiles: doc.Tiles, anywhere: doc.Anywhere,
		props: doc.Props,
	}
}

// Encode validates terrain, placements, and zones and returns UTF-8 JSON in a
// stable field order. It writes version 1 when there are no zones, so a level
// that uses no new feature stays readable by every tool, and version 2
// otherwise. It preserves the supplied row, placement, and zone order, does not
// modify any slice, and returns no bytes on validation failure. The caller owns
// the returned bytes.
func Encode(rows []string, placements []Placement, zones []Zone) ([]byte, error) {
	return EncodeDocument(Document{Rows: rows, Placements: placements, Zones: zones})
}

// EncodeSight is Encode with a sight radius. A radius of 0 means the level sets
// none and gives Encode's output; a radius from 1 to vision.MaxRadius writes
// version 3 with a sight object, where every sight_block zone must be a trigger.
// A version 3 level always writes its zones array, even when it is empty.
func EncodeSight(rows []string, placements []Placement, zones []Zone, radius int) ([]byte, error) {
	return EncodeDocument(Document{Rows: rows, Placements: placements, Zones: zones, Sight: radius})
}

// EncodeDocument validates the document and writes the lowest version that
// holds it: version 7 if the level has props, version 6 if a placement has props, version 5 if it
// has a tile layer
// or an anywhere kind, version 4 if it has a surface, a layer, or an object with a
// layer; otherwise 3 with a sight radius, 2 with a zone, and 1 for terrain and
// placements alone. It does not modify the document and returns no bytes on a
// validation failure.
func EncodeDocument(doc Document) ([]byte, error) {
	if err := doc.Check(); err != nil {
		return nil, err
	}
	rows, placements, zones, sight := doc.Rows, doc.Placements, doc.Zones, doc.Sight
	width := len(rows[0])
	v7 := doc.Props != Props{}
	v6 := v7 || doc.board().hasProps()
	v5 := v6 || len(doc.Tiles) != 0 || len(doc.Anywhere) != 0
	v4 := v5 || len(doc.Ground) != 0 || len(doc.Layers) != 0 || doc.board().hasLayerField()

	// Validation limits rows, kinds, roles, and layers to ASCII that needs no JSON
	// escaping. Reserve the maximum per entry so emission never grows the buffer.
	propBytes := len(doc.Props.text) + 16
	for _, p := range placements {
		propBytes += len(p.Props.text) + 12
	}
	data := make([]byte, 0, propBytes+128+len(rows)*(width+8)+len(placements)*128+len(zones)*200+
		len(
			doc.Ground,
		)*200+len(doc.Layers)*36+len(doc.Tiles)*(len(rows)*(width+8)+64)+len(doc.Anywhere)*36)
	version := byte('1')
	switch {
	case v7:
		version = '7'
	case v6:
		version = '6'
	case v5:
		version = '5'
	case v4:
		version = '4'
	case sight != 0:
		version = '3'
	case len(zones) != 0:
		version = '2'
	}
	data = append(data, "{\n  \"version\": "...)
	data = append(data, version)
	data = append(data, ",\n  \"rows\": ["...)
	for i, row := range rows {
		if i != 0 {
			data = append(data, ',')
		}
		data = append(data, "\n    \""...)
		data = append(data, row...)
		data = append(data, '"')
	}
	data = append(data, "\n  ],\n  \"placements\": ["...)
	for i, p := range placements {
		if i != 0 {
			data = append(data, ',')
		}
		data = append(data, "\n    {\"id\": "...)
		data = strconv.AppendUint(data, uint64(p.ID), 10)
		data = append(data, ", \"kind\": \""...)
		data = append(data, p.Kind...)
		data = append(data, "\", \"x\": "...)
		data = strconv.AppendInt(data, int64(p.X), 10)
		data = append(data, ", \"y\": "...)
		data = strconv.AppendInt(data, int64(p.Y), 10)
		data = appendLayer(data, p.Layer)
		data = appendProps(data, p.Props)
		data = append(data, '}')
	}
	if len(placements) != 0 {
		data = append(data, "\n  "...)
	}
	data = append(data, ']')
	if len(zones) != 0 || sight != 0 || v4 {
		data = append(data, ",\n  \"zones\": ["...)
		for i, z := range zones {
			if i != 0 {
				data = append(data, ',')
			}
			data = append(data, "\n    {\"id\": "...)
			data = strconv.AppendUint(data, uint64(z.ID), 10)
			data = append(data, ", \"kind\": \""...)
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
		if len(zones) != 0 {
			data = append(data, "\n  "...)
		}
		data = append(data, ']')
	}
	if sight != 0 {
		data = append(data, ",\n  \"sight\": {\"radius\": "...)
		data = strconv.AppendInt(data, int64(sight), 10)
		data = append(data, '}')
	}
	if len(doc.Ground) != 0 {
		data = append(data, ",\n  \"ground\": ["...)
		for i, s := range doc.Ground {
			if i != 0 {
				data = append(data, ',')
			}
			data = append(data, "\n    {\"id\": "...)
			data = strconv.AppendUint(data, uint64(s.ID), 10)
			data = append(data, ", \"kind\": \""...)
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
		data = append(data, "\n  ]"...)
	}
	if len(doc.Layers) != 0 {
		data = append(data, ",\n  \"layers\": ["...)
		for i, name := range doc.Layers {
			if i != 0 {
				data = append(data, ", "...)
			}
			data = append(data, '"')
			data = append(data, name...)
			data = append(data, '"')
		}
		data = append(data, ']')
	}
	if len(doc.Tiles) != 0 {
		data = appendTiles(data, doc.Tiles)
	}
	if len(doc.Anywhere) != 0 {
		data = appendAnywhere(data, doc.Anywhere)
	}
	if v7 {
		data = appendRootProps(data, doc.Props)
	}
	data = append(data, "\n}\n"...)
	if len(data) > MaxBytes {
		return nil, errors.New("encoded level exceeds the byte limit")
	}
	return data, nil
}

type field struct {
	name  string
	value int
}

func appendInts(data []byte, fields []field) []byte {
	for _, f := range fields {
		data = append(data, ", \""...)
		data = append(data, f.name...)
		data = append(data, "\": "...)
		data = strconv.AppendInt(data, int64(f.value), 10)
	}
	return data
}

func appendLayer(data []byte, layer string) []byte {
	if layer == "" {
		return data
	}
	data = append(data, ", \"layer\": \""...)
	data = append(data, layer...)
	return append(data, '"')
}
