package driver

import (
	"encoding/binary"
	"image"
	"image/color"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/krapht-foundation/goje/engine"
	"github.com/krapht-foundation/goje/engine/enginetest"
)

// gameScene draws a red rectangle and a region of the game's image, and may be a Hasher.
type gameScene struct{ testScene }

func (*gameScene) Draw(c engine.Canvas) {
	c.Clear(color.NRGBA{B: 80, A: 255})
	c.Rect(2, 2, 100, 60, color.NRGBA{R: 255, A: 255})
	c.Image(image.Rect(0, 0, 2, 2), 120, 70, 8, 8)
}

type hashedScene struct{ gameScene }

func (*hashedScene) StateHash() uint64 { return 0xabc }

// gameImage is a 2 × 2 opaque green image.
func gameImage() *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i+1], img.Pix[i+3] = 255, 255
	}
	return img
}

func overlaySession(tb testing.TB, factory engine.SceneFactory, o *Overlay) *Session {
	tb.Helper()
	texture := gameImage()
	config := Config{
		Width:      200,
		Height:     100,
		Texture:    texture,
		ImageSize:  texture.Rect.Size(),
		MaxTexture: 4096,
	}
	if o != nil {
		config.Texture, config.Overlay = o.Compose(texture, 0), o
	}
	session, err := Start(tb.Context(), factory, config)
	if err != nil {
		tb.Fatal(err)
	}
	return session
}

// advance runs one frame, which has one update from its second call on, at tick times 20 ms.
func advance(tb testing.TB, s *Session, tick int) *Frame {
	tb.Helper()
	frame, err := s.Advance(time.Duration(tick) * 20 * time.Millisecond)
	if err != nil {
		tb.Fatal(err)
	}
	return frame
}

func TestOverlayLines(t *testing.T) {
	o := &Overlay{logical: image.Pt(320, 180), scale: 2.5, ticks: 7}
	o.shown = stats{
		fps: 59, updateAvg: 1500 * time.Nanosecond, updateMax: 9 * time.Microsecond,
		drawAvg: 2 * time.Millisecond, drawMax: 3 * time.Millisecond,
	}
	want := []string{
		"FPS 59",
		"TICK 7",
		"UPD 1us MAX 9us",
		"DRW 2000us MAX 3000us",
		"HASH -",
		"VIEW 320x180 SCALE 2.50",
	}
	if got := o.lines(); !slices.Equal(got, want) {
		t.Fatalf("lines = %q; want %q", got, want)
	}
	o.hash, o.hashed = 0xabc, true
	o.Lines = func() []string { return []string{"ENEMIES 12"} }
	o.sceneLines = []string{"ROOM 3"}
	want = []string{
		"FPS 59", "TICK 7", "UPD 1us MAX 9us", "DRW 2000us MAX 3000us",
		"HASH 0000000000000abc", "VIEW 320x180 SCALE 2.50", "ENEMIES 12", "ROOM 3",
	}
	if got := o.lines(); !slices.Equal(got, want) {
		t.Fatalf("lines with a hash and a game line = %q; want %q", got, want)
	}
}

func TestOverlayRecordsOneSecond(t *testing.T) {
	var o Overlay
	o.recordUpdate(10 * time.Microsecond)
	o.recordUpdate(30 * time.Microsecond)
	o.recordFrame(0, 100*time.Microsecond)
	o.recordFrame(500*time.Millisecond, 300*time.Microsecond)
	if o.shown.fps != 0 {
		t.Fatal("the figures changed before the second ended")
	}
	o.recordFrame(time.Second, 200*time.Microsecond)
	want := stats{
		fps: 3, updateAvg: 20 * time.Microsecond, updateMax: 30 * time.Microsecond,
		drawAvg: 200 * time.Microsecond, drawMax: 300 * time.Microsecond,
	}
	if o.shown != want {
		t.Fatalf("shown = %+v; want %+v", o.shown, want)
	}
	if o.frames != 0 || o.updateSum != 0 || o.drawMax != 0 {
		t.Fatal("the second in progress was not cleared")
	}
}

