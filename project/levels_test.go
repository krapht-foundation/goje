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
		"version 2":        {`{"version":2,"levels":["a.json"],"ground":"g.png"}`, `"levels" needs project version 3`},
		"kinds version 2":  {`{"version":2,"level":"a.json","ground":"g.png","zoneKinds":["x"]}`, `"zoneKinds" needs project version 3`},
		"both":             {`{"version":3,"level":"a.json","levels":["a.json"],"ground":"g.png"}`, `cannot both be set`},
		"neither":          {`{"version":3,"ground":"g.png"}`, `missing field "level" or "levels"`},
		"neither v1":       {`{"version":1,"ground":"g.png"}`, `missing field "level"`},
		"empty":            {`{"version":3,"levels":[],"ground":"g.png"}`, `needs 1 to 16 entries`},
		"twice":            {`{"version":3,"levels":[` + many + `],"ground":"g.png"}`, `lists "a.json" twice`},
		"bad path":         {`{"version":3,"levels":["A.json"],"ground":"g.png"}`, `levels entries must each be a portable`},
		"not a string":     {`{"version":3,"levels":[1],"ground":"g.png"}`, `levels entries must each be`},
		"not an array":     {`{"version":3,"levels":"a.json","ground":"g.png"}`, `levels: expected "["`},
		"duplicate field":  {`{"version":3,"levels":["a.json"],"levels":["b.json"],"ground":"g.png"}`, `duplicate field "levels"`},
		"bad kind":         {`{"version":3,"level":"a.json","ground":"g.png","placementKinds":["Spawn"]}`, `placementKinds entries must each be a kind`},
		"duplicate kinds":  {`{"version":3,"level":"a.json","ground":"g.png","zoneKinds":["x"],"zoneKinds":["y"]}`, `duplicate field "zoneKinds"`},
		"unterminated":     {`{"version":3,"levels":["a.json"`, `goje.json`},
		"too many":         {fmt.Sprintf(`{"version":3,"levels":[%s],"ground":"g.png"}`, levelNames(17)), `holds at most 16 entries`},
		"too many kinds":   {fmt.Sprintf(`{"version":3,"level":"a.json","ground":"g.png","zoneKinds":[%s]}`, kindNames(33)), `holds at most 32 entries`},
		"undeclared":       {threeLevels + `,"placementKinds":["tower"]}`, `levels[0]: "a.json": placement ID 1: kind "spawn" is not one of the declared placement kinds`},
		"undeclared zone":  {threeLevels + `,"zoneKinds":["tree"]}`, `levels[1]: "b.json": zone ID 1: kind "water" is not one of the declared zone kinds`},
		"layers version 2": {`{"version":2,"level":"a.json","ground":"g.png","tileLayers":{"t":1}}`, `"tileLayers" needs project version 3`},
		"layers empty":     {`{"version":3,"level":"a.json","ground":"g.png","tileLayers":{}}`, `tileLayers needs 1 to 8 layers`},
		"layers bad name":  {`{"version":3,"level":"a.json","ground":"g.png","tileLayers":{"Terrain":1}}`, `tileLayers names must each be a kind identifier`},
		"layers twice":     {`{"version":3,"level":"a.json","ground":"g.png","tileLayers":{"t":1,"t":2}}`, `tileLayers lists "t" twice`},
		"layers repeated":  {`{"version":3,"level":"a.json","ground":"g.png","tileLayers":{"t":1},"tileLayers":{"u":1}}`, `duplicate field "tileLayers"`},
		"layers too big":   {`{"version":3,"level":"a.json","ground":"g.png","tileLayers":{"t":62}}`, `tileLayers t must be a whole number from 0 to 61`},
		"layers negative":  {`{"version":3,"level":"a.json","ground":"g.png","tileLayers":{"t":-1}}`, `tileLayers t must be a whole number from 0 to 61`},
		"layers decimal":   {`{"version":3,"level":"a.json","ground":"g.png","tileLayers":{"t":1.5}}`, `tileLayers t must be a whole number from 0 to 61`},
		"layers string":    {`{"version":3,"level":"a.json","ground":"g.png","tileLayers":{"t":"1"}}`, `tileLayers t must be a whole number from 0 to 61`},
		"layers array":     {`{"version":3,"level":"a.json","ground":"g.png","tileLayers":[1]}`, `tileLayers: expected "{"`},
		"layers too many":  {fmt.Sprintf(`{"version":3,"level":"a.json","ground":"g.png","tileLayers":{%s}}`, layerNames(9)), `tileLayers holds at most 8 layers`},
		"bad second":       {`{"version":3,"levels":["a.json","missing.json"],"ground":"g.png"}`, `levels[1]: stat "missing.json"`},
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

