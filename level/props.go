package level

import (
	"encoding/json"
	"errors"
	"fmt"
	"iter"
	"math"
	"slices"
	"strconv"
	"strings"
)

const (
	// MaxProps is the largest number of properties on one placement.
	MaxProps = 8
	// MaxPropText is the longest string value of a property, in bytes.
	MaxPropText = 64
	// MinPropInt is the smallest integer property. The range is that of 32 bits, so a value reads
	// the same on every target.
	MinPropInt = math.MinInt32
	// MaxPropInt is the largest integer property.
	MaxPropInt = math.MaxInt32
)

// Props is a placement's set of free-form properties, such as a material, a health, or a facing,
// which a game reads and the level does not interpret. A property has a key and a value that is
// an integer, a string, or a boolean. There are no floats, so a value is exact on every target
// and a level hashes the same everywhere. The zero Props has no property.
//
// A Props is comparable and immutable. [NewProps] is the only way to build one that is not
// empty, and it enforces every rule that a reader does, so a placement's Props is always valid.
// The canonical form is the one a writer emits: keys in byte order.
type Props struct {
	// text holds the entries of the canonical JSON object without its braces: `"k": 1, "s": "x"`.
	// A key has the shape of a kind and a string has no quote or escape, so neither is escaped.
	text string
}

// NewProps returns the Props of the entries. A key has the shape of a kind (see [ValidKind]). A
// value is an int from [MinPropInt] to [MaxPropInt], a bool, or a string of at most
// [MaxPropText] bytes of printable ASCII without '"' and '\'. At most [MaxProps] entries are
// allowed, and no entries gives the zero Props.
func NewProps(entries map[string]any) (Props, error) {
	if len(entries) > MaxProps {
		return Props{}, fmt.Errorf("at most %d props are allowed", MaxProps)
	}
	keys := make([]string, 0, len(entries))
	for key := range entries {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	var text strings.Builder
	for i, key := range keys {
		if !validKind(key) {
			return Props{}, fmt.Errorf("prop %.40q: a key has the shape of a kind", key)
		}
		if i != 0 {
			text.WriteString(", ")
		}
		text.WriteString(`"` + key + `": `)
		switch v := entries[key].(type) {
		case int:
			if v < MinPropInt || v > MaxPropInt {
				return Props{}, fmt.Errorf("prop %q: %d is outside the 32-bit range", key, v)
			}
			text.WriteString(strconv.Itoa(v))
		case bool:
			text.WriteString(strconv.FormatBool(v))
		case string:
			if err := checkPropText(v); err != nil {
				return Props{}, fmt.Errorf("prop %q: %w", key, err)
			}
			text.WriteString(`"` + v + `"`)
		default:
			return Props{}, fmt.Errorf("prop %q: a value is an int, a string, or a bool", key)
		}
	}
	return Props{text.String()}, nil
}

func checkPropText(s string) error {
	if len(s) > MaxPropText {
		return fmt.Errorf("a string is at most %d bytes", MaxPropText)
	}
	for i := range len(s) {
		if c := s[i]; c < ' ' || c > '~' || c == '"' || c == '\\' {
			return fmt.Errorf(
				"byte 0x%02x is not allowed in a string: use printable ASCII without '\"' and '\\'",
				c,
			)
		}
	}
	return nil
}

// Len returns the number of properties.
func (p Props) Len() int {
	n := 0
	for range p.All() {
		n++
	}
	return n
}

// All yields every property in key order. A value is an int, a string, or a bool.
func (p Props) All() iter.Seq2[string, any] {
	return func(yield func(string, any) bool) {
		rest := p.text
		for rest != "" {
			key, after, _ := strings.Cut(rest[1:], `": `)
			var value any
			if after[0] == '"' {
				end := strings.IndexByte(after[1:], '"') + 1
				value, rest = after[1:end], strings.TrimPrefix(after[end+1:], ", ")
			} else {
				token, more, _ := strings.Cut(after, ", ")
				rest = more
				if token == "true" || token == "false" {
					value = token == "true"
				} else {
					n, err := strconv.Atoi(token)
					if err != nil { // Unreachable: NewProps wrote the token from an int.
						return
					}
					value = n
				}
			}
			if !yield(key, value) {
				return
			}
		}
	}
}

// Int returns the integer property of that key, and false when the key is missing or its value
// is not an integer.
func (p Props) Int(key string) (int, bool) {
	v, ok := p.get(key)
	n, isInt := v.(int)
	return n, ok && isInt
}

// Text returns the string property of that key, and false when the key is missing or its value
// is not a string.
func (p Props) Text(key string) (string, bool) {
	v, ok := p.get(key)
	s, isText := v.(string)
	return s, ok && isText
}

// Bool returns the boolean property of that key, and false when the key is missing or its value
// is not a boolean.
func (p Props) Bool(key string) (value, ok bool) {
	v, found := p.get(key)
	b, isBool := v.(bool)
	return b, found && isBool
}

func (p Props) get(key string) (any, bool) {
	for k, v := range p.All() {
		if k == key {
			return v, true
		}
	}
	return nil, false
}

func (b Board) hasProps() bool {
	return slices.ContainsFunc(b.placements, func(p Placement) bool { return p.Props != Props{} })
}

// readProps reads a placement's props object. Token parsing catches a duplicate key and a value
// of another type before NewProps applies the limits.
func readProps(d *json.Decoder) (Props, error) {
	if err := delimiter(d, '{'); err != nil {
		return Props{}, err
	}
	entries := make(map[string]any, MaxProps)
	for d.More() {
		if len(entries) == MaxProps {
			return Props{}, fmt.Errorf("at most %d props are allowed", MaxProps)
		}
		key, err := readString(d)
		if err != nil {
			return Props{}, err
		}
		if _, dup := entries[key]; dup {
			return Props{}, fmt.Errorf("duplicate prop %.40q", key)
		}
		token, err := d.Token()
		if err != nil {
			return Props{}, fmt.Errorf("prop %.40q: %w", key, err)
		}
		switch v := token.(type) {
		case json.Number:
			n, err := strconv.ParseInt(string(v), 10, 32)
			if err != nil {
				return Props{}, fmt.Errorf("prop %.40q: a number is a 32-bit integer", key)
			}
			entries[key] = int(n)
		case string, bool:
			entries[key] = v
		default:
			return Props{}, fmt.Errorf("prop %.40q: a value is an integer, a string, or a boolean", key)
		}
	}
	if err := delimiter(d, '}'); err != nil {
		return Props{}, err
	}
	if len(entries) == 0 {
		return Props{}, errors.New("props must hold at least one entry; leave the field out instead")
	}
	return NewProps(entries)
}

func appendProps(data []byte, p Props) []byte {
	if p == (Props{}) {
		return data
	}
	data = append(data, ", \"props\": {"...)
	data = append(data, p.text...)
	return append(data, '}')
}

// appendRootProps writes the level's props object on its own line, after the other root fields.
func appendRootProps(data []byte, p Props) []byte {
	data = append(data, ",\n  \"props\": {"...)
	data = append(data, p.text...)
	return append(data, '}')
}
