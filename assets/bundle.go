// Package assets loads a game's assets from an assets.json manifest, or from the goje.json of a
// project that has none: it validates every file with
// the decoder that the game would use, packs the images into one atlas, and returns them in a
// read-only [Bundle]. A deterministic lock, assets.lock.json, records the validated set, and a
// [Watcher] reloads a changed set in a development build. The format and the rules are in
// specs/assets-m47.md.
package assets

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"hash/fnv"
	"image"
	"image/png"
	"io"
	"io/fs"
	"slices"
	"strings"

	"github.com/krapht-foundation/goje/audio"
	"github.com/krapht-foundation/goje/internal/atlas"
	"github.com/krapht-foundation/goje/level"
	"github.com/krapht-foundation/goje/locale"
	"github.com/krapht-foundation/goje/sprite"
	"github.com/krapht-foundation/goje/tile"
)

// file is one validated file of an asset.
type file struct {
	path string
	data []byte
	sum  [sha256.Size]byte
}

// asset is one decoded asset. Only the field of its kind is set.
type asset struct {
	Entry
	files    []file
	at       image.Point
	rect     image.Rectangle
	sheet    *sprite.Sheet
	board    level.Board
	strings  *locale.Table
	sound    audio.Clip
	score    audio.Score
	autotile tile.SquareSet
}

// Bundle is a validated, decoded asset set. It is read-only and safe for concurrent reads.
type Bundle struct {
	atlas    *image.NRGBA
	assets   []*asset
	byName   map[string]*asset
	manifest file
	version  uint64
}

// Load reads and validates every asset of the manifest in root, in manifest order, and returns no
// partial bundle on failure. If root holds a lock, Load also fails with the first difference
// between the set and the lock.
func Load(root fs.FS) (*Bundle, error) {
	bundle, _, err := load(root, true)
	return bundle, err
}

// load is Load with the lock check optional. It also returns the paths that it read or tried to
// read, the manifest's first, so that a watcher knows which files to watch after a failure.
func load(root fs.FS, checkLock bool) (*Bundle, []string, error) {
	budget := int64(maxTotalBytes)
	name, manifest, entries, err := readManifest(root)
	if err != nil {
		return nil, []string{name}, err
	}
	paths := []string{name}
	b := &Bundle{
		assets: make([]*asset, 0, len(entries)),
		byName: make(map[string]*asset, len(entries)),
		manifest: file{
			path: name, data: manifest, sum: sha256.Sum256(manifest),
		},
	}
	for _, entry := range entries {
		paths = append(paths, entry.files()...)
	}
	groundSize, err := groundSizeOf(root, entries)
	if err != nil {
		return nil, paths, err
	}
	var images []image.Image
	for _, entry := range entries {
		a := &asset{Entry: entry}
		for _, name := range entry.files() {
			data, err := readFile(root, name, budget)
			if err != nil {
				return nil, paths, fmt.Errorf("asset %q: %w", entry.Name, err)
			}
			budget -= int64(len(data))
			a.files = append(a.files, file{path: name, data: data, sum: sha256.Sum256(data)})
		}
		pixels, err := a.decode(groundSize)
		if err != nil {
			return nil, paths, fmt.Errorf("asset %q (%s): %w", entry.Name, a.files[0].path, err)
		}
		if pixels != nil {
			images = append(images, pixels)
			a.rect.Max = pixels.Bounds().Size()
		}
		b.assets = append(b.assets, a)
		b.byName[entry.Name] = a
	}
	packed, at := atlas.Pack(images...)
	b.atlas = packed
	for _, a := range b.assets {
		if !a.rect.Empty() {
			a.at, at = at[0], at[1:]
			a.rect = a.rect.Add(a.at)
		}
	}
	b.version = b.hash()
	if checkLock {
		if err := b.checkLock(root); err != nil {
			return nil, paths, err
		}
	}
	return b, paths, nil
}

// readFile reads a whole file of at most limit bytes. A larger file is an error, so that no read
// is unbounded.
func readFile(root fs.FS, name string, limit int64) ([]byte, error) {
	f, err := root.Open(name)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", name, err)
	}
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	err = errors.Join(err, f.Close())
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", name, err)
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("%s exceeds the limit of %d bytes", name, limit)
	}
	return data, nil
}

// decode validates the asset's files and keeps the decoded form. It returns the asset's image
// for packing, or nil for a kind without one.
func (a *asset) decode(groundSize image.Point) (image.Image, error) {
	r := bytes.NewReader(a.files[0].data)
	var err error
	switch a.Kind {
	case KindImage:
		return decodeImage(a.files[0].data)
	case KindTile:
		return tile.Decode(r)
	case KindGround:
		return tile.DecodeSized(r, groundSize.X, groundSize.Y)
	case KindAutotile:
		if a.autotile, err = tile.DecodeSquareSet(r, groundSize.X, groundSize.Y); err != nil {
			return nil, err
		}
		return a.autotile.Image(), nil
	case KindSheet:
		if a.sheet, err = sprite.Decode(r, bytes.NewReader(a.files[1].data)); err != nil {
			return nil, err
		}
		return a.sheet.Image(), nil
	case KindLevel:
		a.board, err = level.Decode(r)
	case KindStrings:
		a.strings, err = locale.Decode(r)
		if err == nil {
			err = completeLocales(a.strings)
		}
	case KindSound:
		a.sound, err = audio.DecodeWAV(r)
	case KindScore:
		a.score, err = audio.DecodeScore(a.files[0].data)
	}
	return nil, err
}

