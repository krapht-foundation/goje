package update

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
)

// entry is one archive member; typ is a tar type flag, with zero meaning a
// regular file.
type entry struct {
	name, body string
	exec       bool
	typ        byte
}

func tarGz(tb testing.TB, entries []entry) []byte {
	tb.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, e := range entries {
		h := &tar.Header{Name: e.name, Mode: 0o644, Typeflag: e.typ, Linkname: "target"}
		switch e.typ {
		case tar.TypeDir:
			h.Mode = 0o755
		case 0, tar.TypeReg:
			h.Typeflag, h.Size, h.Linkname = tar.TypeReg, int64(len(e.body)), ""
			if e.exec {
				h.Mode = 0o755
			}
		}
		if err := tw.WriteHeader(h); err != nil {
			tb.Fatal(err)
		}
		if h.Size > 0 {
			if _, err := tw.Write([]byte(e.body)); err != nil {
				tb.Fatal(err)
			}
		}
	}
	if err := errors.Join(tw.Close(), gz.Close()); err != nil {
		tb.Fatal(err)
	}
	return buf.Bytes()
}

func zipBytes(tb testing.TB, entries []entry) []byte {
	tb.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, e := range entries {
		h := &zip.FileHeader{Name: e.name, Method: zip.Deflate}
		switch e.typ {
		case tar.TypeDir:
			h.SetMode(fs.ModeDir | 0o755)
		case tar.TypeSymlink:
			h.SetMode(fs.ModeSymlink | 0o777)
		case tar.TypeChar:
			h.SetMode(fs.ModeDevice | fs.ModeCharDevice | 0o644)
		default:
			h.SetMode(0o644)
			if e.exec {
				h.SetMode(0o755)
			}
		}
		w, err := zw.CreateHeader(h)
		if err != nil {
			tb.Fatal(err)
		}
		if _, err := w.Write([]byte(e.body)); err != nil {
			tb.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		tb.Fatal(err)
	}
	return buf.Bytes()
}

// formats builds the same entries as each supported archive kind.
var formats = []struct {
	ext   string
	build func(testing.TB, []entry) []byte
}{{"tar.gz", tarGz}, {"zip", zipBytes}}

func writeArchive(t *testing.T, ext string, data []byte) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "game-1.0."+ext)
	if err := os.WriteFile(p, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

// snapshot maps every path under dir to its mode and content.
func snapshot(tb testing.TB, dir string) map[string]string {
	tb.Helper()
	got := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		rel = filepath.ToSlash(rel)
		info, err := d.Info()
		if err != nil {
			return err
		}
		if d.IsDir() {
			got[rel] = "dir " + info.Mode().String()
			return nil
		}
		data, err := os.ReadFile(p)
		got[rel] = info.Mode().String() + " " + string(data)
		return err
	})
	if err != nil {
		tb.Fatal(err)
	}
	return got
}

