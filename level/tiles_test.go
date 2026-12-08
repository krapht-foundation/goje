package level_test

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	"github.com/krapht-foundation/goje/level"
)

func tileDoc() level.Document {
	return level.Document{
		Rows: []string{".#.", "..."},
		Placements: []level.Placement{
			{ID: 1, Kind: "stairs", X: 1, Y: 0},
			{ID: 2, Kind: "orc", X: 0, Y: 1},
		},
		Tiles: []level.TileLayer{
			{Name: "terrain", Rows: []string{"09a", "zAZ"}},
			{Name: "traps", Rows: []string{"000", "010"}},
		},
		Anywhere: []string{"stairs"},
	}
}

func TestTileLayersRoundTripAndRead(t *testing.T) {
	data, err := level.EncodeDocument(tileDoc())
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(data, []byte(`"version": 5`)) {
		t.Fatalf("tile layers must write version 5:\n%s", data)
	}
	board, err := level.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if board.Version() != 5 || !slices.Equal(board.TileLayers(), []string{"terrain", "traps"}) ||
		!slices.Equal(board.Anywhere(), []string{"stairs"}) {
		t.Fatalf(
			"version %d, layers %v, anywhere %v",
			board.Version(),
			board.TileLayers(),
			board.Anywhere(),
		)
	}
	terrain, ok := board.Tiles("terrain")
	if !ok {
		t.Fatal("no terrain layer")
	}
	for i, want := range []int{0, 9, 10, 35, 36, 61} {
		got, ok := terrain.At(i%3, i/3)
		if !ok || got != want {
			t.Errorf("terrain cell %d: got %d, %v, want %d", i, got, ok, want)
		}
	}
	if _, ok := terrain.At(3, 0); ok {
		t.Error("a cell right of the board has a value")
	}
	if _, ok := terrain.At(0, -1); ok {
		t.Error("a cell above the board has a value")
	}
	if _, ok := board.Tiles("missing"); ok {
		t.Error("a missing layer was found")
	}
	again, err := level.EncodeDocument(level.Document{
		Rows: []string{".#.", "..."}, Placements: slices.Collect(board.Placements()),
		Tiles: tileDoc().Tiles, Anywhere: board.Anywhere(),
	})
	if err != nil || !bytes.Equal(again, data) {
		t.Fatalf("re-encoding changed the bytes: %v", err)
	}
}

func TestTileRowValues(t *testing.T) {
	values := make([]uint8, level.MaxTile+1)
	for i := range values {
		values[i] = uint8(i)
	}
	doc := level.Document{
		Rows:  []string{strings.Repeat(".", len(values))},
		Tiles: []level.TileLayer{{Name: "all", Rows: []string{level.TileRow(values)}}},
	}
	data, err := level.EncodeDocument(doc)
	if err != nil {
		t.Fatal(err)
	}
	board, err := level.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	tiles, _ := board.Tiles("all")
	for i := range values {
		if got, _ := tiles.At(i, 0); got != i {
			t.Fatalf("value %d came back as %d", i, got)
		}
	}
	doc.Rows = []string{"."}
	doc.Tiles = []level.TileLayer{
		{Name: "all", Rows: []string{level.TileRow([]uint8{level.MaxTile + 1})}},
	}
	if err := doc.Check(); err == nil || !strings.Contains(err.Error(), "not a tile value") {
		t.Fatalf("a value above the maximum: %v", err)
	}
}

func TestAnywhereAllowsOnlyListedKindsOnWalls(t *testing.T) {
	doc := tileDoc()
	doc.Placements = []level.Placement{{ID: 1, Kind: "orc", X: 1, Y: 0}}
	err := doc.Check()
	if err == nil || !strings.Contains(err.Error(), "is blocked") {
		t.Fatalf("an unlisted kind on a wall: %v", err)
	}
	doc.Anywhere = []string{"orc"}
	if err = doc.Check(); err != nil {
		t.Fatalf("a listed kind on a wall: %v", err)
	}
	doc.Tiles = nil
	data, err := level.EncodeDocument(doc)
	if err != nil || !bytes.Contains(data, []byte(`"version": 5`)) {
		t.Fatalf("anywhere alone must write version 5: %v\n%s", err, data)
	}
}