func TestOverlayToggle(t *testing.T) {
	var o Overlay
	f3 := engine.Input{Pressed: engine.KeyF3}
	var fourFingers engine.Input
	for i := range 4 {
		fourFingers.Touches[i].Active = true
	}
	steps := []struct {
		in   engine.Input
		want bool
	}{
		{engine.Input{}, false},
		{f3, true},
		{engine.Input{Held: engine.KeyF3}, true}, // Held without a press is not a toggle.
		{f3, false},
		{fourFingers, true},
		{fourFingers, true}, // Keeping four fingers down toggles once.
		{engine.Input{}, true},
		{fourFingers, false},
	}
	for i, step := range steps {
		o.Observe(step.in)
		if o.visible != step.want {
			t.Fatalf("step %d: visible = %v; want %v", i, o.visible, step.want)
		}
	}
	if o.ticks != uint64(len(steps)) {
		t.Fatalf("ticks = %d; want %d", o.ticks, len(steps))
	}
}

func TestOverlayHashLineOnlyForHasher(t *testing.T) {
	for name, tc := range map[string]struct {
		factory engine.SceneFactory
		want    bool
	}{
		"hasher":     {func() engine.Scene { return &hashedScene{} }, true},
		"not hasher": {func() engine.Scene { return &gameScene{} }, false},
	} {
		o := &Overlay{}
		s := overlaySession(t, tc.factory, o)
		advance(t, s, 0)
		s.Loop.KeyDown(engine.KeyF3, false)
		advance(t, s, 1)
		advance(t, s, 2)
		text := strings.Join(o.lines(), "\n")
		if o.hashed != tc.want || strings.Contains(text, "HASH 0") != tc.want ||
			strings.Contains(text, "HASH -") == tc.want {
			t.Errorf("%s: hashed = %v, lines %q; want a hash %v", name, o.hashed, o.lines(), tc.want)
		}
	}
}

// TestOverlayHiddenChangesNothing compares a session with a hidden overlay with one without.
func TestOverlayHiddenChangesNothing(t *testing.T) {
	plain := overlaySession(t, func() engine.Scene { return &gameScene{} }, nil)
	hidden := overlaySession(t, func() engine.Scene { return &gameScene{} }, &Overlay{})
	for tick := range 5 {
		a, b := advance(t, plain, tick), advance(t, hidden, tick)
		// The image quad's texture coordinates divide by the taller texture, which samples the same
		// texels, so the solid quad and the batch length are what must match.
		if len(a.Vertices) != len(b.Vertices) || a.Background != b.Background ||
			!slices.Equal(a.Vertices[:6*VertexStride], b.Vertices[:6*VertexStride]) {
			t.Fatalf("tick %d: a hidden overlay changed the frame", tick)
		}
	}
}

func TestOverlayHiddenAllocatesNothing(t *testing.T) {
	s := overlaySession(t, func() engine.Scene { return &gameScene{} }, &Overlay{})
	advance(t, s, 0)
	tick := 0
	if n := testing.AllocsPerRun(100, func() { tick++; advance(t, s, tick) }); n != 0 {
		t.Fatalf("a hidden overlay allocated %v times per frame; want 0", n)
	}
}

// TestOverlayShownDrawsOverTheGame checks that F3 adds vertices after the scene's, on the top
// layer,
// and that the game's own quads stay byte for byte what they were.
func TestOverlayShownDrawsOverTheGame(t *testing.T) {
	plain := overlaySession(t, func() engine.Scene { return &gameScene{} }, nil)
	shown := overlaySession(t, func() engine.Scene { return &gameScene{} }, &Overlay{})
	advance(t, plain, 0)
	advance(t, shown, 0)
	shown.Loop.KeyDown(engine.KeyF3, false)
	a, b := advance(t, plain, 1), advance(t, shown, 1)
	if len(b.Vertices) <= len(a.Vertices) {
		t.Fatalf(
			"the shown overlay drew %d bytes; the game alone drew %d",
			len(b.Vertices),
			len(a.Vertices),
		)
	}
	if len(b.Vertices)-len(a.Vertices) <= 6*VertexStride {
		t.Fatal("the overlay drew a backdrop and no glyph")
	}
	// The scene's quads carry texture coordinates of the larger texture, so compare the solid
	// rectangle, which has none.
	solid := a.Vertices[:6*VertexStride]
	if !slices.Equal(b.Vertices[:len(solid)], solid) {
		t.Fatal("the overlay changed the scene's solid quad")
	}
}

