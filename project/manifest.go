package project

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"io"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/krapht-foundation/goje/level"
	"github.com/krapht-foundation/goje/tile"
)

const (
	maxManifestBytes = 4 << 10
	maxPathBytes     = 128
	maxGroundSize    = 256
	// layoutSquare47 is the only value of "autotileLayout": the 47-variant sheet of engine/autotile.
	layoutSquare47 = "square47"
	// maxLevels and maxKinds bound the arrays of a version 3 manifest, which stay within the size
	// limit of the file: 16 paths of 128 bytes fit in 4 KiB.
	maxLevels = 16
	maxKinds  = 32
)

type manifest struct {
	level string
	// levels is every level path in file order: the single level, or the "levels" array.
	levels []string
	// placementKinds and zoneKinds are the declared kinds, or nil when the manifest has none.
	placementKinds, zoneKinds []string
	// tileLayers maps each declared tile layer to its largest value, or is nil when the manifest
	// declares none.
	tileLayers map[string]int
	// placementProps maps a placement kind to its declared prop keys and their types, and
	// levelProps does the same for the level's own props. Each is nil when the manifest has none.
	placementProps map[string]map[string]string
	levelProps     map[string]string
	ground         string
	autotile       string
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
		case "levels":
			if result.levels != nil {
				return manifest{}, errors.New(`duplicate field "levels"`)
			}
			paths, listErr := readStrings(decoder, "levels", maxLevels, func(path string) bool {
				return ValidPath(path, ".json")
			}, "a portable relative .json path of at most 128 bytes")
			if listErr != nil {
				return manifest{}, listErr
			}
			result.levels = paths
		case "tileLayers":
			if result.tileLayers != nil {
				return manifest{}, errors.New(`duplicate field "tileLayers"`)
			}
			layers, layersErr := readTileLayers(decoder)
			if layersErr != nil {
				return manifest{}, layersErr
			}
			result.tileLayers = layers
		case "placementProps":
			if result.placementProps != nil {
				return manifest{}, errors.New(`duplicate field "placementProps"`)
			}
			declared, propsErr := readPlacementProps(decoder)
			if propsErr != nil {
				return manifest{}, propsErr
			}
			result.placementProps = declared
		case "levelProps":
			if result.levelProps != nil {
				return manifest{}, errors.New(`duplicate field "levelProps"`)
			}
			declared, propsErr := readPropTypes(decoder, "levelProps")
			if propsErr != nil {
				return manifest{}, propsErr
			}
			result.levelProps = declared
		case "placementKinds", "zoneKinds":
			name, dest := "placementKinds", &result.placementKinds
			if field == "zoneKinds" {
				name, dest = "zoneKinds", &result.zoneKinds
			}
			if *dest != nil {
				return manifest{}, fmt.Errorf("duplicate field %q", name)
			}
			kinds, listErr := readStrings(decoder, name, maxKinds, level.ValidKind, "a kind identifier")
			if listErr != nil {
				return manifest{}, listErr
			}
			*dest = kinds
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
	if result.level != "" && result.levels != nil {
		return manifest{}, errors.New(`fields "level" and "levels" cannot both be set`)
	}
	if result.level == "" && result.levels == nil {
		if version == 3 {
			return manifest{}, errors.New(`missing field "level" or "levels"`)
		}
		return manifest{}, errors.New(`missing field "level"`)
	}
	if version < 3 {
		for field, set := range map[string]bool{
			"levels": result.levels != nil, "placementKinds": result.placementKinds != nil,
			"zoneKinds": result.zoneKinds != nil, "tileLayers": result.tileLayers != nil,
			"placementProps": result.placementProps != nil, "levelProps": result.levelProps != nil,
		} {
			if set {
				return manifest{}, fmt.Errorf("field %q needs project version 3", field)
			}
		}
	}
	if result.placementKinds != nil {
		for kind := range result.placementProps {
			if !slices.Contains(result.placementKinds, kind) {
				return manifest{}, fmt.Errorf(
					"placementProps declares %q, which is not one of the placementKinds", kind,
				)
			}
		}
	}
	if result.level != "" {
		result.levels = []string{result.level}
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
	case "3":
		return 3, nil
	}
	return 0, fmt.Errorf("unsupported project version %.64s (want 1, 2, or 3)", number)
}

// readTileLayers reads {"NAME": MAX, ...}: 1 to level.MaxTileLayers distinct layer names, each with
// a whole number from 0 to level.MaxTile, the largest value a cell of that layer may hold.
func readTileLayers(decoder *json.Decoder) (map[string]int, error) {
	if err := readDelimiter(decoder, '{'); err != nil {
		return nil, fmt.Errorf("tileLayers: %w", err)
	}
	layers := map[string]int{}
	for decoder.More() {
		name, err := decoder.Token()
		if err != nil {
			return nil, fmt.Errorf("read tileLayers field: %w", err)
		}
		text, isString := name.(string)
		if !isString || !level.ValidKind(text) {
			return nil, fmt.Errorf("tileLayers names must each be a kind identifier, got %.64q", text)
		}
		if _, dup := layers[text]; dup {
			return nil, fmt.Errorf("tileLayers lists %q twice", text)
		}
		if len(layers) == level.MaxTileLayers {
			return nil, fmt.Errorf("tileLayers holds at most %d layers", level.MaxTileLayers)
		}
		value, err := decoder.Token()
		if err != nil {
			return nil, fmt.Errorf("tileLayers %s: %w", text, err)
		}
		number, ok := value.(json.Number)
		n, convErr := strconv.Atoi(string(number))
		if !ok || convErr != nil || n < 0 || n > level.MaxTile {
			return nil, fmt.Errorf(
				"tileLayers %s must be a whole number from 0 to %d", text, level.MaxTile,
			)
		}
		layers[text] = n
	}
	if err := readDelimiter(decoder, '}'); err != nil {
		return nil, fmt.Errorf("tileLayers: %w", err)
	}
	if len(layers) == 0 {
		return nil, fmt.Errorf("tileLayers needs 1 to %d layers", level.MaxTileLayers)
	}
	return layers, nil
}

