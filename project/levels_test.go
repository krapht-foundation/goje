package project_test

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/krapht-foundation/goje/project"
)

const (
	spawnLevel = `{"version":1,"rows":["..."],"placements":[{"id":1,"kind":"spawn","x":0,"y":0}]}`
	waterLevel = `{"version":2,"rows":["..."],"placements":[],"zones":[` +
		`{"id":1,"kind":"water","role":"trigger","x":0,"y":0,"w":1,"h":1,"bottom":0,"top":8}]}`
	threeLevels = `{"version":3,"levels":["a.json","b.json","c.json"],"ground":"g.png"`
)

func gameFS(tb testing.TB, manifest string) fstest.MapFS {
	tb.Helper()
	var ground bytes.Buffer
	if err := png.Encode(&ground, image.NewNRGBA(image.Rect(0, 0, 32, 16))); err != nil {
		tb.Fatal(err)
	}
	return fstest.MapFS{
		"goje.json": {Data: []byte(manifest)},
		"g.png":     {Data: ground.Bytes()},
		"a.json":    {Data: []byte(spawnLevel)},
		"b.json":    {Data: []byte(waterLevel)},
		"c.json":    {Data: []byte(`{"version":1,"rows":["#"],"placements":[]}`)},
	}
}

func TestLoadSeveralLevels(t *testing.T) {
	loaded, err := project.Load(
		gameFS(t, threeLevels+`,"placementKinds":["spawn"],"zoneKinds":["water"]}`),
	)
	if err != nil {
		t.Fatal(err)
	}
	paths := make([]string, 0, len(loaded.Levels))
	for _, l := range loaded.Levels {
		paths = append(paths, l.Path)
	}
	if !slices.Equal(paths, []string{"a.json", "b.json", "c.json"}) {
		t.Fatalf("levels = %v", paths)
	}
	if w, _ := loaded.Level.Size(); w != 3 || loaded.Levels[2].Board.Walkable(0, 0) {
		t.Fatal("Level is not the first level, or the last level was not read")
	}
	if !slices.Equal(loaded.PlacementKinds, []string{"spawn"}) ||
		!slices.Equal(loaded.ZoneKinds, []string{"water"}) {
		t.Fatalf("kinds = %v, %v", loaded.PlacementKinds, loaded.ZoneKinds)
	}
}

func TestSingleLevelKeepsMeaning(t *testing.T) {
	loaded, err := project.Load(gameFS(t, `{"version":3,"level":"a.json","ground":"g.png"}`))
	if err != nil || len(loaded.Levels) != 1 || loaded.Levels[0].Path != "a.json" ||
		loaded.PlacementKinds != nil || loaded.ZoneKinds != nil {
		t.Fatalf("version 3 with one level: %+v, %v", loaded, err)
	}
	loaded, err = project.Load(gameFS(t, `{"version":1,"level":"a.json","ground":"g.png"}`))
	if err != nil || len(loaded.Levels) != 1 {
		t.Fatalf("version 1: %v", err)
	}
}

func TestRejectLevelsManifest(t *testing.T) {
	many := strings.TrimSuffix(strings.Repeat(`"a.json",`, 2), ",")
	for name, tc := range map[string]struct{ manifest, diagnostic string }{
		"version 2":       {`{"version":2,"levels":["a.json"],"ground":"g.png"}`, `"levels" needs project version 3`},
		"kinds version 2": {`{"version":2,"level":"a.json","ground":"g.png","zoneKinds":["x"]}`, `"zoneKinds" needs project version 3`},
		"both":            {`{"version":3,"level":"a.json","levels":["a.json"],"ground":"g.png"}`, `cannot both be set`},
		"neither":         {`{"version":3,"ground":"g.png"}`, `missing field "level" or "levels"`},
		"neither v1":      {`{"version":1,"ground":"g.png"}`, `missing field "level"`},
		"empty":           {`{"version":3,"levels":[],"ground":"g.png"}`, `needs 1 to 16 entries`},
		"twice":           {`{"version":3,"levels":[` + many + `],"ground":"g.png"}`, `lists "a.json" twice`},
		"bad path":        {`{"version":3,"levels":["A.json"],"ground":"g.png"}`, `levels entries must each be a portable`},
		"not a string":    {`{"version":3,"levels":[1],"ground":"g.png"}`, `levels entries must each be`},
		"not an array":    {`{"version":3,"levels":"a.json","ground":"g.png"}`, `levels: expected "["`},
		"duplicate field": {`{"version":3,"levels":["a.json"],"levels":["b.json"],"ground":"g.png"}`, `duplicate field "levels"`},
		"bad kind":        {`{"version":3,"level":"a.json","ground":"g.png","placementKinds":["Spawn"]}`, `placementKinds entries must each be a kind`},
		"duplicate kinds": {`{"version":3,"level":"a.json","ground":"g.png","zoneKinds":["x"],"zoneKinds":["y"]}`, `duplicate field "zoneKinds"`},
		"unterminated":    {`{"version":3,"levels":["a.json"`, `goje.json`},
		"too many":        {fmt.Sprintf(`{"version":3,"levels":[%s],"ground":"g.png"}`, levelNames(17)), `holds at most 16 entries`},
		"too many kinds":  {fmt.Sprintf(`{"version":3,"level":"a.json","ground":"g.png","zoneKinds":[%s]}`, kindNames(33)), `holds at most 32 entries`},
		"undeclared":      {threeLevels + `,"placementKinds":["tower"]}`, `levels[0]: "a.json": placement ID 1: kind "spawn" is not one of the declared placement kinds`},
		"undeclared zone": {threeLevels + `,"zoneKinds":["tree"]}`, `levels[1]: "b.json": zone ID 1: kind "water" is not one of the declared zone kinds`},
		"bad second":      {`{"version":3,"levels":["a.json","missing.json"],"ground":"g.png"}`, `levels[1]: stat "missing.json"`},
	} {
		t.Run(name, func(t *testing.T) {
			assertRejected(t, gameFS(t, tc.manifest), tc.diagnostic)
		})
	}
}

func levelNames(n int) string {
	names := make([]string, n)
	for i := range names {
		names[i] = fmt.Sprintf(`"l%d.json"`, i)
	}
	return strings.Join(names, ",")
}

func kindNames(n int) string {
	names := make([]string, n)
	for i := range names {
		names[i] = fmt.Sprintf(`"k%d"`, i)
	}
	return strings.Join(names, ",")
}

func FuzzLoad(f *testing.F) {
	f.Add(`{"version":1,"level":"a.json","ground":"g.png"}`)
	f.Add(threeLevels + `,"placementKinds":["spawn"],"zoneKinds":["water"]}`)
	f.Add(`{"version":3,"levels":[],"ground":"g.png"}`)
	f.Fuzz(func(t *testing.T, manifest string) {
		loaded, err := project.Load(gameFS(t, manifest))
		if err != nil {
			if loaded.Levels != nil || loaded.Ground != nil {
				t.Fatal("a failed load returned a partial project")
			}
			return
		}
		if len(loaded.Levels) < 1 || len(loaded.Levels) > 16 || len(loaded.PlacementKinds) > 32 ||
			len(loaded.ZoneKinds) > 32 {
			t.Fatalf(
				"accepted %d levels, %d + %d kinds",
				len(loaded.Levels),
				len(loaded.PlacementKinds),
				len(loaded.ZoneKinds),
			)
		}
		for _, l := range loaded.Levels {
			if err := l.Board.CheckKinds(loaded.PlacementKinds, loaded.ZoneKinds); err != nil {
				t.Fatalf("accepted a level that breaks the declared kinds: %v", err)
			}
		}
	})
}