// TestOverlayChangesOnlyItsRectangle draws a scene with and without the panel on a software
// canvas and compares the pictures outside the panel's rectangle.
func TestOverlayChangesOnlyItsRectangle(t *testing.T) {
	var o Overlay
	atlas := o.Compose(gameImage(), 0)
	game := &gameScene{}
	plain, panel := enginetest.NewRaster(atlas, 200, 100, 3), enginetest.NewRaster(atlas, 200, 100, 3)
	game.Draw(plain)
	game.Draw(panel)
	area := o.drawPanel(panel)
	a, b := plain.Picture(), panel.Picture()
	inside, outside := 0, 0
	for y := range a.Rect.Dy() {
		for x := range a.Rect.Dx() {
			scaled := image.Pt(x/3, y/3)
			same := a.NRGBAAt(x, y) == b.NRGBAAt(x, y)
			switch {
			case scaled.In(area) && !same:
				inside++
			case !scaled.In(area) && !same:
				outside++
			}
		}
	}
	if inside == 0 {
		t.Fatal("the panel changed no pixel")
	}
	if outside != 0 {
		t.Fatalf("the panel changed %d pixels outside its rectangle %v", outside, area)
	}
	if area.Min != (image.Point{}) || area.Dx() <= 0 || area.Dy() <= 0 {
		t.Fatalf("panel rectangle = %v", area)
	}
}

func TestOverlayComposeKeepsTheGameImage(t *testing.T) {
	var o Overlay
	img := gameImage()
	out := o.Compose(img, 0)
	if out == img || img.Rect.Dy() != 2 {
		t.Fatal("Compose changed or returned its input")
	}
	if out.NRGBAAt(1, 1) != img.NRGBAAt(1, 1) || out.NRGBAAt(0, 0).G != 255 {
		t.Fatal("the game's pixels moved")
	}
	if got := o.Compose(img, 8); got != img || o.ready {
		t.Fatal("Compose built a texture beyond the limit")
	}
}

func TestOverlaySetImageKeepsFont(t *testing.T) {
	o := &Overlay{}
	s := overlaySession(t, func() engine.Scene { return &gameScene{} }, o)
	if err := s.SetImage(solid(4, 4)); err != nil {
		t.Fatal(err)
	}
	got := s.TakeImage()
	if got.Rect.Dy() <= 4 || s.frame.imageSize != image.Pt(4, 4) || s.frame.atlas != got.Rect.Size() {
		t.Fatalf("texture %v, image size %v, atlas %v", got.Rect, s.frame.imageSize, s.frame.atlas)
	}
	if err := s.SetImage(solid(4, 4090)); err != nil || o.ready {
		t.Fatalf(
			"a texture too tall for the font: error %v, ready %v; want it accepted without the font",
			err,
			o.ready,
		)
	}
}

