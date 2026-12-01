package locale_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/krapht-foundation/goje/locale"
)

const valid = `{
  "version": 1,
  "default": "en",
  "locales": {
    "en": {"menu.resume": "Resume", "hp": "{0}/{1} HP", "brace": "{{x}}", "only_en": "English"},
    "pt": {"menu.resume": "Continuar", "hp": "{1} de {0}"},
    "pt-br": {"menu.resume": "Retomar"}
  }
}`

func mustDecode(t *testing.T, s string) *locale.Table {
	t.Helper()
	table, err := locale.Decode(strings.NewReader(s))
	if err != nil {
		t.Fatal(err)
	}
	return table
}

func TestLookup(t *testing.T) {
	table := mustDecode(t, valid)
	if table.Default() != "en" || !slices.Equal(table.Locales(), []string{"en", "pt", "pt-br"}) {
		t.Fatalf("Default, Locales = %q, %q", table.Default(), table.Locales())
	}
	if !table.Has("PT-BR") || table.Has("de") {
		t.Fatal("Has ignores case and rejects absent locales")
	}
	for _, c := range []struct{ tag, key, want string }{
		{"pt-br", "menu.resume", "Retomar"},
		{"PT-BR", "menu.resume", "Retomar"},
		{"pt-br", "hp", "{1} de {0}"},
		{"pt-br", "only_en", "English"},
		{"pt-br", "nope", "nope"},
		{"de", "menu.resume", "Resume"},
		{"en", "brace", "{x}"},
	} {
		if got := table.Get(c.tag, c.key); got != c.want {
			t.Errorf("Get(%q, %q) = %q, want %q", c.tag, c.key, got, c.want)
		}
	}
	for _, c := range []struct {
		tag, key string
		args     []string
		want     string
	}{
		{"en", "hp", []string{"3", "9"}, "3/9 HP"},
		{"pt-br", "hp", []string{"3", "9"}, "9 de 3"},
		{"en", "hp", []string{"3"}, "3/ HP"},
		{"en", "brace", nil, "{x}"},
		{"en", "menu.resume", []string{"x"}, "Resume"},
	} {
		if got := table.Format(c.tag, c.key, c.args...); got != c.want {
			t.Errorf("Format(%q, %q, %q) = %q, want %q", c.tag, c.key, c.args, got, c.want)
		}
	}
	got, want := table.Missing("pt-br"), []string{"hp", "brace", "only_en"}
	if !slices.Equal(got, want) {
		t.Errorf("Missing(pt-br) = %q, want %q", got, want)
	}
	if got := table.Missing("EN"); got != nil {
		t.Errorf("Missing(EN) = %q, want none", got)
	}
}

func TestGetPlainAllocatesNothing(t *testing.T) {
	table := mustDecode(t, valid)
	if n := testing.AllocsPerRun(100, func() { table.Get("pt-br", "only_en") }); n != 0 {
		t.Fatalf("Get allocates %v times", n)
	}
}

func TestDecodeRejects(t *testing.T) {
	entries := func(n int) string {
		var b strings.Builder
		for i := range n {
			fmt.Fprintf(&b, `"k%d":"v",`, i)
		}
		return strings.TrimSuffix(b.String(), ",")
	}
	locales := func(n int) string {
		var b strings.Builder
		for i := range n {
			fmt.Fprintf(&b, `"a%c":{"k":"v"},`, 'a'+i)
		}
		return strings.TrimSuffix(b.String(), ",")
	}
	doc := func(locales string) string {
		return `{"version":1,"default":"en","locales":{` + locales + `}}`
	}
	value := func(v string) string { return doc(`"en":{"k":` + v + `}`) }
	for name, input := range map[string]string{
		"bad version":            `{"version":2,"default":"en","locales":{"en":{"k":"v"}}}`,
		"float version":          `{"version":1.0,"default":"en","locales":{"en":{"k":"v"}}}`,
		"missing default":        `{"version":1,"locales":{"en":{"k":"v"}}}`,
		"default not in locales": `{"version":1,"default":"id","locales":{"en":{"k":"v"}}}`,
		"unknown field":          `{"version":1,"default":"en","extra":1,"locales":{"en":{"k":"v"}}}`,
		"duplicate field":        `{"version":1,"version":1,"default":"en","locales":{"en":{"k":"v"}}}`,
		"null field":             `{"version":1,"default":null,"locales":{"en":{"k":"v"}}}`,
		"duplicate locale":       doc(`"en":{"k":"v"},"en":{"k":"v"}`),
		"duplicate key":          doc(`"en":{"k":"v","k":"w"}`),
		"null value":             value(`null`),
		"non-string value":       value(`1`),
		"bad tag":                doc(`"en":{"k":"v"},"EN-us":{"k":"v"}`),
		"long tag":               doc(`"en":{"k":"v"},"en-abcdefghi":{"k":"v"}`),
		"bad key":                doc(`"en":{"Key":"v"}`),
		"lone open brace":        value(`"a{b"`),
		"lone close brace":       value(`"a}b"`),
		"letter placeholder":     value(`"{x}"`),
		"two-digit placeholder":  value(`"{10}"`),
		"NUL":                    value(`"a\u0000b"`),
		"long value":             value(`"` + strings.Repeat("a", 1025) + `"`),
		"4097 entries":           doc(`"en":{` + entries(4097) + `}`),
		"17 locales":             doc(`"en":{"k":"v"},` + locales(16)),
		"empty locale":           doc(`"en":{}`),
		"no locales":             `{"version":1,"default":"en","locales":{}}`,
		"too large":              value(`"v"`) + strings.Repeat(" ", 256<<10),
		"trailing data":          value(`"v"`) + `{}`,
		"invalid UTF-8":          value("\"\xff\""),
	} {
		if table, err := locale.Decode(strings.NewReader(input)); err == nil || table != nil {
			t.Errorf("%s: Decode = %v, %v; want nil, error", name, table, err)
		}
	}
	// The limits themselves are accepted.
	mustDecode(t, doc(`"en":{`+entries(4096)+`},`+locales(15)))
	mustDecode(t, value(`"`+strings.Repeat("a", 1024)+`"`))
}

func ExampleTable_Format() {
	table, err := locale.Decode(strings.NewReader(`{
  "version": 1,
  "default": "en",
  "locales": {
    "en": {"score": "Score: {0} of {1}"},
    "id": {"score": "Skor: {0} dari {1}"}
  }
}`))
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(table.Format("en", "score", "3", "5"))
	fmt.Println(table.Format("id-ID", "score", "3", "5"))
	// Output:
	// Score: 3 of 5
	// Skor: 3 dari 5
}
