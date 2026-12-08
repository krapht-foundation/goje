package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	t.Parallel()
	var log bytes.Buffer
	opts, err := parse([]string{"package"}, "linux", &log)
	if err != nil {
		t.Fatal(err)
	}
	want := options{
		command: "package",
		out:     "dist",
		version: "0.0.0",
		pkg:     ".",
		web:     true,
		desktop: true,
	}
	if opts != want {
		t.Fatalf("defaults = %+v, want %+v", opts, want)
	}
	opts, err = parse([]string{
		"build", "-o", "out", "-name", "my-game2", "-version", "1.20.3-rc.1", "-id", "org.example.Game",
		"-tags", "a,b", "-icon", "i.png", "-target", "web", "./game",
	}, "darwin", &log)
	if err != nil {
		t.Fatal(err)
	}
	want = options{
		command: "build", out: "out", name: "my-game2", version: "1.20.3-rc.1", id: "org.example.Game",
		tags: "a,b", icon: "i.png", pkg: "./game", web: true,
	}
	if opts != want {
		t.Fatalf("flags = %+v, want %+v", opts, want)
	}
	if log.Len() != 0 {
		t.Fatalf("unexpected log %q", log.String())
	}
	opts, err = parse([]string{"build"}, "freebsd", &log)
	if err != nil || !opts.web || opts.desktop ||
		!strings.Contains(log.String(), "only for the web") {
		t.Fatalf("all on freebsd = %+v, %v, log %q; want web only with a note", opts, err, log.String())
	}
	opts, err = parse(
		[]string{"package", "-after-build", "p.sh", "-installer", "-maintainer", "a <a@b.c>"},
		"linux",
		&log,
	)
	if err != nil || opts.afterBuild != "p.sh" || !opts.installer || opts.maintainer != "a <a@b.c>" {
		t.Fatalf("installer flags = %+v, %v", opts, err)
	}
	opts, err = parse([]string{"package", "-target", "desktop", "-sign", "k.key"}, "windows", &log)
	if err != nil || opts.web || !opts.desktop || opts.sign != "k.key" {
		t.Fatalf("signed desktop package on windows = %+v, %v", opts, err)
	}
}

func TestParseRejects(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		args []string
		goos string
		want string
	}{
		{nil, "linux", "first argument"},
		{[]string{"run"}, "linux", "first argument"},
		{[]string{"build", "-x"}, "linux", "not defined"},
		{[]string{"build", "a", "b"}, "linux", "at most one package"},
		{[]string{"build", "-o", ""}, "linux", "-o must not be empty"},
		{[]string{"build", "-name", "Game"}, "linux", "-name"},
		{[]string{"build", "-name", "9lives"}, "linux", "-name"},
		{[]string{"build", "-name", strings.Repeat("a", 33)}, "linux", "-name"},
		{[]string{"build", "-version", "1.2"}, "linux", "-version"},
		{[]string{"build", "-version", "v1.2.3"}, "linux", "-version"},
		{[]string{"build", "-version", "01.2.3"}, "linux", "-version"},
		{[]string{"build", "-version", "1.2.3+build"}, "linux", "-version"},
		{[]string{"build", "-id", "game"}, "linux", "-id"},
		{[]string{"build", "-id", "com.example/game"}, "linux", "-id"},
		{[]string{"build", "-tags", "a b"}, "linux", "-tags"},
		{[]string{"build", "-target", "android"}, "linux", "-target"},
		{[]string{"build", "-sign", "k.key"}, "linux", "-sign applies only to package"},
		{[]string{"build", "-installer"}, "linux", "-installer applies only to package"},
		{[]string{"package", "-maintainer", "a <a@b.c>"}, "linux", "-maintainer needs -installer"},
		{[]string{"package", "-installer", "-maintainer", "a\nb"}, "linux", "one line"},
		{[]string{"package", "-installer", "-target", "web"}, "linux", "need a desktop build"},
		{[]string{"build", "-after-build", "p", "-target", "web"}, "linux", "need a desktop build"},
		{[]string{"package", "-installer"}, "freebsd", "need a desktop build"},
	} {
		_, err := parse(test.args, test.goos, &bytes.Buffer{})
		if !errors.Is(err, errUsage) || !strings.Contains(err.Error(), test.want) {
			t.Errorf("parse(%q) error = %v, want usage error mentioning %q", test.args, err, test.want)
		}
	}
	for _, goos := range []string{"freebsd", "js"} {
		_, err := parse([]string{"package", "-target", "desktop"}, goos, &bytes.Buffer{})
		if err == nil || !strings.Contains(err.Error(), "supports only darwin, linux, and windows") ||
			!strings.Contains(err.Error(), goos) {
			t.Errorf("desktop on %s error = %v, want unsupported host", goos, err)
		}
	}
}

