package level

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
)

const (
	// MaxTileLayers is the largest number of tile layers in a level.
	MaxTileLayers = 8
	// MaxTile is the largest value of a tile cell. A cell holds one of 62 values, 0 to 61.
	MaxTile = 61
	// MaxAnywhere is the largest number of placement kinds that a level lists as allowed on any cell.
	MaxAnywhere = 16

	// Digits, then lowercase letters, then uppercase letters: the character of value v is
	// tileAlphabet[v], so a row of a tile layer is as wide as the board and readable in a diff.
	tileAlphabet = "0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ"
)

// TileLayer is a named grid of small integers, one per ground cell, such as the terrain of a
// map: water, trees, or traps. Each row is one string as wide as the board, and a character
// holds a value from 0 to [MaxTile]: '0' to '9' are 0 to 9, 'a' to 'z' are 10 to 35, and
// 'A' to 'Z' are 36 to 61. What a value means is the game's. [TileRow] builds a row from values.
type TileLayer struct {
	Name string // The shape of a kind, unique among the level's tile layers.
	Rows []string
}

// TileRow returns the row string of values. A value above [MaxTile] becomes a byte that
// [Document.Check] rejects, so a generator does not need to test each value.
func TileRow(values []uint8) string {
	row := make([]byte, len(values))
	for i, v := range values {
		row[i] = '!'
		if v <= MaxTile {
			row[i] = tileAlphabet[v]
		}
	}
	return string(row)
}

func tileValue(c byte) int {
	switch {
	case c >= '0' && c <= '9':
		return int(c - '0')
	case c >= 'a' && c <= 'z':
		return int(c-'a') + 10
	case c >= 'A' && c <= 'Z':
		return int(c-'A') + 36
	}
	return -1
}

// Tiles is a read-only view of one tile layer of a [Board]. The zero Tiles is empty.
type Tiles struct{ rows []string }

// At returns the value of the cell, from 0 to [MaxTile], and false outside the board.
func (t Tiles) At(x, y int) (value int, ok bool) {
	if y < 0 || y >= len(t.rows) || x < 0 || x >= len(t.rows[y]) {
		return 0, false
	}
	return tileValue(t.rows[y][x]), true
}

// Rows returns a copy of the layer's row strings, in the form [TileLayer] holds them.
func (t Tiles) Rows() []string { return slices.Clone(t.rows) }

// TileLayers returns a copy of the names of the tile layers in document order. Only a version 5
// level has any.
func (b Board) TileLayers() []string {
	names := make([]string, len(b.tiles))
	for i, t := range b.tiles {
		names[i] = t.Name
	}
	return names
}

// Tiles returns the tile layer of that name and whether the level has one.
func (b Board) Tiles(name string) (Tiles, bool) {
	for _, t := range b.tiles {
		if t.Name == name {
			return Tiles{t.Rows}, true
		}
	}
	return Tiles{}, false
}

// Anywhere returns a copy of the placement kinds that the level allows on any cell, walls
// included, in document order. Only a version 5 level has any. Every other kind needs a
// walkable cell.
func (b Board) Anywhere() []string { return slices.Clone(b.anywhere) }

func readTiles(d *json.Decoder) ([]TileLayer, error) {
	if err := delimiter(d, '['); err != nil {
		return nil, err
	}
	var layers []TileLayer
	for d.More() {
		if len(layers) == MaxTileLayers {
			return nil, fmt.Errorf("at most %d tile layers are allowed", MaxTileLayers)
		}
		layer, err := readTileLayer(d)
		if err != nil {
			return nil, fmt.Errorf("tile layer %d: %w", len(layers), err)
		}
		layers = append(layers, layer)
	}
	return layers, delimiter(d, ']')
}

func readTileLayer(d *json.Decoder) (TileLayer, error) {
	var layer TileLayer
	err := readObject(d, []string{"name", "rows"}, 2, func(field string) error {
		var err error
		if field == "name" {
			layer.Name, err = readLayerName(d)
		} else {
			layer.Rows, err = readTileRows(d)
		}
		return err
	})
	return layer, err
}

