package main

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestParseDev(t *testing.T) {
	t.Parallel()
	got, err := parseDev(nil, "linux")
	if err != nil || got != (devOptions{target: "web", addr: "127.0.0.1:8090", pkg: "."}) {
		t.Fatalf("defaults = %+v, %v", got, err)
	}
	got, err = parseDev([]string{
		"-target", "desktop", "-assets", "art", "-addr", "[::1]:9000", "./game",
	}, "darwin")
	want := devOptions{target: "desktop", assets: "art", addr: "[::1]:9000", pkg: "./game"}
	if err != nil || got != want {
		t.Fatalf("flags = %+v, %v; want %+v", got, err, want)
	}
	for _, addr := range []string{"127.0.0.1:0", "127.5.5.5:1", "[::1]:65535"} {
		if _, err = parseDev([]string{"-addr", addr}, "linux"); err != nil {
			t.Errorf("-addr %s: %v", addr, err)
		}
	}
	for name, args := range map[string][]string{
		"any address":       {"-addr", "0.0.0.0:8090"},
		"no host":           {"-addr", ":8090"},
		"name":              {"-addr", "localhost:8090"},
		"other name":        {"-addr", "example.com:80"},
		"network address":   {"-addr", "192.168.1.2:8090"},
		"public address":    {"-addr", "8.8.8.8:80"},
		"unspecified IPv6":  {"-addr", "[::]:80"},
		"no port":           {"-addr", "127.0.0.1"},
		"big port":          {"-addr", "127.0.0.1:65536"},
		"text port":         {"-addr", "127.0.0.1:http"},
		"empty address":     {"-addr", ""},
		"target":            {"-target", "all"},
		"two packages":      {"a", "b"},
		"unknown flag":      {"-tags", "x"},
		"loopback prefixed": {"-addr", "127.0.0.1.example.com:80"},
	} {
		if _, err = parseDev(args, "linux"); !errors.Is(err, errUsage) {
			t.Errorf("%s: err = %v, want a usage error", name, err)
		}
	}
	if _, err = parseDev([]string{"-target", "desktop"}, "freebsd"); err == nil ||
		errors.Is(err, errUsage) {
		t.Errorf("desktop on freebsd: %v", err)
	}
}

