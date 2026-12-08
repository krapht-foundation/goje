package main

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseSize(t *testing.T) {
	for text, want := range map[string][2]int{"32x16": {32, 16}, "1x256": {1, 256}} {
		if w, h, err := parseSize(text); err != nil || w != want[0] || h != want[1] {
			t.Errorf("parseSize(%q) = %d, %d, %v", text, w, h, err)
		}
	}
	for _, text := range []string{"", "32", "32x", "x16", "0x16", "32x257", "-1x16", "32X16", "3.2x16", "32x16x1"} {
		if _, _, err := parseSize(text); err == nil {
			t.Errorf("parseSize(%q) succeeded", text)
		}
	}
}

func TestCheckSize(t *testing.T) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewNRGBA(image.Rect(0, 0, 32, 32))); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "tile.png")
	if err := os.WriteFile(path, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := check(path, 32, 32); err != nil {
		t.Fatal(err)
	}
	if err := check(
		path,
		32,
		16,
	); err == nil ||
		!strings.Contains(err.Error(), "must be 32 × 16 pixels, got 32 × 32") {
		t.Fatalf("check error = %v, want both sizes", err)
	}
}

func TestCheckSquareSheet(t *testing.T) {
	write := func(w, h int) string {
		var buf bytes.Buffer
		if err := png.Encode(&buf, image.NewNRGBA(image.Rect(0, 0, w, h))); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(t.TempDir(), "sheet.png")
		if err := os.WriteFile(path, buf.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	if err := checkSquare(write(8*16, 6*16), 16, 16); err != nil {
		t.Fatal(err)
	}
	// A single tile is not a sheet, and a sheet is not one tile.
	if err := checkSquare(write(16, 16), 16, 16); err == nil ||
		!strings.Contains(err.Error(), "must be 128 × 96 pixels, got 16 × 16") {
		t.Fatalf("a single tile as a sheet: %v", err)
	}
	if err := check(write(8*16, 6*16), 16, 16); err == nil {
		t.Fatal("a sheet passed as one tile")
	}
	if err := checkSquare(write(8*16, 6*16), 16, 8); err == nil {
		t.Fatal("a sheet of other tiles passed")
	}
}
