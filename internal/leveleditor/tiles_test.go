package leveleditor_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/krapht-foundation/goje/internal/leveleditor"
	"github.com/krapht-foundation/goje/level"
)

// The editor does not draw tile layers or the anywhere list, so it must write back what it read.
func TestVersion5DataSurvivesEditing(t *testing.T) {
	source, err := level.EncodeDocument(level.Document{
		Rows: []string{"..#.", "...."},
		Placements: []level.Placement{
			{ID: 1, Kind: "stairs", X: 2, Y: 0}, {ID: 2, Kind: "orc", X: 0, Y: 1},
		},
		Tiles: []level.TileLayer{
			{Name: "terrain", Rows: []string{"01aZ", "9876"}},
			{Name: "traps", Rows: []string{"0000", "0100"}},
		},
		Anywhere: []string{"stairs"},
	})
	if err != nil {
		t.Fatal(err)
	}
	var doc leveleditor.Document
	if err = doc.Open(bytes.NewReader(source)); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(export(t, &doc), source) {
		t.Fatal("opening and exporting changed a version 5 level")
	}
	stroke(t, &doc, leveleditor.Wall, [][2]int{{3, 1}}, true)
	edited := export(t, &doc)
	board, err := level.Decode(bytes.NewReader(edited))
	if err != nil {
		t.Fatal(err)
	}
	terrain, _ := board.Tiles("terrain")
	if v, _ := terrain.At(
		3,
		0,
	); v != 61 || len(board.TileLayers()) != 2 ||
		len(board.Anywhere()) != 1 {
		t.Fatalf("an edit lost version 5 data: %v, %v", board.TileLayers(), board.Anywhere())
	}
	if !doc.Undo() || !bytes.Equal(export(t, &doc), source) {
		t.Fatal("undo did not restore the version 5 level")
	}
}

func TestAnywhereKindsMayStandOnWalls(t *testing.T) {
	source, err := level.EncodeDocument(level.Document{
		Rows:       []string{".#"},
		Placements: []level.Placement{{ID: 1, Kind: "orc", X: 0, Y: 0}},
		Anywhere:   []string{"stairs"},
	})
	if err != nil {
		t.Fatal(err)
	}
	var doc leveleditor.Document
	if err := doc.Open(bytes.NewReader(source)); err != nil {
		t.Fatal(err)
	}
	if _, err := doc.AddPlacement(level.Placement{Kind: "orc", X: 1, Y: 0}); err == nil ||
		!strings.Contains(err.Error(), "is a wall") {
		t.Fatalf("an ordinary kind on a wall: %v", err)
	}
	if err := doc.Move(0, 0, 1, 0); err == nil {
		t.Fatal("an ordinary kind moved onto a wall")
	}
	if err := doc.SetPlacementKind(1, "stairs"); err != nil {
		t.Fatal(err)
	}
	if err := doc.Move(0, 0, 1, 0); err != nil {
		t.Fatalf("an anywhere kind moved onto a wall: %v", err)
	}
	if err := doc.SetPlacementKind(1, "orc"); err == nil {
		t.Fatal("an ordinary kind replaced the anywhere kind on a wall")
	}
	if _, err := doc.AddPlacement(level.Placement{Kind: "stairs", X: 0, Y: 0}); err != nil {
		t.Fatal(err)
	}
	if _, err := level.Decode(bytes.NewReader(export(t, &doc))); err != nil {
		t.Fatalf("the export is not a valid level: %v", err)
	}
}

// The editor does not edit placement props, so it must write back what it read through every
// edit that keeps the placement, and a prefab captured from the level carries none.
func TestPlacementPropsSurviveEditing(t *testing.T) {
	props, err := level.NewProps(map[string]any{"material": "wood", "hp": 4, "heavy": true})
	if err != nil {
		t.Fatal(err)
	}
	source, err := level.EncodeDocument(level.Document{
		Rows: []string{"...."},
		Placements: []level.Placement{
			{ID: 1, Kind: "block", X: 1, Y: 0, Props: props}, {ID: 2, Kind: "pig", X: 3, Y: 0},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	var doc leveleditor.Document
	if err = doc.Open(bytes.NewReader(source)); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(export(t, &doc), source) {
		t.Fatal("opening and exporting changed a version 6 level")
	}
	if err = doc.Move(1, 0, 0, 0); err != nil {
		t.Fatal(err)
	}
	if err = doc.SetPlacementKind(1, "crate"); err != nil {
		t.Fatal(err)
	}
	board, err := level.Decode(bytes.NewReader(export(t, &doc)))
	if err != nil {
		t.Fatal(err)
	}
	for p := range board.Placements() {
		if p.ID == 1 && (p.Props != props || p.Kind != "crate" || p.X != 0) {
			t.Fatalf("an edit changed the placement: %+v", p)
		}
	}
	first, second := doc.Undo(), doc.Undo() // The kind change, then the move.
	if !first || !second || !bytes.Equal(export(t, &doc), source) {
		t.Fatal("undo did not restore the version 6 level")
	}
	if err = doc.Capture("post", 0, 0, 4, 1); err != nil {
		t.Fatalf("a capture of placements with props: %v", err)
	}
}
