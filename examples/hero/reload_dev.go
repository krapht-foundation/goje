//go:build goje_dev

package main

import (
	"io/fs"
	"log/slog"
	"time"

	"github.com/krapht-foundation/goje/assets"
	"github.com/krapht-foundation/goje/engine"
)

// pollEvery is how often the watcher looks at the files.
const pollEvery = 250 * time.Millisecond

// reloader is the watcher of a development build that reads its assets from a directory or a
// server, and the last failure it logged.
type reloader struct {
	watcher *assets.Watcher
	logged  string
}

// openBundle loads the assets from the development root if the build has one, and watches it.
// Otherwise it loads the embedded assets as a release build does. The watcher's first load skips
// the
// lock, which an edit makes stale on purpose.
func openBundle(embedded fs.FS) (*assets.Bundle, reloader, error) {
	root, ok := assets.DevRoot()
	if !ok {
		b, err := assets.Load(embedded)
		return b, reloader{}, err
	}
	watcher, err := assets.NewWatcher(root, pollEvery)
	if err != nil {
		return nil, reloader{}, err
	}
	return watcher.Bundle(), reloader{watcher: watcher}, nil
}

// poll takes a new bundle from the watcher and replaces the game's art with it. A failure is logged
// once for each distinct message and leaves the world and the host's image as they were.
func (g *gameScreen) poll(tick engine.Tick) {
	r := &g.w.reloader
	if r.watcher == nil {
		return
	}
	err := r.watcher.Err()
	if next, ok := r.watcher.Poll(); ok {
		if err = g.reload(next, tick.SetImage); err == nil {
			slog.Info("hero: reloaded the assets", "version", next.Version())
			r.logged = ""
			return
		}
	}
	switch {
	case err == nil:
		r.logged = ""
	case err.Error() != r.logged:
		r.logged = err.Error()
		slog.Error("hero: the assets did not reload, keeping the old ones", "error", err)
	}
}
