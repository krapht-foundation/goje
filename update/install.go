package update

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// The limits of specs/installers-m54.md for an untrusted archive.
const (
	maxEntries   = 4096
	maxEntrySize = 1 << 30
	maxTotalSize = 4 << 30
	// stagePrefix starts the name of the staging directory that Install makes
	// inside the install directory, so that it shares the filesystem.
	stagePrefix = ".goje-install-"
)

// oldPattern matches the names that Install gives to a replaced entry.
var oldPattern = regexp.MustCompile(`\.old(\.\d+)?$`)

// InstallOptions tunes Install for tests. Its zero value installs with the
// limits and the file system calls of specs/installers-m54.md.
type InstallOptions struct {
	// rename replaces os.Rename in the swap; rollback always uses os.Rename.
	rename func(oldPath, newPath string) error
	// entrySize and totalSize replace the entry and total byte limits when set.
	entrySize, totalSize int64
}

// InstallResult reports what an installation left behind.
type InstallResult struct {
	// Leftover lists replaced entries that could not be removed, as happens on
	// Windows while the old executable runs. Cleanup removes them later.
	Leftover []string
}

// Install replaces the entries of dir with those of archive, a .tar.gz or
// .zip that the caller has already verified with Save. It treats the contents
// as untrusted: it rejects unsafe paths, links, special files, duplicates, and
// oversized archives while extracting into a staging directory inside dir.
// It then moves each top-level entry aside as NAME.old and renames the staged
// one into place. Any failure restores dir to its previous state. It never
// starts a process and does not compare versions.
func Install(archive, dir string, opts InstallOptions) (res InstallResult, err error) {
	if opts.rename == nil {
		opts.rename = os.Rename
	}
	if opts.entrySize == 0 {
		opts.entrySize = maxEntrySize
	}
	if opts.totalSize == 0 {
		opts.totalSize = maxTotalSize
	}
	if info, statErr := os.Stat(dir); statErr != nil || !info.IsDir() {
		return res, fmt.Errorf("update: install directory %q is not a directory", dir)
	}
	stage, err := os.MkdirTemp(dir, stagePrefix)
	if err != nil {
		return res, fmt.Errorf("update: %w", err)
	}
	defer func() {
		if rmErr := os.RemoveAll(stage); rmErr != nil {
			if err != nil {
				err = errors.Join(err, rmErr)
			} else {
				res.Leftover = append(res.Leftover, stage)
			}
		}
	}()
	x := &extractor{stage: stage, opts: opts, seen: map[string]bool{}}
	switch lower := strings.ToLower(archive); {
	case strings.HasSuffix(lower, ".tar.gz"):
		err = x.untar(archive)
	case strings.HasSuffix(lower, ".zip"):
		err = x.unzip(archive)
	default:
		err = fmt.Errorf("update: %s is neither a .tar.gz nor a .zip", archive)
	}
	if err == nil && len(x.tops) == 0 {
		err = fmt.Errorf("update: %s has no entries", archive)
	}
	if err != nil {
		return res, err
	}
	slices.Sort(x.tops)
	olds, err := swap(dir, stage, x.tops, opts.rename)
	if err != nil {
		return res, err
	}
	for _, old := range olds {
		if rmErr := os.RemoveAll(old); rmErr != nil {
			res.Leftover = append(res.Leftover, old)
		}
	}
	return res, nil
}

