//go:build !wasm

package main

import (
	"bytes"
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/krapht-foundation/goje/tile"
)

const (
	spawn = `{"version":1,"rows":["..","#."],"placements":[{"id":1,"kind":"spawn","x":0,"y":0}]}`
	tower = `{"version":1,"rows":["."],"placements":[{"id":1,"kind":"tower","x":0,"y":0}]}`
)

func write(t *testing.T, dir, name, data string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestCourtyardRulesAreTheDefault(t *testing.T) {
	var out bytes.Buffer
	if err := check(write(t, t.TempDir(), "a.json", spawn), &out); err == nil ||
		!strings.Contains(err.Error(), "not one the reference courtyard uses") {
		t.Fatalf("a game's level against the courtyard: %v", err)
	}
}

func TestGameKindsFlags(t *testing.T) {
	dir := t.TempDir()
	var out bytes.Buffer
	if err := checkKinds(
		write(t, dir, "a.json", spawn),
		[]string{"spawn"},
		nil,
		nil,
		&out,
	); err != nil ||
		!strings.Contains(out.String(), "valid level (version 1, 2 × 2 cells, 1 placements, 0 zones") {
		t.Fatalf("a declared kind: %v, %q", err, out.String())
	}
	if err := checkKinds(
		write(t, dir, "b.json", tower),
		[]string{"spawn"},
		nil,
		nil,
		&out,
	); err == nil ||
		!strings.Contains(err.Error(), `kind "tower" is not one of the declared placement kinds`) {
		t.Fatalf("an undeclared kind: %v", err)
	}
	if err := checkKinds(
		write(t, dir, "c.json", spawn),
		[]string{"Spawn"},
		nil,
		nil,
		&out,
	); err == nil {
		t.Fatal("a malformed kind was accepted")
	}
}

func TestProjectMode(t *testing.T) {
	dir := t.TempDir()
	ground, err := tile.EncodePNG(image.NewNRGBA(image.Rect(0, 0, 32, 16)))
	if err != nil {
		t.Fatal(err)
	}
	write(t, dir, "ground.png", string(ground))
	write(t, dir, "a.json", spawn)
	write(t, dir, "b.json", spawn)
	write(
		t,
		dir,
		"goje.json",
		`{"version":3,"levels":["a.json","b.json"],"ground":"ground.png","placementKinds":["spawn"]}`,
	)
	var out bytes.Buffer
	if err := checkProject(
		dir,
		"",
		&out,
	); err != nil ||
		strings.Count(out.String(), "valid level") != 2 {
		t.Fatalf("every level: %v, %q", err, out.String())
	}
	// A level that the manifest does not list is checked against the declared kinds too.
	if err := checkProject(dir, write(t, t.TempDir(), "x.json", tower), &out); err == nil ||
		!strings.Contains(err.Error(), `"tower"`) {
		t.Fatalf("an unlisted level with an undeclared kind: %v", err)
	}
	write(t, dir, "b.json", tower)
	if err := checkProject(
		dir,
		"",
		&out,
	); err == nil ||
		!strings.Contains(err.Error(), `levels[1]: "b.json"`) {
		t.Fatalf("a listed level with an undeclared kind: %v", err)
	}
}

const terrainLevel = `{"version":5,"rows":["..."],"placements":[],"zones":[],` +
	`"tiles":[{"name":"terrain","rows":["049"]}]}`

func TestTileLayersFlag(t *testing.T) {
	path := write(t, t.TempDir(), "t.json", terrainLevel)
	for flagValue, diagnostic := range map[string]string{
		"terrain=9":           "",
		"terrain=9,decor=3":   "",
		"terrain=8":           `cell (2, 0) is 9, above the declared maximum 8`,
		"decor=9":             `tile layer "terrain" is not one of the declared tile layers`,
		"terrain=62":          "must be NAME=MAX",
		"terrain":             "must be NAME=MAX",
		"Terrain=1":           "must be NAME=MAX",
		"terrain=1,terrain=2": "is listed twice",
	} {
		maxima, err := parseTileLayers(flagValue)
		if err == nil {
			err = checkKinds(path, nil, nil, maxima, &bytes.Buffer{})
		}
		if diagnostic == "" && err != nil || diagnostic != "" &&
			(err == nil || !strings.Contains(err.Error(), diagnostic)) {
			t.Errorf("-tiles %s: error %v, want %q", flagValue, err, diagnostic)
		}
	}
}

func TestProjectChecksDeclaredTileLayersAndResolvesTheFile(t *testing.T) {
	dir := t.TempDir()
	ground, err := tile.EncodePNG(image.NewNRGBA(image.Rect(0, 0, 32, 16)))
	if err != nil {
		t.Fatal(err)
	}
	write(t, dir, "ground.png", string(ground))
	if err = os.Mkdir(filepath.Join(dir, "levels"), 0o700); err != nil {
		t.Fatal(err)
	}
	write(t, dir, "levels/t.json", terrainLevel)
	write(t, dir, "goje.json",
		`{"version":3,"level":"levels/t.json","ground":"ground.png","tileLayers":{"terrain":9}}`)
	other := write(t, t.TempDir(), "x.json",
		strings.Replace(terrainLevel, `"049"`, `"04a"`, 1))
	var out bytes.Buffer
	if err = checkProject(dir, "levels/t.json", &out); err != nil ||
		!strings.Contains(out.String(), filepath.Join(dir, "levels", "t.json")) {
		t.Fatalf("a path relative to the project: %v, %q", err, out.String())
	}
	if err = checkProject(dir, other, &out); err == nil ||
		!strings.Contains(err.Error(), `cell (2, 0) is 10, above the declared maximum 9`) {
		t.Fatalf("a value above the declared maximum: %v", err)
	}
	// A path relative to the working directory keeps working when the project has no such file.
	t.Chdir(filepath.Dir(other))
	if err = checkProject(dir, "x.json", &out); err == nil ||
		!strings.Contains(err.Error(), `above the declared maximum 9`) {
		t.Fatalf("a path relative to the working directory: %v", err)
	}
	// The project's file wins over a file of the same name in the working directory.
	write(t, dir, "x.json", terrainLevel)
	if err = checkProject(dir, "x.json", &out); err != nil {
		t.Fatalf("the project's own x.json: %v", err)
	}
}

func TestPropsAreReportedWithThePlacementID(t *testing.T) {
	dir := t.TempDir()
	const head = `{"version":6,"rows":["..","#."],"placements":[{"id":7,"kind":"spawn","x":0,"y":0,"props":`
	var out bytes.Buffer
	if err := checkKinds(
		write(t, dir, "ok.json", head+`{"hp":3,"name":"a"}}],"zones":[]}`),
		[]string{"spawn"}, nil, nil, &out,
	); err != nil || !strings.Contains(out.String(), "valid level (version 6,") {
		t.Fatalf("a level with props: %v, %q", err, out.String())
	}
	err := checkKinds(
		write(t, dir, "bad.json", head+`{"hp":1.5}}],"zones":[]}`),
		[]string{"spawn"}, nil, nil, &out,
	)
	if err == nil || !strings.Contains(err.Error(), `placement ID 7: props: prop "hp"`) {
		t.Fatalf("a float prop: %v", err)
	}
	old := strings.Replace(head, `"version":6`, `"version":5`, 1) + `{"hp":3}}],"zones":[]}`
	if err := checkKinds(write(t, dir, "old.json", old), nil, nil, nil, &out); err == nil ||
		!strings.Contains(err.Error(), "props need version 6") {
		t.Fatalf("props in a version 5 file: %v", err)
	}
}