func layerNames(n int) string {
	names := make([]string, n)
	for i := range names {
		names[i] = fmt.Sprintf(`"k%d":1`, i)
	}
	return strings.Join(names, ",")
}

const tiledLevel = `{"version":5,"rows":["..."],"placements":[],"zones":[],"tiles":[{"name":"terrain","rows":["09a"]}]}`

func TestLoadChecksTileLayers(t *testing.T) {
	files := func(layers string) fstest.MapFS {
		fsys := gameFS(t, `{"version":3,"levels":["a.json","t.json"],"ground":"g.png"`+layers+`}`)
		fsys["t.json"] = &fstest.MapFile{Data: []byte(tiledLevel)}
		return fsys
	}
	loaded, err := project.Load(files(`,"tileLayers":{"terrain":10,"decor":3}`))
	if err != nil {
		t.Fatal(err)
	}
	if loaded.TileLayers["terrain"] != 10 || loaded.TileLayers["decor"] != 3 ||
		len(loaded.TileLayers) != 2 {
		t.Fatalf("TileLayers = %v", loaded.TileLayers)
	}
	if loaded, err = project.Load(files("")); err != nil || loaded.TileLayers != nil {
		t.Fatalf("without the field: %v, %v", loaded.TileLayers, err)
	}
	assertRejected(t, files(`,"tileLayers":{"terrain":9}`),
		`levels[1]: "t.json": tile layer "terrain": cell (2, 0) is 10, above the declared maximum 9`)
	assertRejected(t, files(`,"tileLayers":{"decor":9}`),
		`levels[1]: "t.json": tile layer "terrain" is not one of the declared tile layers`)
}

func FuzzLoad(f *testing.F) {
	f.Add(`{"version":1,"level":"a.json","ground":"g.png"}`)
	f.Add(threeLevels + `,"placementKinds":["spawn"],"zoneKinds":["water"]}`)
	f.Add(`{"version":3,"levels":[],"ground":"g.png"}`)
	f.Add(`{"version":3,"level":"a.json","ground":"g.png","tileLayers":{"terrain":9,"x":0}}`)
	f.Add(`{"version":3,"level":"a.json","ground":"g.png","placementProps":{"spawn":{"hp":"int"}},` +
		`"levelProps":{"title":"string"}}`)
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
			if err := l.Board.CheckTileLayers(
				loaded.TileLayers,
			); err != nil ||
				len(loaded.TileLayers) > 8 {
				t.Fatalf("accepted a level that breaks the declared tile layers: %v", err)
			}
			if err := l.Board.CheckPlacementProps(loaded.PlacementProps); err != nil ||
				l.Board.CheckLevelProps(loaded.LevelProps) != nil || len(loaded.PlacementProps) > 32 {
				t.Fatalf("accepted a level that breaks the declared props: %v", err)
			}
		}
	})
}

func TestLoadKeepsPlacementProps(t *testing.T) {
	const props = `{"version":6,"rows":["..."],"placements":[{"id":1,"kind":"spawn","x":0,"y":0,` +
		`"props":{"hp":3}}],"zones":[]}`
	fsys := gameFS(t, `{"version":3,"level":"p.json","ground":"g.png","placementKinds":["spawn"]}`)
	fsys["p.json"] = &fstest.MapFile{Data: []byte(props)}
	loaded, err := project.Load(fsys)
	if err != nil {
		t.Fatal(err)
	}
	for p := range loaded.Level.Placements() {
		if hp, ok := p.Props.Int("hp"); !ok || hp != 3 {
			t.Fatalf("hp = %d, %v", hp, ok)
		}
	}
	fsys["p.json"] = &fstest.MapFile{
		Data: []byte(strings.Replace(props, `"hp":3`, `"hp":"x","hp":1`, 1)),
	}
	assertRejected(t, fsys, `placement ID 1: props: duplicate prop "hp"`)
}

const propsLevelFile = `{"version":7,"rows":["..."],"placements":[{"id":4,"kind":"box","x":0,"y":0,` +
	`"props":{"material":"wood","w":2}}],"zones":[],"props":{"title":"Warm up"}}`