func TestResolveRejects(t *testing.T) {
	opts := options{command: "build", out: t.TempDir(), version: "0.0.0", web: true}
	opts.pkg = "github.com/krapht-foundation/goje/project"
	if _, err := resolve(t.Context(), opts); err == nil ||
		!strings.Contains(err.Error(), "not a main package") {
		t.Fatalf("library package error = %v", err)
	}
	opts.pkg = "github.com/krapht-foundation/goje/cmd/..."
	if _, err := resolve(t.Context(), opts); err == nil ||
		!strings.Contains(err.Error(), "exactly one package") {
		t.Fatalf("pattern error = %v", err)
	}
	opts.pkg = "../playground"
	opts.icon = "shell/index.html"
	if _, err := resolve(t.Context(), opts); err == nil || !strings.Contains(err.Error(), "PNG") {
		t.Fatalf("icon error = %v", err)
	}
	opts.icon, opts.desktop = "", true
	cross := "windows"
	if runtime.GOOS == cross {
		cross = "linux"
	}
	t.Setenv("GOOS", cross)
	if _, err := resolve(t.Context(), opts); err == nil ||
		!strings.Contains(err.Error(), "only for the host system") {
		t.Fatalf("cross desktop error = %v", err)
	}
}

func TestPrintArtifactsListsExactlyWhatWasWritten(t *testing.T) {
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name     string
		opts     options
		platform string
		release  bool
		sign     bool
		want     string
	}{
		{
			name: "build for the web only", opts: options{out: "dist", web: true},
			want: "web: dist/web\n",
		},
		{
			name: "build for linux without the web", opts: options{out: "dist", desktop: true},
			platform: "linux-amd64", want: "desktop: dist/desktop/linux-amd64\n",
		},
		{
			name: "build for macOS", opts: options{out: "dist", name: "game", web: true, desktop: true},
			platform: "darwin-arm64", want: "web: dist/web\ndesktop: dist/desktop/darwin-arm64/game.app\n",
		},
		{
			name: "build for windows", opts: options{out: "dist", name: "game", desktop: true},
			platform: "windows-amd64", want: "desktop: dist/desktop/windows-amd64/game.exe\n",
		},
		{
			name: "package for the web only", opts: options{out: "dist", name: "game", web: true},
			release: true,
			want:    "web: dist/web\nchecksums: dist/release/SHA256SUMS\nrelease: dist/release/game-1.0.0-web.zip\n",
		},
		{
			name: "signed package for linux", opts: options{out: "dist", name: "game", web: true, desktop: true},
			platform: "linux-amd64", release: true, sign: true,
			want: "web: dist/web\ndesktop: dist/desktop/linux-amd64\n" +
				"checksums: dist/release/SHA256SUMS\nsignature: dist/release/SHA256SUMS.sig\n" +
				"release: dist/release/game-1.0.0-linux-amd64.tar.gz\nrelease: dist/release/game-1.0.0-web.zip\n" +
				"update manifest: dist/release/update.json\n",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Chdir(t.TempDir())
			fakeBuild(t, "dist")
			if test.release {
				var private ed25519.PrivateKey
				if test.sign {
					private = key
				}
				if err := pack("dist", "game", "1.0.0", test.platform, defaultDate, private); err != nil {
					t.Fatal(err)
				}
			}
			var out bytes.Buffer
			g := &game{options: test.opts, platform: test.platform}
			if err := printArtifacts(&out, g, test.release); err != nil {
				t.Fatal(err)
			}
			// The tool prints paths as the system writes them, so the expected text follows its
			// separator.
			want := strings.ReplaceAll(test.want, "/", string(filepath.Separator))
			if out.String() != want {
				t.Errorf("artifacts =\n%s\nwant\n%s", out.String(), want)
			}
		})
	}
}

func TestPrintArtifactsListsAnInstallerAndKeepsOutsidePathsWhole(t *testing.T) {
	t.Chdir(t.TempDir())
	out := t.TempDir()
	fakeBuild(t, out)
	if err := pack(out, "game", "1.0.0", "linux-amd64", defaultDate, nil); err != nil {
		t.Fatal(err)
	}
	deb := filepath.Join(out, "release", "game-1.0.0-linux-amd64.deb")
	if err := os.WriteFile(deb, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	var got bytes.Buffer
	g := new(game)
	g.options = options{out: out, name: "game", web: true}
	if err := printArtifacts(&got, g, true); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"web: " + filepath.Join(out, "web") + "\n", "release: " + deb + "\n",
		"checksums: " + filepath.Join(out, "release", "SHA256SUMS") + "\n",
	} {
		if !strings.Contains(got.String(), want) {
			t.Errorf("artifacts lack %q:\n%s", want, got.String())
		}
	}
}
