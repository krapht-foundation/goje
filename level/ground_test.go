package level_test

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	"github.com/krapht-foundation/goje/level"
)

// The canonical encoding of a version 4 level with sight, a ramp, a one-way ledge, and layers.
const validV4 = "{\n  \"version\": 4,\n  \"rows\": [\n    \"....\",\n    \"..#.\"\n  ],\n" +
	"  \"placements\": [\n    {\"id\": 1, \"kind\": \"scout\", \"x\": 0, \"y\": 0, \"layer\": \"actors\"}\n  ],\n" +
	"  \"zones\": [\n" +
	"    {\"id\": 1, \"kind\": \"door\", \"role\": \"trigger\", \"x\": 3, \"y\": 0, \"w\": 1, \"h\": 1, \"bottom\": 0, \"top\": 32, \"layer\": \"actors\"}\n" +
	"  ],\n  \"sight\": {\"radius\": 4},\n" +
	"  \"ground\": [\n" +
	"    {\"id\": 1, \"kind\": \"ramp_pos_x\", \"x\": 0, \"y\": 0, \"w\": 2, \"h\": 1, \"low\": 0, \"high\": 16, \"one_way\": false, \"layer\": \"ramps\"},\n" +
	"    {\"id\": 2, \"kind\": \"flat\", \"x\": 2, \"y\": 0, \"w\": 2, \"h\": 1, \"low\": 40, \"high\": 40, \"one_way\": true}\n" +
	"  ],\n  \"layers\": [\"ramps\", \"actors\"]\n}\n"