// decodeImage decodes a PNG after checking its size, so that a large header allocates nothing.
func decodeImage(data []byte) (image.Image, error) {
	config, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("read PNG header: %w", err)
	}
	if config.Width > maxImageSide || config.Height > maxImageSide {
		return nil, fmt.Errorf("image is %d × %d pixels, over %d × %[3]d",
			config.Width, config.Height, maxImageSide)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("decode PNG: %w", err)
	}
	return img, nil
}

// completeLocales requires every locale to have every key of the default locale.
func completeLocales(table *locale.Table) error {
	for _, tag := range table.Locales() {
		if missing := table.Missing(tag); len(missing) > 0 {
			return fmt.Errorf("locale %q lacks %q", tag, missing[0])
		}
	}
	return nil
}

// hash is the 64-bit FNV-1a of the file digests in manifest order, then the manifest bytes.
func (b *Bundle) hash() uint64 {
	h := fnv.New64a()
	for _, a := range b.assets {
		for _, f := range a.files {
			_, _ = h.Write(f.sum[:]) // A hash never fails to write.
		}
	}
	_, _ = h.Write(b.manifest.data)
	return h.Sum64()
}

// Version is the 64-bit FNV-1a hash of the file digests and the manifest bytes. It changes when
// anything in the set changes and is equal for equal sets.
func (b *Bundle) Version() uint64 { return b.version }

// Image returns the atlas of the packed images. It must not be modified.
func (b *Bundle) Image() *image.NRGBA { return b.atlas }

// Entries returns the manifest's assets in order.
func (b *Bundle) Entries() []Entry {
	entries := make([]Entry, len(b.assets))
	for i, a := range b.assets {
		entries[i] = a.Entry
	}
	return entries
}

// lookup returns the asset of the name, if it has one of the kinds.
func (b *Bundle) lookup(name string, kinds ...Kind) (*asset, bool) {
	a, ok := b.byName[name]
	if !ok || !slices.Contains(kinds, a.Kind) {
		return nil, false
	}
	return a, true
}

// At returns the offset of an image, tile, ground, autotile, or sheet asset in the atlas.
func (b *Bundle) At(name string) (image.Point, bool) {
	a, ok := b.lookup(name, KindImage, KindTile, KindGround, KindAutotile, KindSheet)
	if !ok {
		return image.Point{}, false
	}
	return a.at, true
}

// Rect returns the rectangle of an image, tile, ground, autotile, or sheet asset in the atlas.
func (b *Bundle) Rect(name string) (image.Rectangle, bool) {
	a, ok := b.lookup(name, KindImage, KindTile, KindGround, KindAutotile, KindSheet)
	if !ok {
		return image.Rectangle{}, false
	}
	return a.rect, true
}

// Sheet returns a sheet asset. Its clips are in the sheet's own coordinates; move them with
// [sprite.Clip.InAtlas] and [Bundle.At].
func (b *Bundle) Sheet(name string) (*sprite.Sheet, bool) {
	a, ok := b.lookup(name, KindSheet)
	if !ok {
		return nil, false
	}
	return a.sheet, true
}

// Autotile returns an autotile asset. Its variant rectangles are in the sheet's own coordinates;
// move them with the offset that [Bundle.At] returns.
func (b *Bundle) Autotile(name string) (tile.SquareSet, bool) {
	a, ok := b.lookup(name, KindAutotile)
	if !ok {
		return tile.SquareSet{}, false
	}
	return a.autotile, true
}

// Level returns a level asset.
func (b *Bundle) Level(name string) (level.Board, bool) {
	a, ok := b.lookup(name, KindLevel)
	if !ok {
		return level.Board{}, false
	}
	return a.board, true
}

// Strings returns a strings asset.
func (b *Bundle) Strings(name string) (*locale.Table, bool) {
	a, ok := b.lookup(name, KindStrings)
	if !ok {
		return nil, false
	}
	return a.strings, true
}

// Sound returns a sound asset.
func (b *Bundle) Sound(name string) (audio.Clip, bool) {
	a, ok := b.lookup(name, KindSound)
	if !ok {
		return audio.Clip{}, false
	}
	return a.sound, true
}

// Score returns a score asset. Render it with [audio.RenderScore].
func (b *Bundle) Score(name string) (audio.Score, bool) {
	a, ok := b.lookup(name, KindScore)
	if !ok {
		return audio.Score{}, false
	}
	return a.score, true
}

// File returns the bytes of one file of an asset, selected by its extension: ".png" or ".json" for
// a sheet, and the kind's own extension for the others. The bytes must not be modified.
func (b *Bundle) File(name, ext string) ([]byte, bool) {
	a, ok := b.byName[name]
	if !ok {
		return nil, false
	}
	for _, f := range a.files {
		if ext != "" && strings.HasSuffix(f.path, ext) {
			return f.data, true
		}
	}
	return nil, false
}