// TestAtlasTextureCoordinates checks that coordinates divide by the whole texture, while a game
// still cannot draw from beyond its own image.
func TestAtlasTextureCoordinates(t *testing.T) {
	frame := Frame{imageSize: image.Pt(2, 2), atlas: image.Pt(2, 10)}
	frame.Image(image.Rect(0, 0, 2, 2), 0, 0, 2, 2)
	if len(frame.Vertices) != 6*VertexStride {
		t.Fatal("the game's own region did not draw")
	}
	// The bottom edge of the first vertex row is texel 2 of 10 rows, less the edge inset.
	bottom := math.Float32frombits(binary.LittleEndian.Uint32(frame.Vertices[2*VertexStride+12:]))
	if bottom <= 0.15 || bottom > 0.2 {
		t.Fatalf("bottom texture coordinate = %v; want just under 0.2", bottom)
	}
	frame.Vertices = frame.Vertices[:0]
	frame.Image(image.Rect(0, 2, 2, 4), 0, 0, 2, 2)
	if len(frame.Vertices) != 0 {
		t.Fatal("the game drew from the overlay's font sheet")
	}
}

func TestOverlayToggleKey(t *testing.T) {
	o := Overlay{Toggle: engine.KeyFor('`')}
	var tilde engine.Input
	tilde.PressKey(engine.KeyFor('`'))
	o.Observe(engine.Input{Pressed: engine.KeyF3})
	if o.visible {
		t.Fatal("F3 toggled an overlay that names another key")
	}
	o.Observe(tilde)
	if !o.visible {
		t.Fatal("the named key did not toggle the overlay")
	}
}

func TestOverlayCorners(t *testing.T) {
	var base Overlay
	atlas := base.Compose(gameImage(), 0)
	for corner, tc := range []struct{ right, bottom bool }{{false, false}, {true, false}, {false, true}, {true, true}} {
		o := Overlay{Corner: uint8(corner), logical: image.Pt(200, 100), scale: 1}
		o.Compose(gameImage(), 0)
		area := o.drawPanel(enginetest.NewRaster(atlas, 200, 100, 1))
		if (area.Max.X == 200) != tc.right || (area.Min.X == 0) == tc.right ||
			(area.Max.Y == 100) != tc.bottom || (area.Min.Y == 0) == tc.bottom {
			t.Errorf("corner %d: panel at %v in a 200x100 view", corner, area)
		}
	}
}

// devScene offers lines to the overlay.
type devScene struct{ gameScene }

func (*devScene) DevLines() []string { return []string{"ROOM 3"} }

func TestOverlayShowsTheSceneLines(t *testing.T) {
	o := &Overlay{}
	s := overlaySession(t, func() engine.Scene { return &devScene{} }, o)
	advance(t, s, 0)
	s.Loop.KeyDown(engine.KeyF3, false)
	advance(t, s, 1)
	advance(t, s, 2)
	if !slices.Contains(o.lines(), "ROOM 3") {
		t.Fatalf("lines = %q; want the scene's ROOM 3", o.lines())
	}
}

// TestOverlayStillIsDeterministic draws the panel on a software canvas, as cmd/shot does, and
// checks that it is shown only after the toggle key and does not depend on the clock.
func TestOverlayStillIsDeterministic(t *testing.T) {
	var o Overlay
	atlas := o.Compose(gameImage(), 0)
	rt, err := engine.Start(func() engine.Scene { return &devScene{} })
	if err != nil {
		t.Fatal(err)
	}
	defer rt.Stop()
	view := image.Pt(200, 100)
	hidden := enginetest.NewRaster(atlas, 200, 100, 1)
	o.Still(hidden, rt, view, 1)
	if got := hidden.Picture(); !slices.Equal(
		got.Pix,
		enginetest.NewRaster(atlas, 200, 100, 1).Picture().Pix,
	) {
		t.Fatal("a hidden overlay drew")
	}
	o.Observe(engine.Input{Pressed: engine.KeyF3})
	first, second := enginetest.NewRaster(
		atlas,
		200,
		100,
		1,
	), enginetest.NewRaster(
		atlas,
		200,
		100,
		1,
	)
	o.recordUpdate(time.Millisecond)
	o.Still(first, rt, view, 1)
	o.Still(second, rt, view, 1)
	if !slices.Equal(first.Picture().Pix, second.Picture().Pix) ||
		slices.Equal(first.Picture().Pix, hidden.Picture().Pix) {
		t.Fatal("the shown overlay is not drawn the same twice, or not drawn")
	}
}
