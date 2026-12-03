//go:build goje_dev

package assets

import "testing"

func TestValidDevPath(t *testing.T) {
	t.Parallel()
	for path, want := range map[string]bool{
		"/":              true,
		"/assets/":       true,
		"/a/b-c_d.e/":    true,
		"/assets":        true,
		"":               false,
		"assets/":        false,
		"//host/":        false,
		"//":             false,
		"/a/../b":        false,
		"/..":            false,
		"/a/..":          false,
		"/a..b/":         true,
		"/a b/":          false,
		"/a?b/":          false,
		"/a%2e%2e/":      false,
		"/a\\b/":         false,
		"http://x/a/":    false,
		"/é/":            false,
		"/a\n/":          false,
		"/assets/?x=y#z": false,
	} {
		if got := validDevPath(path); got != want {
			t.Errorf("validDevPath(%q) = %v, want %v", path, got, want)
		}
	}
	if fsys, ok := newHTTPFS("//evil.example/"); ok || fsys != nil {
		t.Error("newHTTPFS accepted a cross-origin path")
	}
}
