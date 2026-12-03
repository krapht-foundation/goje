package main

import (
	"bytes"
	"errors"
	"image"
	"image/draw"
	"image/png"
	"io/fs"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/krapht-foundation/goje/assets"
	"github.com/krapht-foundation/goje/engine"
)

// bundleWith loads the embedded assets after edit changed them. The lock is dropped, since an edit
// makes it stale, as a development build does.
func bundleWith(tb testing.TB, edit func(fstest.MapFS)) *assets.Bundle {
	tb.Helper()
	root, err := fs.Sub(files, "assets")
	if err != nil {
		tb.Fatal(err)
	}
	set := fstest.MapFS{}
	err = fs.WalkDir(root, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || name == assets.LockName {
			return err
		}
		data, err := fs.ReadFile(root, name)
		set[name] = &fstest.MapFile{Data: data}
		return err
	})
	if err != nil {
		tb.Fatal(err)
	}
	edit(set)
	b, err := assets.Load(set)
	if err != nil {
		tb.Fatal(err)
	}
	return b
}

// taller adds transparent rows under the hero sheet, which keeps its clips valid and moves the
// enemy sheet down the atlas.
func taller(set fstest.MapFS) {
	src, err := png.Decode(bytes.NewReader(set["hero.png"].Data))
	if err != nil {
		panic(err)
	}
	dst := image.NewNRGBA(image.Rect(0, 0, src.Bounds().Dx(), src.Bounds().Dy()+6))
	draw.Draw(dst, src.Bounds(), src, image.Point{}, draw.Src)
	var out bytes.Buffer
	if err = png.Encode(&out, dst); err != nil {
		panic(err)
	}
	set["hero.png"].Data = out.Bytes()
}

// moreWall turns one floor cell of the arena into a wall.
func moreWall(set fstest.MapFS) {
	level := string(set["arena.json"].Data)
	set["arena.json"].Data = []byte(strings.Replace(level, `"#..#...#..#"`, `"#.##...#..#"`, 1))
}

func accept(*image.NRGBA) error { return nil }

// startGame runs a game screen in a runtime and returns the screen.
func startGame(tb testing.TB, w *world) (*engine.Runtime, *gameScreen) {
	tb.Helper()
	var g *gameScreen
	runtime, err := engine.Start(w.newFlow(func(s *gameScreen) { g = s }))
	if err != nil {
		tb.Fatal(err)
	}
	return runtime, g
}

func TestReplacedWorldEqualsAFreshOne(t *testing.T) {
	w, _, err := fromBundle(bundleWith(t, func(fstest.MapFS) {}))
	if err != nil {
		t.Fatal(err)
	}
	next := bundleWith(t, taller)
	if err = w.replace(next, accept); err != nil {
		t.Fatal(err)
	}
	fresh, _, err := fromBundle(next)
	if err != nil {
		t.Fatal(err)
	}
	for name, pair := range map[string][2]any{
		"atlas": {w.atlas, fresh.atlas}, "ground": {w.ground, fresh.ground},
		"face": {w.face, fresh.face}, "idle": {w.idle, fresh.idle}, "move": {w.move, fresh.move},
		"dash": {w.dash, fresh.dash}, "swing clip": {w.swingClip, fresh.swingClip},
		"enemies": {w.enemy, fresh.enemy}, "text": {w.text, fresh.text}, "lang": {w.lang, fresh.lang},
	} {
		if !reflect.DeepEqual(pair[0], pair[1]) {
			t.Errorf("after a reload the %s differs from a fresh load", name)
		}
	}
	old, _, err := fromBundle(bundleWith(t, func(fstest.MapFS) {}))
	if err != nil {
		t.Fatal(err)
	}
	if reflect.DeepEqual(old.enemy, w.enemy) {
		t.Error("the reload did not move the enemy art in the atlas")
	}
}

func TestReloadKeepsTheRunningGame(t *testing.T) {
	inputs := script(300)
	run := func(reloadAt int) (hash uint64, w *world) {
		w = newWorld(t)
		runtime, g := startGame(t, w)
		for i, in := range inputs {
			if i == reloadAt {
				if err := g.reload(
					bundleWith(t, func(set fstest.MapFS) { taller(set); moreWall(set) }),
					accept,
				); err != nil {
					t.Fatal(err)
				}
			}
			if err := runtime.Step(in); err != nil {
				t.Fatal(err)
			}
		}
		return g.scene.StateHash(), w
	}
	want, _ := run(-1)
	got, w := run(120)
	if got != want {
		t.Errorf("a reload changed the game's state hash: %#x, want %#x", got, want)
	}
	if w.next == nil || len(w.walls) != len(newWorld(t).walls) {
		t.Errorf(
			"the running game's level changed before a restart: %d walls, next %v",
			len(w.walls),
			w.next,
		)
	}
}

func TestFailedReloadLeavesTheOldWorld(t *testing.T) {
	w := newWorld(t)
	before := *w
	setFailed := errors.New("the host refused the image")
	if err := w.replace(
		bundleWith(t, taller),
		func(*image.NRGBA) error { return setFailed },
	); !errors.Is(
		err,
		setFailed,
	) {
		t.Fatalf("a refused image gave %v, want %v", err, setFailed)
	}
	noEnemies := bundleWith(t, func(set fstest.MapFS) {
		manifest := string(set["assets.json"].Data)
		start := strings.Index(manifest, `    { "name": "enemies"`)
		end := start + strings.Index(manifest[start:], "\n") + 1
		set["assets.json"].Data = []byte(manifest[:start] + manifest[end:])
	})
	called := false
	if err := w.replace(
		noEnemies,
		func(*image.NRGBA) error { called = true; return nil },
	); err == nil ||
		called {
		t.Fatalf(
			"a bundle without enemies gave %v and called the host %v, want an error and no call",
			err,
			called,
		)
	}
	if !reflect.DeepEqual(&before, w) {
		t.Error("a failed reload changed the world")
	}
}

func TestNewLevelAppliesOnRestart(t *testing.T) {
	w := newWorld(t)
	runtime, g := startGame(t, w)
	oldLevel, oldMeta, walls := w.levelJSON, w.meta, len(w.walls)
	next := bundleWith(t, moreWall)
	if err := g.reload(next, accept); err != nil {
		t.Fatal(err)
	}
	if err := runtime.Step(engine.Input{}); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(w.levelJSON, oldLevel) || w.meta != oldMeta || len(w.walls) != walls {
		t.Fatal("the level changed while the game was running")
	}
	if err := runtime.Step(engine.Input{Pressed: engine.KeyR}); err != nil {
		t.Fatal(err)
	}
	want, _ := next.File("arena", ".json")
	if !bytes.Equal(w.levelJSON, want) || w.meta == oldMeta || len(w.walls) != walls+1 ||
		w.next != nil {
		t.Errorf("a restart did not take up the new level: %d walls, want %d", len(w.walls), walls+1)
	}
}
