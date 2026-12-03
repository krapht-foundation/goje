//go:build goje_dev && !(js && wasm)

package assets

import (
	"errors"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"
	"time"
)

func TestDevRootEnvironment(t *testing.T) {
	t.Setenv("GOJE_ASSETS", "")
	if fsys, ok := DevRoot(); ok || fsys != nil {
		t.Fatalf("an unset variable returned %v, %v", fsys, ok)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("hi"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GOJE_ASSETS", dir)
	fsys, ok := DevRoot()
	if !ok {
		t.Fatal("DevRoot ignored GOJE_ASSETS")
	}
	if data, err := fs.ReadFile(fsys, "a.txt"); err != nil || string(data) != "hi" {
		t.Errorf("read = %q, %v", data, err)
	}
}

func TestHTTPFS(t *testing.T) {
	t.Parallel()
	mod := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	var methods []string
	files := fstest.MapFS{
		"a.txt":   {Data: []byte("hello"), ModTime: mod},
		"d/b.txt": {Data: []byte("b")},
	}
	handler := http.StripPrefix("/assets/", http.FileServerFS(files))
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		methods = append(methods, r.Method+" "+r.URL.Path)
		if r.URL.Path == "/assets/fail.txt" {
			http.Error(w, "boom", http.StatusInternalServerError)
			return
		}
		handler.ServeHTTP(w, r)
	}))
	defer server.Close()
	// The client sends the path to the test server in place of the page's origin.
	client := server.Client()
	client.Transport = rewrite{server.Listener.Addr().String(), client.Transport}
	fsys, ok := newHTTPFSClient(client, "/assets")
	if !ok {
		t.Fatal("a valid path was refused")
	}
	data, err := fs.ReadFile(fsys, "d/b.txt")
	if err != nil || string(data) != "b" {
		t.Fatalf("ReadFile = %q, %v", data, err)
	}
	info, err := fs.Stat(fsys, "a.txt")
	if err != nil || info.Size() != 5 || !info.ModTime().Equal(mod) || info.IsDir() {
		t.Fatalf("Stat = %v, %v", info, err)
	}
	if got := methods[len(methods)-1]; got != "HEAD /assets/a.txt" {
		t.Errorf("Stat sent %q, want a HEAD", got)
	}
	if _, err := fsys.Open("nope.txt"); !errorsIsNotExist(err) {
		t.Errorf("a missing file: %v", err)
	}
	if _, err := fs.Stat(fsys, "nope.txt"); !errorsIsNotExist(err) {
		t.Errorf("a missing file's Stat: %v", err)
	}
	if _, err := fsys.Open("fail.txt"); err == nil || errorsIsNotExist(err) {
		t.Errorf("a server error: %v", err)
	}
	for _, name := range []string{"../a.txt", "/a.txt", ".", "", "a/../a.txt"} {
		if _, err := fsys.Open(name); err == nil {
			t.Errorf("Open(%q) succeeded", name)
		}
	}
}

func errorsIsNotExist(err error) bool { return errors.Is(err, fs.ErrNotExist) }

// rewrite sends every request to one host.
type rewrite struct {
	host string
	next http.RoundTripper
}

func (r rewrite) RoundTrip(req *http.Request) (*http.Response, error) {
	req = req.Clone(req.Context())
	req.URL.Scheme, req.URL.Host = "http", r.host
	return r.next.RoundTrip(req)
}