// readTileRows bounds the rows and their width as the board's own rows are, before the board's
// size is known. check compares them with the board and checks every character.
func readTileRows(d *json.Decoder) ([]string, error) {
	if err := delimiter(d, '['); err != nil {
		return nil, err
	}
	var rows []string
	for d.More() {
		if len(rows) == maxSide {
			return nil, fmt.Errorf("at most %d rows are allowed", maxSide)
		}
		row, err := readString(d)
		if err != nil {
			return nil, fmt.Errorf("row %d: %w", len(rows), err)
		}
		if len(row) > maxSide {
			return nil, fmt.Errorf("row %d is longer than %d cells", len(rows), maxSide)
		}
		rows = append(rows, row)
	}
	return rows, delimiter(d, ']')
}

func readAnywhere(d *json.Decoder) ([]string, error) {
	if err := delimiter(d, '['); err != nil {
		return nil, err
	}
	var kinds []string
	for d.More() {
		if len(kinds) == MaxAnywhere {
			return nil, fmt.Errorf("at most %d kinds are allowed", MaxAnywhere)
		}
		kind, err := readString(d)
		if err != nil {
			return nil, fmt.Errorf("kind %d: %w", len(kinds), err)
		}
		kinds = append(kinds, kind)
	}
	return kinds, delimiter(d, ']')
}

func (b Board) checkTiles() error {
	if len(b.tiles) > MaxTileLayers {
		return fmt.Errorf("at most %d tile layers are allowed", MaxTileLayers)
	}
	width, height := b.Size()
	for i, t := range b.tiles {
		if !validKind(t.Name) {
			return fmt.Errorf("tile layer %d: invalid layer name", i)
		}
		if slices.ContainsFunc(b.tiles[:i], func(o TileLayer) bool { return o.Name == t.Name }) {
			return fmt.Errorf("duplicate tile layer %q", t.Name)
		}
		if len(t.Rows) != height {
			return fmt.Errorf(
				"tile layer %q: has %d rows and the board has %d",
				t.Name,
				len(t.Rows),
				height,
			)
		}
		for y, row := range t.Rows {
			if len(row) != width {
				return fmt.Errorf(
					"tile layer %q: row %d has %d cells and the board is %d wide",
					t.Name, y, len(row), width,
				)
			}
			for x := range len(row) {
				if tileValue(row[x]) < 0 {
					return fmt.Errorf(
						"tile layer %q: cell (%d, %d): byte 0x%02x is not a tile value; a row holds 0-9, a-z, and A-Z",
						t.Name,
						x,
						y,
						row[x],
					)
				}
			}
		}
	}
	return b.checkAnywhere()
}

func (b Board) checkAnywhere() error {
	if len(b.anywhere) > MaxAnywhere {
		return fmt.Errorf("at most %d anywhere kinds are allowed", MaxAnywhere)
	}
	for i, kind := range b.anywhere {
		if !validKind(kind) {
			return fmt.Errorf("anywhere kind %d: invalid kind identifier", i)
		}
		if slices.Contains(b.anywhere[:i], kind) {
			return errors.New("duplicate anywhere kind " + kind)
		}
	}
	return nil
}

func appendTiles(data []byte, tiles []TileLayer) []byte {
	data = append(data, ",\n  \"tiles\": ["...)
	for i, t := range tiles {
		if i != 0 {
			data = append(data, ',')
		}
		data = append(data, "\n    {\"name\": \""...)
		data = append(data, t.Name...)
		data = append(data, "\", \"rows\": ["...)
		for j, row := range t.Rows {
			if j != 0 {
				data = append(data, ',')
			}
			data = append(data, "\n      \""...)
			data = append(data, row...)
			data = append(data, '"')
		}
		data = append(data, "\n    ]}"...)
	}
	return append(data, "\n  ]"...)
}

func appendAnywhere(data []byte, kinds []string) []byte {
	data = append(data, ",\n  \"anywhere\": ["...)
	for i, kind := range kinds {
		if i != 0 {
			data = append(data, ", "...)
		}
		data = append(data, '"')
		data = append(data, kind...)
		data = append(data, '"')
	}
	return append(data, ']')
}