// readPlacementProps reads {"KIND": {"KEY": "TYPE", ...}, ...}: 1 to maxKinds distinct kinds, each
// with the prop declaration that readPropTypes reads.
func readPlacementProps(decoder *json.Decoder) (map[string]map[string]string, error) {
	if err := readDelimiter(decoder, '{'); err != nil {
		return nil, fmt.Errorf("placementProps: %w", err)
	}
	declared := map[string]map[string]string{}
	for decoder.More() {
		name, err := decoder.Token()
		if err != nil {
			return nil, fmt.Errorf("read placementProps field: %w", err)
		}
		kind, isString := name.(string)
		if !isString || !level.ValidKind(kind) {
			return nil, fmt.Errorf("placementProps names must each be a kind identifier, got %.64q", kind)
		}
		if _, dup := declared[kind]; dup {
			return nil, fmt.Errorf("placementProps lists %q twice", kind)
		}
		if len(declared) == maxKinds {
			return nil, fmt.Errorf("placementProps holds at most %d kinds", maxKinds)
		}
		if declared[kind], err = readPropTypes(decoder, "placementProps "+kind); err != nil {
			return nil, err
		}
	}
	if err := readDelimiter(decoder, '}'); err != nil {
		return nil, fmt.Errorf("placementProps: %w", err)
	}
	if len(declared) == 0 {
		return nil, fmt.Errorf("placementProps needs 1 to %d kinds", maxKinds)
	}
	return declared, nil
}

// readPropTypes reads {"KEY": "TYPE", ...}: 1 to level.MaxProps distinct keys, each a kind
// identifier, with the type "int", "string", or "bool".
func readPropTypes(decoder *json.Decoder, field string) (map[string]string, error) {
	if err := readDelimiter(decoder, '{'); err != nil {
		return nil, fmt.Errorf("%s: %w", field, err)
	}
	types := map[string]string{}
	for decoder.More() {
		name, err := decoder.Token()
		if err != nil {
			return nil, fmt.Errorf("read %s field: %w", field, err)
		}
		key, isString := name.(string)
		if !isString || !level.ValidKind(key) {
			return nil, fmt.Errorf("%s keys must each be a kind identifier, got %.64q", field, key)
		}
		if _, dup := types[key]; dup {
			return nil, fmt.Errorf("%s lists %q twice", field, key)
		}
		if len(types) == level.MaxProps {
			return nil, fmt.Errorf("%s holds at most %d props", field, level.MaxProps)
		}
		value, err := decoder.Token()
		if err != nil {
			return nil, fmt.Errorf("%s %s: %w", field, key, err)
		}
		valueType, ok := value.(string)
		if !ok || (valueType != "int" && valueType != "string" && valueType != "bool") {
			return nil, fmt.Errorf(`%s %s must be "int", "string", or "bool"`, field, key)
		}
		types[key] = valueType
	}
	if err := readDelimiter(decoder, '}'); err != nil {
		return nil, fmt.Errorf("%s: %w", field, err)
	}
	if len(types) == 0 {
		return nil, fmt.Errorf("%s needs 1 to %d props", field, level.MaxProps)
	}
	return types, nil
}

// readStrings reads a JSON array of 1 to limit distinct strings that all satisfy valid.
func readStrings(
	decoder *json.Decoder,
	field string,
	limit int,
	valid func(string) bool,
	shape string,
) ([]string, error) {
	if err := readDelimiter(decoder, '['); err != nil {
		return nil, fmt.Errorf("%s: %w", field, err)
	}
	var values []string
	for decoder.More() {
		value, err := decoder.Token()
		if err != nil {
			return nil, fmt.Errorf("%s: %w", field, err)
		}
		text, ok := value.(string)
		if !ok || !valid(text) {
			return nil, fmt.Errorf("%s entries must each be %s", field, shape)
		}
		if slices.Contains(values, text) {
			return nil, fmt.Errorf("%s lists %.64q twice", field, text)
		}
		if len(values) == limit {
			return nil, fmt.Errorf("%s holds at most %d entries", field, limit)
		}
		values = append(values, text)
	}
	if err := readDelimiter(decoder, ']'); err != nil {
		return nil, fmt.Errorf("%s: %w", field, err)
	}
	if len(values) == 0 {
		return nil, fmt.Errorf("%s needs 1 to %d entries", field, limit)
	}
	return values, nil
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