// Cleanup finishes what earlier installs left in dir; a game calls it at
// start. It removes abandoned staging directories. For each NAME.old or
// NAME.old.N it removes the entry when NAME exists. When NAME is missing, the
// process died after moving NAME aside and before placing the new one, so it
// renames the lowest-numbered such entry back to NAME and removes the others.
// Any entry whose name ends in .old or .old.N is treated this way, so dir
// should hold only the game.
func Cleanup(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("update: %w", err)
	}
	asides := map[string][]string{} // NAME to its aside names, unnumbered first
	rank := func(name string) int { // The unnumbered NAME.old ranks first.
		n, convErr := strconv.Atoi(name[strings.LastIndex(name, ".")+1:])
		if convErr != nil {
			return 0
		}
		return n
	}
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, stagePrefix) {
			err = errors.Join(err, os.RemoveAll(filepath.Join(dir, name)))
		} else if loc := oldPattern.FindStringIndex(name); loc != nil {
			asides[name[:loc[0]]] = append(asides[name[:loc[0]]], name)
		}
	}
	for base, names := range asides {
		slices.SortFunc(names, func(a, b string) int { return rank(a) - rank(b) })
		target := filepath.Join(dir, base)
		if _, statErr := os.Lstat(target); errors.Is(statErr, os.ErrNotExist) {
			if renameErr := os.Rename(filepath.Join(dir, names[0]), target); renameErr != nil {
				err = errors.Join(err, renameErr)
				continue // Keep every aside entry when the restore fails.
			}
			names = names[1:]
		} else if statErr != nil {
			err = errors.Join(err, statErr)
			continue
		}
		for _, name := range names {
			err = errors.Join(err, os.RemoveAll(filepath.Join(dir, name)))
		}
	}
	if err != nil {
		return fmt.Errorf("update: cleanup: %w", err)
	}
	return nil
}

// moved records one top-level entry's progress through the swap.
type moved struct {
	top, old string // old is empty when dir had no such entry
	placed   bool
}

// swap moves each existing top-level entry aside and renames the staged one
// into place. On failure it undoes every step and returns the error, so dir
// is as it was; on success it returns the aside names.
func swap(
	dir, stage string,
	tops []string,
	rename func(oldPath, newPath string) error,
) ([]string, error) {
	var done []moved
	fail := func(cause error) ([]string, error) {
		for _, m := range slices.Backward(done) {
			target := filepath.Join(dir, m.top)
			if m.placed {
				cause = errors.Join(cause, os.Rename(target, filepath.Join(stage, m.top)))
			}
			if m.old != "" {
				cause = errors.Join(cause, os.Rename(m.old, target))
			}
		}
		return nil, fmt.Errorf("update: install: %w", cause)
	}
	for _, top := range tops {
		target := filepath.Join(dir, top)
		m := moved{top: top}
		if _, statErr := os.Lstat(target); statErr == nil {
			old, nameErr := freeOldName(target)
			if nameErr != nil {
				return fail(nameErr)
			}
			if renameErr := rename(target, old); renameErr != nil {
				return fail(renameErr)
			}
			m.old = old
		} else if !errors.Is(statErr, os.ErrNotExist) {
			return fail(statErr)
		}
		done = append(done, m)
		if renameErr := rename(filepath.Join(stage, top), target); renameErr != nil {
			return fail(renameErr)
		}
		done[len(done)-1].placed = true
	}
	olds := make([]string, 0, len(done))
	for _, m := range done {
		if m.old != "" {
			olds = append(olds, m.old)
		}
	}
	return olds, nil
}

// freeOldName returns target.old, or target.old.N for the first free N.
func freeOldName(target string) (string, error) {
	for i := 0; ; i++ {
		name := target + ".old"
		if i > 0 {
			name = fmt.Sprintf("%s.old.%d", target, i)
		}
		if _, err := os.Lstat(name); errors.Is(err, os.ErrNotExist) {
			return name, nil
		} else if err != nil {
			return "", fmt.Errorf("update: %w", err)
		}
	}
}

// extractor validates entries and writes them into the staging directory.
type extractor struct {
	stage string
	opts  InstallOptions
	seen  map[string]bool
	tops  []string
	count int
	total int64
}

func (x *extractor) untar(archive string) error {
	f, err := os.Open(archive) // #nosec G304 -- The caller chose the archive.
	if err != nil {
		return fmt.Errorf("update: %w", err)
	}
	defer f.Close() //nolint:errcheck // Read-only file.
	gz, err := gzip.NewReader(f)
	if err != nil {
		return fmt.Errorf("update: %s is not a gzip file: %w", archive, err)
	}
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("update: read %s: %w", archive, err)
		}
		if h.Typeflag != tar.TypeReg && h.Typeflag != tar.TypeDir {
			return fmt.Errorf("update: entry %q is a link, device, or special file", h.Name)
		}
		err = x.add(h.Name, h.Typeflag == tar.TypeDir, h.FileInfo().Mode()&0o111 != 0, h.Size, tr)
		if err != nil {
			return err
		}
	}
}

