package level_test

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	"github.com/krapht-foundation/goje/level"
)

func TestEncodeLargestBoard(t *testing.T) {
	rows := make([]string, 128)
	for y := range rows {
		rows[y] = strings.Repeat(".", 128)
	}
	placements := make([]level.Placement, 1024)
	for i := range placements {
		placements[i] = level.Placement{
			ID: ^uint32(0) - uint32(i), Kind: strings.Repeat("k", 32), X: 120 + i%8, Y: i / 8,
		}
	}
	data, err := level.Encode(rows, placements, nil)
	if err != nil {
		t.Fatal(err)
	}
	board, err := level.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if w, h := board.Size(); w != 128 || h != 128 ||
		!slices.Equal(slices.Collect(board.Placements()), placements) {
		t.Fatal("maximum-size export lost geometry or reordered placements")
	}
}

func TestEncodeRejectsInvalidContent(t *testing.T) {
	p := level.Placement{ID: 7, Kind: "scout"}
	for _, tc := range []struct {
		name       string
		rows       []string
		placements []level.Placement
	}{
		{"no rows", nil, nil},
		{"ragged rows", []string{"..", "."}, nil},
		{"invalid terrain", []string{`\"`}, nil},
		{"too many placements", []string{"."}, make([]level.Placement, 1025)},
		{"invalid id", []string{"."}, []level.Placement{{Kind: "scout"}}},
		{"invalid kind", []string{"."}, []level.Placement{{ID: 7, Kind: `bad"name`}}},
		{"negative cell", []string{"."}, []level.Placement{{ID: 7, Kind: "scout", X: -1}}},
		{"duplicate ID", []string{".."}, []level.Placement{p, {ID: 7, Kind: "scout", X: 1}}},
		{"occupied", []string{".."}, []level.Placement{p, {ID: 8, Kind: "scout"}}},
		{"blocked", []string{"#"}, []level.Placement{p}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if data, err := level.Encode(tc.rows, tc.placements, nil); err == nil || data != nil {
				t.Fatalf("invalid level returned %q and error %v", data, err)
			}
		})
	}
}

// TestPlacementRuleErrorsNameTheRuleAndTheCell checks that a writer is told the same rule and
// the same cell as a reader.
func TestPlacementRuleErrorsNameTheRuleAndTheCell(t *testing.T) {
	for name, tc := range map[string]struct {
		rows       []string
		placements []level.Placement
		want       string
	}{
		"wall": {
			[]string{".#"},
			[]level.Placement{{ID: 3, Kind: "scout", X: 1}},
			"placement ID 3: cell (1, 0) is blocked: it is a wall ('#') and a placement needs a walkable cell ('.')",
		},
		"two in one cell": {
			[]string{".."},
			[]level.Placement{{ID: 3, Kind: "scout", X: 1}, {ID: 9, Kind: "guard", X: 1}},
			"placement ID 9: cell (1, 0) is occupied by placement ID 3 and a cell holds at most one placement",
		},
		"unknown cell": {
			[]string{".x"},
			nil,
			"cell (1, 0): byte 0x78 is not a cell; a row holds '.' for a walkable cell and '#' for a wall",
		},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := level.Encode(tc.rows, tc.placements, nil)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Encode error = %v, want %q", err, tc.want)
			}
		})
	}
	prefab := level.Prefab{
		Name: "pair", Width: 2, Height: 1,
		Placements: []level.Placement{{Kind: "a"}, {Kind: "b"}},
	}
	prefab.Placements[1].X = 0
	want := "placement ID 2: cell (0, 0) is occupied by placement ID 1 and a cell holds at most one placement"
	if err := prefab.Check(); err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("Prefab.Check error = %v, want %q", err, want)
	}
}
