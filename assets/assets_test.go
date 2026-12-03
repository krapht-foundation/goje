package assets

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io/fs"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/krapht-foundation/goje/audio"
	"github.com/krapht-foundation/goje/level"
	"github.com/krapht-foundation/goje/platform"
)

const manifestText = `{
  "version": 1,
  "assets": [
    {"name": "floor", "kind": "tile", "path": "floor.png"},
    {"name": "pic", "kind": "image", "path": "art/pic.png"},
    {"name": "hero", "kind": "sheet", "path": "hero"},
    {"name": "arena", "kind": "level", "path": "arena.json"},
    {"name": "text", "kind": "strings", "path": "text.json"},
    {"name": "swing", "kind": "sound", "path": "sounds/swing.wav"}
  ]
}`

const stringsText = `{"version":1,"default":"en","locales":{"en":{"a":"A"},"pt":{"a":"Á"}}}`

func pngBytes(t *testing.T, w, h int, c color.NRGBA) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.Draw(img, img.Bounds(), image.NewUniform(c), image.Point{}, draw.Src)
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func sheetJSON(w, h int) string {
	return fmt.Sprintf(`{"version":1,"clips":[{"name":"idle","frames":[`+
		`{"x":0,"y":0,"width":%d,"height":%d,"pivotX":0,"pivotY":%d,"ticks":1}]}]}`, w, h, h)
}

