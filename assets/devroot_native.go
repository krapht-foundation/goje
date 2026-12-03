//go:build goje_dev && !(js && wasm)

package assets

import (
	"io/fs"
	"net/http"
	"os"
)

func devRoot() (fs.FS, bool) {
	dir := os.Getenv("GOJE_ASSETS")
	if dir == "" {
		return nil, false
	}
	return os.DirFS(dir), true
}

// prepare has nothing to ask of a native HTTP client.
func prepare(*http.Request) {}
