package anim

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"

	"github.com/krapht-foundation/goje/engine"
	"github.com/krapht-foundation/goje/sprite"
)

// frame is the JSON of a frame at column col of a sheet of 8 by 8 frames.
func frame(col, ticks int, extra string) string {
	return fmt.Sprintf(
		`{"x":%d,"y":0,"width":8,"height":8,"pivotX":4,"pivotY":8,"ticks":%d%s}`,
		col*8,
		ticks,
		extra,
	)
}

// testSheet has "idle" for every facing, and "walk" facing down, left, right, and up with two
// frames each, the down clip announcing a footstep.
func testSheet(tb testing.TB, names ...string) *sprite.Sheet {
	tb.Helper()
	clips := make([]string, 0, len(names))
	col := 0
	for _, name := range names {
		extra := ""
		if name == "walk_down" {
			extra = `,"events":["step"]`
		}
		clips = append(
			clips,
			fmt.Sprintf(`{"name":%q,"frames":[%s,%s]}`, name, frame(col, 2, extra), frame(col+1, 2, "")),
		)
		col += 2
	}
	var pixels bytes.Buffer
	if err := png.Encode(&pixels, image.NewNRGBA(image.Rect(0, 0, 8*col, 8))); err != nil {
		tb.Fatal(err)
	}
	s, err := sprite.Decode(
		&pixels,
		strings.NewReader(`{"version":2,"clips":[`+strings.Join(clips, ",")+`]}`),
	)
	if err != nil {
		tb.Fatal(err)
	}
	return s
}

type imageCall struct {
	src        image.Rectangle
	x, y, w, h float32
}

type recorder struct {
	engine.CanvasDefaults
	calls []imageCall
}

func (r *recorder) Clear(color.NRGBA)                         {}
func (r *recorder) Rect(_, _, _, _ float32, _ color.NRGBA)    {}
func (r *recorder) Line(_, _, _, _, _ float32, _ color.NRGBA) {}
func (r *recorder) ImageTinted(image.Rectangle, float32, float32, float32, float32, color.NRGBA) {
}

func (r *recorder) Image(src image.Rectangle, x, y, w, h float32) {
	r.calls = append(r.calls, imageCall{src, x, y, w, h})
}

var walkSheet = []string{"idle", "walk_down", "walk_left", "walk_right", "walk_up"}

func TestLoadResolvesEveryFacingAndFallsBack(t *testing.T) {
	set, err := Load(testSheet(t, walkSheet...), image.Pt(100, 50), "idle", "walk")
	if err != nil {
		t.Fatal(err)
	}
	if set.Len() != 2 {
		t.Fatalf("Len = %d, want 2", set.Len())
	}
	// The sheet's first frame of each clip is at column 0 (idle), 2, 4, 6, and 8.
	for d, col := range map[Dir]int{Down: 2, Left: 4, Right: 6, Up: 8} {
		var a Animator
		a.Set = set
		a.Play(1, d)
		var r recorder
		a.Draw(&r, 20, 30)
		want := imageCall{image.Rect(100+col*8, 50, 100+col*8+8, 58), 16, 22, 8, 8}
		if len(r.calls) != 1 || r.calls[0] != want {
			t.Errorf("walk facing %v drew %v, want %v", d, r.calls, want)
		}
		// The unfaced "idle" clip is the same for every direction.
		a.Play(0, d)
		r = recorder{}
		a.Draw(&r, 0, 0)
		if len(r.calls) != 1 || r.calls[0].src != image.Rect(100, 50, 108, 58) {
			t.Errorf("idle facing %v drew %v", d, r.calls)
		}
	}
}

func TestLoadErrors(t *testing.T) {
	if _, err := Load(nil, image.Point{}, "idle"); !errors.Is(err, ErrNoSheet) {
		t.Errorf("nil sheet: %v", err)
	}
	// Three directions of "walk" and no plain "walk" is a missing clip, and the error names it.
	_, err := Load(testSheet(t, "walk_down", "walk_left", "walk_right"), image.Point{}, "walk")
	if !errors.Is(err, ErrNoClip) || !strings.Contains(err.Error(), "walk_up") {
		t.Errorf("missing direction: %v", err)
	}
	if _, err := Load(
		testSheet(t, "idle"),
		image.Point{},
		"idle",
		"jump",
	); !errors.Is(
		err,
		ErrNoClip,
	) {
		t.Errorf("missing action: %v", err)
	}
	if s, err := Load(testSheet(t, "idle"), image.Point{}); err != nil || s.Len() != 0 {
		t.Errorf("no actions: %v, %v", s, err)
	}
}

