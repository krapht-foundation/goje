package leveleditor_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/krapht-foundation/goje/level"
)

var ledge = level.Surface{Kind: level.SurfaceFlat, X: 1, Y: 1, W: 2, H: 1, Low: 8, High: 8}

func TestSurfacesAreAddedEditedDeletedAndUndone(t *testing.T) {
	doc := openZoneLevel(t, zoneLevel)
	original := export(t, doc)

	id, err := doc.AddSurface(ledge)
	if err != nil || id != 1 {
		t.Fatalf("AddSurface = %d, %v; want ID 1", id, err)
	}
	ramp := level.Surface{Kind: level.SurfaceRampPosX, X: 0, Y: 2, W: 4, H: 1, High: 24, OneWay: true}
	if id, err = doc.AddSurface(ramp); err != nil || id != 2 {
		t.Fatalf("second AddSurface = %d, %v; want ID 2", id, err)
	}
	if !strings.Contains(string(export(t, doc)), `"version": 4`) {
		t.Fatal("a level with a surface must export as version 4")
	}
	edited := ledge
	edited.ID, edited.Low, edited.High = 1, 16, 16
	if err := doc.EditSurface(edited); err != nil {
		t.Fatal(err)
	}
	if err := doc.EditSurface(edited); err != nil || doc.Surfaces()[0] != edited {
		t.Fatalf("identical edit = %v", err)
	}
	if err := doc.DeleteSurface(1); err != nil || len(doc.Surfaces()) != 1 {
		t.Fatalf("DeleteSurface = %v", err)
	}
	if got := doc.Surfaces()[0]; got.ID != 2 {
		t.Fatalf("remaining surface = %+v", got)
	}

	// Add, add, edit, delete are four actions; the identical edit entered none.
	for range 4 {
		if !doc.Undo() {
			t.Fatal("undo failed")
		}
	}
	if doc.Undo() || doc.Dirty() || !bytes.Equal(export(t, doc), original) {
		t.Fatal("undoing every surface edit must restore the original bytes and clean state")
	}
	for range 4 {
		doc.Redo()
	}
	if len(doc.Surfaces()) != 1 || !doc.Dirty() {
		t.Fatalf("redo left %+v", doc.Surfaces())
	}
}

func TestInvalidSurfaceEditsAreRefusedAndLeaveNoHistory(t *testing.T) {
	doc := openZoneLevel(t, zoneLevel)
	if _, err := doc.AddSurface(ledge); err != nil {
		t.Fatal(err)
	}
	before := export(t, doc)
	bad := map[string]level.Surface{
		"outside":      {Kind: level.SurfaceFlat, X: 3, Y: 0, W: 2, H: 1},
		"unknown kind": {Kind: "slab", W: 1, H: 1},
		"flat sloped":  {Kind: level.SurfaceFlat, W: 1, H: 1, High: 1},
		"flat ramp":    {Kind: level.SurfaceRampNegY, W: 1, H: 1},
		"too tall":     {Kind: level.SurfaceFlat, W: 1, H: 1, Low: 40000, High: 40000},
		"zero width":   {Kind: level.SurfaceFlat, H: 1},
		"unknown layer": {
			Kind: level.SurfaceFlat, W: 1, H: 1, Layer: "ghost",
		},
	}
	for name, s := range bad {
		if _, err := doc.AddSurface(s); err == nil {
			t.Errorf("%s: AddSurface accepted %+v", name, s)
		}
	}
	missing := ledge
	missing.ID = 9
	if doc.EditSurface(missing) == nil || doc.DeleteSurface(9) == nil {
		t.Error("an unknown surface ID was accepted")
	}
	if !bytes.Equal(export(t, doc), before) {
		t.Fatal("a refused edit changed the level")
	}
	doc.Undo()
	if doc.CanUndo() {
		t.Fatal("a refused edit entered the history")
	}
}

