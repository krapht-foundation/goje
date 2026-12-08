package project_test

import (
	"bytes"
	"embed"
	"fmt"
	"image"
	"image/png"
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/krapht-foundation/goje/project"
	"github.com/krapht-foundation/goje/tile"
)

//go:embed testdata/valid
var assets embed.FS

const validManifest = `{"version":1,"level":"levels/arena.json","ground":"art/stone.png"}`

func TestLoadEmbedded(t *testing.T) {
	root, err := fs.Sub(assets, "testdata/valid")
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := project.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	width, height := loaded.Level.Size()
	if width != 2 || height != 2 || loaded.Level.Walkable(1, 0) {
		t.Fatalf("wrong level: %d × %d, wall walkable = %t", width, height, loaded.Level.Walkable(1, 0))
	}
	foundBeacon := false
	for p := range loaded.Level.Placements() {
		foundBeacon = p.Kind == "beacon" && p.X == 1 && p.Y == 1
	}
	if !foundBeacon {
		t.Fatal("game-defined beacon placement did not survive the project load")
	}
	red, green, blue, alpha := loaded.Ground.At(13, 5).RGBA()
	_, _, _, cornerAlpha := loaded.Ground.At(0, 0).RGBA()
	accent := [4]uint32{red >> 8, green >> 8, blue >> 8, alpha >> 8}
	if accent != [4]uint32{174, 92, 214, 255} || cornerAlpha != 0 {
		t.Fatalf("wrong ground pixels: accent %v, corner alpha %04x", accent, cornerAlpha)
	}
}

func TestRejectManifest(t *testing.T) {
	for name, tc := range map[string]struct{ input, diagnostic string }{
		"malformed":         {`{"version":1`, "goje.json"},
		"non-object":        {`[]`, "expected"},
		"over budget":       {validManifest + strings.Repeat(" ", 4097-len(validManifest)), "4096 bytes"},
		"non UTF-8":         {validManifest + "\xff", "UTF-8"},
		"trailing value":    {validManifest + ` {}`, "unexpected data"},
		"missing ground":    {`{"version":1,"level":"arena.json"}`, `missing field "ground"`},
		"duplicate version": {`{"version":1,"version":1}`, `duplicate field "version"`},
		"duplicate path":    {`{"level":"arena.json","\u006cevel":"other.json"}`, `duplicate field "level"`},
		"wrong-case key":    {`{"Version":1}`, `unknown field "Version"`},
		"unknown nested":    {`{"extra":{"version":1}}`, `unknown field "extra"`},
		"null path":         {`{"ground":null}`, "ground must be"},
		"nested path":       {`{"ground":[]}`, "ground must be"},
		"unknown version":   {`{"version":4}`, "unsupported project version 4 (want 1, 2, or 3)"},
		"v1 autotile":       {`{"version":1,"level":"a.json","ground":"g.png","autotile":"s.png"}`, `"autotile" needs project version 2`},
		"autotile first":    {`{"autotile":"s.png","level":"a.json","ground":"g.png","version":1}`, `"autotile" needs project version 2`},
		"dup autotile":      {`{"autotile":"s.png","autotile":"s.png"}`, `duplicate field "autotile"`},
		"null autotile":     {`{"version":2,"autotile":null}`, "autotile must be"},
		"autotile ext":      {`{"version":2,"autotile":"s.json"}`, "autotile must be a portable relative"},
		"null version":      {`{"version":null}`, "version must be a JSON integer"},
		"fractional":        {`{"version":1.0}`, "version must be a JSON integer"},
		"exponent":          {`{"version":1e0}`, "version must be a JSON integer"},
	} {
		t.Run(name, func(t *testing.T) {
			assertRejected(t, fstest.MapFS{"goje.json": {Data: []byte(tc.input)}}, tc.diagnostic)
		})
	}
}

