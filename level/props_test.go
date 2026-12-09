package level_test

import (
	"bytes"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/krapht-foundation/goje/level"
)

const (
	propsHead = `{"version":6,"rows":[".#.","..."],"placements":[`
	propsTail = `],"zones":[]}`
)

func mustProps(t *testing.T, entries map[string]any) level.Props {
	t.Helper()
	p, err := level.NewProps(entries)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestPropsRoundTripAndAccessors(t *testing.T) {
	props := mustProps(t, map[string]any{"hp": -3, "material": "wood 4x1", "armed": true, "n": 0})
	doc := level.Document{
		Rows: []string{".#.", "..."},
		Placements: []level.Placement{
			{ID: 1, Kind: "block", X: 0, Y: 1, Props: props},
			{ID: 2, Kind: "pig", X: 2, Y: 0},
		},
	}
	data, err := level.EncodeDocument(doc)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"id": 1, "kind": "block", "x": 0, "y": 1, "props": {"armed": true, "hp": -3, ` +
		`"material": "wood 4x1", "n": 0}},`
	if !bytes.Contains(data, []byte(`"version": 6`)) || !bytes.Contains(data, []byte(want)) {
		t.Fatalf("props must write version 6 with keys in order:\n%s", data)
	}
	board, err := level.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if board.Version() != 6 || !slices.Equal(slices.Collect(board.Placements()), doc.Placements) {
		t.Fatalf("version %d, placements %+v", board.Version(), slices.Collect(board.Placements()))
	}
	got := slices.Collect(board.Placements())[0].Props
	if n, ok := got.Int("hp"); !ok || n != -3 {
		t.Errorf("hp = %d, %v", n, ok)
	}
	if s, ok := got.Text("material"); !ok || s != "wood 4x1" {
		t.Errorf("material = %q, %v", s, ok)
	}
	if b, ok := got.Bool("armed"); !ok || !b {
		t.Errorf("armed = %v, %v", b, ok)
	}
	if _, ok := got.Int("material"); ok {
		t.Error("a string answered Int")
	}
	if _, ok := got.Text("missing"); ok || got.Len() != 4 {
		t.Errorf("missing key found or Len = %d", got.Len())
	}
	if again, err := level.EncodeDocument(
		level.Document{Rows: doc.Rows, Placements: slices.Collect(board.Placements())},
	); err != nil ||
		!bytes.Equal(again, data) {
		t.Fatalf("re-encoding changed the bytes: %v", err)
	}
}

// A level that uses no props keeps the version and the bytes it had before version 6.
func TestNoPropsKeepsTheOlderVersionAndBytes(t *testing.T) {
	v5 := tileDoc()
	data, err := level.EncodeDocument(v5)
	if err != nil || !bytes.Contains(data, []byte(`"version": 5`)) ||
		bytes.Contains(data, []byte("props")) {
		t.Fatalf("a level without props must stay version 5: %v\n%s", err, data)
	}
	empty, err := level.NewProps(nil)
	if err != nil || empty != (level.Props{}) {
		t.Fatalf("NewProps(nil) = %v, %v, want the zero Props", empty, err)
	}
	v5.Placements[0].Props = empty
	if again, _ := level.EncodeDocument(v5); !bytes.Equal(again, data) {
		t.Fatal("an empty Props changed the bytes")
	}
}

func TestPropsReadInAnyOrderAndNormalize(t *testing.T) {
	doc := propsHead + `{"props":{"z":1,"a":"x"},"id":9,"kind":"k","x":0,"y":0}` + propsTail
	board, err := level.Decode(strings.NewReader(doc))
	if err != nil {
		t.Fatal(err)
	}
	var keys []string
	for p := range board.Placements() {
		for k := range p.Props.All() {
			keys = append(keys, k)
		}
	}
	if !slices.Equal(keys, []string{"a", "z"}) {
		t.Fatalf("keys = %v, want byte order", keys)
	}
}

func TestPropsRejections(t *testing.T) {
	long := strings.Repeat("a", 65)
	nine := `{"id":3,"kind":"k","x":0,"y":0,"props":{` +
		`"a":1,"b":1,"c":1,"d":1,"e":1,"f":1,"g":1,"h":1,"i":1}}`
	for _, tc := range []struct{ name, doc, want string }{
		{"version 5", `{"version":5,"rows":["."],"placements":[{"id":1,"kind":"k","x":0,"y":0,"props":{"a":1}}],"zones":[]}`, "props need version 6"},
		{"version last", `{"rows":["."],"placements":[{"id":1,"kind":"k","x":0,"y":0,"props":{"a":1}}],"zones":[],"version":2}`, "props need version 6"},
		{"empty", propsHead + `{"id":4,"kind":"k","x":0,"y":0,"props":{}}` + propsTail, "ID 4: props: props must hold at least one entry"},
		{"duplicate key", propsHead + `{"id":4,"kind":"k","x":0,"y":0,"props":{"a":1,"a":2}}` + propsTail, `placement ID 4: props: duplicate prop "a"`},
		{"duplicate field", propsHead + `{"id":4,"kind":"k","x":0,"y":0,"props":{"a":1},"props":{"b":1}}` + propsTail, `duplicate field "props"`},
		{"float", propsHead + `{"id":4,"kind":"k","x":0,"y":0,"props":{"a":1.5}}` + propsTail, `placement ID 4: props: prop "a": a number is a 32-bit integer`},
		{"exponent", propsHead + `{"id":4,"kind":"k","x":0,"y":0,"props":{"a":1e2}}` + propsTail, "32-bit integer"},
		{"too large", propsHead + `{"id":4,"kind":"k","x":0,"y":0,"props":{"a":2147483648}}` + propsTail, "32-bit integer"},
		{"too small", propsHead + `{"id":4,"kind":"k","x":0,"y":0,"props":{"a":-2147483649}}` + propsTail, "32-bit integer"},
		{"null", propsHead + `{"id":4,"kind":"k","x":0,"y":0,"props":{"a":null}}` + propsTail, "an integer, a string, or a boolean"},
		{"array", propsHead + `{"id":4,"kind":"k","x":0,"y":0,"props":{"a":[1]}}` + propsTail, "an integer, a string, or a boolean"},
		{"object", propsHead + `{"id":4,"kind":"k","x":0,"y":0,"props":{"a":{}}}` + propsTail, "an integer, a string, or a boolean"},
		{"not an object", propsHead + `{"id":4,"kind":"k","x":0,"y":0,"props":[1]}` + propsTail, `expected "{"`},
		{"bad key", propsHead + `{"id":4,"kind":"k","x":0,"y":0,"props":{"A":1}}` + propsTail, "a key has the shape of a kind"},
		{"long string", propsHead + `{"id":4,"kind":"k","x":0,"y":0,"props":{"a":"` + long + `"}}` + propsTail, "at most 64 bytes"},
		{"escape", propsHead + `{"id":4,"kind":"k","x":0,"y":0,"props":{"a":"x\ny"}}` + propsTail, "byte 0x0a is not allowed"},
		{"quote", propsHead + `{"id":4,"kind":"k","x":0,"y":0,"props":{"a":"x\"y"}}` + propsTail, "byte 0x22 is not allowed"},
		{"non ASCII", propsHead + `{"id":4,"kind":"k","x":0,"y":0,"props":{"a":"é"}}` + propsTail, "byte 0xc3 is not allowed"},
		{"too many", propsHead + nine + propsTail, "ID 3: props: at most 8 props"},
		{"props before id", propsHead + `{"props":{"a":1.5},"id":6,"kind":"k","x":0,"y":0}` + propsTail, "placement 0: props:"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := level.Decode(strings.NewReader(tc.doc))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want %q", err, tc.want)
			}
		})
	}
}

func TestNewPropsRejections(t *testing.T) {
	for name, entries := range map[string]map[string]any{
		"float":    {"a": 1.5},
		"int64":    {"a": int64(1)},
		"range":    {"a": 1 << 31},
		"bad key":  {"Bad": 1},
		"nil":      {"a": nil},
		"too many": {"a": 1, "b": 1, "c": 1, "d": 1, "e": 1, "f": 1, "g": 1, "h": 1, "i": 1},
		"tab":      {"a": "x\ty"},
	} {
		if p, err := level.NewProps(entries); err == nil {
			t.Errorf("%s: accepted %v", name, p)
		}
	}
	atLimit := map[string]any{
		"a": level.MaxPropInt,
		"b": level.MinPropInt,
		"c": strings.Repeat("~", 64),
		"d": "",
	}
	p := mustProps(t, atLimit)
	got := map[string]any{}
	maps.Insert(got, p.All())
	if !maps.Equal(got, atLimit) {
		t.Fatalf("limits did not round trip: %v", got)
	}
}

// Placement stays comparable, which editors and tests rely on.
func TestPlacementWithPropsIsComparable(t *testing.T) {
	a := level.Placement{ID: 1, Kind: "k", Props: mustProps(t, map[string]any{"a": 1, "b": "x"})}
	b := level.Placement{ID: 1, Kind: "k", Props: mustProps(t, map[string]any{"b": "x", "a": 1})}
	c := level.Placement{ID: 1, Kind: "k", Props: mustProps(t, map[string]any{"a": 2, "b": "x"})}
	if a != b || a == c {
		t.Fatal(
			"equal props must compare equal whatever the insertion order, and unequal ones must not",
		)
	}
}

func TestEncodeRejectsPropsOnAPrefabPlacement(t *testing.T) {
	p := level.Prefab{
		Name: "post", Width: 1, Height: 1,
		Placements: []level.Placement{{Kind: "k", Props: mustProps(t, map[string]any{"a": 1})}},
	}
	if err := p.Check(); err == nil || !strings.Contains(err.Error(), "does not carry props") {
		t.Fatalf("Check = %v", err)
	}
}
