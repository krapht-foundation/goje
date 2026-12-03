//go:build !goje_dev

package assets

import "testing"

func TestDevRootReleaseIgnoresEnvironment(t *testing.T) {
	t.Setenv("GOJE_ASSETS", t.TempDir())
	if fsys, ok := DevRoot(); ok || fsys != nil {
		t.Fatalf("a release build returned %v, %v", fsys, ok)
	}
}