func TestRejectPaths(t *testing.T) {
	for _, name := range []string{
		"", "/arena.json", "../arena.json", "levels/./arena.json", "levels//arena.json", `levels\arena.json`,
		"c:/arena.json", "http://host/arena.json", "levels/%2e%2e/arena.json", "levels/arena.JSON", "Arena.json",
		"levels/arena.png", "levels/.json", "_levels/arena.json", "arena file.json", "lével.json", "con/arena.json",
		"levels/lpt9.json", strings.Repeat("x", 124) + ".json",
	} {
		t.Run(name, func(t *testing.T) {
			input := fmt.Sprintf(`{"version":1,"level":%q,"ground":"art/stone.png"}`, name)
			root := fstest.MapFS{"goje.json": {Data: []byte(input)}}
			assertRejected(t, root, "level must be a portable relative")
		})
	}
}

func TestRejectAssets(t *testing.T) {
	for name, tc := range map[string]struct {
		board, ground *fstest.MapFile
		diagnostic    string
	}{
		"missing level":    {nil, nil, `stat "levels/arena.json"`},
		"directory":        {&fstest.MapFile{Mode: fs.ModeDir}, nil, `"levels/arena.json" is not a regular file`},
		"named pipe":       {&fstest.MapFile{Mode: fs.ModeNamedPipe}, nil, `"levels/arena.json" is not a regular file`},
		"malformed level":  {&fstest.MapFile{Data: []byte(`{}`)}, nil, `decode "levels/arena.json"`},
		"oversized level":  {&fstest.MapFile{Data: make([]byte, 256<<10+1)}, nil, "level exceeds"},
		"missing ground":   {validBoard(), nil, `stat "art/stone.png"`},
		"malformed ground": {validBoard(), &fstest.MapFile{Data: []byte("not a PNG")}, `decode "art/stone.png"`},
		"oversized ground": {validBoard(), &fstest.MapFile{Data: make([]byte, 64<<10+1)}, "tile PNG exceeds"},
	} {
		t.Run(name, func(t *testing.T) {
			root := fstest.MapFS{"goje.json": {Data: []byte(validManifest)}}
			if tc.board != nil {
				root["levels/arena.json"] = tc.board
			}
			if tc.ground != nil {
				root["art/stone.png"] = tc.ground
			}
			assertRejected(t, root, tc.diagnostic)
		})
	}
}

func TestLoadAutotile(t *testing.T) {
	set, err := tile.EncodeSet(image.NewNRGBA(image.Rect(0, 0, 128, 64)))
	if err != nil {
		t.Fatal(err)
	}
	ground, err := fs.ReadFile(assets, "testdata/valid/art/stone.png")
	if err != nil {
		t.Fatal(err)
	}
	base := func(manifest string) fstest.MapFS {
		return fstest.MapFS{
			"goje.json":         {Data: []byte(manifest)},
			"levels/arena.json": validBoard(),
			"art/stone.png":     {Data: ground},
		}
	}
	const v2 = `{"version":2,"level":"levels/arena.json","ground":"art/stone.png","autotile":"art/set.png"}`
	t.Run("version 2 with set", func(t *testing.T) {
		root := base(v2)
		root["art/set.png"] = &fstest.MapFile{Data: set}
		loaded, err := project.Load(root)
		if err != nil || loaded.Autotile == nil || loaded.Autotile.Image().Bounds().Dx() != 128 {
			t.Fatalf("Load = %v, set %v", err, loaded.Autotile)
		}
	})
	t.Run("version 2 without set", func(t *testing.T) {
		loaded, err := project.Load(
			base(`{"version":2,"level":"levels/arena.json","ground":"art/stone.png"}`),
		)
		if err != nil || loaded.Autotile != nil {
			t.Fatalf("Load = %v, set %v", err, loaded.Autotile)
		}
	})
	t.Run("version 1 has no set", func(t *testing.T) {
		loaded, err := project.Load(base(validManifest))
		if err != nil || loaded.Autotile != nil {
			t.Fatalf("Load = %v, set %v", err, loaded.Autotile)
		}
	})
	for name, tc := range map[string]struct {
		file       *fstest.MapFile
		diagnostic string
	}{
		"missing set":   {nil, `stat "art/set.png"`},
		"directory":     {&fstest.MapFile{Mode: fs.ModeDir}, `"art/set.png" is not a regular file`},
		"single tile":   {&fstest.MapFile{Data: ground}, "128 × 64"},
		"oversized set": {&fstest.MapFile{Data: make([]byte, 64<<10+1)}, "tile set PNG exceeds"},
	} {
		t.Run(name, func(t *testing.T) {
			root := base(v2)
			if tc.file != nil {
				root["art/set.png"] = tc.file
			}
			assertRejected(t, root, tc.diagnostic)
		})
	}
}

