//go:build goje_dev

package assets

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strings"
	"time"
)

// devPath is the form of the page's assets parameter.
var devPath = regexp.MustCompile(`^/[A-Za-z0-9._/-]*$`)

// validDevPath accepts an absolute path on the page's own origin: no "//" prefix, which would name
// another host, and no ".." segment.
func validDevPath(p string) bool {
	if !devPath.MatchString(p) || strings.HasPrefix(p, "//") {
		return false
	}
	for segment := range strings.SplitSeq(p, "/") {
		if segment == ".." {
			return false
		}
	}
	return true
}

// httpFS is a read-only file system over HTTP. Open is a GET and Stat is a HEAD that uses
// Content-Length and Last-Modified.
type httpFS struct {
	client *http.Client
	base   string // Ends in "/".
}

func newHTTPFS(p string) (fs.FS, bool) {
	return newHTTPFSClient(http.DefaultClient, p)
}

func newHTTPFSClient(client *http.Client, p string) (fs.FS, bool) {
	if !validDevPath(p) {
		return nil, false
	}
	if !strings.HasSuffix(p, "/") {
		p += "/"
	}
	return &httpFS{client: client, base: p}, true
}

// request sends one request for name. A missing file is [fs.ErrNotExist].
func (h *httpFS) request(method, op, name string) (*http.Response, error) {
	if !fs.ValidPath(name) || name == "." {
		return nil, &fs.PathError{Op: op, Path: name, Err: fs.ErrInvalid}
	}
	// The path is relative to the page's origin, which a browser's fetch resolves.
	req, err := http.NewRequestWithContext(
		context.Background(),
		method,
		(&url.URL{Path: h.base + name}).String(),
		http.NoBody,
	)
	if err != nil {
		return nil, &fs.PathError{Op: op, Path: name, Err: err}
	}
	prepare(req)
	resp, err := h.client.Do(req)
	if err != nil {
		return nil, &fs.PathError{Op: op, Path: name, Err: err}
	}
	switch resp.StatusCode {
	case http.StatusOK:
		return resp, nil
	case http.StatusNotFound:
		err = fs.ErrNotExist
	default:
		err = fmt.Errorf("HTTP %s", resp.Status)
	}
	err = errors.Join(err, resp.Body.Close())
	return nil, &fs.PathError{Op: op, Path: name, Err: err}
}

// Open implements [fs.FS] with a GET.
func (h *httpFS) Open(name string) (fs.File, error) {
	resp, err := h.request(http.MethodGet, "open", name) //nolint:bodyclose // The file closes it.
	if err != nil {
		return nil, err
	}
	return &httpFile{ReadCloser: resp.Body, info: infoOf(name, resp)}, nil
}

// Stat implements [fs.StatFS] with a HEAD.
func (h *httpFS) Stat(name string) (fs.FileInfo, error) {
	resp, err := h.request(http.MethodHead, "stat", name)
	if err != nil {
		return nil, err
	}
	if err = resp.Body.Close(); err != nil {
		return nil, &fs.PathError{Op: "stat", Path: name, Err: err}
	}
	return infoOf(name, resp), nil
}

type httpFile struct {
	io.ReadCloser
	info httpInfo
}

func (f *httpFile) Stat() (fs.FileInfo, error) { return f.info, nil }

type httpInfo struct {
	name string
	size int64
	mod  time.Time
}

func infoOf(name string, resp *http.Response) httpInfo {
	mod, err := http.ParseTime(resp.Header.Get("Last-Modified"))
	if err != nil {
		mod = time.Time{} // A server without Last-Modified reports a file that never changes.
	}
	return httpInfo{name: path.Base(name), size: resp.ContentLength, mod: mod}
}

func (i httpInfo) Name() string       { return i.name }
func (i httpInfo) Size() int64        { return i.size }
func (i httpInfo) Mode() fs.FileMode  { return 0o444 }
func (i httpInfo) ModTime() time.Time { return i.mod }
func (i httpInfo) IsDir() bool        { return false }
func (i httpInfo) Sys() any           { return nil }
