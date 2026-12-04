package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// debDepends names the libraries every desktop build links, as found by the Debian container
// check of specs/installers-m54.md.
const debDepends = "libc6, libgl1, libx11-6"

// defaultMaintainer fills the required Maintainer field when -maintainer is unset.
const defaultMaintainer = "unknown <unknown@example.invalid>"

// writeDeb writes the Debian package of the Linux desktop output in dir. Entries are sorted,
// owned by root, and carry modTime and fixed modes, so equal inputs give equal bytes.
func writeDeb(output, dir, platform, name, version, maintainer string, modTime time.Time) error {
	if platform != "linux-amd64" {
		return fmt.Errorf("the Debian package is built for linux-amd64, not %s", platform)
	}
	if maintainer == "" {
		maintainer = defaultMaintainer
	}
	control := fmt.Sprintf("Package: %s\nVersion: %s\nArchitecture: amd64\nMaintainer: %s\n"+
		"Depends: %s\nSection: games\nPriority: optional\nDescription: %[1]s\n",
		name, strings.ReplaceAll(version, "-", "~"), maintainer, debDepends)
	lib, share := "usr/lib/"+name, "usr/share/"
	files := []debFile{
		{name: "./", mode: fs.ModeDir | 0o755},
		{name: "./usr/", mode: fs.ModeDir | 0o755},
		{name: "./usr/bin/", mode: fs.ModeDir | 0o755},
		{name: "./usr/bin/" + name, link: "../lib/" + name + "/" + name},
		{name: "./usr/lib/", mode: fs.ModeDir | 0o755},
		{name: "./" + lib + "/", mode: fs.ModeDir | 0o755},
		{name: "./" + lib + "/" + name, path: filepath.Join(dir, name), mode: 0o755},
		{name: "./" + share, mode: fs.ModeDir | 0o755},
		{name: "./" + share + "applications/", mode: fs.ModeDir | 0o755},
		{
			name: "./" + share + "applications/" + name + ".desktop",
			path: filepath.Join(dir, name+".desktop"),
			mode: 0o644,
		},
		{name: "./" + share + "icons/", mode: fs.ModeDir | 0o755},
		{name: "./" + share + "icons/hicolor/", mode: fs.ModeDir | 0o755},
		{name: "./" + share + "icons/hicolor/512x512/", mode: fs.ModeDir | 0o755},
		{name: "./" + share + "icons/hicolor/512x512/apps/", mode: fs.ModeDir | 0o755},
		{
			name: "./" + share + "icons/hicolor/512x512/apps/" + name + ".png",
			path: filepath.Join(dir, name+".png"),
			mode: 0o644,
		},
	}
	var controlTar, dataTar bytes.Buffer
	if err := writeDebTar(
		&controlTar,
		[]debFile{{name: "./control", data: []byte(control), mode: 0o644}},
		modTime,
	); err != nil {
		return err
	}
	if err := writeDebTar(&dataTar, files, modTime); err != nil {
		return err
	}
	var deb bytes.Buffer
	deb.WriteString("!<arch>\n")
	for _, member := range []struct {
		name string
		data []byte
	}{
		{"debian-binary", []byte("2.0\n")}, {"control.tar.gz", controlTar.Bytes()}, {"data.tar.gz", dataTar.Bytes()},
	} {
		writeArMember(&deb, member.name, member.data, modTime)
	}
	err := os.WriteFile(output, deb.Bytes(), 0o644) // #nosec G306 G703 -- Release files are public.
	if err != nil {
		return fmt.Errorf("write %s: %w", output, err)
	}
	return nil
}

// writeArMember writes one member of the common ar format: a 60-byte header of space-padded
// decimal and octal fields, the data, and a newline if the data has an odd length.
func writeArMember(w *bytes.Buffer, name string, data []byte, modTime time.Time) {
	fmt.Fprintf(w, "%-16s%-12d%-6d%-6d%-8s%-10d`\n", name, modTime.Unix(), 0, 0, "100644", len(data))
	w.Write(data)
	if len(data)%2 == 1 {
		w.WriteByte('\n')
	}
}

// debFile is one tar member of a package. A path names the file whose bytes it holds, a link
// makes it a symlink, and a name that ends in a slash is a directory.
type debFile struct {
	name, path, link string
	data             []byte
	mode             fs.FileMode
}

func writeDebTar(out io.Writer, files []debFile, modTime time.Time) error {
	compressed, err := gzip.NewWriterLevel(out, gzip.BestCompression)
	if err != nil {
		return fmt.Errorf("start gzip: %w", err)
	}
	archive := tar.NewWriter(compressed)
	for _, f := range files {
		header := &tar.Header{
			Typeflag: tar.TypeReg, Name: f.name, Mode: int64(f.mode.Perm()), Uname: "root", Gname: "root",
			ModTime: modTime, Format: tar.FormatUSTAR,
		}
		switch {
		case f.mode.IsDir():
			header.Typeflag = tar.TypeDir
		case f.link != "":
			header.Typeflag, header.Linkname, header.Mode = tar.TypeSymlink, f.link, 0o777
		case f.path != "":
			info, statErr := os.Stat(f.path)
			if statErr != nil {
				return fmt.Errorf("stat %s: %w", f.path, statErr)
			}
			header.Size = info.Size()
		default:
			header.Size = int64(len(f.data))
		}
		if writeErr := archive.WriteHeader(header); writeErr != nil {
			return fmt.Errorf("add %s: %w", f.name, writeErr)
		}
		var err error
		switch {
		case f.path != "":
			err = copyFile(archive, f.path)
		case len(f.data) > 0:
			_, err = archive.Write(f.data)
		}
		if err != nil {
			return fmt.Errorf("add %s: %w", f.name, err)
		}
	}
	return errors.Join(archive.Close(), compressed.Close())
}