func validBoard() *fstest.MapFile {
	return &fstest.MapFile{Data: []byte(`{"version":1,"rows":["."],"placements":[]}`)}
}

func assertRejected(t *testing.T, root fs.FS, diagnostic string) {
	t.Helper()
	loaded, err := project.Load(root)
	if err == nil || !strings.Contains(err.Error(), diagnostic) {
		t.Fatalf("load error = %v, want %q", err, diagnostic)
	}
	if width, height := loaded.Level.Size(); width != 0 || height != 0 || loaded.Ground != nil ||
		loaded.Autotile != nil {
		t.Fatal("load exposed a partial project")
	}
}

func TestGroundSize(t *testing.T) {
	square := func(w, h int) *fstest.MapFile {
		var buf bytes.Buffer
		if err := png.Encode(&buf, image.NewNRGBA(image.Rect(0, 0, w, h))); err != nil {
			t.Fatal(err)
		}
		return &fstest.MapFile{Data: buf.Bytes()}
	}
	const head = `{"version":%d,"level":"levels/arena.json","ground":"art/stone.png"%s}`
	load := func(version int, extra string, ground *fstest.MapFile) (project.Project, error) {
		return project.Load(fstest.MapFS{
			"goje.json":         {Data: fmt.Appendf(nil, head, version, extra)},
			"levels/arena.json": validBoard(),
			"art/stone.png":     ground,
			"art/set.png":       {Data: make([]byte, 1)},
		})
	}
	for name, tc := range map[string]struct {
		version int
		extra   string
		w, h    int
		want    image.Point
	}{
		"default":   {1, "", 32, 16, image.Pt(32, 16)},
		"custom v1": {1, `,"groundSize":{"width":32,"height":32}`, 32, 32, image.Pt(32, 32)},
		"custom v2": {2, `,"groundSize":{"height":8,"width":256}`, 256, 8, image.Pt(256, 8)},
		"explicit":  {1, `,"groundSize":{"width":32,"height":16}`, 32, 16, image.Pt(32, 16)},
		"smallest":  {1, `,"groundSize":{"width":1,"height":1}`, 1, 1, image.Pt(1, 1)},
	} {
		t.Run(name, func(t *testing.T) {
			loaded, err := load(tc.version, tc.extra, square(tc.w, tc.h))
			if err != nil || loaded.GroundSize != tc.want || loaded.Ground.Bounds().Size() != tc.want {
				t.Fatalf("load = %v, size %v, want %v", err, loaded.GroundSize, tc.want)
			}
		})
	}
	for name, tc := range map[string]struct{ extra, diagnostic string }{
		"too wide":      {`,"groundSize":{"width":257,"height":16}`, "width must be a whole number from 1 to 256"},
		"too tall":      {`,"groundSize":{"width":32,"height":257}`, "height must be a whole number from 1 to 256"},
		"zero":          {`,"groundSize":{"width":0,"height":16}`, "width must be a whole number"},
		"negative":      {`,"groundSize":{"width":32,"height":-16}`, "height must be a whole number"},
		"fractional":    {`,"groundSize":{"width":32.5,"height":16}`, "width must be a whole number"},
		"exponent":      {`,"groundSize":{"width":3.2e1,"height":16}`, "width must be a whole number"},
		"string":        {`,"groundSize":{"width":"32","height":16}`, "width must be a whole number"},
		"null":          {`,"groundSize":{"width":null,"height":16}`, "width must be a whole number"},
		"huge":          {`,"groundSize":{"width":99999999999999999999,"height":16}`, "width must be a whole number"},
		"missing":       {`,"groundSize":{"width":32}`, `needs both "width" and "height"`},
		"empty":         {`,"groundSize":{}`, `needs both "width" and "height"`},
		"not object":    {`,"groundSize":32`, "groundSize"},
		"array":         {`,"groundSize":[32,16]`, "groundSize"},
		"unknown field": {`,"groundSize":{"width":32,"height":16,"depth":1}`, `unknown groundSize field "depth"`},
		"dup side":      {`,"groundSize":{"width":32,"width":32,"height":16}`, `duplicate groundSize field "width"`},
		"dup field": {
			`,"groundSize":{"width":32,"height":16},"groundSize":{"width":32,"height":16}`,
			`duplicate field "groundSize"`,
		},
		"autotile": {
			`,"autotile":"art/set.png","groundSize":{"width":32,"height":32}`,
			`"groundSize" must be 32 × 16 with an "autotile" set`,
		},
		"autotile first": {
			`,"groundSize":{"width":32,"height":32},"autotile":"art/set.png"`,
			`"groundSize" must be 32 × 16 with an "autotile" set`,
		},
	} {
		t.Run("reject "+name, func(t *testing.T) {
			loaded, err := load(2, tc.extra, square(32, 16))
			if err == nil || !strings.Contains(err.Error(), tc.diagnostic) || loaded.Ground != nil {
				t.Fatalf("load error = %v, want %q", err, tc.diagnostic)
			}
		})
	}
	t.Run("size mismatch names both sizes", func(t *testing.T) {
		_, err := load(1, `,"groundSize":{"width":32,"height":32}`, square(32, 16))
		if err == nil || !strings.Contains(err.Error(), "must be 32 × 32 pixels, got 32 × 16") {
			t.Fatalf("load error = %v", err)
		}
		_, err = load(1, "", square(32, 32))
		if err == nil || !strings.Contains(err.Error(), "must be 32 × 16 pixels, got 32 × 32") {
			t.Fatalf("default load error = %v", err)
		}
	})
	t.Run("byte limit", func(t *testing.T) {
		ground := &fstest.MapFile{Data: make([]byte, 64<<10+1)}
		if _, err := load(1, `,"groundSize":{"width":256,"height":256}`, ground); err == nil ||
			!strings.Contains(err.Error(), "tile PNG exceeds 64 KiB") {
			t.Fatalf("load error = %v", err)
		}
	})
	t.Run("explicit default with autotile", func(t *testing.T) {
		_, err := load(
			2,
			`,"autotile":"art/set.png","groundSize":{"width":32,"height":16}`,
			square(32, 16),
		)
		if err == nil || strings.Contains(err.Error(), "groundSize") {
			t.Fatalf("load error = %v, want only the autotile decode failure", err)
		}
	})
}

