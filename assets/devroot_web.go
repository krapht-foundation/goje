//go:build goje_dev && js && wasm

package assets

import (
	"io/fs"
	"net/http"
	"net/url"
	"strings"
	"syscall/js"
)

func devRoot() (fs.FS, bool) {
	query, err := url.ParseQuery(
		strings.TrimPrefix(js.Global().Get("location").Get("search").String(), "?"),
	)
	if err != nil || !query.Has("assets") {
		return nil, false
	}
	return newHTTPFS(query.Get("assets"))
}

// prepare sets the browser fetch's mode. The development server already sends
// Cache-Control: no-store, and the transport rejects unsupported js.fetch headers.
func prepare(req *http.Request) {
	req.Header.Set("js.fetch:mode", "same-origin")
}
