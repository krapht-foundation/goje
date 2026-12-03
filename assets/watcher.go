package assets

import (
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"sync"
	"sync/atomic"
	"time"
)

// MinInterval is the shortest polling interval of a [Watcher].
const MinInterval = 100 * time.Millisecond

// signature identifies a file's version by its size and modification time. A file that does not
// exist has its own signature, so that its creation and its removal are changes.
type signature struct {
	size    int64
	modNano int64
	missing bool
}

// Watcher polls an asset set and loads a changed one off the game loop. It never calls the
// game: the game takes a new bundle with [Watcher.Poll] on its own loop.
type Watcher struct {
	root    fs.FS
	pending atomic.Pointer[Bundle]
	good    atomic.Pointer[Bundle]

	mu  sync.Mutex // Guards err.
	err error

	// The fields below belong to check, which runs on one goroutine at a time.
	paths []string
	sigs  []signature

	stop chan struct{}
	done chan struct{}
	once sync.Once
}

// NewWatcher loads the set in root once, without the lock check, and starts a goroutine that polls
// it every interval, which must be at least [MinInterval]. It returns the load's error.
func NewWatcher(root fs.FS, every time.Duration) (*Watcher, error) {
	if every < MinInterval {
		return nil, fmt.Errorf("watch interval %v is under %v", every, MinInterval)
	}
	w, err := newWatcher(root)
	if err != nil {
		return nil, err
	}
	ticker := time.NewTicker(every)
	go func() {
		defer close(w.done)
		defer ticker.Stop()
		for {
			select {
			case <-w.stop:
				return
			case <-ticker.C:
				w.check()
			}
		}
	}()
	return w, nil
}

// newWatcher loads the set without starting the goroutine, so that a test drives check itself.
func newWatcher(root fs.FS) (*Watcher, error) {
	b, paths, err := load(root, false)
	if err != nil {
		return nil, err
	}
	w := &Watcher{root: root, paths: paths, stop: make(chan struct{}), done: make(chan struct{})}
	// shortcut: a write between the load and this signature is missed until the next change;
	// upgrade by signing before reading if that ever matters.
	w.sigs, _ = w.sign()
	w.good.Store(b)
	return w, nil
}

// sign takes the signature of every watched file. It reports false if the file system cannot
// say, which makes every poll read the set.
func (w *Watcher) sign() ([]signature, bool) {
	sigs := make([]signature, len(w.paths))
	for i, name := range w.paths {
		info, err := fs.Stat(w.root, name)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			sigs[i] = signature{missing: true}
		case err != nil:
			return nil, false
		default:
			sigs[i] = signature{size: info.Size(), modNano: info.ModTime().UnixNano()}
		}
	}
	return sigs, true
}

// check is one poll: it reads nothing unless a signature changed.
func (w *Watcher) check() {
	sigs, known := w.sign()
	if known && slices.Equal(sigs, w.sigs) {
		return
	}
	b, paths, err := load(w.root, false)
	// The signatures were taken before the read, so a write during the read shows at the next poll.
	// New paths have no signatures yet, and an empty list makes the next poll read once more.
	w.sigs = sigs
	if !slices.Equal(paths, w.paths) {
		w.paths, w.sigs = paths, nil
	}
	w.mu.Lock()
	w.err = err
	w.mu.Unlock()
	if err == nil && b.Version() != w.good.Load().Version() {
		w.good.Store(b)
		w.pending.Store(b)
	}
}

// Poll returns the pending bundle and true once, and nil and false otherwise. It does not block
// and does not allocate.
func (w *Watcher) Poll() (*Bundle, bool) {
	b := w.pending.Swap(nil)
	return b, b != nil
}

// Err returns the failure of the last load, or nil after a load that succeeded.
func (w *Watcher) Err() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.err
}

// Bundle returns the newest good bundle.
func (w *Watcher) Bundle() *Bundle { return w.good.Load() }

// Close stops the goroutine and waits for it. It may be called more than once.
func (w *Watcher) Close() {
	w.once.Do(func() { close(w.stop) })
	<-w.done
}
