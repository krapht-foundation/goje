package assets

import (
	"image"
	"image/color"
	"strings"
	"testing"
	"testing/fstest"
)

// autotileSet is the project of squareSet with a 128 × 96 road sheet, which is 8 × 6 tiles of the
// project's 16 × 16 ground, and a manifest that names it.
func autotileSet(t *testing.T) fstest.MapFS {
	t.Helper()
	fsys := squareSet(t)
	fsys["road.png"] = &fstest.MapFile{Data: pngBytes(t, 128, 96, color.NRGBA{G: 9, A: 255})}
	fsys["assets.json"] = &fstest.MapFile{Data: []byte(`{"version":1,"assets":[` +
		`{"name":"floor","kind":"ground","path":"floor.png"},` +
		`{"name":"road","kind":"autotile","path":"road.png"}]}`)}
	return fsys
}

func TestAutotileKindPacksAndLocksTheSheet(t *testing.T) {
	t.Parallel()
	fsys := autotileSet(t)
	b := mustLoad(t, fsys)
	rect, ok := b.Rect("road")
	if !ok || rect.Dx() != 128 || rect.Dy() != 96 {
		t.Fatalf("Rect(road) = %v, %v, want a 128 × 96 rectangle", rect, ok)
	}
	at, _ := b.At("road")
	set, ok := b.Autotile("road")
	if !ok || set.Variant(46) == (image.Rectangle{}) || set.Variant(47) != (image.Rectangle{}) {
		t.Fatalf("Autotile(road) = %v, %v", set, ok)
	}
	if rect.Min != at {
		t.Errorf("Rect starts at %v, At is %v", rect.Min, at)
	}
	if _, ok = b.Autotile("floor"); ok {
		t.Error("Autotile returned a ground asset")
	}
	if _, ok = b.Sheet("road"); ok {
		t.Error("Sheet returned an autotile asset")
	}
	// The sheet's tile size comes from the project even when no ground asset is listed.
	alone := autotileSet(t)
	alone["assets.json"] = &fstest.MapFile{Data: []byte(`{"version":1,"assets":[` +
		`{"name":"road","kind":"autotile","path":"road.png"}]}`)}
	mustLoad(t, alone)
	lock, err := b.Lock()
	if err != nil {
		t.Fatal(err)
	}
	// One changed pixel of the sheet makes the lock stale, which goje assets -check reports.
	changed := autotileSet(t)
	changed["road.png"] = &fstest.MapFile{Data: pngBytes(t, 128, 96, color.NRGBA{G: 10, A: 255})}
	fsys["assets.lock.json"] = &fstest.MapFile{Data: lock}
	changed["assets.lock.json"] = &fstest.MapFile{Data: lock}
	if _, err = Load(fsys); err != nil {
		t.Fatalf("the unchanged set against its lock: %v", err)
	}
	if _, err = Load(
		changed,
	); err == nil ||
		!strings.Contains(err.Error(), "file road.png of asset") {
		t.Fatalf("a changed sheet against the old lock: %v", err)
	}
}

func TestAutotileKindRejections(t *testing.T) {
	t.Parallel()
	oneTile := autotileSet(t)
	oneTile["road.png"] = &fstest.MapFile{Data: pngBytes(t, 16, 16, color.NRGBA{A: 255})}
	wrongSize := autotileSet(t)
	wrongSize["road.png"] = &fstest.MapFile{Data: pngBytes(t, 256, 96, color.NRGBA{A: 255})}
	notPNG := autotileSet(t)
	notPNG["road.png"] = &fstest.MapFile{Data: []byte("not a PNG")}
	noProject := autotileSet(t)
	delete(noProject, "goje.json")
	wrongExt := autotileSet(t)
	wrongExt["assets.json"] = &fstest.MapFile{Data: []byte(`{"version":1,"assets":[` +
		`{"name":"road","kind":"autotile","path":"road.json"}]}`)}
	for name, tc := range map[string]struct {
		fsys fstest.MapFS
		want string
	}{
		"one tile":     {oneTile, "must be 128 × 96 pixels, got 16 × 16"},
		"another size": {wrongSize, "must be 128 × 96 pixels, got 256 × 96"},
		"not a PNG":    {notPNG, "road"},
		"no project":   {noProject, "needs a valid goje.json"},
		"wrong path":   {wrongExt, `ending in ".png"`},
	} {
		if _, err := Load(tc.fsys); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err = %v, want %q", name, err, tc.want)
		}
	}
}
