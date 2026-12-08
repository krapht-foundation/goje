package assets

import (
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"io/fs"
	pathpkg "path"
	"slices"
	"strings"

	"github.com/krapht-foundation/goje/project"
)

// projectName is the project manifest, which stands in for a missing assets.json.
const projectName = "goje.json"

// readManifest returns the name and bytes of the manifest and its entries. A root with no
// assets.json but with a goje.json is a project whose assets are the project's own files, so that
// a game with one manifest needs no second one.
func readManifest(root fs.FS) (name string, data []byte, entries []Entry, err error) {
	data, err = readFile(root, ManifestName, maxManifestBytes)
	if errors.Is(err, fs.ErrNotExist) {
		derived, derivedEntries, projectErr := deriveEntries(root)
		switch {
		case projectErr == nil:
			return projectName, derived, derivedEntries, nil
		case !errors.Is(projectErr, fs.ErrNotExist):
			return projectName, nil, nil, fmt.Errorf("%s: %w", projectName, projectErr)
		}
	}
	if errors.Is(err, fs.ErrNotExist) {
		return ManifestName, nil, nil, fmt.Errorf("the directory has neither %s nor %s: %w",
			ManifestName, projectName, err)
	}
	if err != nil {
		return ManifestName, nil, nil, err
	}
	entries, err = decodeManifest(data)
	if err != nil {
		err = fmt.Errorf("%s: %w", ManifestName, err)
	}
	return ManifestName, data, entries, err
}

// deriveEntries names the levels, the ground, and the autotile sheet of the project in root. It
// validates the whole project first, so that the paths read below are known to be valid. The
// project does not expose the ground and autotile paths, so they come from the manifest, which
// project.Load has already checked.
func deriveEntries(root fs.FS) ([]byte, []Entry, error) {
	data, err := readFile(root, projectName, maxManifestBytes)
	if err != nil {
		return nil, nil, err
	}
	loaded, err := project.Load(root)
	if err != nil {
		return nil, nil, err
	}
	var paths struct{ Ground, Autotile string }
	if err = json.Unmarshal(data, &paths); err != nil {
		return nil, nil, fmt.Errorf("read paths: %w", err)
	}
	entries := make([]Entry, 0, len(loaded.Levels)+2)
	used := map[string]bool{"ground": true, "autotile": true}
	for _, l := range loaded.Levels {
		name := "level" // A project with one level keeps this name in every release.
		if len(loaded.Levels) > 1 {
			name = uniqueName(levelName(l.Path), used)
		}
		entries = append(entries, Entry{Name: name, Kind: KindLevel, Path: l.Path})
	}
	entries = append(entries, Entry{Name: "ground", Kind: KindGround, Path: paths.Ground})
	if paths.Autotile != "" {
		entries = append(entries, Entry{Name: "autotile", Kind: KindImage, Path: paths.Autotile})
	}
	return data, entries, nil
}

// levelName turns a level path into an asset name: the file's stem, lowercase, with every
// character that a name does not allow replaced by an underscore, and an l in front of a stem
// that does not start with a letter. A project path component starts with a lowercase letter or a
// digit and has only lowercase letters, digits, "_", and "-", so only "-" and a digit can need it.
func levelName(path string) string {
	stem := strings.TrimSuffix(pathpkg.Base(path), ".json")
	stem = strings.ReplaceAll(stem, "-", "_")
	if stem[0] < 'a' || stem[0] > 'z' {
		stem = "l" + stem
	}
	return stem[:min(len(stem), maxNameBytes-3)] // Room for a "_NN" suffix.
}

// uniqueName returns name, or name_2, name_3, and so on, whichever is not in used yet, and adds
// the result to used.
func uniqueName(name string, used map[string]bool) string {
	unique := name
	for n := 2; used[unique]; n++ {
		unique = fmt.Sprintf("%s_%d", name, n)
	}
	used[unique] = true
	return unique
}

// groundSizeOf returns the ground size of the project in root if an entry has the ground or
// autotile kind, and the zero point otherwise. The project must load: a ground asset is the
// project's ground, and an autotile sheet is made of tiles of its size.
func groundSizeOf(root fs.FS, entries []Entry) (image.Point, error) {
	if !slices.ContainsFunc(entries, func(e Entry) bool {
		return e.Kind == KindGround || e.Kind == KindAutotile
	}) {
		return image.Point{}, nil
	}
	loaded, err := project.Load(root)
	if err != nil {
		return image.Point{}, fmt.Errorf(
			"a ground or autotile asset needs a valid %s: %w",
			projectName,
			err,
		)
	}
	return loaded.GroundSize, nil
}