func TestVersion4RoundTrip(t *testing.T) {
	board, err := level.Decode(strings.NewReader(validV4))
	if err != nil {
		t.Fatal(err)
	}
	want := []level.Surface{
		{
			Kind: level.SurfaceRampPosX, ID: 1, X: 0, Y: 0, W: 2, H: 1, Low: 0, High: 16,
			Layer: "ramps",
		},
		{Kind: level.SurfaceFlat, ID: 2, X: 2, Y: 0, W: 2, H: 1, Low: 40, High: 40, OneWay: true},
	}
	if got := slices.Collect(board.Surfaces()); !slices.Equal(got, want) {
		t.Fatalf("Surfaces() = %+v, want %+v", got, want)
	}
	if got := board.Layers(); !slices.Equal(got, []string{"ramps", "actors"}) {
		t.Fatalf("Layers() = %v", got)
	}
	if p := slices.Collect(board.Placements())[0]; p.Layer != "actors" {
		t.Fatalf("placement layer = %q, want actors", p.Layer)
	}
	if r, ok := board.Sight(); r != 4 || !ok {
		t.Fatalf("Sight() = %d, %v, want 4, true", r, ok)
	}
	data, err := level.EncodeDocument(level.Document{
		Rows:       rowsOf(board),
		Placements: slices.Collect(board.Placements()),
		Zones:      slices.Collect(board.Zones()),
		Sight:      4,
		Ground:     want,
		Layers:     board.Layers(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != validV4 {
		t.Fatalf("encoding differs from the canonical file:\n%s", data)
	}
}

// A level that uses none of the version 4 data keeps the bytes of its lowest version.
func TestEncodeDocumentWritesTheLowestVersion(t *testing.T) {
	rows := []string{"..", ".."}
	zone := level.Zone{ID: 1, Kind: "a", Role: level.RoleSolid, W: 1, H: 1, Top: 8}
	for _, tc := range []struct {
		name string
		doc  level.Document
		want string
	}{
		{"terrain", level.Document{Rows: rows}, `"version": 1`},
		{"zone", level.Document{Rows: rows, Zones: []level.Zone{zone}}, `"version": 2`},
		{"sight", level.Document{Rows: rows, Sight: 2}, `"version": 3`},
		{
			"ground",
			level.Document{Rows: rows, Ground: []level.Surface{{
				Kind: level.SurfaceFlat, ID: 1, W: 1, H: 1,
			}}},
			`"version": 4`,
		},
		{"layers", level.Document{Rows: rows, Layers: []string{"a"}}, `"version": 4`},
	} {
		data, err := level.EncodeDocument(tc.doc)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if !bytes.Contains(data, []byte(tc.want)) {
			t.Errorf("%s: wrote\n%s\nwant %s", tc.name, data, tc.want)
		}
	}
	old, err := level.Encode(rows, nil, []level.Zone{zone})
	if err != nil {
		t.Fatal(err)
	}
	same, err := level.EncodeDocument(level.Document{Rows: rows, Zones: []level.Zone{zone}})
	if err != nil || !bytes.Equal(old, same) {
		t.Fatalf("Encode and EncodeDocument differ for a version 2 level: %v", err)
	}
}

func TestDecodeRejectsInvalidVersion4(t *testing.T) {
	for _, tc := range []struct{ name, old, replacement, diagnostic string }{
		{"ramp without rise", `"low": 0, "high": 16`, `"low": 16, "high": 16`, "a ramp needs high above low"},
		{"flat with rise", `"low": 40, "high": 40`, `"low": 40, "high": 41`, "a flat surface needs high equal to low"},
		{"height above the limit", `"high": 16`, `"high": 32768`, "unsigned 15-bit"},
		{"unknown kind", `"ramp_pos_x"`, `"stair"`, `unknown kind "stair"`},
		{"outside the board", `"w": 2, "h": 1, "low": 0`, `"w": 5, "h": 1, "low": 0`, "not inside the 4 × 2 board"},
		{"zero width", `"w": 2, "h": 1, "low": 0`, `"w": 0, "h": 1, "low": 0`, "not inside the 4 × 2 board"},
		{"duplicate surface ID", `"id": 2, "kind": "flat"`, `"id": 1, "kind": "flat"`, "duplicate surface ID 1"},
		{"zero surface ID", `"id": 2, "kind": "flat"`, `"id": 0, "kind": "flat"`, "surface ID must be positive"},
		{"missing one_way", `"one_way": true`, `"layer": "ramps"`, `missing field "one_way"`},
		{"one_way not a boolean", `"one_way": true`, `"one_way": 1`, "expected true or false"},
		{"unknown surface field", `"one_way": true`, `"one_way": true, "slope": 1`, `unknown field "slope"`},
		{"duplicate surface field", `"low": 40`, `"low": 40, "low": 40`, `duplicate field "low"`},
		{"duplicate layer", `["ramps", "actors"]`, `["ramps", "ramps"]`, `duplicate layer "ramps"`},
		{"malformed layer", `["ramps", "actors"]`, `["ramps", "Actors"]`, "invalid layer name"},
		{"empty layer", `"layer": "actors"}`, `"layer": ""}`, "invalid layer name"},
		{"missing layer", `"layer": "ramps"`, `"layer": "walls"`, `layer "walls" is not in the level's layers`},
		{"missing layers array", `,
  "layers": ["ramps", "actors"]`, ``, `layer "actors" is not in the level's layers`},
		{"null ground", `"ground": [`, `"ground": null, "x": [`, "expected"},
		{"too many layers", `["ramps", "actors"]`, `[` + manyLayers(17) + `]`, "at most 16 layers"},
		{"missing zones", `"zones": [`, `"xzones": [`, `unknown field "xzones"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input := strings.Replace(validV4, tc.old, tc.replacement, 1)
			if input == validV4 {
				t.Fatal("the case does not change the document")
			}
			board, err := level.Decode(strings.NewReader(input))
			if err == nil || !strings.Contains(err.Error(), tc.diagnostic) {
				t.Fatalf("error = %v, want %q", err, tc.diagnostic)
			}
			if w, h := board.Size(); w != 0 || h != 0 {
				t.Fatalf("error returned a partial board: %d×%d", w, h)
			}
		})
	}
}

func manyLayers(n int) string {
	names := make([]string, n)
	for i := range names {
		names[i] = `"l` + strings.Repeat("a", i) + `"`
	}
	return strings.Join(names, ", ")
}

// Version 4 data in an earlier version is rejected wherever the version field sits.
func TestDecodeRejectsVersion4DataInEarlierVersions(t *testing.T) {
	const layers = `"layers": ["a"]`
	const ground = `"ground": [{"id": 1, "kind": "flat", "x": 0, "y": 0, "w": 1, "h": 1, "low": 0, "high": 0, "one_way": false}]`
	for _, tc := range []struct{ name, body, diagnostic string }{
		{"ground", `"rows": ["."], "placements": [], "zones": [], ` + ground, "ground needs version 4"},
		{"layers", `"rows": ["."], "placements": [], "zones": [], ` + layers, "layers need version 4"},
		{
			"layer on a placement",
			`"rows": ["."], "placements": [{"id": 1, "kind": "a", "x": 0, "y": 0, "layer": "a"}], "zones": []`,
			"layer needs version 4",
		},
	} {
		for _, version := range []string{"2", "3"} {
			for _, first := range []bool{true, false} {
				body := tc.body
				if version == "3" {
					body += `, "sight": {"radius": 1}`
				}
				input := `{"version": ` + version + `, ` + body + `}`
				if !first {
					input = `{` + body + `, "version": ` + version + `}`
				}
				_, err := level.Decode(strings.NewReader(input))
				if err == nil || !strings.Contains(err.Error(), tc.diagnostic) {
					t.Errorf("%s in version %s (version first: %v): error = %v, want %q",
						tc.name, version, first, err, tc.diagnostic)
				}
			}
		}
	}
}

func TestDocumentCheck(t *testing.T) {
	rows := []string{"..", ".#"}
	for _, tc := range []struct {
		name string
		doc  level.Document
		want string
	}{
		{"no rows", level.Document{}, "board must have"},
		{
			"surface outside",
			level.Document{Rows: rows, Ground: []level.Surface{{
				Kind: level.SurfaceFlat, ID: 1, W: 3, H: 1,
			}}},
			"not inside the 2 × 2 board",
		},
		{
			"unknown layer on a zone",
			level.Document{
				Rows: rows,
				Zones: []level.Zone{{
					ID: 1, Kind: "a", Role: level.RoleSolid, W: 1, H: 1, Top: 8, Layer: "x",
				}},
			},
			`layer "x"`,
		},
		{"sight above the limit", level.Document{Rows: rows, Sight: 182}, "sight radius 182"},
	} {
		if err := tc.doc.Check(); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: error = %v, want %q", tc.name, err, tc.want)
		}
	}
	if err := (level.Document{Rows: rows}).Check(); err != nil {
		t.Errorf("a plain level: %v", err)
	}
}