func TestSurfaceLimitHolds(t *testing.T) {
	doc := openZoneLevel(t, zoneLevel)
	for range level.MaxSurfaces {
		if _, err := doc.AddSurface(ledge); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := doc.AddSurface(ledge); err == nil {
		t.Fatal("surface 1025 was accepted")
	}
}

func TestLayersAreRenamedRemovedAndUndone(t *testing.T) {
	doc := openZoneLevel(t, zoneLevel)
	original := export(t, doc)
	for _, name := range []string{"back", "front"} {
		if err := doc.AddLayer(name); err != nil {
			t.Fatal(err)
		}
	}
	if err := doc.AddLayer("back"); err == nil {
		t.Fatal("a duplicate layer was accepted")
	}
	if err := doc.AddLayer("Bad"); err == nil {
		t.Fatal("a malformed layer was accepted")
	}
	s := ledge
	s.Layer = "back"
	if _, err := doc.AddSurface(s); err != nil {
		t.Fatal(err)
	}
	z := deck
	z.Layer = "back"
	if _, err := doc.AddZone(z); err != nil {
		t.Fatal(err)
	}
	if err := doc.SetPlacementLayer(1, "back"); err != nil {
		t.Fatal(err)
	}
	if err := doc.SetPlacementLayer(1, "ghost"); err == nil {
		t.Fatal("a placement joined a layer the level lacks")
	}
	if err := doc.RemoveLayer("back"); err == nil {
		t.Fatal("a used layer was removed")
	}
	if err := doc.RenameLayer("back", "front"); err == nil {
		t.Fatal("a rename onto an existing layer was accepted")
	}
	if err := doc.RenameLayer("back", "rear"); err != nil {
		t.Fatal(err)
	}
	if got := doc.Surfaces()[0].Layer + doc.Zones()[0].Layer; got != "rearrear" {
		t.Fatalf("renamed object layers = %q", got)
	}
	if _, p := doc.Cell(0, 0); p.Layer != "rear" {
		t.Fatalf("placement layer = %q", p.Layer)
	}
	if err := doc.RemoveLayer("front"); err != nil {
		t.Fatal(err)
	}
	data := string(export(t, doc))
	if !strings.Contains(data, `"layers": ["rear"]`) || !strings.Contains(data, `"layer": "rear"`) {
		t.Fatalf("export = %s", data)
	}
	for doc.Undo() {
	}
	if !bytes.Equal(export(t, doc), original) || len(doc.Layers()) != 0 {
		t.Fatal("undoing every edit must restore the level")
	}
}

func TestLayerLimitAndEditsOfLayeredObjects(t *testing.T) {
	doc := openZoneLevel(t, zoneLevel)
	for i := range level.MaxLayers {
		if err := doc.AddLayer("l" + string(rune('a'+i))); err != nil {
			t.Fatal(err)
		}
	}
	if err := doc.AddLayer("extra"); err == nil {
		t.Fatal("layer 17 was accepted")
	}
	z := deck
	z.Layer = "ghost"
	if _, err := doc.AddZone(z); err == nil {
		t.Fatal("a zone joined a layer the level lacks")
	}
	if _, err := doc.AddPlacement(level.Placement{Kind: "a", X: 1, Layer: "ghost"}); err == nil {
		t.Fatal("a placement joined a layer the level lacks")
	}
}

func TestOpenKeepsGroundAndLayersAndOlderBytes(t *testing.T) {
	const v4 = "{\n  \"version\": 4,\n  \"rows\": [\n    \"..\"\n  ],\n  \"placements\": [\n    {\"id\": 1, \"kind\": \"a\", \"x\": 0, \"y\": 0, \"layer\": \"up\"}\n  ],\n  \"zones\": [],\n  \"ground\": [\n    {\"id\": 3, \"kind\": \"ramp_neg_y\", \"x\": 0, \"y\": 0, \"w\": 2, \"h\": 1, \"low\": 1, \"high\": 9, \"one_way\": true, \"layer\": \"up\"}\n  ],\n  \"layers\": [\"up\", \"down\"]\n}\n"
	doc := openZoneLevel(t, v4)
	if string(export(t, doc)) != v4 {
		t.Fatalf("version 4 level changed on a round trip:\n%s", export(t, doc))
	}
	if err := doc.DeleteSurface(3); err != nil {
		t.Fatal(err)
	}
	if err := doc.SetPlacementLayer(1, ""); err != nil {
		t.Fatal(err)
	}
	if err := doc.RemoveLayer("up"); err != nil {
		t.Fatal(err)
	}
	if err := doc.RemoveLayer("down"); err != nil {
		t.Fatal(err)
	}
	if got := string(export(t, doc)); !strings.Contains(got, `"version": 1`) {
		t.Fatalf("a level without version 4 data must export as version 1:\n%s", got)
	}
}