func (x *extractor) unzip(archive string) error {
	r, err := zip.OpenReader(archive)
	if err != nil {
		return fmt.Errorf("update: %s is not a zip file: %w", archive, err)
	}
	defer r.Close() //nolint:errcheck // Read-only file.
	if len(r.File) > maxEntries {
		return fmt.Errorf("update: %s has more than %d entries", archive, maxEntries)
	}
	for _, zf := range r.File {
		mode := zf.Mode()
		if mode.Type() != 0 && !mode.IsDir() {
			return fmt.Errorf("update: entry %q is a link, device, or special file", zf.Name)
		}
		body, err := zf.Open()
		if err != nil {
			return fmt.Errorf("update: read %q: %w", zf.Name, err)
		}
		// A size beyond int64 is far past every limit, so it becomes one that fails.
		size := int64(min(zf.UncompressedSize64, 1<<62)) // #nosec G115 -- Clamped above.
		err = x.add(zf.Name, mode.IsDir(), mode&0o111 != 0, size, body)
		if joined := errors.Join(err, body.Close()); joined != nil {
			return joined
		}
	}
	return nil
}

// add checks one entry and writes it under the staging directory. body yields
// exactly size bytes for a file; a short or long body is an error, since the
// header cannot be trusted.
func (x *extractor) add(raw string, isDir, executable bool, size int64, body io.Reader) error {
	p, err := entryPath(raw)
	if err != nil {
		return err
	}
	x.count++
	if x.count > maxEntries {
		return fmt.Errorf("update: more than %d entries", maxEntries)
	}
	if p == "." {
		if isDir {
			return nil
		}
		return fmt.Errorf("update: entry %q names the install directory", raw)
	}
	if x.seen[p] {
		return fmt.Errorf("update: duplicate entry %q", p)
	}
	x.seen[p] = true
	top, _, _ := strings.Cut(p, "/")
	if !slices.Contains(x.tops, top) {
		x.tops = append(x.tops, top)
	}
	dst := filepath.Join(x.stage, filepath.FromSlash(p))
	if isDir {
		if err = os.MkdirAll(dst, 0o755); err != nil { // #nosec G301 -- Directories are executable.
			return fmt.Errorf("update: %w", err)
		}
		return nil
	}
	if size < 0 || size > x.opts.entrySize {
		return fmt.Errorf("update: entry %q is larger than %d bytes", p, x.opts.entrySize)
	}
	if x.total += size; x.total > x.opts.totalSize {
		return fmt.Errorf("update: entries total more than %d bytes", x.opts.totalSize)
	}
	if err = os.MkdirAll(filepath.Dir(dst), 0o755); err != nil { // #nosec G301 -- As above.
		return fmt.Errorf("update: %w", err)
	}
	mode := os.FileMode(0o644)
	if executable {
		mode = 0o755
	}
	f, err := os.OpenFile(
		dst,
		os.O_WRONLY|os.O_CREATE|os.O_EXCL,
		mode,
	) // #nosec G304 -- Inside the staging directory by entryPath.
	if err != nil {
		return fmt.Errorf("update: %w", err)
	}
	n, err := io.Copy(f, io.LimitReader(body, size+1))
	if err == nil && n != size {
		err = fmt.Errorf("update: entry %q is not %d bytes long", p, size)
	}
	if err == nil {
		err = f.Chmod(mode) // The umask may have narrowed the mode.
	}
	if err = errors.Join(err, f.Close()); err != nil {
		return fmt.Errorf("update: write %q: %w", p, err)
	}
	return nil
}

// entryPath returns the cleaned slash path of an archive entry, or "." for the
// root, and rejects absolute paths, "..", drive and UNC prefixes, and names
// that no platform can store.
func entryPath(raw string) (string, error) {
	if raw == "" || strings.ContainsAny(raw, "\\\x00") || strings.HasPrefix(raw, "/") ||
		len(raw) >= 2 && raw[1] == ':' {
		return "", fmt.Errorf("update: entry path %q is absolute or unsafe", raw)
	}
	for part := range strings.SplitSeq(raw, "/") {
		if part == ".." {
			return "", fmt.Errorf("update: entry path %q contains a .. element", raw)
		}
	}
	return path.Clean(raw), nil
}