func TestDevAssets(t *testing.T) {
	t.Parallel()
	pkg := t.TempDir()
	for _, dir := range []string{"assets", "other"} {
		if err := os.Mkdir(filepath.Join(pkg, dir), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	got, err := devAssets(pkg, "")
	if err != nil || got != filepath.Join(pkg, "assets") {
		t.Errorf("default = %q, %v", got, err)
	}
	if got, err = devAssets(
		pkg,
		filepath.Join(pkg, "other"),
	); err != nil ||
		got != filepath.Join(pkg, "other") {
		t.Errorf("chosen = %q, %v", got, err)
	}
	if _, err = devAssets(pkg, filepath.Join(pkg, "nope")); err == nil {
		t.Error("a missing directory was accepted")
	}
	if err = os.WriteFile(filepath.Join(pkg, "assets.json"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err = devAssets(pkg, ""); err != nil || got != pkg {
		t.Errorf("a package with assets.json = %q, %v; want the package directory", got, err)
	}
	if _, err = devAssets(pkg, filepath.Join(pkg, "assets.json")); err == nil {
		t.Error("a file was accepted as the assets directory")
	}
}

func devSite(t *testing.T) http.Handler {
	t.Helper()
	web, assets := t.TempDir(), t.TempDir()
	for dir, files := range map[string]map[string]string{
		web: {
			"index.html": "<html>", "game.wasm": "\x00asm", "wasm_exec.js": "//", "sw.js": "worker",
			"manifest.webmanifest": "{}", "icon-512.png": "png",
		},
		assets: {"assets.json": "manifest"},
	} {
		for name, data := range files {
			if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	return devHandler(web, assets)
}

func TestDevHandler(t *testing.T) {
	t.Parallel()
	handler := devSite(t)
	do := func(method, target string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(
			rec,
			httptest.NewRequestWithContext(context.Background(), method, target, http.NoBody),
		)
		return rec
	}
	for _, test := range []struct {
		method, target string
		status         int
		body           string
	}{
		{"GET", "/", http.StatusFound, ""},
		{"HEAD", "/", http.StatusFound, ""},
		{"GET", "/?assets=/assets/", http.StatusOK, "<html>"},
		{"GET", "/game.wasm", http.StatusOK, "\x00asm"},
		{"GET", "/wasm_exec.js", http.StatusOK, "//"},
		{"GET", "/assets/assets.json", http.StatusOK, "manifest"},
		{"HEAD", "/assets/assets.json", http.StatusOK, ""},
		{"GET", "/sw.js", http.StatusNotFound, ""},
		{"GET", "/assets/nope.png", http.StatusNotFound, ""},
		{"GET", "/index.html", http.StatusNotFound, ""},
		{"POST", "/game.wasm", http.StatusMethodNotAllowed, ""},
		{"PUT", "/assets/assets.json", http.StatusMethodNotAllowed, ""},
		{"DELETE", "/", http.StatusMethodNotAllowed, ""},
		{"OPTIONS", "/", http.StatusMethodNotAllowed, ""},
	} {
		rec := do(test.method, test.target)
		if rec.Code != test.status {
			t.Errorf("%s %s = %d, want %d", test.method, test.target, rec.Code, test.status)
		}
		// The file server drops the header from its own error pages, which nothing caches.
		got := rec.Header().Get("Cache-Control")
		if got != "no-store" && test.target != "/assets/nope.png" {
			t.Errorf("%s %s Cache-Control = %q", test.method, test.target, got)
		}
		if test.body != "" && !strings.Contains(rec.Body.String(), test.body) {
			t.Errorf("%s %s body = %q, want %q", test.method, test.target, rec.Body, test.body)
		}
	}
	if got := do("GET", "/").Header().Get("Location"); got != "/?assets=/assets/" {
		t.Errorf("the page redirects to %q, want the assets query", got)
	}
	if got := do("GET", "/game.wasm").Header().Get("Content-Type"); got != "application/wasm" {
		t.Errorf("game.wasm is %q", got)
	}
	head := do("HEAD", "/assets/assets.json")
	if head.Header().Get("Content-Length") != "8" || head.Header().Get("Last-Modified") == "" ||
		head.Body.Len() != 0 {
		t.Errorf("HEAD headers = %v, body %q", head.Header(), head.Body)
	}
}

// lines sends each report line, so that a test can wait for the server's address.
type lines chan string

func (l lines) Write(p []byte) (int, error) { l <- string(p); return len(p), nil }

func TestServeLoopbackAndInterrupt(t *testing.T) {
	t.Parallel()
	web, assets := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(assets, "a.txt"), []byte("a"), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	log := make(lines, 1)
	done := make(chan error, 1)
	go func() { done <- serve(ctx, "127.0.0.1:0", web, assets, log) }()
	var note string
	select {
	case note = <-log:
	case err := <-done:
		t.Fatalf("serve returned early: %v", err)
	case <-time.After(10 * time.Second):
		t.Fatal("serve did not start")
	}
	addr := strings.Fields(note)[2]
	if !strings.HasPrefix(addr, "http://127.0.0.1:") {
		t.Fatalf("serving at %q, want a loopback address", addr)
	}
	resp, err := http.Get(addr + "assets/a.txt") //nolint:noctx // A short local request.
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if string(body) != "a" || resp.Header.Get("Cache-Control") != "no-store" {
		t.Errorf("served %q with %v", body, resp.Header)
	}
	cancel()
	select {
	case err = <-done:
		if err != nil {
			t.Errorf("an interrupt ended serve with %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("serve ignored the interrupt")
	}
}
