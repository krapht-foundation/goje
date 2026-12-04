package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

type arMember struct {
	name  string
	mtime string
	data  []byte
}

// readAr parses the common ar format strictly: magic, 60-byte headers, even padding.
func readAr(tb testing.TB, data []byte) []arMember {
	tb.Helper()
	if !bytes.HasPrefix(data, []byte("!<arch>\n")) {
		tb.Fatalf("missing ar magic in %q", data[:8])
	}
	data = data[8:]
	var members []arMember
	for len(data) > 0 {
		if len(data) < 60 || string(data[58:60]) != "`\n" {
			tb.Fatalf("bad ar header %q", data[:min(60, len(data))])
		}
		size, err := strconv.Atoi(strings.TrimSpace(string(data[48:58])))
		if err != nil || 60+size > len(data) {
			tb.Fatalf("bad ar size %q", data[48:58])
		}
		if mode := strings.TrimSpace(string(data[40:48])); mode != "100644" {
			tb.Fatalf("ar mode = %q", mode)
		}
		members = append(members, arMember{
			strings.TrimSpace(
				string(data[:16]),
			),
			strings.TrimSpace(string(data[16:28])),
			data[60 : 60+size],
		})
		data = data[60+size:]
		if size%2 == 1 {
			if len(data) == 0 || data[0] != '\n' {
				tb.Fatal("missing ar padding")
			}
			data = data[1:]
		}
	}
	return members
}

type tarFile struct {
	typeflag byte
	mode     int64
	link     string
	data     string
}

func readTarGz(tb testing.TB, data []byte) (names []string, files map[string]tarFile) {
	tb.Helper()
	zr, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		tb.Fatal(err)
	}
	archive := tar.NewReader(zr)
	files = map[string]tarFile{}
	for {
		h, err := archive.Next()
		if errors.Is(err, io.EOF) {
			return names, files
		}
		if err != nil {
			tb.Fatal(err)
		}
		if h.Uid != 0 || h.Gid != 0 || h.Uname != "root" || h.Gname != "root" ||
			!h.ModTime.Equal(defaultDate) {
			tb.Errorf("%s owner/time = %d:%d %s:%s %v", h.Name, h.Uid, h.Gid, h.Uname, h.Gname, h.ModTime)
		}
		body, err := io.ReadAll(archive)
		if err != nil {
			tb.Fatal(err)
		}
		names = append(names, h.Name)
		files[h.Name] = tarFile{h.Typeflag, h.Mode, h.Linkname, string(body)}
	}
}

func fakeLinux(tb testing.TB) string {
	tb.Helper()
	dir := filepath.Join(tb.TempDir(), "desktop", "linux-amd64")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		tb.Fatal(err)
	}
	for file, body := range map[string]string{"game": "ELF", "game.desktop": "[Desktop Entry]\nExec=game\n", "game.png": "PNG"} {
		if err := os.WriteFile(filepath.Join(dir, file), []byte(body), 0o600); err != nil {
			tb.Fatal(err)
		}
	}
	return dir
}

