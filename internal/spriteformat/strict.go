package spriteformat

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

// The strict JSON helpers below let the other asset formats of the editors read objects the same
// way as the sprite sheet: unknown, duplicate, missing, and null fields are all refused.

// ReadObject reads one object whose fields are listed in order; the first required ones must
// appear.
func ReadObject(d *json.Decoder, fields []string, required int, readField func(int) error) error {
	return readObject(d, fields, required, readField)
}

// ReadDelimiter reads one delimiter token and checks it.
func ReadDelimiter(d *json.Decoder, want json.Delim) error { return delimiter(d, want) }

// ReadInt reads one JSON integer; decimal and exponent spellings are refused.
func ReadInt(d *json.Decoder) (int, error) { return readInt(d) }

// ReadString reads one JSON string.
func ReadString(d *json.Decoder) (string, error) {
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

// ReadBool reads one JSON boolean.
func ReadBool(d *json.Decoder) (bool, error) {
	token, err := d.Token()
	if err != nil {
		return false, fmt.Errorf("read boolean: %w", err)
	}
	b, ok := token.(bool)
	if !ok {
		return false, errors.New("expected boolean")
	}
	return b, nil
}

// ValidName reports whether name is a clip name: 1–32 bytes, a lowercase ASCII letter and then
// lowercase letters, digits, and underscores.
func ValidName(name string) bool { return validName(name) }

// ReadBounded reads at most limit bytes and fails if there is more.
func ReadBounded(r io.Reader, limit int64) ([]byte, error) { return readBounded(r, limit) }
