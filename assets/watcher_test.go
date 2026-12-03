package assets

import (
	"errors"
	"image/color"
	"io/fs"
	"runtime"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"
)

// countFS counts opens, which are the reads of a load, and can hide Stat.
type countFS struct {
	fstest.MapFS
	mu    sync.Mutex
	opens int
}

func (c *countFS) Open(name string) (fs.File, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.opens++
	return c.MapFS.Open(name)
}

func (c *countFS) Stat(name string) (fs.FileInfo, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.MapFS.Stat(name)
}

// noStatFS cannot say anything about a file before it is opened, and then fails.
type noStatFS struct{ *countFS }

func (noStatFS) Stat(string) (fs.FileInfo, error) { return nil, errors.New("no stat") }

func (c *countFS) take() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	n := c.opens
	c.opens = 0
	return n
}

// touch gives a file new content and a new modification time, as a save does.
func touch(fsys fstest.MapFS, name string, data []byte) {
	fsys[name] = &fstest.MapFile{Data: data, ModTime: fsys[name].ModTime.Add(time.Second)}
}

func newTest(t *testing.T) (*Watcher, *countFS) {
	t.Helper()
	fsys := &countFS{MapFS: set(t)}
	w, err := newWatcher(fsys)
	if err != nil {
		t.Fatal(err)
	}
	fsys.take()
	return w, fsys
}

func TestWatcherUnchangedReadsNothing(t *testing.T) {
	t.Parallel()
	w, fsys := newTest(t)
	for range 3 {
		w.check()
	}
	if n := fsys.take(); n != 0 {
		t.Errorf("unchanged polls opened %d files", n)
	}
	if b, ok := w.Poll(); b != nil || ok || w.Err() != nil {
		t.Errorf("unchanged set: Poll = %v, %v; Err = %v", b, ok, w.Err())
	}
}

func TestWatcherChange(t *testing.T) {
	t.Parallel()
	w, fsys := newTest(t)
	first := w.Bundle()
	touch(fsys.MapFS, "art/pic.png", pngBytes(t, 8, 6, color.NRGBA{G: 9, A: 255}))
	w.check()
	got, ok := w.Poll()
	if !ok || got == first || got.Version() == first.Version() || w.Bundle() != got {
		t.Fatalf("Poll = %v, %v; want the new bundle", got, ok)
	}
	if again, ok := w.Poll(); ok || again != nil {
		t.Error("Poll returned the bundle twice")
	}
	if fsys.take() == 0 {
		t.Error("a change was not read")
	}
	w.check()
	if n := fsys.take(); n != 0 {
		t.Errorf("a poll after the reload opened %d files", n)
	}
}

func TestWatcherSameContentIsNotNew(t *testing.T) {
	t.Parallel()
	w, fsys := newTest(t)
	touch(fsys.MapFS, "text.json", fsys.MapFS["text.json"].Data)
	w.check()
	if b, ok := w.Poll(); ok || b != nil || w.Err() != nil {
		t.Error("a new modification time with the same bytes made a bundle")
	}
}

func TestWatcherHalfFileThenFix(t *testing.T) {
	t.Parallel()
	w, fsys := newTest(t)
	good := w.Bundle()
	whole := fsys.MapFS["hero.png"].Data
	touch(fsys.MapFS, "hero.png", whole[:len(whole)/2])
	w.check()
	if b, ok := w.Poll(); ok || b != nil {
		t.Fatal("a half file reached the game")
	}
	if err := w.Err(); err == nil || !strings.Contains(err.Error(), "hero") || w.Bundle() != good {
		t.Fatalf("Err = %v, Bundle changed = %v", err, w.Bundle() != good)
	}
	fsys.take()
	w.check()
	if n := fsys.take(); n != 0 {
		t.Errorf("an unchanged broken file was read again (%d opens)", n)
	}
	touch(fsys.MapFS, "hero.png", pngBytes(t, 24, 24, color.NRGBA{R: 7, A: 255}))
	w.check()
	if b, ok := w.Poll(); !ok || b == good || w.Err() != nil {
		t.Errorf("the fix: Poll = %v, %v; Err = %v", b, ok, w.Err())
	}
}

func TestWatcherDeleteAndRestore(t *testing.T) {
	t.Parallel()
	w, fsys := newTest(t)
	good := w.Bundle()
	saved := fsys.MapFS["arena.json"]
	delete(fsys.MapFS, "arena.json")
	w.check()
	if _, ok := w.Poll(); ok || !errors.Is(w.Err(), fs.ErrNotExist) || w.Bundle() != good {
		t.Fatalf("a deleted file: Err = %v", w.Err())
	}
	// The same file again, with the old content and a later time.
	fsys.MapFS["arena.json"] = &fstest.MapFile{
		Data:    saved.Data,
		ModTime: saved.ModTime.Add(time.Minute),
	}
	w.check()
	if w.Err() != nil {
		t.Errorf("a restored file: Err = %v", w.Err())
	}
	if _, ok := w.Poll(); ok {
		t.Error("restoring the same bytes made a new bundle")
	}
}

