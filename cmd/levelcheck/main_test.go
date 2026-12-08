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
	if err := checkKinds(write(t, dir, "a.json", spawn), []string{"spawn"}, nil, &out); err != nil ||
		!strings.Contains(out.String(), "valid level (version 1, 2 × 2 cells, 1 placements, 0 zones") {
		t.Fatalf("a declared kind: %v, %q", err, out.String())
	}
	if err := checkKinds(write(t, dir, "b.json", tower), []string{"spawn"}, nil, &out); err == nil ||
		!strings.Contains(err.Error(), `kind "tower" is not one of the declared placement kinds`) {
		t.Fatalf("an undeclared kind: %v", err)
	}
	if err := checkKinds(write(t, dir, "c.json", spawn), []string{"Spawn"}, nil, &out); err == nil {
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