// set returns a valid asset set. The files have fixed modification times.
func set(t *testing.T) fstest.MapFS {
	t.Helper()
	board, err := level.Encode([]string{"....", "...."}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	sound, err := audio.EncodeWAV(make([]byte, 64))
	if err != nil {
		t.Fatal(err)
	}
	mod := time.Unix(1000, 0)
	files := map[string][]byte{
		"assets.json":      []byte(manifestText),
		"floor.png":        pngBytes(t, 32, 16, color.NRGBA{R: 255, A: 255}),
		"art/pic.png":      pngBytes(t, 8, 6, color.NRGBA{G: 255, A: 255}),
		"hero.png":         pngBytes(t, 24, 24, color.NRGBA{B: 255, A: 255}),
		"hero.json":        []byte(sheetJSON(24, 24)),
		"arena.json":       board,
		"text.json":        []byte(stringsText),
		"sounds/swing.wav": sound,
	}
	fsys := fstest.MapFS{}
	for name, data := range files {
		fsys[name] = &fstest.MapFile{Data: data, ModTime: mod}
	}
	return fsys
}

func mustLoad(t *testing.T, root fs.FS) *Bundle {
	t.Helper()
	b, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestLoadKindsAndPacking(t *testing.T) {
	t.Parallel()
	fsys := set(t)
	b := mustLoad(t, fsys)
	decoded := func(name string) image.Image {
		img, err := png.Decode(bytes.NewReader(fsys[name].Data))
		if err != nil {
			t.Fatal(err)
		}
		return img
	}
	atlas, at := platform.Pack(decoded("floor.png"), decoded("art/pic.png"), decoded("hero.png"))
	if !bytes.Equal(b.Image().Pix, atlas.Pix) || b.Image().Rect != atlas.Rect {
		t.Fatal("the atlas differs from platform.Pack of the images in manifest order")
	}
	for i, name := range []string{"floor", "pic", "hero"} {
		got, ok := b.At(name)
		if !ok || got != at[i] {
			t.Errorf("At(%q) = %v, %v; want %v", name, got, ok, at[i])
		}
		rect, ok := b.Rect(name)
		size := decoded([]string{"floor.png", "art/pic.png", "hero.png"}[i]).Bounds().Size()
		want := image.Rectangle{Min: at[i], Max: at[i].Add(size)}
		if !ok || rect != want {
			t.Errorf("Rect(%q) = %v, %v; want %v", name, rect, ok, want)
		}
	}
	if sheet, ok := b.Sheet("hero"); !ok {
		t.Error("Sheet(hero) is missing")
	} else if _, ok := sheet.Clip("idle"); !ok {
		t.Error("the sheet lacks its clip")
	}
	if board, ok := b.Level("arena"); !ok || board.Version() != 1 {
		t.Errorf("Level(arena) = %v, %v", board, ok)
	}
	if table, ok := b.Strings("text"); !ok || table.Get("pt", "a") != "Á" {
		t.Error("Strings(text) is wrong")
	}
	if clip, ok := b.Sound("swing"); !ok || len(clip.PCM()) != 64 {
		t.Error("Sound(swing) is wrong")
	}
	if got, ok := b.File("hero", ".json"); !ok || !bytes.Equal(got, fsys["hero.json"].Data) {
		t.Error("File(hero, .json) is wrong")
	}
	if got, ok := b.File("swing", ".wav"); !ok || !bytes.Equal(got, fsys["sounds/swing.wav"].Data) {
		t.Error("File(swing, .wav) is wrong")
	}
	if len(b.Entries()) != 6 || b.Entries()[2] != (Entry{"hero", KindSheet, "hero"}) {
		t.Errorf("Entries = %v", b.Entries())
	}
}

func TestWrongNamesAndKinds(t *testing.T) {
	t.Parallel()
	b := mustLoad(t, set(t))
	if _, ok := b.At("arena"); ok {
		t.Error("At accepted a level")
	}
	if _, ok := b.Rect("nope"); ok {
		t.Error("Rect accepted an unknown name")
	}
	if _, ok := b.Sheet("floor"); ok {
		t.Error("Sheet accepted a tile")
	}
	if _, ok := b.Level("text"); ok {
		t.Error("Level accepted strings")
	}
	if _, ok := b.Strings("arena"); ok {
		t.Error("Strings accepted a level")
	}
	if _, ok := b.Sound("hero"); ok {
		t.Error("Sound accepted a sheet")
	}
	for _, ext := range []string{".wav", "", ".xml"} {
		if _, ok := b.File("hero", ext); ok {
			t.Errorf("File accepted extension %q", ext)
		}
	}
	if _, ok := b.File("nope", ".png"); ok {
		t.Error("File accepted an unknown name")
	}
}

func TestManifestRejections(t *testing.T) {
	t.Parallel()
	entry := func(name, kind, path string) string {
		return fmt.Sprintf(`{"name":%q,"kind":%q,"path":%q}`, name, kind, path)
	}
	wrap := func(entries ...string) string {
		return `{"version":1,"assets":[` + strings.Join(entries, ",") + `]}`
	}
	many := make([]string, 129)
	for i := range many {
		many[i] = entry(fmt.Sprintf("a%d", i), "image", fmt.Sprintf("a%d.png", i))
	}
	long := strings.Repeat("a", 33)
	for name, text := range map[string]string{
		"empty":                "",
		"not an object":        `[]`,
		"bad version":          `{"version":2,"assets":[]}`,
		"float version":        `{"version":1.0,"assets":[]}`,
		"null version":         `{"version":null,"assets":[]}`,
		"string version":       `{"version":"1","assets":[]}`,
		"missing version":      `{"assets":[]}`,
		"missing assets":       `{"version":1}`,
		"null assets":          `{"version":1,"assets":null}`,
		"duplicate version":    `{"version":1,"version":1,"assets":[]}`,
		"duplicate assets":     `{"version":1,"assets":[],"assets":[]}`,
		"unknown field":        `{"version":1,"assets":[],"extra":1}`,
		"trailing data":        wrap() + ` {}`,
		"unknown entry field":  wrap(`{"name":"a","kind":"image","path":"a.png","x":"y"}`),
		"missing name":         wrap(`{"kind":"image","path":"a.png"}`),
		"missing kind":         wrap(`{"name":"a","path":"a.png"}`),
		"missing path":         wrap(`{"name":"a","kind":"image"}`),
		"duplicate name field": wrap(`{"name":"a","name":"b","kind":"image","path":"a.png"}`),
		"null field":           wrap(`{"name":"a","kind":null,"path":"a.png"}`),
		"number field":         wrap(`{"name":1,"kind":"image","path":"a.png"}`),
		"entry not object":     wrap(`"a"`),
		"empty name":           wrap(entry("", "image", "a.png")),
		"upper name":           wrap(entry("A", "image", "a.png")),
		"digit name":           wrap(entry("1a", "image", "a.png")),
		"hyphen name":          wrap(entry("a-b", "image", "a.png")),
		"long name":            wrap(entry(long, "image", "a.png")),
		"duplicate name":       wrap(entry("a", "image", "a.png"), entry("a", "image", "b.png")),
		"unknown kind":         wrap(entry("a", "font", "a.png")),
		"wrong extension":      wrap(entry("a", "image", "a.json")),
		"sheet extension":      wrap(entry("a", "sheet", "a.png")),
		"absolute path":        wrap(entry("a", "image", "/a.png")),
		"dot dot path":         wrap(entry("a", "image", "../a.png")),
		"upper path":           wrap(entry("a", "image", "A.png")),
		"reserved path":        wrap(entry("a", "image", "nul.png")),
		"long path":            wrap(entry("a", "image", strings.Repeat("a", 125)+".png")),
		"shared file":          wrap(entry("a", "image", "a.png"), entry("b", "tile", "a.png")),
		"sheet shares png":     wrap(entry("a", "image", "s.png"), entry("b", "sheet", "s")),
		"too many assets":      wrap(many...),
		"too large":            wrap() + strings.Repeat(" ", maxManifestBytes),
		"not UTF-8":            wrap() + "\xff",
	} {
		if _, err := decodeManifest([]byte(text)); err == nil {
			t.Errorf("%s: decodeManifest accepted %.60q", name, text)
		}
	}
	if entries, err := decodeManifest(
		[]byte(wrap(many[:128]...)),
	); err != nil ||
		len(entries) != 128 {
		t.Errorf("128 assets: %d, %v", len(entries), err)
	}
	if entries, err := decodeManifest([]byte(wrap())); err != nil || len(entries) != 0 {
		t.Errorf("no assets: %d, %v", len(entries), err)
	}
	empty := mustLoad(t, fstest.MapFS{"assets.json": {Data: []byte(wrap())}})
	if empty.Image().Bounds().Dx() != 0 {
		t.Error("an empty set has pixels")
	}
}

func TestLoadRejections(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name, file, contains string
		data                 []byte
	}{
		{"missing manifest", "assets.json", "assets.json", nil},
		{"missing file", "floor.png", "floor", nil},
		{"wrong tile size", "floor.png", "floor", pngBytes(t, 31, 16, color.NRGBA{})},
		{"damaged tile", "floor.png", "floor", []byte("not a png")},
		{"image too wide", "art/pic.png", "pic", pngBytes(t, 4097, 1, color.NRGBA{})},
		{"image too tall", "art/pic.png", "pic", pngBytes(t, 1, 4097, color.NRGBA{})},
		{"bad clips", "hero.json", "hero", []byte(sheetJSON(99, 99))},
		{"bad sheet png", "hero.png", "hero", []byte("x")},
		{"bad level", "arena.json", "arena", []byte("{}")},
		{"bad strings", "text.json", "text", []byte("{}")},
		{
			"incomplete locale", "text.json", `locale "pt" lacks "b"`,
			[]byte(`{"version":1,"default":"en","locales":{"en":{"a":"A","b":"B"},"pt":{"a":"A"}}}`),
		},
		{"bad sound", "sounds/swing.wav", "swing", []byte("RIFF")},
		{"bad manifest", "assets.json", "assets.json", []byte(`{"version":2,"assets":[]}`)},
	} {
		fsys := set(t)
		if test.name == "missing manifest" || test.name == "missing file" {
			delete(fsys, test.file)
		} else {
			fsys[test.file] = &fstest.MapFile{Data: test.data}
		}
		b, err := Load(fsys)
		if err == nil || b != nil || !strings.Contains(err.Error(), test.contains) {
			t.Errorf("%s: Load = %v, %v; want an error with %q", test.name, b, err, test.contains)
		}
	}
	if _, err := Load(
		fstest.MapFS{"assets.json": {Data: []byte("{" + strings.Repeat(" ", maxManifestBytes))}},
	); err == nil {
		t.Error("an oversize manifest loaded")
	}
}

func TestReadFileLimit(t *testing.T) {
	t.Parallel()
	fsys := fstest.MapFS{"a": {Data: make([]byte, 10)}}
	if _, err := readFile(fsys, "a", 10); err != nil {
		t.Errorf("a file at the limit: %v", err)
	}
	if _, err := readFile(fsys, "a", 9); err == nil {
		t.Error("a file over the limit was read")
	}
}

func TestVersion(t *testing.T) {
	t.Parallel()
	base := mustLoad(t, set(t)).Version()
	if again := mustLoad(t, set(t)).Version(); again != base {
		t.Errorf("equal sets have versions %x and %x", base, again)
	}
	pixel := set(t)
	pixel["art/pic.png"].Data = pngBytes(t, 8, 6, color.NRGBA{G: 254, A: 255})
	space := set(t)
	space["assets.json"].Data = append(slices.Clone(space["assets.json"].Data), '\n')
	sound := set(t)
	sound["sounds/swing.wav"].Data, _ = audio.EncodeWAV(make([]byte, 66))
	for name, fsys := range map[string]fstest.MapFS{"pixel": pixel, "manifest": space, "sound": sound} {
		if got := mustLoad(t, fsys).Version(); got == base {
			t.Errorf("a changed %s kept version %x", name, base)
		}
	}
}

func TestLockBytes(t *testing.T) {
	t.Parallel()
	b := mustLoad(t, set(t))
	lock, err := b.Lock()
	if err != nil {
		t.Fatal(err)
	}
	again, _ := mustLoad(t, set(t)).Lock()
	if !bytes.Equal(lock, again) || !bytes.HasSuffix(lock, []byte("}\n")) {
		t.Fatal("the lock is not deterministic text that ends in a newline")
	}
	var parsed struct {
		Version  int
		Atlas    struct{ Width, Height int }
		Manifest struct{ Path, SHA256 string }
		Assets   []struct {
			Name, Kind string
			At         *struct{ X, Y int }
			Files      []struct{ Path, SHA256 string }
		}
	}
	if err := json.Unmarshal(lock, &parsed); err != nil {
		t.Fatal(err)
	}
	if parsed.Version != 1 || parsed.Atlas.Width != 32 || parsed.Atlas.Height != 16+2+6+2+24 ||
		parsed.Manifest.Path != "assets.json" || len(parsed.Manifest.SHA256) != 64 {
		t.Errorf("lock header = %+v", parsed)
	}
	names := make([]string, len(parsed.Assets))
	for i, a := range parsed.Assets {
		names[i] = a.Name
	}
	if !slices.Equal(names, []string{"floor", "pic", "hero", "arena", "text", "swing"}) {
		t.Errorf("asset order = %v", names)
	}
	if hero := parsed.Assets[2]; hero.At == nil || hero.At.Y != 26 || len(hero.Files) != 2 ||
		hero.Files[0].Path != "hero.png" || hero.Files[1].Path != "hero.json" {
		t.Errorf("hero entry = %+v", hero)
	}
	if arena := parsed.Assets[3]; arena.At != nil || arena.Files[0].Path != "arena.json" {
		t.Errorf("arena entry = %+v", arena)
	}
}

func TestLockChecks(t *testing.T) {
	t.Parallel()
	fsys := set(t)
	lock, err := mustLoad(t, fsys).Lock()
	if err != nil {
		t.Fatal(err)
	}
	withLock := func(edit func(fstest.MapFS)) error {
		root := set(t)
		root[LockName] = &fstest.MapFile{Data: lock}
		edit(root)
		_, err := Load(root)
		return err
	}
	if err := withLock(func(fstest.MapFS) {}); err != nil {
		t.Fatalf("a matching lock failed: %v", err)
	}
	for _, test := range []struct {
		name, want string
		edit       func(fstest.MapFS)
	}{
		{"pixel", "file floor.png of asset \"floor\"", func(f fstest.MapFS) {
			f["floor.png"].Data = pngBytes(t, 32, 16, color.NRGBA{R: 1, A: 255})
		}},
		{"sheet json", "file hero.json of asset \"hero\"", func(f fstest.MapFS) {
			f["hero.json"].Data = []byte(strings.Replace(sheetJSON(24, 24), `"ticks":1`, `"ticks":2`, 1))
		}},
		{"manifest", "assets.json changed", func(f fstest.MapFS) {
			f["assets.json"].Data = append(f["assets.json"].Data, '\n')
		}},
		{"bad lock", LockName, func(f fstest.MapFS) { f[LockName].Data = []byte("{") }},
		{"lock trailing data", "unexpected data", func(f fstest.MapFS) {
			f[LockName].Data = append(slices.Clone(lock), "{}"...)
		}},
	} {
		if err := withLock(test.edit); err == nil || !strings.Contains(err.Error(), test.want) {
			t.Errorf("%s: err = %v, want %q", test.name, err, test.want)
		}
	}
	// Differences that the digests alone do not show, checked on the lock's own fields.
	b := mustLoad(t, fsys)
	for _, test := range []struct{ name, from, to, want string }{
		{"version", `"version": 1,`, `"version": 2,`, "version"},
		{"atlas", `"width": 32`, `"width": 33`, "atlas"},
		{"kind", `"kind": "tile"`, `"kind": "image"`, `"floor" has kind`},
		{"name", `"name": "pic"`, `"name": "pix"`, `"pic"`},
		{"position", `"y": 18`, `"y": 19`, "moved in the atlas"},
	} {
		changed := strings.Replace(string(lock), test.from, test.to, 1)
		if changed == string(lock) {
			t.Fatalf("%s: the lock lacks %q", test.name, test.from)
		}
		if err := b.VerifyLock(
			[]byte(changed),
		); err == nil ||
			!strings.Contains(err.Error(), test.want) {
			t.Errorf("%s: err = %v, want %q", test.name, err, test.want)
		}
	}
	var doc map[string]any
	if err := json.Unmarshal(lock, &doc); err != nil {
		t.Fatal(err)
	}
	list := doc["assets"].([]any)
	for name, assets := range map[string][]any{
		"missing": list[:5], "extra": append(slices.Clone(list), map[string]any{"name": "more"}),
	} {
		doc["assets"] = assets
		data, _ := json.Marshal(doc)
		if err := b.VerifyLock(data); err == nil {
			t.Errorf("%s asset in the lock passed", name)
		}
	}
}

func TestNoLockNoCheck(t *testing.T) {
	t.Parallel()
	fsys := set(t)
	mustLoad(t, fsys)
	if _, ok := fsys[LockName]; ok {
		t.Fatal("Load wrote a lock")
	}
}
