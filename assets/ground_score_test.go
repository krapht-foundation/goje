package assets

import (
	"image/color"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/krapht-foundation/goje/audio"
	"github.com/krapht-foundation/goje/level"
)

const squareProjectText = `{"version":1,"level":"arena.json","ground":"floor.png",` +
	`"groundSize":{"width":16,"height":16}}`

func scoreBytes(t *testing.T) []byte {
	t.Helper()
	data, err := audio.EncodeScore(audio.Score{
		Version: audio.ScoreVersion,
		Tempo:   120,
		Steps:   16,
		Channels: []audio.Channel{
			{Waveform: audio.Sine, Notes: []audio.Note{{Step: 0, Pitch: 69, Length: 4, Level: 100}}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// squareSet is a project with a 16 × 16 ground, a score, and a manifest that names them.
func squareSet(t *testing.T) fstest.MapFS {
	t.Helper()
	board, err := level.Encode([]string{"....", "...."}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	return fstest.MapFS{
		"goje.json":  {Data: []byte(squareProjectText)},
		"arena.json": {Data: board},
		"floor.png":  {Data: pngBytes(t, 16, 16, color.NRGBA{R: 9, A: 255})},
		"title.json": {Data: scoreBytes(t)},
		"assets.json": {Data: []byte(`{"version":1,"assets":[` +
			`{"name":"floor","kind":"ground","path":"floor.png"},` +
			`{"name":"title","kind":"score","path":"title.json"}]}`)},
	}
}

func TestGroundKindUsesProjectGroundSize(t *testing.T) {
	t.Parallel()
	b := mustLoad(t, squareSet(t))
	if r, ok := b.Rect("floor"); !ok || r.Dx() != 16 || r.Dy() != 16 {
		t.Errorf("Rect(floor) = %v, %v, want a 16 × 16 rectangle", r, ok)
	}
	// The same 16 × 16 PNG is not a tile, which is 32 × 16.
	fsys := squareSet(t)
	fsys["assets.json"] = &fstest.MapFile{Data: []byte(
		`{"version":1,"assets":[{"name":"floor","kind":"tile","path":"floor.png"}]}`)}
	if _, err := Load(fsys); err == nil {
		t.Error("a 16 × 16 PNG loaded as a tile")
	}
}

func TestGroundKindRejections(t *testing.T) {
	t.Parallel()
	wrongSize := squareSet(t)
	wrongSize["floor.png"] = &fstest.MapFile{Data: pngBytes(t, 32, 16, color.NRGBA{A: 255})}
	noProject := squareSet(t)
	delete(noProject, "goje.json")
	for name, tc := range map[string]struct {
		fsys fstest.MapFS
		want string
	}{
		"a PNG of another size": {wrongSize, "ground"},
		"no project":            {noProject, "needs a valid goje.json"},
	} {
		if _, err := Load(tc.fsys); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err = %v, want %q", name, err, tc.want)
		}
	}
}

func TestScoreKind(t *testing.T) {
	t.Parallel()
	b := mustLoad(t, squareSet(t))
	score, ok := b.Score("title")
	if !ok || score.Tempo != 120 || score.Steps != 16 {
		t.Errorf("Score(title) = %+v, %v", score, ok)
	}
	if _, ok := b.Score("floor"); ok {
		t.Error("Score accepted a ground asset")
	}
	bad := squareSet(t)
	bad["title.json"] = &fstest.MapFile{Data: []byte(`{"version":1,"tempo":9999}`)}
	if _, err := Load(bad); err == nil || !strings.Contains(err.Error(), `asset "title"`) {
		t.Errorf("an invalid score: err = %v, want the asset named", err)
	}
	big := squareSet(t)
	big["title.json"] = &fstest.MapFile{Data: make([]byte, audio.MaxScoreBytes+1)}
	if _, err := Load(big); err == nil {
		t.Error("an oversized score loaded")
	}
}

func TestProjectWithoutManifest(t *testing.T) {
	t.Parallel()
	fsys := squareSet(t)
	delete(fsys, "assets.json")
	delete(fsys, "title.json")
	b := mustLoad(t, fsys)
	entries := b.Entries()
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name+":"+string(entry.Kind))
	}
	if got := strings.Join(names, " "); got != "level:level ground:ground" {
		t.Errorf("entries = %q", got)
	}
	if r, _ := b.Rect("ground"); r.Dx() != 16 {
		t.Errorf("ground width = %d, want 16", r.Dx())
	}
	lock, err := b.Lock()
	if err != nil || !strings.Contains(string(lock), `"path": "goje.json"`) {
		t.Fatalf("lock = %s, %v, want the project as the manifest", lock, err)
	}
	if err := b.VerifyLock(lock); err != nil {
		t.Error(err)
	}
	fsys["floor.png"] = &fstest.MapFile{Data: pngBytes(t, 16, 16, color.NRGBA{G: 9, A: 255})}
	if err := mustLoad(
		t,
		fsys,
	).VerifyLock(lock); err == nil ||
		!strings.Contains(err.Error(), "floor.png") {
		t.Errorf("a changed ground: %v", err)
	}
	fsys["goje.json"] = &fstest.MapFile{Data: []byte(`{"version":1}`)}
	if _, err := Load(fsys); err == nil || !strings.Contains(err.Error(), "goje.json") {
		t.Errorf("an invalid project: %v", err)
	}
	delete(fsys, "goje.json")
	if _, err := Load(fsys); err == nil || !strings.Contains(err.Error(), "assets.json") {
		t.Errorf("no manifest at all: %v", err)
	}
}

// FuzzLoadManifestAndScore feeds hostile manifests and scores to Load, which must reject them
// without a panic and never return a partial bundle.
func FuzzLoadManifestAndScore(f *testing.F) {
	f.Add(
		[]byte(`{"version":1,"assets":[{"name":"t","kind":"score","path":"t.json"}]}`),
		[]byte(`{"version":1}`),
	)
	f.Add([]byte(`{"version":1,"assets":[{"name":"g","kind":"ground","path":"t.json"}]}`), []byte{})
	f.Add([]byte(`{"version":1,"assets":[{"name":"r","kind":"autotile","path":"t.png"}]}`), []byte{})
	f.Fuzz(func(t *testing.T, manifest, score []byte) {
		fsys := fstest.MapFS{
			"assets.json": {Data: manifest},
			"t.json":      {Data: score},
			"t.png":       {Data: score},
			"goje.json":   {Data: []byte(squareProjectText)},
		}
		if b, err := Load(fsys); (b == nil) == (err == nil) {
			t.Errorf("Load returned %v and %v", b, err)
		}
	})
}

// TestDerivedLevelNames checks the names that a project's levels get when it has no assets.json:
// the legacy single level is "level", and the levels of a version 3 manifest take their stems.
func TestDerivedLevelNames(t *testing.T) {
	t.Parallel()
	board, err := level.Encode([]string{"...."}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	files := func(manifest string, levels ...string) fstest.MapFS {
		fsys := fstest.MapFS{
			"goje.json": {Data: []byte(manifest)},
			"floor.png": {Data: pngBytes(t, 32, 16, color.NRGBA{A: 255})},
		}
		for _, name := range levels {
			fsys[name] = &fstest.MapFile{Data: board}
		}
		return fsys
	}
	entries := func(fsys fstest.MapFS) string {
		all := mustLoad(t, fsys).Entries()
		got := make([]string, 0, len(all))
		for _, e := range all {
			got = append(got, e.Name+"="+e.Path)
		}
		return strings.Join(got, " ")
	}
	legacy := files(`{"version":1,"level":"arena.json","ground":"floor.png"}`, "arena.json")
	if got, want := entries(legacy), "level=arena.json ground=floor.png"; got != want {
		t.Errorf("legacy entries = %q, want %q", got, want)
	}
	many := files(
		`{"version":3,"levels":["levels/boss-1.json","dungeon/boss-1.json","2nd.json","ground.json"],`+
			`"ground":"floor.png"}`,
		"levels/boss-1.json",
		"dungeon/boss-1.json",
		"2nd.json",
		"ground.json",
	)
	want := "boss_1=levels/boss-1.json boss_1_2=dungeon/boss-1.json l2nd=2nd.json " +
		"ground_2=ground.json ground=floor.png"
	if got := entries(many); got != want {
		t.Errorf("version 3 entries = %q, want %q", got, want)
	}
	b := mustLoad(t, many)
	if _, ok := b.Level("l2nd"); !ok {
		t.Error("a derived level is not reachable by its name")
	}
}
