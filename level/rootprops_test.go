package level_test

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	"github.com/krapht-foundation/goje/level"
)

func TestLevelPropsWriteVersion7AndRoundTrip(t *testing.T) {
	doc := level.Document{
		Rows: []string{"..", ".."},
		Placements: []level.Placement{
			{ID: 1, Kind: "sling", X: 0, Y: 1, Props: mustProps(t, map[string]any{"hp": 2})},
		},
		Props: mustProps(t, map[string]any{"title": "Warm up", "par": 3, "hard": false}),
	}
	data, err := level.EncodeDocument(doc)
	if err != nil {
		t.Fatal(err)
	}
	want := "{\n  \"version\": 7,\n  \"rows\": [\n    \"..\",\n    \"..\"\n  ],\n  \"placements\": [\n" +
		"    {\"id\": 1, \"kind\": \"sling\", \"x\": 0, \"y\": 1, \"props\": {\"hp\": 2}}\n  ],\n" +
		"  \"zones\": [],\n  \"props\": {\"hard\": false, \"par\": 3, \"title\": \"Warm up\"}\n}\n"
	if string(data) != want {
		t.Fatalf("encoding:\n%s\nwant:\n%s", data, want)
	}
	board, err := level.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if title, ok := board.Props().Text("title"); board.Version() != 7 || !ok || title != "Warm up" ||
		board.Props() != doc.Props {
		t.Fatalf("version %d, title %q, %v", board.Version(), title, ok)
	}
	again, err := level.EncodeDocument(level.Document{
		Rows: doc.Rows, Placements: slices.Collect(board.Placements()), Props: board.Props(),
	})
	if err != nil || !bytes.Equal(again, data) {
		t.Fatalf("re-encoding changed the bytes: %v", err)
	}
}

// Only a level that uses root props is version 7. A placement's props alone stay version 6.
func TestLevelWithoutRootPropsKeepsItsVersion(t *testing.T) {
	doc := level.Document{
		Rows:       []string{"."},
		Placements: []level.Placement{{ID: 1, Kind: "a", Props: mustProps(t, map[string]any{"x": 1})}},
	}
	data, err := level.EncodeDocument(doc)
	if err != nil || !bytes.Contains(data, []byte(`"version": 6`)) ||
		bytes.Contains(data, []byte("\n  \"props\"")) {
		t.Fatalf("placement props alone must stay version 6: %v\n%s", err, data)
	}
	doc.Props = mustProps(t, nil)
	if again, _ := level.EncodeDocument(doc); !bytes.Equal(again, data) {
		t.Fatal("an empty root Props changed the bytes")
	}
}

func TestLevelPropsRejections(t *testing.T) {
	const head = `{"version":7,"rows":["."],"placements":[],"zones":[]`
	for _, tc := range []struct{ name, doc, want string }{
		{"version 6", `{"version":6,"rows":["."],"placements":[],"zones":[],"props":{"a":1}}`, "level props need version 7"},
		{"version last", `{"rows":["."],"placements":[],"zones":[],"props":{"a":1},"version":5}`, "level props need version 7"},
		{"version 8", `{"version":8,"rows":["."],"placements":[],"zones":[]}`, "unsupported level version 8 (want 1 to 7)"},
		{"empty", head + `,"props":{}}`, "props: props must hold at least one entry"},
		{"duplicate field", head + `,"props":{"a":1},"props":{"a":2}}`, `duplicate field "props"`},
		{"duplicate key", head + `,"props":{"a":1,"a":2}}`, `duplicate prop "a"`},
		{"float", head + `,"props":{"a":1.5}}`, "a number is a 32-bit integer"},
		{"null", head + `,"props":{"a":null}}`, "an integer, a string, or a boolean"},
		{"bad key", head + `,"props":{"A":1}}`, "a key has the shape of a kind"},
		{"quote", head + `,"props":{"a":"x\"y"}}`, "byte 0x22 is not allowed"},
		{"too many", head + `,"props":{"a":1,"b":1,"c":1,"d":1,"e":1,"f":1,"g":1,"h":1,"i":1}}`, "at most 8 props"},
		{"not an object", head + `,"props":[1]}`, `expected "{"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := level.Decode(strings.NewReader(tc.doc))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want %q", err, tc.want)
			}
		})
	}
	// A version 7 file need not use its props, as a version 6 file need not use placement props.
	if _, err := level.Decode(strings.NewReader(head + `}`)); err != nil {
		t.Fatalf("a version 7 level without props: %v", err)
	}
}

func TestCheckProps(t *testing.T) {
	board, err := level.Decode(strings.NewReader(
		`{"version":7,"rows":["..."],"placements":[` +
			`{"id":1,"kind":"box","x":0,"y":0,"props":{"material":"wood","w":2}},` +
			`{"id":2,"kind":"pig","x":1,"y":0,"props":{"hp":3}},{"id":3,"kind":"box","x":2,"y":0}],` +
			`"zones":[],"props":{"title":"A"}}`))
	if err != nil {
		t.Fatal(err)
	}
	box := map[string]string{"w": "int", "material": "string"}
	for name, tc := range map[string]struct {
		placements map[string]map[string]string
		level      map[string]string
		want       string
	}{
		"matching":    {placements: map[string]map[string]string{"box": box}, level: map[string]string{"title": "string"}},
		"none":        {},
		"other kind":  {placements: map[string]map[string]string{"pig": {"hp": "int"}}},
		"missing key": {placements: map[string]map[string]string{"box": {"w": "int"}}, want: `placement ID 1: kind "box": prop "material" is not one of the declared props`},
		"wrong type":  {placements: map[string]map[string]string{"box": {"w": "bool", "material": "string"}}, want: `prop "w" is int, and the declaration says bool`},
		"level key":   {level: map[string]string{"name": "string"}, want: `level props: prop "title" is not one of the declared props`},
		"level type":  {level: map[string]string{"title": "int"}, want: `level props: prop "title" is string, and the declaration says int`},
	} {
		err := board.CheckPlacementProps(tc.placements)
		if err == nil {
			err = board.CheckLevelProps(tc.level)
		}
		if tc.want == "" && err != nil ||
			tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)) {
			t.Errorf("%s: got %v, want %q", name, err, tc.want)
		}
	}
}
