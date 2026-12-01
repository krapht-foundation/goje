// Package locale holds string tables for localization in the strings v1
// format; see specs/strings-v1.md.
package locale

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"unicode/utf8"
)

// Limits of strings v1; see specs/strings-v1.md.
const (
	MaxJSONBytes  = 256 << 10
	MaxLocales    = 16
	MaxEntries    = 4096
	MaxKeyBytes   = 64
	MaxValueBytes = 1024
)

// Table is a decoded string table. It is read-only after Decode and safe for
// concurrent use.
type Table struct {
	def     string
	tags    []string
	locales map[string]map[string]entry
	keys    []string // Keys of the default locale in file order.
}

// entry is a value ready for lookup. A template has placeholders and keeps
// its source text; any other value has its escaped braces already replaced.
type entry struct {
	text     string
	template bool
}

// Decode reads one strings v1 table. It returns a nil Table on error and does
// not close the reader.
func Decode(r io.Reader) (*Table, error) {
	data, err := io.ReadAll(io.LimitReader(r, MaxJSONBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read strings: %w", err)
	}
	if len(data) > MaxJSONBytes {
		return nil, fmt.Errorf("strings exceed %d bytes", MaxJSONBytes)
	}
	t, err := decode(data)
	if err != nil {
		return nil, fmt.Errorf("strings: %w", err)
	}
	return t, nil
}

// Default returns the tag of the default locale.
func (t *Table) Default() string { return t.def }

// Locales returns the locale tags in file order.
func (t *Table) Locales() []string { return slices.Clone(t.tags) }

// Has reports whether the table has the locale, ignoring case.
func (t *Table) Has(tag string) bool {
	_, ok := t.locales[strings.ToLower(tag)]
	return ok
}

// Get returns the value of key in the locale tag, ignoring case. It falls back
// to the tag's base language, which is the tag without its last subtag, then
// to the default locale, and then returns the key itself. Escaped braces come
// back as single braces, except in a value with placeholders, which comes
// back as its unexpanded template; use Format for those.
func (t *Table) Get(tag, key string) string {
	return t.lookup(tag, key).text
}

// Format looks up key like Get and replaces each placeholder {n} with
// args[n], or with nothing when args has no element n. {{ and }} become { and
// }.
func (t *Table) Format(tag, key string, args ...string) string {
	e := t.lookup(tag, key)
	if !e.template {
		return e.text
	}
	return expand(e.text, args)
}

// Missing returns the keys of the default locale that the locale tag lacks,
// in the default locale's file order. It does not fall back to a base
// language, and a locale that the table lacks is missing every key.
func (t *Table) Missing(tag string) []string {
	entries := t.locales[strings.ToLower(tag)]
	var missing []string
	for _, key := range t.keys {
		if _, ok := entries[key]; !ok {
			missing = append(missing, key)
		}
	}
	return missing
}

func (t *Table) lookup(tag, key string) entry {
	tag = strings.ToLower(tag)
	if e, ok := t.locales[tag][key]; ok {
		return e
	}
	if i := strings.LastIndexByte(tag, '-'); i >= 0 {
		if e, ok := t.locales[tag[:i]][key]; ok {
			return e
		}
	}
	if e, ok := t.locales[t.def][key]; ok {
		return e
	}
	return entry{text: key}
}

// Fields in file order of the specification. All are required.
var fields = [...]string{"version", "default", "locales"}

func decode(data []byte) (*Table, error) {
	if !utf8.Valid(data) {
		return nil, errors.New("must be UTF-8")
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	if err := delimiter(d, '{'); err != nil {
		return nil, err
	}
	t := &Table{locales: map[string]map[string]entry{}}
	orders := map[string][]string{}
	var seen uint
	for d.More() {
		name, err := readString(d)
		if err != nil {
			return nil, fmt.Errorf("field name: %w", err)
		}
		field := slices.Index(fields[:], name)
		if field < 0 {
			return nil, fmt.Errorf("unknown field %.64q", name)
		}
		if seen&(1<<field) != 0 {
			return nil, fmt.Errorf("duplicate field %q", name)
		}
		seen |= 1 << field
		switch field {
		case 0:
			var token json.Token
			if token, err = d.Token(); err == nil && token != json.Number("1") {
				err = errors.New("must be 1")
			}
		case 1:
			t.def, err = readString(d)
		default:
			err = readLocales(d, t, orders)
		}
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
	}
	if err := delimiter(d, '}'); err != nil {
		return nil, err
	}
	if _, err := d.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("unexpected data after strings")
	}
	for i, name := range fields {
		if seen&(1<<i) == 0 {
			return nil, fmt.Errorf("missing field %q", name)
		}
	}
	if _, ok := t.locales[t.def]; !ok {
		return nil, fmt.Errorf("default locale %.64q is not in locales", t.def)
	}
	t.keys = orders[t.def]
	return t, nil
}

func readLocales(d *json.Decoder, t *Table, orders map[string][]string) error {
	if err := delimiter(d, '{'); err != nil {
		return err
	}
	for d.More() {
		tag, err := readString(d)
		if err != nil {
			return fmt.Errorf("locale tag: %w", err)
		}
		if !validTag(tag) {
			return fmt.Errorf("invalid locale tag %.64q", tag)
		}
		if _, ok := t.locales[tag]; ok {
			return fmt.Errorf("duplicate locale %q", tag)
		}
		if len(t.tags) == MaxLocales {
			return fmt.Errorf("more than %d locales", MaxLocales)
		}
		entries, order, err := readEntries(d)
		if err != nil {
			return fmt.Errorf("%s: %w", tag, err)
		}
		t.tags = append(t.tags, tag)
		t.locales[tag] = entries
		orders[tag] = order
	}
	if len(t.tags) == 0 {
		return errors.New("need at least one locale")
	}
	return delimiter(d, '}')
}

func readEntries(d *json.Decoder) (entries map[string]entry, order []string, err error) {
	if err := delimiter(d, '{'); err != nil {
		return nil, nil, err
	}
	entries = map[string]entry{}
	for d.More() {
		key, err := readString(d)
		if err != nil {
			return nil, nil, fmt.Errorf("key: %w", err)
		}
		if !validKey(key) {
			return nil, nil, fmt.Errorf("invalid key %.64q", key)
		}
		if _, ok := entries[key]; ok {
			return nil, nil, fmt.Errorf("duplicate key %q", key)
		}
		if len(order) == MaxEntries {
			return nil, nil, fmt.Errorf("more than %d entries", MaxEntries)
		}
		value, err := readString(d)
		if err != nil {
			return nil, nil, fmt.Errorf("%s: %w", key, err)
		}
		e, err := parseValue(value)
		if err != nil {
			return nil, nil, fmt.Errorf("%s: %w", key, err)
		}
		entries[key] = e
		order = append(order, key)
	}
	if len(order) == 0 {
		return nil, nil, errors.New("need at least one entry")
	}
	return entries, order, delimiter(d, '}')
}

// parseValue checks the size, NUL bytes, and braces of a value.
func parseValue(s string) (entry, error) {
	if len(s) > MaxValueBytes {
		return entry{}, fmt.Errorf("value exceeds %d bytes", MaxValueBytes)
	}
	if strings.IndexByte(s, 0) >= 0 {
		return entry{}, errors.New("value contains NUL")
	}
	braces, template := false, false
	for i := 0; i < len(s); i++ {
		switch {
		case s[i] != '{' && s[i] != '}':
			continue
		case i+1 < len(s) && s[i+1] == s[i]:
			braces = true
			i++
		case s[i] == '{' && i+2 < len(s) && s[i+1] >= '0' && s[i+1] <= '9' && s[i+2] == '}':
			template = true
			i += 2
		default:
			return entry{}, fmt.Errorf("invalid brace at byte %d", i)
		}
	}
	if braces && !template {
		s = expand(s, nil)
	}
	return entry{text: s, template: template}, nil
}

// expand replaces placeholders and escaped braces in a checked value.
func expand(s string, args []string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c != '{' && c != '}':
			b.WriteByte(c)
		case s[i+1] == c:
			b.WriteByte(c)
			i++
		default:
			if n := int(s[i+1] - '0'); n < len(args) {
				b.WriteString(args[n])
			}
			i += 2
		}
	}
	return b.String()
}

const (
	letters = "abcdefghijklmnopqrstuvwxyz"
	digits  = "0123456789"
)

func validTag(s string) bool {
	lang, sub, hasSub := strings.Cut(s, "-")
	if len(lang) < 2 || len(lang) > 3 || strings.Trim(lang, letters) != "" {
		return false
	}
	return !hasSub || len(sub) >= 2 && len(sub) <= 8 && strings.Trim(sub, letters+digits) == ""
}

func validKey(s string) bool {
	return len(s) >= 1 && len(s) <= MaxKeyBytes && strings.Trim(s, letters+digits+"_.") == ""
}

func delimiter(d *json.Decoder, want json.Delim) error {
	token, err := d.Token()
	if err != nil {
		return fmt.Errorf("read %q: %w", want, err)
	}
	if token != want {
		return fmt.Errorf("expected %q", want)
	}
	return nil
}

func readString(d *json.Decoder) (string, error) {
	token, err := d.Token()
	if err != nil {
		return "", fmt.Errorf("read string: %w", err)
	}
	s, ok := token.(string)
	if !ok {
		return "", errors.New("expected string")
	}
	return s, nil
}