func TestTileLayerRejections(t *testing.T) {
	const head = `{"version":5,"rows":[".#.","..."],"placements":[],"zones":[]`
	for _, tc := range []struct{ name, doc, want string }{
		{"short layer", head + `,"tiles":[{"name":"a","rows":["000"]}]}`, "has 1 rows and the board has 2"},
		{"narrow row", head + `,"tiles":[{"name":"a","rows":["000","00"]}]}`, "row 1 has 2 cells"},
		{"bad byte", head + `,"tiles":[{"name":"a","rows":["000","0-0"]}]}`, "byte 0x2d is not a tile value"},
		{"duplicate", head + `,"tiles":[{"name":"a","rows":["000","000"]},{"name":"a","rows":["000","000"]}]}`, "duplicate tile layer"},
		{"bad name", head + `,"tiles":[{"name":"A","rows":["000","000"]}]}`, "invalid layer name"},
		{"missing rows", head + `,"tiles":[{"name":"a"}]}`, `missing field "rows"`},
		{"unknown field", head + `,"tiles":[{"name":"a","rows":["000","000"],"x":1}]}`, `unknown field "x"`},
		{"too many", head + `,"tiles":[` + strings.TrimSuffix(strings.Repeat(`{"name":"a","rows":["000","000"]},`, 9), ",") + `]}`, "at most 8 tile layers"},
		{"duplicate field", head + `,"tiles":[],"tiles":[]}`, `duplicate field "tiles"`},
		{"anywhere kind", head + `,"anywhere":["Bad"]}`, "invalid kind identifier"},
		{"anywhere twice", head + `,"anywhere":["a","a"]}`, "duplicate anywhere kind a"},
		{"anywhere count", head + `,"anywhere":[` + strings.TrimSuffix(strings.Repeat(`"a",`, 17), ",") + `]}`, "at most 16 kinds"},
		{"version 4", strings.Replace(head, `"version":5`, `"version":4`, 1) + `,"tiles":[]}`, "tiles need version 5"},
		{"version 4 anywhere", strings.Replace(head, `"version":5`, `"version":4`, 1) + `,"anywhere":[]}`, "anywhere needs version 5"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := level.Decode(strings.NewReader(tc.doc))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want %q", err, tc.want)
			}
		})
	}
}

func TestLargestLevelWithTileLayers(t *testing.T) {
	row := strings.Repeat("Z", 128)
	rows := make([]string, 128)
	tile := level.TileLayer{Rows: make([]string, 128)}
	for y := range rows {
		rows[y] = strings.Repeat(".", 128)
		tile.Rows[y] = row
	}
	doc := level.Document{Rows: rows}
	for _, name := range []string{"a", "b", "c", "d", "e", "f", "g", "h"} {
		tile.Name = name
		doc.Tiles = append(doc.Tiles, tile)
	}
	data, err := level.EncodeDocument(doc)
	if err != nil {
		t.Fatal(err)
	}
	if len(data) > level.MaxBytes {
		t.Fatalf("%d bytes exceed the limit", len(data))
	}
	if _, err := level.Decode(bytes.NewReader(data)); err != nil {
		t.Fatal(err)
	}
}

func TestCheckTileLayers(t *testing.T) {
	data, err := level.EncodeDocument(tileDoc())
	if err != nil {
		t.Fatal(err)
	}
	board, err := level.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	for name, tc := range map[string]struct {
		maxima     map[string]int
		diagnostic string
	}{
		"none declared":    {nil, ""},
		"in range":         {map[string]int{"terrain": 61, "traps": 1}, ""},
		"unused layer":     {map[string]int{"terrain": 61, "traps": 1, "fog": 3}, ""},
		"value too large":  {map[string]int{"terrain": 61, "traps": 0}, `tile layer "traps": cell (1, 1) is 1, above the declared maximum 0`},
		"first bad cell":   {map[string]int{"terrain": 9, "traps": 1}, `tile layer "terrain": cell (2, 0) is 10, above the declared maximum 9`},
		"layer undeclared": {map[string]int{"terrain": 61}, `tile layer "traps" is not one of the declared tile layers`},
	} {
		t.Run(name, func(t *testing.T) {
			err := board.CheckTileLayers(tc.maxima)
			if tc.diagnostic == "" && err != nil {
				t.Fatal(err)
			}
			if tc.diagnostic != "" && (err == nil || !strings.Contains(err.Error(), tc.diagnostic)) {
				t.Fatalf("error = %v, want %q", err, tc.diagnostic)
			}
		})
	}
}
