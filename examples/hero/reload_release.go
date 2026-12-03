//go:build !goje_dev

package main

import (
	"io/fs"

	"github.com/krapht-foundation/goje/assets"
	"github.com/krapht-foundation/goje/engine"
)

// reloader is empty in a release build, which links no watcher.
type reloader struct{}

// openBundle loads the embedded assets, which must match their lock.
func openBundle(root fs.FS) (*assets.Bundle, reloader, error) {
	b, err := assets.Load(root)
	return b, reloader{}, err
}

// poll does nothing in a release build.
func (*gameScreen) poll(engine.Tick) {}
