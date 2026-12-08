//go:build !wasm

package main

import (
	"bytes"
	"image"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/krapht-foundation/goje/tile"
)

func TestCheckSymlinks(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "project")
	if err := os.Mkdir(root, 0o750); err != nil {
		t.Fatal(err)
	}
	manifest := []byte(`{"version":1,"level":"level.json","ground":"ground.png"}`)
	outside := filepath.Join(parent, "outside.json")
	if err := os.WriteFile(outside, manifest, 0o600); err != nil {
		t.Fatal(err)
	}
	for name, target := range map[string]string{"escaping": "../outside.json", "absolute": outside} {
		t.Run(name, func(t *testing.T) {
			link := filepath.Join(root, "goje.json")
			if err := os.Symlink(target, link); err != nil {
				if os.IsPermission(err) {
					t.Skipf("cannot create symlink: %v", err)
				}
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := os.Remove(link); err != nil {
					t.Error(err)
				}
			})
			if err := check(
				root,
				io.Discard,
			); err == nil ||
				!strings.Contains(err.Error(), `stat "goje.json"`) {
				t.Fatalf("check error = %v, want rejection at manifest symlink", err)
			}
		})
	}
	t.Run("relative inside root", func(t *testing.T) {
		if err := os.WriteFile(filepath.Join(root, "manifest.json"), manifest, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink("manifest.json", filepath.Join(root, "goje.json")); err != nil {
			if os.IsPermission(err) {
				t.Skipf("cannot create symlink: %v", err)
			}
			t.Fatal(err)
		}
		if err := check(
			root,
			io.Discard,
		); err == nil ||
			!strings.Contains(err.Error(), `stat "level.json"`) {
			t.Fatalf("check error = %v, want missing level after following manifest symlink", err)
		}
	})
}

func TestCheckReportsSet(t *testing.T) {
	root := t.TempDir()
	write := func(name string, data []byte) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, name), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	ground, err := tile.EncodePNG(image.NewNRGBA(image.Rect(0, 0, 32, 16)))
	if err != nil {
		t.Fatal(err)
	}
	set, err := tile.EncodeSet(image.NewNRGBA(image.Rect(0, 0, 128, 64)))
	if err != nil {
		t.Fatal(err)
	}
	write("level.json", []byte(`{"version":1,"rows":["."],"placements":[]}`))
	write("ground.png", ground)
	write("set.png", set)
	for manifest, want := range map[string]string{
		`{"version":1,"level":"level.json","ground":"ground.png"}`:                      "no autotile set",
		`{"version":2,"level":"level.json","ground":"ground.png","autotile":"set.png"}`: ", autotile set)",
	} {
		write("goje.json", []byte(manifest))
		var out bytes.Buffer
		if err := check(root, &out); err != nil || !strings.Contains(out.String(), want) {
			t.Fatalf("check = %v, output %q, want %q", err, out.String(), want)
		}
	}
}

func TestCheckReportsGroundSize(t *testing.T) {
	root := t.TempDir()
	ground, err := encodeSquare()
	if err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string][]byte{
		"level.json": []byte(`{"version":1,"rows":["."],"placements":[]}`),
		"ground.png": ground,
		"goje.json": []byte(
			`{"version":1,"level":"level.json","ground":"ground.png","groundSize":{"width":32,"height":32}}`),
	} {
		if err := os.WriteFile(filepath.Join(root, name), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	var out bytes.Buffer
	if err := check(
		root,
		&out,
	); err != nil ||
		!strings.Contains(
			out.String(),
			"ground 32 × 32 pixels (declared by groundSize), no autotile set)",
		) {
		t.Fatalf("check = %v, output %q", err, out.String())
	}
}

func encodeSquare() ([]byte, error) {
	var buf bytes.Buffer
	err := png.Encode(&buf, image.NewNRGBA(image.Rect(0, 0, 32, 32)))
	return buf.Bytes(), err
}

func TestCheckReportsSquareSet(t *testing.T) {
	root := t.TempDir()
	ground, err := encodeSquare()
	if err != nil {
		t.Fatal(err)
	}
	var set bytes.Buffer
	if err := png.Encode(&set, image.NewNRGBA(image.Rect(0, 0, 8*32, 6*32))); err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string][]byte{
		"level.json": []byte(`{"version":1,"rows":["."],"placements":[]}`),
		"ground.png": ground,
		"set.png":    set.Bytes(),
		"goje.json": []byte(`{"version":2,"level":"level.json","ground":"ground.png","autotile":"set.png",` +
			`"autotileLayout":"square47","groundSize":{"width":32,"height":32}}`),
	} {
		if err := os.WriteFile(filepath.Join(root, name), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	var out bytes.Buffer
	if err := check(
		root,
		&out,
	); err != nil ||
		!strings.Contains(out.String(), ", square autotile set of 47 variants)") {
		t.Fatalf("check = %v, output %q", err, out.String())
	}
}

func TestCheckWithoutManifestSaysSo(t *testing.T) {
	var out bytes.Buffer
	if err := check(t.TempDir(), &out); err != nil {
		t.Fatalf("check of a directory with no goje.json = %v, want success as goje build has", err)
	}
	if !strings.Contains(out.String(), "no goje.json") {
		t.Errorf("output = %q, want it to say that there is no goje.json", out.String())
	}
}