func installedDir(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, body := range files {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestInstall(t *testing.T) {
	t.Parallel()
	bundle := []entry{
		{name: "Game.app/", typ: tar.TypeDir},
		{name: "Game.app/Contents/Info.plist", body: "plist2"},
		{name: "Game.app/Contents/MacOS/Game", body: "bin2", exec: true},
		{name: "Game.app/Contents/Resources/icon.png", body: "png2"},
	}
	for _, f := range formats {
		for _, tc := range []struct {
			name     string
			entries  []entry
			existing map[string]string
			want     map[string]string
		}{
			{
				name: "app bundle replaces an old bundle", entries: bundle,
				existing: map[string]string{
					"Game.app/Contents/Info.plist": "plist1", "Game.app/Contents/stale": "stale",
					"saves/slot1": "keep",
				},
				want: map[string]string{
					"Game.app/Contents/Info.plist": "plist2", "Game.app/Contents/MacOS/Game": "bin2",
					"Game.app/Contents/Resources/icon.png": "png2", "saves/slot1": "keep",
				},
			},
			{
				name: "flat executable into an empty directory", entries: []entry{{name: "./Game", body: "bin2", exec: true}},
				want: map[string]string{"Game": "bin2"},
			},
			{
				name: "flat executable over a file", entries: []entry{{name: "Game", body: "bin2", exec: true}},
				existing: map[string]string{"Game": "bin1", "Game.old": "mine"},
				want:     map[string]string{"Game": "bin2", "Game.old": "mine"},
			},
		} {
			t.Run(f.ext+"/"+tc.name, func(t *testing.T) {
				t.Parallel()
				dir := installedDir(t, tc.existing)
				res, err := Install(writeArchive(t, f.ext, f.build(t, tc.entries)), dir, InstallOptions{})
				if err != nil || len(res.Leftover) != 0 {
					t.Fatalf("Install = %+v, %v", res, err)
				}
				got := snapshot(t, dir)
				for name, body := range tc.want {
					if !strings.HasSuffix(got[name], " "+body) {
						t.Errorf("%s = %q, want content %q", name, got[name], body)
					}
				}
				for name := range got {
					base := filepath.Base(name)
					if strings.HasPrefix(base, stagePrefix) ||
						(oldPattern.MatchString(base) && tc.want[name] == "") {
						t.Errorf("left behind %s", name)
					}
					if strings.Contains(name, "stale") {
						t.Errorf("kept %s from the replaced entry", name)
					}
				}
				if runtime.GOOS != "windows" {
					for name, want := range map[string]string{
						"Game.app/Contents/MacOS/Game": "-rwxr-xr-x", "Game": "-rwxr-xr-x",
						"Game.app/Contents/Info.plist": "-rw-r--r--", "Game.app": "dir drwxr-xr-x",
					} {
						if g, ok := got[name]; ok && !strings.HasPrefix(g, want) {
							t.Errorf("%s = %q, want mode %s", name, g, want)
						}
					}
				}
			})
		}
	}
}

func TestInstallRejects(t *testing.T) {
	t.Parallel()
	many := make([]entry, maxEntries+1)
	for i := range many {
		many[i] = entry{name: fmt.Sprintf("f%d", i)}
	}
	ok := entry{name: "Game", body: "new"}
	for _, tc := range []struct {
		name    string
		entries []entry
		opts    InstallOptions
		want    string
	}{
		{"absolute", []entry{ok, {name: "/etc/x"}}, InstallOptions{}, "absolute"},
		{"parent", []entry{ok, {name: "../x"}}, InstallOptions{}, ".."},
		{"nested parent", []entry{ok, {name: "a/../../x"}}, InstallOptions{}, ".."},
		{"drive", []entry{ok, {name: "C:/x"}}, InstallOptions{}, "unsafe"},
		{"drive relative", []entry{ok, {name: "C:x"}}, InstallOptions{}, "unsafe"},
		{"unc", []entry{ok, {name: `\\server\share\x`}}, InstallOptions{}, "unsafe"},
		{"backslash parent", []entry{ok, {name: `a\..\..\x`}}, InstallOptions{}, "unsafe"},
		{"symlink", []entry{ok, {name: "link", typ: tar.TypeSymlink}}, InstallOptions{}, "link"},
		{"device", []entry{ok, {name: "dev", typ: tar.TypeChar}}, InstallOptions{}, "special"},
		{"duplicate", []entry{ok, {name: "Game", body: "again"}}, InstallOptions{}, "duplicate"},
		{"duplicate after clean", []entry{ok, {name: "./Game"}}, InstallOptions{}, "duplicate"},
		{"too many entries", many, InstallOptions{}, "entries"},
		{"large entry", []entry{ok, {name: "big", body: strings.Repeat("x", 11)}}, InstallOptions{entrySize: 10}, "larger"},
		{
			"large total",
			[]entry{{name: "a", body: "0123456789"}, {name: "b", body: "0123456789"}},
			InstallOptions{totalSize: 15},
			"total",
		},
		{"file under a file", []entry{ok, {name: "Game/x"}}, InstallOptions{}, "update:"},
		{"empty", nil, InstallOptions{}, "no entries"},
	} {
		for _, f := range formats {
			t.Run(f.ext+"/"+tc.name, func(t *testing.T) {
				t.Parallel()
				dir := installedDir(t, map[string]string{"Game": "old", "keep/x": "keep"})
				before := snapshot(t, dir)
				_, err := Install(writeArchive(t, f.ext, f.build(t, tc.entries)), dir, tc.opts)
				if err == nil || !strings.Contains(err.Error(), tc.want) {
					t.Fatalf("error = %v, want %q", err, tc.want)
				}
				if after := snapshot(t, dir); !mapsEqual(before, after) {
					t.Errorf("a rejected archive changed the directory:\nbefore %v\nafter  %v", before, after)
				}
			})
		}
	}
}

func TestInstallRejectsBadArchive(t *testing.T) {
	t.Parallel()
	garbage := []byte("not an archive")
	for _, tc := range []struct {
		ext  string
		data []byte
	}{
		{"zip", garbage},
		{"tar.gz", garbage},
		{"txt", garbage},
		{"zip", tarGz(t, []entry{{name: "a"}})},
		{"tar.gz", zipBytes(t, []entry{{name: "a"}})},
	} {
		dir := installedDir(t, map[string]string{"Game": "old"})
		before := snapshot(t, dir)
		if _, err := Install(writeArchive(t, tc.ext, tc.data), dir, InstallOptions{}); err == nil {
			t.Errorf("%s with other content installed", tc.ext)
		}
		if !mapsEqual(before, snapshot(t, dir)) {
			t.Errorf("%s changed the directory", tc.ext)
		}
	}
	if _, err := Install(
		"missing.zip",
		filepath.Join(t.TempDir(), "absent"),
		InstallOptions{},
	); err == nil {
		t.Error("installed into a missing directory")
	}
}

// TestInstallRollback fails each rename of the swap in turn and requires the
// directory to come back exactly.
func TestInstallRollback(t *testing.T) {
	t.Parallel()
	entries := []entry{
		{name: "a", body: "new a"}, {name: "b/x", body: "new b"}, {name: "c", body: "new c"},
	}
	existing := map[string]string{"a": "old a", "b/x": "old b", "other": "other"}
	for _, f := range formats {
		archive := writeArchive(t, f.ext, f.build(t, entries))
		calls := 0
		dir := installedDir(t, existing)
		if _, err := Install(archive, dir, InstallOptions{rename: func(o, n string) error {
			calls++
			return os.Rename(o, n)
		}}); err != nil {
			t.Fatal(err)
		}
		if calls != 5 {
			t.Fatalf(
				"a success took %d renames, want 5 (two for each replaced entry, one for a new one)",
				calls,
			)
		}
		for failAt := 1; failAt <= calls; failAt++ {
			t.Run(fmt.Sprintf("%s/rename %d", f.ext, failAt), func(t *testing.T) {
				t.Parallel()
				dir := installedDir(t, existing)
				before := snapshot(t, dir)
				n := 0
				_, err := Install(archive, dir, InstallOptions{rename: func(o, nw string) error {
					n++
					if n == failAt {
						return errors.New("injected")
					}
					return os.Rename(o, nw)
				}})
				if err == nil || !strings.Contains(err.Error(), "injected") {
					t.Fatalf("error = %v", err)
				}
				if after := snapshot(t, dir); !mapsEqual(before, after) {
					t.Errorf("rollback differs:\nbefore %v\nafter  %v", before, after)
				}
			})
		}
	}
}

// TestCleanup covers an abandoned staging directory, leftovers next to a
// present original, and a process that died after moving an entry aside and
// before placing the new one.
func TestCleanup(t *testing.T) {
	t.Parallel()
	dir := installedDir(t, map[string]string{
		"Game": "new", "Game.old": "old", "Game.old.1": "older",
		"Data.old.2": "two", "Data.old.10": "ten", "Data.old.1": "one", "Lost.old": "lost",
		".goje-install-123/Game": "half", "keep.txt": "keep", "olden": "keep",
	})
	if err := Cleanup(dir); err != nil {
		t.Fatal(err)
	}
	got := snapshot(t, dir)
	for name, want := range map[string]string{
		"Game": "new", "Data": "one", "Lost": "lost", "keep.txt": "keep", "olden": "keep",
	} {
		if !strings.HasSuffix(got[name], " "+want) {
			t.Errorf("%s = %q, want content %q", name, got[name], want)
		}
	}
	if len(got) != 6 { // The root and the five entries.
		t.Errorf("after Cleanup %v", got)
	}
	if err := Cleanup(filepath.Join(dir, "missing")); err == nil {
		t.Error("Cleanup of a missing directory succeeded")
	}
}

// TestInstallCrashRestores builds the state of an install that died after the
// old game was moved aside and before the new one was placed, and requires
// Cleanup to restore the old game byte for byte.
func TestInstallCrashRestores(t *testing.T) {
	t.Parallel()
	existing := map[string]string{"Game/bin": "old bin", "Game/data": "old data", "other": "other"}
	dir := installedDir(t, existing)
	before := snapshot(t, dir)
	if err := os.Rename(filepath.Join(dir, "Game"), filepath.Join(dir, "Game.old")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, stagePrefix+"dead"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := Cleanup(dir); err != nil {
		t.Fatal(err)
	}
	if after := snapshot(t, dir); !mapsEqual(before, after) {
		t.Errorf("restore differs:\nbefore %v\nafter  %v", before, after)
	}
}

// TestInstallLeftover makes the old entry impossible to remove, as a running
// executable is on Windows, and requires Install to succeed, report it, and
// Cleanup to remove it later.
func TestInstallLeftover(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs Unix permissions that a non-root user cannot bypass")
	}
	dir := installedDir(t, map[string]string{"Game/sub/file": "old"})
	sub := filepath.Join(dir, "Game", "sub")
	if err := os.Chmod(sub, 0o500); err != nil { // #nosec G302 -- Makes removal fail.
		t.Fatal(err)
	}
	res, err := Install(writeArchive(t, "zip", zipBytes(t, []entry{{name: "Game", body: "new"}})),
		dir, InstallOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(dir, "Game.old"); !slices.Equal(res.Leftover, []string{want}) {
		t.Fatalf("Leftover = %v, want [%s]", res.Leftover, want)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "Game")); string(got) != "new" {
		t.Errorf("Game = %q, want the new file", got)
	}
	if err := os.Chmod(
		filepath.Join(dir, "Game.old", "sub"),
		0o700,
	); err != nil { // #nosec G302 -- Test cleanup.
		t.Fatal(err)
	}
	if err := Cleanup(dir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(dir, "Game.old")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("Cleanup left Game.old: %v", err)
	}
}

// TestInstallKeepsOldNames shows that a suffix that exists is skipped and that
// only the entries Install made are removed.
func TestInstallKeepsOldNames(t *testing.T) {
	t.Parallel()
	dir := installedDir(t, map[string]string{"Game": "old", "Game.old": "theirs"})
	archive := writeArchive(t, "zip", zipBytes(t, []entry{{name: "Game", body: "new"}}))
	var asides []string
	_, err := Install(archive, dir, InstallOptions{rename: func(o, n string) error {
		asides = append(asides, filepath.Base(n))
		return os.Rename(o, n)
	}})
	if err != nil {
		t.Fatal(err)
	}
	if asides[0] != "Game.old.1" {
		t.Errorf("old entry moved to %q, want Game.old.1", asides[0])
	}
	if got := snapshot(t, dir); got["Game.old"] == "" || got["Game.old.1"] != "" {
		t.Errorf("directory = %v", got)
	}
}

// TestInstallRunningExecutable replaces an executable that a child process is
// running, as an update does for the running game.
func TestInstallRunningExecutable(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip(
			"Windows locks a running executable against deletion; Install reports the .old file there",
		)
	}
	if os.Getenv("GOJE_TEST_SLEEP") != "" {
		t.Skip("child process")
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(self) // #nosec G304 -- The test binary.
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	game := filepath.Join(dir, "game")
	if err = os.WriteFile(game, data, 0o700); err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext( // #nosec G204 -- A copy of the test binary.
		t.Context(), game, "-test.run=^TestHelperSleep$")
	cmd.Env = append(os.Environ(), "GOJE_TEST_SLEEP=1")
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	buf := make([]byte, 6)
	if _, err = stdout.Read(buf); err != nil || string(buf) != "ready\n" {
		t.Fatalf("child output %q, %v", buf, err)
	}
	res, err := Install(
		writeArchive(t, "tar.gz", tarGz(t, []entry{{name: "game", body: "v2", exec: true}})),
		dir,
		InstallOptions{},
	)
	if err != nil {
		t.Fatalf("Install over a running executable: %v", err)
	}
	if got, _ := os.ReadFile(game); string(got) != "v2" {
		t.Errorf("game = %q, want the new file", got)
	}
	if err := cmd.Process.Signal(syscall.Signal(0)); err != nil {
		t.Errorf("the old process is not alive: %v", err)
	}
	if len(res.Leftover) != 0 {
		t.Logf("leftover %v", res.Leftover)
	}
}

// TestHelperSleep is the body of the child process of
// TestInstallRunningExecutable.
func TestHelperSleep(t *testing.T) {
	if os.Getenv("GOJE_TEST_SLEEP") == "" {
		t.Skip("helper process")
	}
	fmt.Println("ready")
	time.Sleep(time.Minute)
}

// FuzzInstall requires that no archive makes Install panic or write outside
// the install directory, and that a failure leaves the directory unchanged.
func FuzzInstall(f *testing.F) {
	seeds := []entry{
		{name: "Game", body: "x", exec: true},
		{name: "a/b", body: "y"},
		{name: "../x"},
		{name: "/x"},
		{name: "l", typ: tar.TypeSymlink},
		{name: "d/", typ: tar.TypeDir},
	}
	f.Add(tarGz(f, seeds), false)
	f.Add(zipBytes(f, seeds), true)
	f.Add(tarGz(f, seeds[:2]), false)
	f.Add(zipBytes(f, seeds[:2]), true)
	f.Add([]byte("PK\x05\x06"), true)
	f.Fuzz(func(t *testing.T, data []byte, asZip bool) {
		root := t.TempDir()
		dir := filepath.Join(root, "game")
		if err := os.Mkdir(dir, 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "Game"), []byte("old"), 0o600); err != nil {
			t.Fatal(err)
		}
		name := "a.tar.gz"
		if asZip {
			name = "a.zip"
		}
		if err := os.WriteFile(filepath.Join(root, name), data, 0o600); err != nil {
			t.Fatal(err)
		}
		before := snapshot(t, dir)
		_, err := Install(filepath.Join(root, name), dir, InstallOptions{totalSize: 1 << 20})
		top, readErr := os.ReadDir(root)
		if readErr != nil {
			t.Fatal(readErr)
		}
		if len(top) != 2 {
			t.Errorf("Install wrote outside the install directory: %v", top)
		}
		if err != nil && !mapsEqual(before, snapshot(t, dir)) {
			t.Errorf("a failed Install changed the directory: %v", err)
		}
	})
}

func mapsEqual(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if w, ok := b[k]; !ok || w != v {
			return false
		}
	}
	return true
}