func TestLoadChecksDeclaredProps(t *testing.T) {
	files := func(extra, level string) fstest.MapFS {
		fsys := gameFS(t, `{"version":3,"level":"p.json","ground":"g.png"`+extra+`}`)
		fsys["p.json"] = &fstest.MapFile{Data: []byte(level)}
		return fsys
	}
	const declared = `,"placementKinds":["box"],"placementProps":{"box":{"w":"int","material":"string"}},` +
		`"levelProps":{"title":"string"}`
	loaded, err := project.Load(files(declared, propsLevelFile))
	if err != nil {
		t.Fatal(err)
	}
	if loaded.PlacementProps["box"]["w"] != "int" ||
		loaded.PlacementProps["box"]["material"] != "string" ||
		loaded.LevelProps["title"] != "string" {
		t.Fatalf("declarations = %v, %v", loaded.PlacementProps, loaded.LevelProps)
	}
	loaded, err = project.Load(files("", propsLevelFile))
	if err != nil || loaded.PlacementProps != nil || loaded.LevelProps != nil {
		t.Fatalf("without the fields: %v, %v", loaded.PlacementProps, err)
	}
	for diagnostic, level := range map[string]string{
		`placement ID 4: kind "box": prop "ww" is not one of the declared props`: strings.Replace(
			propsLevelFile, `"w":2`, `"ww":2`, 1),
		`placement ID 4: kind "box": prop "w" is string, and the declaration says int`: strings.Replace(
			propsLevelFile, `"w":2`, `"w":"2"`, 1),
		`level props: prop "titel" is not one of the declared props`: strings.Replace(
			propsLevelFile, `"title"`, `"titel"`, 1),
	} {
		assertRejected(t, files(declared, level), `level: "p.json": `+diagnostic)
	}
	// A kind that the declaration does not name is not checked.
	other := strings.Replace(propsLevelFile, `"kind":"box"`, `"kind":"crate"`, 1)
	if _, err = project.Load(
		files(strings.Replace(declared, `"placementKinds":["box"],`, "", 1), other),
	); err != nil {
		t.Fatalf("an undeclared kind: %v", err)
	}
}

func TestManifestPropDeclarationRejections(t *testing.T) {
	for declaration, diagnostic := range map[string]string{
		`"placementProps":{}`:                                                       "placementProps needs 1 to 32 kinds",
		`"placementProps":{"box":{}}`:                                               "placementProps box needs 1 to 8 props",
		`"placementProps":{"box":{"w":"float"}}`:                                    `placementProps box w must be "int", "string", or "bool"`,
		`"placementProps":{"box":{"w":3}}`:                                          `placementProps box w must be "int"`,
		`"placementProps":{"box":{"W":"int"}}`:                                      "keys must each be a kind identifier",
		`"placementProps":{"Box":{"w":"int"}}`:                                      "names must each be a kind identifier",
		`"placementProps":{"box":{"w":"int","w":"int"}}`:                            `placementProps box lists "w" twice`,
		`"placementProps":{"box":{"w":"int"},"box":{"h":"int"}}`:                    `placementProps lists "box" twice`,
		`"placementProps":{"box":{"w":"int"}},"placementProps":{"box":{"w":"int"}}`: `duplicate field "placementProps"`,
		`"placementProps":[]`:                                                       "placementProps",
		`"levelProps":{}`:                                                           "levelProps needs 1 to 8 props",
		`"levelProps":{"title":"text"}`:                                             `levelProps title must be "int", "string", or "bool"`,
		`"levelProps":{"a":"int","b":"int","c":"int","d":"int","e":"int","f":"int","g":"int","h":"int","i":"int"}`: "levelProps holds at most 8 props",
		`"placementKinds":["crate"],"placementProps":{"box":{"w":"int"}}`:                                          `placementProps declares "box", which is not one of the placementKinds`,
	} {
		assertRejected(
			t,
			gameFS(t, `{"version":3,"level":"a.json","ground":"g.png",`+declaration+`}`),
			diagnostic,
		)
	}
	for _, field := range []string{`"placementProps":{"box":{"w":"int"}}`, `"levelProps":{"title":"string"}`} {
		assertRejected(t, gameFS(t, `{"version":2,"level":"a.json","ground":"g.png",`+field+`}`),
			"needs project version 3")
	}
}
