package main

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/krapht-foundation/goje/level"
)

func tilePNG(t *testing.T, c color.NRGBA) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 32, 16))
	draw.Draw(img, img.Bounds(), image.NewUniform(c), image.Point{}, draw.Src)
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// assetDir writes a small valid asset set and returns its directory.
func assetDir(t *testing.T) string {
	t.Helper()
	board, err := level.Encode([]string{"...."}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	for name, data := range map[string][]byte{
		"assets.json": []byte(`{"version":1,"assets":[` +
			`{"name":"floor","kind":"tile","path":"floor.png"},` +
			`{"name":"arena","kind":"level","path":"arena.json"}]}`),
		"floor.png":  tilePNG(t, color.NRGBA{R: 255, A: 255}),
		"arena.json": board,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestAssetsCommandWritesReproducibleLock(t *testing.T) {
	t.Parallel()
	dir := assetDir(t)
	var log bytes.Buffer
	if err := assetsCommand([]string{dir}, &log); err != nil {
		t.Fatal(err)
	}
	want := "floor tile floor.png at 0,0\narena level arena.json\natlas 32 x 16\n"
	if log.String() != want {
		t.Errorf("report = %q, want %q", log.String(), want)
	}
	lock, err := os.ReadFile(filepath.Join(dir, "assets.lock.json"))
	if err != nil {
		t.Fatal(err)
	}
	// A second run reads the lock it wrote, and writes the same bytes.
	if err = assetsCommand([]string{dir}, &log); err != nil {
		t.Fatal(err)
	}
	again, _ := os.ReadFile(filepath.Join(dir, "assets.lock.json"))
	if !bytes.Equal(lock, again) {
		t.Error("the lock differs between runs")
	}
	if err = assetsCommand([]string{"-check", dir}, &log); err != nil {
		t.Errorf("-check of a fresh lock: %v", err)
	}
	if err = checkAssets(dir); err != nil {
		t.Errorf("checkAssets of a fresh lock: %v", err)
	}
}

func TestAssetsCheck(t *testing.T) {
	t.Parallel()
	dir := assetDir(t)
	lockPath := filepath.Join(dir, "assets.lock.json")
	var log bytes.Buffer
	err := assetsCommand([]string{"-check", dir}, &log)
	if err == nil || !strings.Contains(err.Error(), "missing") || errors.Is(err, errUsage) {
		t.Fatalf("-check without a lock: %v", err)
	}
	if _, statErr := os.Stat(lockPath); statErr == nil {
		t.Fatal("-check wrote a lock")
	}
	if err = assetsCommand([]string{dir}, &log); err != nil {
		t.Fatal(err)
	}
	stale := tilePNG(t, color.NRGBA{G: 255, A: 255})
	if err = os.WriteFile(filepath.Join(dir, "floor.png"), stale, 0o600); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(lockPath)
	for name, check := range map[string]func() error{
		"-check":      func() error { return assetsCommand([]string{"-check", dir}, &log) },
		"goje build":  func() error { return (&game{dir: dir}).build(context.Background()) },
		"checkAssets": func() error { return checkAssets(dir) },
	} {
		if err = check(); err == nil || !strings.Contains(err.Error(), "floor.png") ||
			errors.Is(err, errUsage) {
			t.Errorf("%s with a stale lock: %v", name, err)
		}
	}
	if after, _ := os.ReadFile(lockPath); !bytes.Equal(before, after) {
		t.Error("-check changed the lock")
	}
	// Without -check the stale lock is replaced.
	if err = assetsCommand([]string{dir}, &log); err != nil {
		t.Fatalf("rewriting a stale lock: %v", err)
	}
	if err = assetsCommand([]string{"-check", dir}, &log); err != nil {
		t.Errorf("-check after rewriting: %v", err)
	}
}

func TestAssetsInvalid(t *testing.T) {
	t.Parallel()
	dir := assetDir(t)
	if err := os.WriteFile(filepath.Join(dir, "floor.png"), []byte("no"), 0o600); err != nil {
		t.Fatal(err)
	}
	var log bytes.Buffer
	for name, err := range map[string]error{
		"assets":      assetsCommand([]string{dir}, &log),
		"-check":      assetsCommand([]string{"-check", dir}, &log),
		"goje build":  (&game{dir: dir}).build(context.Background()),
		"checkAssets": checkAssets(dir),
	} {
		if err == nil || !strings.Contains(err.Error(), "floor") || errors.Is(err, errUsage) {
			t.Errorf("%s: err = %v, want an asset error with status 1", name, err)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "assets.lock.json")); err == nil {
		t.Error("an invalid set got a lock")
	}
}

func TestAssetsWithoutManifest(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := checkAssets(dir); err != nil {
		t.Errorf("a package without assets.json: %v", err)
	}
	// A package without a manifest builds as before: the check does not fail it.
	if err := (&game{dir: dir}).build(context.Background()); err != nil {
		t.Errorf("build without assets.json: %v", err)
	}
	err := assetsCommand([]string{dir}, &bytes.Buffer{})
	if err == nil || errors.Is(err, errUsage) || !strings.Contains(err.Error(), "assets.json") {
		t.Errorf("goje assets without a manifest: %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(dir, "assets.lock.json")); statErr == nil {
		t.Error("a lock was written without a manifest")
	}
}

func TestAssetsArguments(t *testing.T) {
	t.Parallel()
	for name, args := range map[string][]string{
		"two directories": {"a", "b"},
		"unknown flag":    {"-fix"},
		"flag value":      {"-check=maybe"},
	} {
		if err := assetsCommand(args, &bytes.Buffer{}); !errors.Is(err, errUsage) {
			t.Errorf("%s: err = %v, want a usage error", name, err)
		}
	}
	// The default directory is the current one, which holds no manifest in this package.
	if err := assetsCommand(nil, &bytes.Buffer{}); err == nil || errors.Is(err, errUsage) {
		t.Errorf("goje assets in a directory without assets.json: %v", err)
	}
}

// TestAssetsForAProjectWithOnlyGojeJSON runs the command on the directory that goje new writes,
// which has a goje.json and no assets.json.
func TestAssetsForAProjectWithOnlyGojeJSON(t *testing.T) {
	t.Parallel()
	dir := assetDir(t)
	if err := os.Remove(filepath.Join(dir, "assets.json")); err != nil {
		t.Fatal(err)
	}
	project := `{"version":1,"level":"arena.json","ground":"floor.png"}`
	if err := os.WriteFile(filepath.Join(dir, "goje.json"), []byte(project), 0o600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := assetsCommand([]string{dir}, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "ground ground floor.png at ") {
		t.Errorf("report lacks the ground:\n%s", out.String())
	}
	if err := assetsCommand([]string{"-check", dir}, &bytes.Buffer{}); err != nil {
		t.Errorf("-check after the lock was written: %v", err)
	}
	if err := os.WriteFile(
		filepath.Join(dir, "floor.png"),
		tilePNG(t, color.NRGBA{G: 255, A: 255}),
		0o600,
	); err != nil {
		t.Fatal(err)
	}
	if err := assetsCommand([]string{"-check", dir}, &bytes.Buffer{}); err == nil ||
		!strings.Contains(err.Error(), "floor.png") {
		t.Errorf("-check after a change: %v, want the file named", err)
	}
	// The build check still looks only for assets.json, so a project builds as before.
	if err := checkAssets(dir); err != nil {
		t.Errorf("checkAssets on a project without assets.json: %v", err)
	}
}

func TestAssetsNamesTheFilesThatAProjectBundleLeavesOut(t *testing.T) {
	t.Parallel()
	dir := assetDir(t)
	if err := os.Remove(filepath.Join(dir, "assets.json")); err != nil {
		t.Fatal(err)
	}
	project := `{"version":1,"level":"arena.json","ground":"floor.png"}`
	if err := os.WriteFile(filepath.Join(dir, "goje.json"), []byte(project), 0o600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := assetsCommand([]string{dir}, &out); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), "note:") {
		t.Errorf("a directory with only bundle files has a note:\n%s", out.String())
	}
	if err := os.MkdirAll(filepath.Join(dir, "sounds"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, ".cache"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"sounds/hit.wav", "hero.png", "hero.json", ".DS_Store", ".cache/x.png"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	out.Reset()
	if err := assetsCommand([]string{dir}, &out); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"note: 3 files under ", "assets.json to cover", "\n  hero.json\n", "\n  hero.png\n",
		"\n  sounds/hit.wav\n",
	} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("report lacks %q:\n%s", want, out.String())
		}
	}
	_, listed, _ := strings.Cut(out.String(), "note:")
	for _, unwanted := range []string{"\n  .DS_Store", "\n  .cache", "\n  arena.json", "\n  goje.json", "\n  floor.png"} {
		if strings.Contains(listed, unwanted) {
			t.Errorf("report names %q:\n%s", unwanted, out.String())
		}
	}
}

func TestAssetsCapsTheListOfLeftOutFiles(t *testing.T) {
	t.Parallel()
	dir := assetDir(t)
	if err := os.Remove(filepath.Join(dir, "assets.json")); err != nil {
		t.Fatal(err)
	}
	project := `{"version":1,"level":"arena.json","ground":"floor.png"}`
	if err := os.WriteFile(filepath.Join(dir, "goje.json"), []byte(project), 0o600); err != nil {
		t.Fatal(err)
	}
	for i := range maxListedUncovered + 5 {
		name := filepath.Join(dir, "s"+strings.Repeat("a", i)+".wav")
		if err := os.WriteFile(name, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	var out bytes.Buffer
	if err := assetsCommand([]string{dir}, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "note: 25 files") ||
		!strings.Contains(out.String(), "  and 5 more\n") ||
		strings.Count(out.String(), ".wav\n") != maxListedUncovered {
		t.Errorf("report:\n%s", out.String())
	}
}

func TestAssetsWithAManifestReportsNoLeftOutFiles(t *testing.T) {
	t.Parallel()
	dir := assetDir(t)
	if err := os.WriteFile(filepath.Join(dir, "extra.wav"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := assetsCommand(
		[]string{dir},
		&out,
	); err != nil ||
		strings.Contains(out.String(), "note:") {
		t.Fatalf("a directory with an assets.json: %v\n%s", err, out.String())
	}
}
