package project

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"io"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/krapht-foundation/goje/tile"
)

const (
	maxManifestBytes = 4 << 10
	maxPathBytes     = 128
	maxGroundSize    = 256
	// layoutSquare47 is the only value of "autotileLayout": the 47-variant sheet of engine/autotile.
	layoutSquare47 = "square47"
)

type manifest struct {
	level    string
	ground   string
	autotile string
	// autotileLayout is layoutSquare47, or empty for the 16-tile isometric set.
	autotileLayout string
	// groundSize is the declared ground size, or the zero Point when absent.
	groundSize image.Point
}

func decodeManifest(r io.Reader) (manifest, error) {
	data, err := io.ReadAll(io.LimitReader(r, maxManifestBytes+1))
	if err != nil {
		return manifest{}, fmt.Errorf("read manifest: %w", err)
	}
	if len(data) > maxManifestBytes {
		return manifest{}, fmt.Errorf("manifest exceeds %d bytes", maxManifestBytes)
	}
	if !utf8.Valid(data) {
		return manifest{}, errors.New("manifest must be UTF-8")
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	if err := readDelimiter(decoder, '{'); err != nil {
		return manifest{}, err
	}
	var result manifest
	var seenVersion bool
	var version int
	// Read only scalar tokens. Unknown fields and nested values cannot become
	// data structures or overwrite an earlier declaration.
	for decoder.More() {
		field, err := decoder.Token()
		if err != nil {
			return manifest{}, fmt.Errorf("read manifest field: %w", err)
		}
		switch field {
		case "version":
			if seenVersion {
				return manifest{}, errors.New(`duplicate field "version"`)
			}
			seenVersion = true
			version, err = readVersion(decoder)
			if err != nil {
				return manifest{}, err
			}
		case "level":
			if err := readAssetPath(decoder, "level", ".json", &result.level); err != nil {
				return manifest{}, err
			}
		case "ground":
			if err := readAssetPath(decoder, "ground", ".png", &result.ground); err != nil {
				return manifest{}, err
			}
		case "autotile":
			if err := readAssetPath(decoder, "autotile", ".png", &result.autotile); err != nil {
				return manifest{}, err
			}
		case "autotileLayout":
			if result.autotileLayout != "" {
				return manifest{}, errors.New(`duplicate field "autotileLayout"`)
			}
			value, tokenErr := decoder.Token()
			if tokenErr != nil {
				return manifest{}, fmt.Errorf("autotileLayout: %w", tokenErr)
			}
			if value != layoutSquare47 {
				return manifest{}, fmt.Errorf("autotileLayout must be %q", layoutSquare47)
			}
			result.autotileLayout = layoutSquare47
		case "groundSize":
			if result.groundSize != (image.Point{}) {
				return manifest{}, errors.New(`duplicate field "groundSize"`)
			}
			size, sizeErr := readGroundSize(decoder)
			if sizeErr != nil {
				return manifest{}, sizeErr
			}
			result.groundSize = size
		default:
			return manifest{}, fmt.Errorf("unknown field %.64q", field)
		}
	}
	if err := readDelimiter(decoder, '}'); err != nil {
		return manifest{}, err
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return manifest{}, errors.New("unexpected data after manifest")
	}
	if !seenVersion {
		return manifest{}, errors.New(`missing field "version"`)
	}
	if result.level == "" {
		return manifest{}, errors.New(`missing field "level"`)
	}
	if result.ground == "" {
		return manifest{}, errors.New(`missing field "ground"`)
	}
	if result.autotileLayout != "" && result.autotile == "" {
		return manifest{}, errors.New(`field "autotileLayout" needs an "autotile" set`)
	}
	if version == 1 && result.autotile != "" {
		return manifest{}, errors.New(`field "autotile" needs project version 2`)
	}
	if result.groundSize == (image.Point{}) {
		result.groundSize = image.Pt(tile.Width, tile.Height)
	} else if result.autotile != "" && result.autotileLayout == "" &&
		result.groundSize != image.Pt(tile.Width, tile.Height) {
		return manifest{}, fmt.Errorf(
			"field \"groundSize\" must be %d × %d with an \"autotile\" set, which is made of %d × %d tiles",
			tile.Width,
			tile.Height,
			tile.Width,
			tile.Height,
		)
	}
	return result, nil
}

func readDelimiter(decoder *json.Decoder, want json.Delim) error {
	value, err := decoder.Token()
	if err != nil {
		return fmt.Errorf("expected %q: %w", want, err)
	}
	if value != want {
		return fmt.Errorf("expected %q", want)
	}
	return nil
}

// readGroundSize reads {"width": W, "height": H} with both sides whole numbers
// from 1 to maxGroundSize, and no other, repeated, or missing field.
func readGroundSize(decoder *json.Decoder) (image.Point, error) {
	if err := readDelimiter(decoder, '{'); err != nil {
		return image.Point{}, fmt.Errorf("groundSize: %w", err)
	}
	var size image.Point
	for decoder.More() {
		field, err := decoder.Token()
		if err != nil {
			return image.Point{}, fmt.Errorf("read groundSize field: %w", err)
		}
		var dest *int
		switch field {
		case "width":
			dest = &size.X
		case "height":
			dest = &size.Y
		default:
			return image.Point{}, fmt.Errorf("unknown groundSize field %.64q", field)
		}
		if *dest != 0 {
			return image.Point{}, fmt.Errorf("duplicate groundSize field %q", field)
		}
		value, err := decoder.Token()
		if err != nil {
			return image.Point{}, fmt.Errorf("groundSize %s: %w", field, err)
		}
		number, ok := value.(json.Number)
		n, convErr := strconv.Atoi(string(number))
		if !ok || convErr != nil || n < 1 || n > maxGroundSize {
			return image.Point{}, fmt.Errorf(
				"groundSize %s must be a whole number from 1 to %d",
				field,
				maxGroundSize,
			)
		}
		*dest = n
	}
	if err := readDelimiter(decoder, '}'); err != nil {
		return image.Point{}, fmt.Errorf("groundSize: %w", err)
	}
	if size.X == 0 || size.Y == 0 {
		return image.Point{}, errors.New(`groundSize needs both "width" and "height"`)
	}
	return size, nil
}

func readVersion(decoder *json.Decoder) (int, error) {
	value, err := decoder.Token()
	if err != nil {
		return 0, fmt.Errorf("version: %w", err)
	}
	number, ok := value.(json.Number)
	if !ok || strings.ContainsAny(string(number), ".eE") {
		return 0, errors.New("version must be a JSON integer")
	}
	switch number {
	case "1":
		return 1, nil
	case "2":
		return 2, nil
	}
	return 0, fmt.Errorf("unsupported project version %.64s (want 1 or 2)", number)
}

func readAssetPath(decoder *json.Decoder, field, ext string, dest *string) error {
	if *dest != "" {
		return fmt.Errorf("duplicate field %q", field)
	}
	value, err := decoder.Token()
	if err != nil {
		return fmt.Errorf("%s: %w", field, err)
	}
	name, ok := value.(string)
	if !ok || !ValidPath(name, ext) {
		return fmt.Errorf(
			"%s must be a portable relative %s path of at most %d bytes",
			field,
			ext,
			maxPathBytes,
		)
	}
	*dest = name
	return nil
}

// ValidPath reports whether name is a portable relative path of at most 128 bytes: components
// separated by "/", each of lowercase letters, digits, "_", and "-" and starting with a letter or
// digit, and not a reserved Windows device name, followed by the extension ext, which may be empty.
// Other manifests, such as the asset manifest, share these rules.
func ValidPath(name, ext string) bool {
	stem, ok := strings.CutSuffix(name, ext)
	if !ok || len(name) > maxPathBytes {
		return false
	}
	for component := range strings.SplitSeq(stem, "/") {
		if component == "" || reserved(component) {
			return false
		}
		for i := range len(component) {
			c := component[i]
			if c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || i > 0 && (c == '_' || c == '-') {
				continue
			}
			return false
		}
	}
	return true
}

func reserved(component string) bool {
	switch component {
	case "con", "prn", "aux", "nul":
		return true
	default:
		return len(component) == 4 && component[3] >= '1' && component[3] <= '9' &&
			(component[:3] == "com" || component[:3] == "lpt")
	}
}
