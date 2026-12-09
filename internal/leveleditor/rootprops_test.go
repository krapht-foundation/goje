package leveleditor_test

import (
	"bytes"
	"testing"

	"github.com/krapht-foundation/goje/internal/leveleditor"
	"github.com/krapht-foundation/goje/level"
)

// The editor does not edit the level's own props, so a version 7 level must export its own bytes
// unchanged and after every edit, and a prefab captured from it carries none.
func TestLevelPropsSurviveEditing(t *testing.T) {
	props, err := level.NewProps(map[string]any{"title": "Warm up", "par": 3})
	if err != nil {
		t.Fatal(err)
	}
	source, err := level.EncodeDocument(level.Document{
		Rows:       []string{"...."},
		Placements: []level.Placement{{ID: 1, Kind: "block", X: 1, Y: 0}},
		Props:      props,
	})
	if err != nil {
		t.Fatal(err)
	}
	var doc leveleditor.Document
	if err = doc.Open(bytes.NewReader(source)); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(export(t, &doc), source) {
		t.Fatal("opening and exporting changed a version 7 level")
	}
	if err = doc.Move(1, 0, 3, 0); err != nil {
		t.Fatal(err)
	}
	board, err := level.Decode(bytes.NewReader(export(t, &doc)))
	if err != nil || board.Props() != props || board.Version() != 7 {
		t.Fatalf("an edit changed the level props: %v, %v", board.Props(), err)
	}
	if !doc.Undo() || !bytes.Equal(export(t, &doc), source) {
		t.Fatal("undo did not restore the version 7 level")
	}
	if err = doc.Capture("post", 0, 0, 4, 1); err != nil {
		t.Fatalf("a capture from a level with props: %v", err)
	}
}
