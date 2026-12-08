package assets

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"

	"github.com/krapht-foundation/goje/project"
)

const (
	// ManifestName is the manifest's file name in the root of the assets directory.
	ManifestName = "assets.json"
	// LockName is the lock's file name, next to the manifest.
	LockName = "assets.lock.json"

	maxManifestBytes = 64 << 10
	maxAssets        = 128
	maxNameBytes     = 32
	maxTotalBytes    = 64 << 20
	maxImageSide     = 4096
)

// Kind is the type of an asset, which decides its files and its decoder.
type Kind string

// The kinds of asset that a manifest can name.
const (
	// KindImage is a PNG of at most 4,096 × 4,096 pixels.
	KindImage Kind = "image"
	// KindTile is a 32 × 16 PNG.
	KindTile Kind = "tile"
	// KindSheet is a sprite sheet: STEM.png and STEM.json.
	KindSheet Kind = "sheet"
	// KindLevel is a level JSON file.
	KindLevel Kind = "level"
	// KindStrings is a string table JSON file.
	KindStrings Kind = "strings"
	// KindSound is a WAV file.
	KindSound Kind = "sound"
	// KindGround is a PNG of the ground size that goje.json declares, 32 × 16 pixels by default.
	// The root must hold a valid project.
	KindGround Kind = "ground"
	// KindScore is a music score JSON file, as [audio.DecodeScore] reads it.
	KindScore Kind = "score"
	// KindAutotile is a PNG sheet of the 47 square autotile variants that [tile.DecodeSquareSet]
	// reads, with tiles of the ground size that goje.json declares. The root must hold a valid
	// project.
	KindAutotile Kind = "autotile"
)

// exts returns the extensions that a kind's path takes and its files have.
func (k Kind) exts() (pathExt string, fileExts []string, ok bool) {
	switch k {
	case KindImage, KindTile, KindGround, KindAutotile:
		return ".png", []string{".png"}, true
	case KindSheet:
		return "", []string{".png", ".json"}, true
	case KindLevel, KindStrings, KindScore:
		return ".json", []string{".json"}, true
	case KindSound:
		return ".wav", []string{".wav"}, true
	default:
		return "", nil, false
	}
}

// Entry is one asset of the manifest.
type Entry struct {
	Name string
	Kind Kind
	Path string
}

// files returns the paths of the entry's files.
func (e Entry) files() []string {
	_, exts, _ := e.Kind.exts()
	paths := make([]string, len(exts))
	for i, ext := range exts {
		paths[i] = e.Path
		if e.Kind == KindSheet {
			paths[i] += ext
		}
	}
	return paths
}