func TestPlayAdvancesRestartsAndReportsEvents(t *testing.T) {
	set, err := Load(testSheet(t, walkSheet...), image.Point{}, "idle", "walk")
	if err != nil {
		t.Fatal(err)
	}
	a := Animator{Set: set}
	col := func() int {
		f, ok := a.Frame()
		if !ok {
			t.Fatal("nothing is playing")
		}
		return f.Source.Min.X / 8
	}
	a.Play(1, Down)
	if col() != 2 || len(a.Events()) != 1 || a.Events()[0] != "step" {
		t.Fatalf("first tick: frame %d, events %v", col(), a.Events())
	}
	a.Play(1, Down)
	if col() != 2 || a.Events() != nil {
		t.Fatalf("second tick: frame %d, events %v", col(), a.Events())
	}
	a.Play(1, Down)
	if col() != 3 {
		t.Fatalf("third tick: frame %d, want the second frame", col())
	}
	a.Play(1, Left) // Turning restarts the clip on its first frame.
	if col() != 4 {
		t.Fatalf("after a turn: frame %d, want 4", col())
	}
	a.Play(1, Left)
	a.Play(1, Left)
	a.Play(1, Left)
	a.Play(1, Left) // Two frames of two ticks each: the clip has looped.
	if col() != 4 {
		t.Errorf("after a loop: frame %d, want 4", col())
	}
}

func TestInvalidPlayClearsAndNeverPanics(t *testing.T) {
	set, _ := Load(testSheet(t, walkSheet...), image.Point{}, "idle", "walk")
	var zero Animator
	var r recorder
	zero.Play(0, Down) // No set.
	zero.Draw(&r, 1, 1)
	if _, ok := zero.Frame(); ok || len(r.calls) != 0 {
		t.Fatalf("an animator without a set drew %v", r.calls)
	}
	a := Animator{Set: set}
	for _, bad := range []struct {
		action int
		dir    Dir
	}{{2, Down}, {-1, Down}, {0, NumDirs}, {1 << 40, Up}, {0, 255}} {
		a.Play(0, Down)
		a.Play(bad.action, bad.dir)
		a.Draw(&r, 1, 1)
		if _, ok := a.Frame(); ok || len(r.calls) != 0 {
			t.Fatalf("Play(%d, %d) kept a frame", bad.action, bad.dir)
		}
	}
	a.Play(1, Up) // A valid call plays again.
	if _, ok := a.Frame(); !ok {
		t.Error("playback did not resume after a valid call")
	}
}

func TestDirString(t *testing.T) {
	for d, want := range map[Dir]string{Down: "down", Left: "left", Right: "right", Up: "up", NumDirs: "unknown"} {
		if d.String() != want {
			t.Errorf("Dir(%d) = %q, want %q", d, d, want)
		}
	}
}

func TestPlayAndDrawAllocateNothing(t *testing.T) {
	set, _ := Load(testSheet(t, walkSheet...), image.Point{}, "idle", "walk")
	a := Animator{Set: set}
	r := &recorder{calls: make([]imageCall, 0, 64)}
	if n := testing.AllocsPerRun(50, func() {
		r.calls = r.calls[:0]
		a.Play(1, Left)
		a.Draw(r, 3, 4)
		_ = a.Events()
	}); n != 0 {
		t.Errorf("allocations = %v, want 0", n)
	}
}

func BenchmarkPlayAndDraw(b *testing.B) {
	set, _ := Load(testSheet(b, walkSheet...), image.Point{}, "idle", "walk")
	a := Animator{Set: set}
	r := &recorder{calls: make([]imageCall, 0, 4)}
	b.ReportAllocs()
	for b.Loop() {
		r.calls = r.calls[:0]
		a.Play(1, Right)
		a.Draw(r, 3, 4)
	}
}