func TestWatcherTwoFilesAtOnce(t *testing.T) {
	t.Parallel()
	w, fsys := newTest(t)
	touch(fsys.MapFS, "floor.png", pngBytes(t, 32, 16, color.NRGBA{R: 3, A: 255}))
	touch(fsys.MapFS, "hero.png", pngBytes(t, 24, 24, color.NRGBA{R: 4, A: 255}))
	w.check()
	b, ok := w.Poll()
	if !ok {
		t.Fatal("two changes made no bundle")
	}
	if _, ok := w.Poll(); ok {
		t.Fatal("two changes made two bundles")
	}
	// A pending bundle that the game did not take is replaced.
	touch(fsys.MapFS, "floor.png", pngBytes(t, 32, 16, color.NRGBA{R: 5, A: 255}))
	w.check()
	touch(fsys.MapFS, "floor.png", pngBytes(t, 32, 16, color.NRGBA{R: 6, A: 255}))
	w.check()
	latest := w.Bundle()
	if got, ok := w.Poll(); !ok || got != latest || got == b {
		t.Error("Poll did not return the newest bundle")
	}
	if _, ok := w.Poll(); ok {
		t.Error("a replaced bundle stayed pending")
	}
}

func TestWatcherNewManifest(t *testing.T) {
	t.Parallel()
	w, fsys := newTest(t)
	text := strings.Replace(
		manifestText,
		`{"name": "swing"`,
		`{"name": "extra", "kind": "image", "path": "extra.png"},
    {"name": "swing"`,
		1,
	)
	touch(fsys.MapFS, "assets.json", []byte(text))
	w.check()
	if w.Err() == nil {
		t.Fatal("a manifest naming a missing file loaded")
	}
	// The new file shows up although the manifest does not change again.
	fsys.MapFS["extra.png"] = &fstest.MapFile{
		Data:    pngBytes(t, 2, 2, color.NRGBA{A: 255}),
		ModTime: time.Unix(5, 0),
	}
	w.check()
	w.check()
	if b, ok := w.Poll(); !ok || w.Err() != nil {
		t.Fatalf("the new file was not seen: %v, %v", b, w.Err())
	}
	if _, ok := w.Bundle().At("extra"); !ok {
		t.Error("the bundle lacks the new asset")
	}
	fsys.take()
	w.check()
	if n := fsys.take(); n != 0 {
		t.Errorf("a settled set opened %d files", n)
	}
}

func TestWatcherWithoutStat(t *testing.T) {
	t.Parallel()
	inner := &countFS{MapFS: set(t)}
	w, err := newWatcher(noStatFS{inner})
	if err != nil {
		t.Fatal(err)
	}
	inner.take()
	w.check()
	if n := inner.take(); n < 8 {
		t.Errorf("a poll without Stat opened %d files, want all 8 and the manifest", n)
	}
	if b, ok := w.Poll(); ok || b != nil {
		t.Error("equal digests made a bundle")
	}
	touch(inner.MapFS, "arena.json", []byte(`{"version":1,"rows":["...."],"placements":[]}`))
	w.check()
	if _, ok := w.Poll(); !ok {
		t.Error("a changed digest was missed")
	}
}

func TestPollAllocatesNothing(t *testing.T) {
	w, fsys := newTest(t)
	if n := testing.AllocsPerRun(100, func() { w.Poll() }); n != 0 {
		t.Errorf("an empty Poll allocated %v times", n)
	}
	touch(fsys.MapFS, "floor.png", pngBytes(t, 32, 16, color.NRGBA{R: 8, A: 255}))
	w.check()
	if n := testing.AllocsPerRun(1, func() { w.Poll() }); n != 0 {
		t.Errorf("a full Poll allocated %v times", n)
	}
}

func TestNewWatcherRejects(t *testing.T) {
	t.Parallel()
	if _, err := NewWatcher(set(t), MinInterval-1); err == nil {
		t.Error("an interval under 100 ms was accepted")
	}
	broken := set(t)
	delete(broken, "floor.png")
	if w, err := NewWatcher(broken, time.Second); err == nil || w != nil {
		t.Error("a broken set started a watcher")
	}
}

func TestWatcherGoroutine(t *testing.T) {
	fsys := &countFS{MapFS: set(t)}
	before := runtime.NumGoroutine()
	w, err := NewWatcher(fsys, MinInterval)
	if err != nil {
		t.Fatal(err)
	}
	fsys.mu.Lock()
	touch(fsys.MapFS, "floor.png", pngBytes(t, 32, 16, color.NRGBA{R: 2, A: 255}))
	fsys.mu.Unlock()
	deadline := time.Now().Add(10 * time.Second)
	for {
		if _, ok := w.Poll(); ok {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the goroutine did not deliver a change")
		}
		time.Sleep(10 * time.Millisecond)
	}
	w.Close()
	w.Close()
	for runtime.NumGoroutine() > before && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if after := runtime.NumGoroutine(); after > before {
		t.Errorf("goroutines: %d before, %d after Close", before, after)
	}
}
