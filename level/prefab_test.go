package level_test

import (
	"bytes"
	"reflect"
	"strings"
	"testing"

	"github.com/krapht-foundation/goje/level"
)

const validLibrary = `{
  "version": 1,
  "prefabs": [
    {
      "name": "guard_post",
      "width": 3,
      "height": 2,
      "placements": [
        {"kind": "guard", "x": 1, "y": 1, "layer": "ledge"}
      ],
      "zones": [
        {"kind": "alarm", "role": "trigger", "x": 0, "y": 0, "w": 3, "h": 2, "bottom": 0, "top": 32}
      ],
      "ground": [
        {"kind": "flat", "x": 0, "y": 0, "w": 3, "h": 1, "low": 8, "high": 8, "one_way": false, "layer": "ledge"}
      ]
    },
    {
      "name": "lone",
      "width": 1,
      "height": 1,
      "placements": [
        {"kind": "crate", "x": 0, "y": 0}
      ],
      "zones": [],
      "ground": []
    }
  ]
}
`

func TestPrefabLibraryRoundTripsCanonicalBytes(t *testing.T) {
	prefabs, err := level.DecodePrefabs(strings.NewReader(validLibrary))
	if err != nil {
		t.Fatal(err)
	}
	if len(prefabs) != 2 || prefabs[0].Ground[0].Layer != "ledge" || prefabs[1].Zones == nil {
		t.Fatalf("decoded %+v", prefabs)
	}
	data, err := level.EncodePrefabs(prefabs)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != validLibrary {
		t.Fatalf("encoded library differs:\n%s", data)
	}
	empty, err := level.EncodePrefabs(nil)
	if err != nil || string(empty) != "{\n  \"version\": 1,\n  \"prefabs\": []\n}\n" {
		t.Fatalf("empty library = %q, %v", empty, err)
	}
	if _, err := level.DecodePrefabs(bytes.NewReader(empty)); err != nil {
		t.Fatal(err)
	}
}

func TestPrefabLibraryRejectsBadInput(t *testing.T) {
	post := func(edit func(string) string) string {
		return edit(
			`{"version":1,"prefabs":[{"name":"a","width":2,"height":2,"placements":[{"kind":"k","x":0,"y":0}],"zones":[],"ground":[]}]}`,
		)
	}
	replace := func(from, to string) string {
		return post(func(s string) string { return strings.Replace(s, from, to, 1) })
	}
	cases := map[string]string{
		"empty":             ``,
		"version 2":         replace(`"version":1`, `"version":2`),
		"missing version":   replace(`"version":1,`, ``),
		"missing prefabs":   `{"version":1}`,
		"duplicate version": replace(`"version":1,`, `"version":1,"version":1,`),
		"unknown field":     replace(`"name":"a"`, `"name":"a","extra":1`),
		"null prefabs":      `{"version":1,"prefabs":null}`,
		"null name":         replace(`"name":"a"`, `"name":null`),
		"missing zones":     replace(`"zones":[],`, ``),
		"missing ground":    replace(`,"ground":[]`, ``),
		"null placement":    replace(`"placements":[{"kind":"k","x":0,"y":0}]`, `"placements":null`),
		"missing y":         replace(`,"y":0`, ``),
		"unknown placement": replace(`"x":0,"y":0}`, `"x":0,"y":0,"id":1}`),
		"float x":           replace(`"x":0`, `"x":0.0`),
		"negative x":        replace(`"x":0`, `"x":-1`),
		"string width":      replace(`"width":2`, `"width":"2"`),
		"zero width":        replace(`"width":2`, `"width":0`),
		"wide":              replace(`"width":2`, `"width":65`),
		"bad name":          replace(`"name":"a"`, `"name":"A"`),
		"long name":         replace(`"name":"a"`, `"name":"`+strings.Repeat("a", 33)+`"`),
		"cell outside":      replace(`"x":0,"y":0}`, `"x":2,"y":0}`),
		"no objects":        replace(`"placements":[{"kind":"k","x":0,"y":0}]`, `"placements":[]`),
		"bad layer":         replace(`"x":0,"y":0}`, `"x":0,"y":0,"layer":"Up"}`),
		"null layer":        replace(`"x":0,"y":0}`, `"x":0,"y":0,"layer":null}`),
		"shared cell": replace(
			`{"kind":"k","x":0,"y":0}`,
			`{"kind":"k","x":0,"y":0},{"kind":"j","x":0,"y":0}`,
		),
		"zone outside": replace(
			`"zones":[]`,
			`"zones":[{"kind":"z","role":"solid","x":1,"y":0,"w":2,"h":1,"bottom":0,"top":1}]`,
		),
		"bad role": replace(
			`"zones":[]`,
			`"zones":[{"kind":"z","role":"x","x":0,"y":0,"w":1,"h":1,"bottom":0,"top":1}]`,
		),
		"flat with slope": replace(
			`"ground":[]`,
			`"ground":[{"kind":"flat","x":0,"y":0,"w":1,"h":1,"low":1,"high":2,"one_way":false}]`,
		),
		"ramp flat": replace(
			`"ground":[]`,
			`"ground":[{"kind":"ramp_pos_x","x":0,"y":0,"w":1,"h":1,"low":2,"high":2,"one_way":false}]`,
		),
		"surface no one_way": replace(
			`"ground":[]`,
			`"ground":[{"kind":"flat","x":0,"y":0,"w":1,"h":1,"low":1,"high":1}]`,
		),
		"surface one_way int": replace(
			`"ground":[]`,
			`"ground":[{"kind":"flat","x":0,"y":0,"w":1,"h":1,"low":1,"high":1,"one_way":1}]`,
		),
		"duplicate name": replace(
			`}]}`,
			`},{"name":"a","width":1,"height":1,"placements":[{"kind":"k","x":0,"y":0}],"zones":[],"ground":[]}]}`,
		),
		"trailing data": post(func(s string) string { return s + `{}` }),
		"over 256 KiB": post(
			func(s string) string { return s + strings.Repeat(" ", level.MaxBytes) },
		),
	}
	for name, input := range cases {
		t.Run(name, func(t *testing.T) {
			if prefabs, err := level.DecodePrefabs(
				strings.NewReader(input),
			); err == nil ||
				prefabs != nil {
				t.Fatalf("DecodePrefabs = %v, %v; want rejection", prefabs, err)
			}
		})
	}
	if _, err := level.DecodePrefabs(
		strings.NewReader(post(func(s string) string { return s + " \n" })),
	); err != nil {
		t.Fatalf("trailing whitespace: %v", err)
	}
}

