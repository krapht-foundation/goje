package assets

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
)

// lockFile is the JSON form of assets.lock.json. Its field order is the file's order.
type lockFile struct {
	Version  int         `json:"version"`
	Atlas    lockAtlas   `json:"atlas"`
	Manifest lockFileSum `json:"manifest"`
	Assets   []lockAsset `json:"assets"`
}

type lockAtlas struct {
	Width  int `json:"width"`
	Height int `json:"height"`
}

type lockAsset struct {
	Name  string        `json:"name"`
	Kind  Kind          `json:"kind"`
	At    *lockPoint    `json:"at,omitempty"`
	Files []lockFileSum `json:"files"`
}

type lockPoint struct {
	X int `json:"x"`
	Y int `json:"y"`
}

type lockFileSum struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
}

func (b *Bundle) lockFile() lockFile {
	size := b.atlas.Bounds().Size()
	lock := lockFile{
		Version:  1,
		Atlas:    lockAtlas{Width: size.X, Height: size.Y},
		Manifest: lockFileSum{Path: b.manifest.path, SHA256: hex.EncodeToString(b.manifest.sum[:])},
		Assets:   make([]lockAsset, len(b.assets)),
	}
	for i, a := range b.assets {
		entry := lockAsset{Name: a.Name, Kind: a.Kind, Files: make([]lockFileSum, len(a.files))}
		if !a.rect.Empty() {
			entry.At = &lockPoint{X: a.at.X, Y: a.at.Y}
		}
		for j, f := range a.files {
			entry.Files[j] = lockFileSum{Path: f.path, SHA256: hex.EncodeToString(f.sum[:])}
		}
		lock.Assets[i] = entry
	}
	return lock
}

// Lock returns the bytes of the bundle's assets.lock.json: indented JSON that ends in a newline,
// the same for the same set.
func (b *Bundle) Lock() ([]byte, error) {
	data, err := json.MarshalIndent(b.lockFile(), "", "  ")
	if err != nil {
		return nil, fmt.Errorf("encode lock: %w", err)
	}
	return append(data, '\n'), nil
}

// checkLock compares the bundle with root's lock, if there is one.
func (b *Bundle) checkLock(root fs.FS) error {
	data, err := readFile(root, LockName, maxManifestBytes<<4)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	return b.VerifyLock(data)
}

// VerifyLock returns nil if lock, the bytes of an assets.lock.json, describes the bundle, and
// otherwise the first difference by name: the manifest, the atlas, and then each asset and file
// in manifest order.
func (b *Bundle) VerifyLock(lock []byte) error {
	var got lockFile
	decoder := json.NewDecoder(bytes.NewReader(lock))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&got); err != nil {
		return fmt.Errorf("%s: %w", LockName, err)
	}
	if _, err := decoder.Token(); err == nil {
		return fmt.Errorf("%s: unexpected data after the lock", LockName)
	}
	want := b.lockFile()
	return diffLock(&want, &got)
}

func diffLock(want, got *lockFile) error {
	stale := func(format string, args ...any) error {
		return fmt.Errorf("%s is stale: %s; run goje assets", LockName, fmt.Sprintf(format, args...))
	}
	switch {
	case got.Version != want.Version:
		return stale("version is %d, want %d", got.Version, want.Version)
	case got.Manifest != want.Manifest:
		return stale("%s changed", want.Manifest.Path)
	}
	for i, a := range want.Assets {
		if i >= len(got.Assets) {
			return stale("asset %q is not in the lock", a.Name)
		}
		g := got.Assets[i]
		switch {
		case g.Name != a.Name:
			return stale("asset %d is %q, the lock has %q", i, a.Name, g.Name)
		case g.Kind != a.Kind:
			return stale("asset %q has kind %q, the lock has %q", a.Name, a.Kind, g.Kind)
		case len(g.Files) != len(a.Files):
			return stale("asset %q has %d files, the lock has %d", a.Name, len(a.Files), len(g.Files))
		}
		for j, f := range a.Files {
			if g.Files[j] != f {
				return stale("file %s of asset %q changed", f.Path, a.Name)
			}
		}
		if (a.At == nil) != (g.At == nil) || a.At != nil && *a.At != *g.At {
			return stale("asset %q moved in the atlas", a.Name)
		}
	}
	if len(got.Assets) > len(want.Assets) {
		return stale(
			"the lock lists asset %q, which the manifest lacks",
			got.Assets[len(want.Assets)].Name,
		)
	}
	if got.Atlas != want.Atlas {
		return stale("the atlas is %d × %d, the lock has %d × %d",
			want.Atlas.Width, want.Atlas.Height, got.Atlas.Width, got.Atlas.Height)
	}
	return nil
}