// decodeManifest reads one asset manifest in strict form, as the project manifest does: it
// reads only scalar tokens, so an unknown or repeated field cannot take effect.
func decodeManifest(data []byte) ([]Entry, error) {
	if len(data) > maxManifestBytes {
		return nil, fmt.Errorf("manifest exceeds %d bytes", maxManifestBytes)
	}
	if !utf8.Valid(data) {
		return nil, errors.New("manifest must be UTF-8")
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	if err := readDelimiter(decoder, '{'); err != nil {
		return nil, err
	}
	var entries []Entry
	var seenVersion, seenAssets bool
	for decoder.More() {
		field, err := decoder.Token()
		if err != nil {
			return nil, fmt.Errorf("read manifest field: %w", err)
		}
		switch field {
		case "version":
			if seenVersion {
				return nil, errors.New(`duplicate field "version"`)
			}
			seenVersion = true
			value, tokenErr := decoder.Token()
			if number, ok := value.(json.Number); tokenErr != nil || !ok || number != "1" {
				return nil, errors.New(`"version" must be the JSON integer 1`)
			}
		case "assets":
			if seenAssets {
				return nil, errors.New(`duplicate field "assets"`)
			}
			seenAssets = true
			if entries, err = readAssets(decoder); err != nil {
				return nil, err
			}
		default:
			return nil, fmt.Errorf("unknown field %.64q", field)
		}
	}
	if err := readDelimiter(decoder, '}'); err != nil {
		return nil, err
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("unexpected data after manifest")
	}
	if !seenVersion {
		return nil, errors.New(`missing field "version"`)
	}
	if !seenAssets {
		return nil, errors.New(`missing field "assets"`)
	}
	return entries, checkEntries(entries)
}

func readAssets(decoder *json.Decoder) ([]Entry, error) {
	if err := readDelimiter(decoder, '['); err != nil {
		return nil, fmt.Errorf(`"assets" must be an array: %w`, err)
	}
	entries := []Entry{}
	for decoder.More() {
		if len(entries) == maxAssets {
			return nil, fmt.Errorf("manifest names more than %d assets", maxAssets)
		}
		entry, err := readEntry(decoder, len(entries))
		if err != nil {
			return nil, err
		}
		entries = append(entries, entry)
	}
	return entries, readDelimiter(decoder, ']')
}

func readEntry(decoder *json.Decoder, index int) (Entry, error) {
	if err := readDelimiter(decoder, '{'); err != nil {
		return Entry{}, fmt.Errorf("asset %d: %w", index, err)
	}
	var entry Entry
	var seen [3]bool
	for decoder.More() {
		field, err := decoder.Token()
		if err != nil {
			return Entry{}, fmt.Errorf("asset %d: %w", index, err)
		}
		value, err := decoder.Token()
		if err != nil {
			return Entry{}, fmt.Errorf("asset %d: %w", index, err)
		}
		text, ok := value.(string)
		if !ok {
			return Entry{}, fmt.Errorf("asset %d: field %.64q must be a string", index, field)
		}
		var dest *string
		var slot int
		switch field {
		case "name":
			dest, slot = &entry.Name, 0
		case "kind":
			dest, slot = (*string)(&entry.Kind), 1
		case "path":
			dest, slot = &entry.Path, 2
		default:
			return Entry{}, fmt.Errorf("asset %d: unknown field %.64q", index, field)
		}
		if seen[slot] {
			return Entry{}, fmt.Errorf("asset %d: duplicate field %q", index, field)
		}
		seen[slot], *dest = true, text
	}
	if err := readDelimiter(decoder, '}'); err != nil {
		return Entry{}, fmt.Errorf("asset %d: %w", index, err)
	}
	for i, name := range [...]string{"name", "kind", "path"} {
		if !seen[i] {
			return Entry{}, fmt.Errorf("asset %d: missing field %q", index, name)
		}
	}
	return entry, nil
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

// checkEntries validates names, kinds, and paths, and that no two assets share a file.
func checkEntries(entries []Entry) error {
	names := make(map[string]bool, len(entries))
	files := make(map[string]string, len(entries))
	for _, entry := range entries {
		if !validName(entry.Name) {
			return fmt.Errorf("name %.64q must match [a-z][a-z0-9_]* and have at most %d bytes",
				entry.Name, maxNameBytes)
		}
		if names[entry.Name] {
			return fmt.Errorf("duplicate asset name %q", entry.Name)
		}
		names[entry.Name] = true
		pathExt, _, ok := entry.Kind.exts()
		if !ok {
			return fmt.Errorf("asset %q: unknown kind %.64q", entry.Name, entry.Kind)
		}
		if !project.ValidPath(entry.Path, pathExt) {
			return fmt.Errorf("asset %q: path %.64q must be a portable relative path of at most "+
				"128 bytes ending in %q", entry.Name, entry.Path, pathExt)
		}
		for _, file := range entry.files() {
			if other, dup := files[file]; dup {
				return fmt.Errorf("assets %q and %q name the same file %q", other, entry.Name, file)
			}
			files[file] = entry.Name
		}
	}
	return nil
}

func validName(name string) bool {
	if name == "" || len(name) > maxNameBytes || name[0] < 'a' || name[0] > 'z' {
		return false
	}
	return !strings.ContainsFunc(name, func(r rune) bool {
		return (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '_'
	})
}