func TestWriteDeb(t *testing.T) {
	t.Parallel()
	dir := fakeLinux(t)
	var built [2][]byte
	for i := range built {
		out := filepath.Join(t.TempDir(), "game.deb")
		if err := writeDeb(out, dir, "linux-amd64", "game", "1.2.3-rc.1", "", defaultDate); err != nil {
			t.Fatal(err)
		}
		var err error
		if built[i], err = os.ReadFile(out); err != nil {
			t.Fatal(err)
		}
	}
	if !bytes.Equal(built[0], built[1]) {
		t.Fatal("two builds of equal inputs differ")
	}
	members := readAr(t, built[0])
	if len(members) != 3 || members[0].name != "debian-binary" ||
		members[1].name != "control.tar.gz" ||
		members[2].name != "data.tar.gz" ||
		string(members[0].data) != "2.0\n" ||
		members[0].mtime != strconv.FormatInt(defaultDate.Unix(), 10) {
		t.Fatalf("ar members = %+v", members)
	}
	_, control := readTarGz(t, members[1].data)
	want := "Package: game\nVersion: 1.2.3~rc.1\nArchitecture: amd64\nMaintainer: " + defaultMaintainer +
		"\nDepends: " + debDepends + "\nSection: games\nPriority: optional\nDescription: game\n"
	if len(control) != 1 || control["./control"].data != want {
		t.Fatalf("control = %+v, want %q", control, want)
	}
	names, data := readTarGz(t, members[2].data)
	var files []string
	for _, name := range names {
		if !strings.HasSuffix(name, "/") {
			files = append(files, name)
		}
	}
	wantFiles := []string{
		"./usr/bin/game", "./usr/lib/game/game", "./usr/share/applications/game.desktop",
		"./usr/share/icons/hicolor/512x512/apps/game.png",
	}
	if strings.Join(files, " ") != strings.Join(wantFiles, " ") {
		t.Fatalf("files = %q, want %q", files, wantFiles)
	}
	if l := data["./usr/bin/game"]; l.typeflag != tar.TypeSymlink || l.link != "../lib/game/game" {
		t.Errorf("symlink = %+v", l)
	}
	if f := data["./usr/lib/game/game"]; f.mode != 0o755 || f.data != "ELF" {
		t.Errorf("executable = %+v", f)
	}
	if f := data["./usr/share/applications/game.desktop"]; f.mode != 0o644 ||
		!strings.Contains(f.data, "Exec=game\n") {
		t.Errorf("desktop entry = %+v", f)
	}
	if f := data["./usr/share/icons/hicolor/512x512/apps/game.png"]; f.mode != 0o644 ||
		f.data != "PNG" {
		t.Errorf("icon = %+v", f)
	}
}

func TestWriteDebOptions(t *testing.T) {
	t.Parallel()
	dir := fakeLinux(t)
	out := filepath.Join(t.TempDir(), "game.deb")
	if err := writeDeb(out, dir, "linux-arm64", "game", "1.0.0", "", defaultDate); err == nil {
		t.Error("linux-arm64 was accepted")
	}
	if err := writeDeb(
		out,
		dir,
		"linux-amd64",
		"game",
		"1.0.0",
		"Ann <ann@example.com>",
		time.Unix(86400, 0).UTC(),
	); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	m := readAr(t, data)
	if m[0].mtime != "86400" {
		t.Errorf("ar mtime = %q, want the source date", m[0].mtime)
	}
	zr, err := gzip.NewReader(bytes.NewReader(m[1].data))
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := io.ReadAll(zr)
	if !bytes.Contains(raw, []byte("Maintainer: Ann <ann@example.com>\n")) {
		t.Error("maintainer missing from control")
	}
}

// The installers stay out of the package's checksums and manifest.
func TestInstallerStaysOutOfChecksums(t *testing.T) {
	t.Parallel()
	out := t.TempDir()
	fakeBuild(t, out)
	if err := pack(out, "game", "1.0.0", "linux-amd64", defaultDate, nil); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(filepath.Join(out, "release", "SHA256SUMS"))
	if err != nil {
		t.Fatal(err)
	}
	g := &game{platform: "linux-amd64"}
	g.out, g.name, g.version = out, "game", "1.0.0"
	if err = g.writeInstaller(t.Context(), defaultDate); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(filepath.Join(out, "release", "game-1.0.0-linux-amd64.deb")); err != nil {
		t.Fatal(err)
	}
	after, err := os.ReadFile(filepath.Join(out, "release", "SHA256SUMS"))
	if err != nil || !bytes.Equal(before, after) || bytes.Contains(after, []byte(".deb")) {
		t.Fatalf("SHA256SUMS changed or lists the installer: %q, %v", after, err)
	}
}