func TestLoadSquareAutotile(t *testing.T) {
	encode := func(w, h int) *fstest.MapFile {
		var buf bytes.Buffer
		if err := png.Encode(&buf, image.NewNRGBA(image.Rect(0, 0, w, h))); err != nil {
			t.Fatal(err)
		}
		return &fstest.MapFile{Data: buf.Bytes()}
	}
	const head = `{"version":%d,"level":"levels/arena.json","ground":"art/stone.png"%s}`
	const square = `,"groundSize":{"width":16,"height":16},"autotile":"art/set.png","autotileLayout":"square47"`
	load := func(version int, extra string, ground, set *fstest.MapFile) (project.Project, error) {
		return project.Load(fstest.MapFS{
			"goje.json":         {Data: fmt.Appendf(nil, head, version, extra)},
			"levels/arena.json": validBoard(),
			"art/stone.png":     ground,
			"art/set.png":       set,
		})
	}
	t.Run("square set", func(t *testing.T) {
		loaded, err := load(2, square, encode(16, 16), encode(128, 96))
		if err != nil || loaded.AutotileSquare == nil || loaded.Autotile != nil {
			t.Fatalf("Load = %v, square %v, isometric %v", err, loaded.AutotileSquare, loaded.Autotile)
		}
		if got, want := loaded.AutotileSquare.Variant(9), image.Rect(16, 16, 32, 32); got != want {
			t.Fatalf("Variant(9) = %v, want %v", got, want)
		}
	})
	t.Run("order of fields", func(t *testing.T) {
		extra := `,"autotileLayout":"square47","autotile":"art/set.png","groundSize":{"width":32,"height":32}`
		loaded, err := load(2, extra, encode(32, 32), encode(256, 192))
		if err != nil || loaded.AutotileSquare == nil || loaded.GroundSize != image.Pt(32, 32) {
			t.Fatalf("Load = %v, size %v", err, loaded.GroundSize)
		}
	})
	t.Run("default ground size", func(t *testing.T) {
		extra := `,"autotile":"art/set.png","autotileLayout":"square47"`
		loaded, err := load(2, extra, encode(32, 16), encode(256, 96))
		if err != nil || loaded.AutotileSquare == nil {
			t.Fatalf("Load = %v", err)
		}
	})
	for name, tc := range map[string]struct {
		extra, diagnostic string
		set               *fstest.MapFile
	}{
		"isometric set at 16 × 16": {square, "square tile set PNG must be 128 × 96", encode(128, 64)},
		"one tile":                 {square, "128 × 96", encode(16, 16)},
		"oversized set":            {square, "square tile set PNG exceeds", &fstest.MapFile{Data: make([]byte, 64<<10+1)}},
		"directory":                {square, `"art/set.png" is not a regular file`, &fstest.MapFile{Mode: fs.ModeDir}},
		"missing set":              {square, `stat "art/set.png"`, nil},
		"layout alone": {
			`,"autotileLayout":"square47"`, `field "autotileLayout" needs an "autotile" set`, encode(128, 96),
		},
		"unknown layout": {
			`,"autotile":"art/set.png","autotileLayout":"blob"`, `autotileLayout must be "square47"`, nil,
		},
		"layout number": {`,"autotile":"art/set.png","autotileLayout":47`, `autotileLayout must be`, nil},
		"layout null":   {`,"autotile":"art/set.png","autotileLayout":null`, `autotileLayout must be`, nil},
		"layout empty":  {`,"autotile":"art/set.png","autotileLayout":""`, `autotileLayout must be`, nil},
		"layout twice": {
			`,"autotile":"art/set.png","autotileLayout":"square47","autotileLayout":"square47"`,
			`duplicate field "autotileLayout"`, nil,
		},
	} {
		t.Run("reject "+name, func(t *testing.T) {
			loaded, err := load(2, tc.extra, encode(16, 16), tc.set)
			if err == nil || !strings.Contains(err.Error(), tc.diagnostic) {
				t.Fatalf("Load error = %v, want %q", err, tc.diagnostic)
			}
			if loaded.AutotileSquare != nil || loaded.Ground != nil {
				t.Fatal("Load exposed a partial project")
			}
		})
	}
	t.Run("reject version 1", func(t *testing.T) {
		_, err := load(1, square, encode(16, 16), encode(128, 96))
		if err == nil || !strings.Contains(err.Error(), `"autotile" needs project version 2`) {
			t.Fatalf("Load error = %v", err)
		}
	})
	t.Run("custom size without layout is still refused", func(t *testing.T) {
		extra := `,"groundSize":{"width":16,"height":16},"autotile":"art/set.png"`
		_, err := load(2, extra, encode(16, 16), encode(128, 96))
		if err == nil ||
			!strings.Contains(err.Error(), `"groundSize" must be 32 × 16 with an "autotile" set`) {
			t.Fatalf("Load error = %v", err)
		}
	})
}
