package leveleditor_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/krapht-foundation/goje/internal/leveleditor"
	"github.com/krapht-foundation/goje/level"
)

const stampLevel = `{"version":1,"rows":["......","..#...","......","......"],"placements":[{"id":4,"kind":"scout","x":0,"y":0},{"id":2,"kind":"crate","x":4,"y":3}]}`

func authoredPost(t *testing.T) (source []byte, doc *leveleditor.Document) {
	t.Helper()
	doc = openZoneLevel(
		t,
		`{"version":1,"rows":["....","....","...."],"placements":[{"id":1,"kind":"guard","x":1,"y":1},{"id":2,"kind":"far","x":3,"y":2}]}`,
	)
	for _, name := range []string{"ledge", "other"} {
		if err := doc.AddLayer(name); err != nil {
			t.Fatal(err)
		}
	}
	if err := doc.SetPlacementLayer(1, "ledge"); err != nil {
		t.Fatal(err)
	}
	if _, err := doc.AddZone(
		level.Zone{Kind: "alarm", Role: level.RoleTrigger, X: 0, Y: 0, W: 3, H: 2, Top: 32},
	); err != nil {
		t.Fatal(err)
	}
	// Reaches past the rectangle, so it is only partly inside.
	if _, err := doc.AddZone(
		level.Zone{Kind: "wide", Role: level.RoleSolid, X: 2, Y: 0, W: 2, H: 1, Top: 8},
	); err != nil {
		t.Fatal(err)
	}
	if _, err := doc.AddSurface(
		level.Surface{Kind: level.SurfaceFlat, W: 3, H: 1, Low: 8, High: 8, Layer: "ledge"},
	); err != nil {
		t.Fatal(err)
	}
	if err := doc.Capture("guard_post", 0, 0, 3, 2); err != nil {
		t.Fatal(err)
	}
	data, err := doc.ExportLibrary()
	if err != nil {
		t.Fatal(err)
	}
	return data, doc
}

func TestCaptureTakesWholeObjectsOnlyAndUndoes(t *testing.T) {
	_, doc := authoredPost(t)
	prefabs := doc.Prefabs()
	if len(prefabs) != 1 {
		t.Fatalf("prefabs = %+v", prefabs)
	}
	p := prefabs[0]
	if p.Width != 3 || p.Height != 2 || len(p.Placements) != 1 || len(p.Zones) != 1 ||
		len(p.Ground) != 1 ||
		p.Placements[0] != (level.Placement{Kind: "guard", X: 1, Y: 1, Layer: "ledge"}) {
		t.Fatalf("prefab = %+v", p)
	}
	if !doc.LibraryDirty() {
		t.Fatal("capture must dirty the library")
	}
	if !doc.Undo() || len(doc.Prefabs()) != 0 {
		t.Fatal("undo must remove the captured prefab")
	}
	if !doc.Redo() || len(doc.Prefabs()) != 1 {
		t.Fatal("redo must capture again")
	}
	for name, run := range map[string]func() error{
		"duplicate name": func() error { return doc.Capture("guard_post", 0, 0, 3, 2) },
		"bad name":       func() error { return doc.Capture("Guard", 0, 0, 3, 2) },
		"off board":      func() error { return doc.Capture("a", 2, 1, 3, 2) },
		"empty":          func() error { return doc.Capture("a", 0, 2, 1, 1) },
		"zero size":      func() error { return doc.Capture("a", 0, 0, 0, 1) },
	} {
		if run() == nil {
			t.Errorf("%s: capture was accepted", name)
		}
	}
}