func TestPrefabLibraryLimits(t *testing.T) {
	one := level.Prefab{Name: "a", Width: 1, Height: 1, Placements: []level.Placement{{Kind: "k"}}}
	many := make([]level.Prefab, 0, level.MaxPrefabs+1)
	for i := range level.MaxPrefabs + 1 {
		p := one
		p.Name = "p" + strings.Repeat("a", i/26) + string(rune('a'+i%26))
		many = append(many, p)
	}
	if _, err := level.EncodePrefabs(many[:level.MaxPrefabs]); err != nil {
		t.Fatalf("64 prefabs: %v", err)
	}
	if _, err := level.EncodePrefabs(many); err == nil {
		t.Fatal("65 prefabs were accepted")
	}
	big := level.Prefab{Name: "big", Width: 64, Height: 64}
	for i := range level.MaxPrefabObjects {
		big.Zones = append(
			big.Zones,
			level.Zone{Kind: "z", Role: level.RoleSolid, X: i % 64, Y: i / 64, W: 1, H: 1, Top: 1},
		)
	}
	data, err := level.EncodePrefabs([]level.Prefab{big})
	if err != nil {
		t.Fatalf("256 zones: %v", err)
	}
	if back, err := level.DecodePrefabs(
		bytes.NewReader(data),
	); err != nil ||
		!reflect.DeepEqual(back[0].Zones, big.Zones) {
		t.Fatalf("round trip = %v", err)
	}
	big.Zones = append(big.Zones, big.Zones[0])
	if _, err := level.EncodePrefabs([]level.Prefab{big}); err == nil {
		t.Fatal("257 zones were accepted")
	}
}

func FuzzDecodePrefabs(f *testing.F) {
	f.Add(validLibrary)
	f.Add(`{"version":1,"prefabs":[]}`)
	f.Fuzz(func(t *testing.T, input string) {
		prefabs, err := level.DecodePrefabs(strings.NewReader(input))
		if err != nil {
			return
		}
		data, err := level.EncodePrefabs(prefabs)
		if err != nil {
			t.Fatalf("encode of a decoded library: %v", err)
		}
		again, err := level.DecodePrefabs(bytes.NewReader(data))
		if err != nil || !reflect.DeepEqual(prefabs, again) {
			t.Fatalf("round trip = %v", err)
		}
	})
}