func TestStampAddsEverythingOrNothing(t *testing.T) {
	data, _ := authoredPost(t)
	doc := openZoneLevel(t, stampLevel)
	if err := doc.OpenLibrary(bytes.NewReader(data)); err != nil {
		t.Fatal(err)
	}
	if doc.LibraryDirty() {
		t.Fatal("an opened library is clean")
	}
	original := export(t, doc)

	if err := doc.Stamp("guard_post", 2, 1); err != nil {
		t.Fatal(err)
	}
	if got := doc.Layers(); len(got) != 1 || got[0] != "ledge" {
		t.Fatalf("layers = %v", got)
	}
	stamped := export(t, doc)
	for _, want := range []string{
		`{"id": 5, "kind": "guard", "x": 3, "y": 2, "layer": "ledge"}`,
		`{"id": 1, "kind": "alarm", "role": "trigger", "x": 2, "y": 1, "w": 3, "h": 2, "bottom": 0, "top": 32}`,
		`{"id": 1, "kind": "flat", "x": 2, "y": 1, "w": 3, "h": 1, "low": 8, "high": 8, "one_way": false, "layer": "ledge"}`,
		`"layers": ["ledge"]`,
	} {
		if !strings.Contains(string(stamped), want) {
			t.Errorf("export lacks %s:\n%s", want, stamped)
		}
	}
	for name, at := range map[string][2]int{"wall": {1, 0}, "unit": {3, 2}, "edge": {4, 2}} {
		if err := doc.Stamp("guard_post", at[0], at[1]); err == nil {
			t.Errorf("%s: stamp accepted", name)
		}
	}
	if !bytes.Equal(export(t, doc), stamped) {
		t.Fatal("a refused stamp changed the level")
	}
	if err := doc.Stamp("missing", 0, 0); err == nil {
		t.Fatal("an unknown prefab was stamped")
	}
	if !doc.Undo() || !bytes.Equal(export(t, doc), original) || doc.CanUndo() {
		t.Fatal("undo must remove the whole stamp and nothing else")
	}
	if !doc.Redo() || !bytes.Equal(export(t, doc), stamped) {
		t.Fatal("redo must restore the stamp")
	}
}

func TestStampRefusalReasons(t *testing.T) {
	data, _ := authoredPost(t)
	doc := openZoneLevel(t, stampLevel)
	if err := doc.OpenLibrary(bytes.NewReader(data)); err != nil {
		t.Fatal(err)
	}
	for name, at := range map[string][2]int{
		"negative":    {-1, 0},
		"below board": {0, 3},
		"on a wall":   {1, 0}, // The guard lands on (2, 1), the wall.
	} {
		if err := doc.Stamp("guard_post", at[0], at[1]); err == nil {
			t.Errorf("%s: stamp accepted", name)
		}
	}
	if doc.CanUndo() || doc.Dirty() {
		t.Fatal("refused stamps must leave no history")
	}
}

func TestStampLimitsAndLayerLimit(t *testing.T) {
	doc := openZoneLevel(t, `{"version":1,"rows":["....","...."],"placements":[]}`)
	for i := range level.MaxLayers {
		if err := doc.AddLayer("l" + string(rune('a'+i))); err != nil {
			t.Fatal(err)
		}
	}
	if err := doc.AddLayer("zz"); err == nil {
		t.Fatal("layer limit not enforced")
	}
	lib := `{"version":1,"prefabs":[{"name":"p","width":1,"height":1,"placements":[],"zones":[],"ground":[{"kind":"flat","x":0,"y":0,"w":1,"h":1,"low":1,"high":1,"one_way":false,"layer":"new_layer"}]}]}`
	if err := doc.OpenLibrary(strings.NewReader(lib)); err != nil {
		t.Fatal(err)
	}
	if err := doc.Stamp("p", 0, 0); err == nil || len(doc.Surfaces()) != 0 {
		t.Fatalf("a stamp past 16 layers = %v", err)
	}
}

func TestLibraryOpenRemoveAndUndoAfterReplacement(t *testing.T) {
	data, doc := authoredPost(t)
	doc.MarkLibraryExported()
	if doc.LibraryDirty() {
		t.Fatal("an exported library is clean")
	}
	if err := doc.OpenLibrary(
		strings.NewReader(`{"version":1,"prefabs":[`),
	); err == nil ||
		len(doc.Prefabs()) != 1 {
		t.Fatal("a failed open must keep the library")
	}
	if err := doc.OpenLibrary(bytes.NewReader(data)); err != nil {
		t.Fatal(err)
	}
	// The capture belongs to the library that file replaced, so its undo leaves this one alone.
	doc.Undo()
	if len(doc.Prefabs()) != 1 || doc.LibraryDirty() {
		t.Fatal("undo changed a library the capture did not touch")
	}
	if err := doc.RemovePrefab(
		"guard_post",
	); err != nil || !doc.LibraryDirty() ||
		len(doc.Prefabs()) != 0 {
		t.Fatalf("RemovePrefab = %v", err)
	}
	if doc.RemovePrefab("guard_post") == nil {
		t.Fatal("removing a missing prefab was accepted")
	}
	again, err := doc.ExportLibrary()
	if err != nil || string(again) != "{\n  \"version\": 1,\n  \"prefabs\": []\n}\n" {
		t.Fatalf("ExportLibrary = %q, %v", again, err)
	}
}
