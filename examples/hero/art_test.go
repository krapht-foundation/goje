package main

import (
	"bytes"
	"flag"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"testing"

	"github.com/krapht-foundation/goje/examples/hero/arena"
	"github.com/krapht-foundation/goje/internal/pixelart"
	"github.com/krapht-foundation/goje/internal/soundmaker"
	"github.com/krapht-foundation/goje/internal/spriteeditor"
	"github.com/krapht-foundation/goje/internal/spriteformat"
	"github.com/krapht-foundation/goje/sprite"
)

var updateArt = flag.Bool(
	"update-art",
	false,
	"rewrite the art and sounds in examples/hero/assets from their sources in art_test.go",
)

// This file is the source of Hero's own art and sounds. The checked-in files are what
// the Pixel Art Maker's document, the Sprite Clip Editor's document, and the Sound
// Maker's synthesis make from the definitions below, and TestArtMatchesItsSource fails
// when they drift apart. After changing a definition, run the test with -update-art.
// The hero's sheet, hero.png, is the Goje tomato and is not generated here; only its
// clips are.

// palette maps a character of a sprite's rows to its pixel. A dot is transparent.
var palette = map[byte]color.NRGBA{
	'#': {R: 24, G: 18, B: 30, A: 255},
	'k': {R: 40, G: 28, B: 40, A: 255},
	'w': {R: 244, G: 241, B: 235, A: 255},
	'R': {R: 224, G: 120, B: 104, A: 255},
	'r': {R: 196, G: 74, B: 66, A: 255},
	'Y': {R: 244, G: 204, B: 112, A: 255},
	'y': {R: 224, G: 160, B: 56, A: 255},
}

// frame is one picture of an enemy, as rows of palette characters.
type frame []string

var (
	gruntA = frame{
		"................",
		".....######.....",
		"...##RRRRRR##...",
		"..#RRRRRRRRRR#..",
		"..#RRwwRRwwRR#..",
		"..#RRwkRRwkRR#..",
		"..#RRRRRRRRRR#..",
		"..#rRkkkkkkRr#..",
		"..#rRkwkwkwRr#..",
		"..#rrRkkkkRrr#..",
		"..#rrrrrrrrrr#..",
		"...#rrrrrrrr#...",
		"...#rr####rr#...",
		"..##rr#..#rr##..",
		"..####....####..",
		"................",
	}
	gruntB = frame{
		"................",
		".....######.....",
		"...##RRRRRR##...",
		"..#RRRRRRRRRR#..",
		"..#RRwwRRwwRR#..",
		"..#RRwkRRwkRR#..",
		"..#RRRRRRRRRR#..",
		"..#rRkkkkkkRr#..",
		"..#rRkwkwkwRr#..",
		"..#rrRkkkkRrr#..",
		"..#rrrrrrrrrr#..",
		"...#rrrrrrrr#...",
		"...#rr####rr#...",
		"...#rr#..#rr#...",
		"...###....###...",
		"................",
	}
	runnerA = frame{
		"....####....",
		"...#YYYY#...",
		"..#YYYYYY#..",
		".#YYwwYYww#.",
		".#YYkwYYkw#.",
		".#YYYYYYYY#.",
		".#yYYYYYYy#.",
		".#yyYkkYyy#.",
		"..#yyyyyy#..",
		"..#yyyyyy#..",
		"...#yyyy#...",
		"...#y##y#...",
		"..##....##..",
		"............",
	}
	runnerB = frame{
		"....####....",
		"...#YYYY#...",
		"..#YYYYYY#..",
		".#YYwwYYww#.",
		".#YYkwYYkw#.",
		".#YYYYYYYY#.",
		".#yYYYYYYy#.",
		".#yyYkkYyy#.",
		"..#yyyyyy#..",
		"..#yyyyyy#..",
		"...#yyyy#...",
		"...#y##y#...",
		"...##..##...",
		"............",
	}
)

// enemySheet places the enemies' frames side by side, left to right. A flash frame is
// the silhouette of its enemy's first frame, drawn when a swing hits.
var enemySheet = []struct {
	rows  frame
	flash bool
	ticks int
	clip  string
}{
	{rows: gruntA, ticks: 10, clip: "grunt"},
	{rows: gruntB, ticks: 10, clip: "grunt"},
	{rows: runnerA, ticks: 6, clip: "runner"},
	{rows: runnerB, ticks: 6, clip: "runner"},
	{rows: gruntA, flash: true, ticks: 1, clip: "grunt_flash"},
	{rows: runnerA, flash: true, ticks: 1, clip: "runner_flash"},
}

// sheetBounds returns where each frame of enemySheet sits and the size of the sheet.
func sheetBounds() (rects []image.Rectangle, size image.Point) {
	for _, f := range enemySheet {
		w, h := len(f.rows[0]), len(f.rows)
		rects = append(rects, image.Rect(size.X, 0, size.X+w, h))
		size = image.Pt(size.X+w, max(size.Y, h))
	}
	return rects, size
}

// paint draws rows through the Pixel Art Maker's pencil, one stroke per pixel.
func paint(tb testing.TB, doc *pixelart.Document, origin image.Point, rows frame, silhouette bool) {
	tb.Helper()
	for y, row := range rows {
		for x := range len(row) {
			ink, ok := palette[row[x]]
			if !ok {
				continue
			}
			if silhouette {
				ink = color.NRGBA{R: 255, G: 255, B: 255, A: 255}
			}
			if !doc.Begin(origin.Add(image.Pt(x, y)), ink) {
				tb.Fatalf("pencil rejected (%d, %d)", x, y)
			}
			doc.Commit()
		}
	}
}

func enemiesPNG(tb testing.TB) []byte {
	tb.Helper()
	rects, size := sheetBounds()
	doc, err := pixelart.New(size)
	if err != nil {
		tb.Fatal(err)
	}
	for i, f := range enemySheet {
		paint(tb, doc, rects[i].Min, f.rows, f.flash)
	}
	data, err := doc.ExportPNG()
	if err != nil {
		tb.Fatal(err)
	}
	return data
}

// floorPNG draws a 32 × 16 diamond tile with a lighter rim and a sparse speckle.
func floorPNG(tb testing.TB) []byte {
	tb.Helper()
	doc, err := pixelart.New(image.Pt(32, 16))
	if err != nil {
		tb.Fatal(err)
	}
	base := color.NRGBA{R: 46, G: 62, B: 80, A: 255}
	rim := color.NRGBA{R: 60, G: 80, B: 102, A: 255}
	speck := color.NRGBA{R: 53, G: 71, B: 92, A: 255}
	for y := range 16 {
		for x := range 32 {
			// Distance from the center in half-tile units, scaled by 64 to stay in integers.
			dx, dy := abs(2*x+1-32), abs(2*y+1-16)
			edge := dx*8 + dy*16 // 256 at the border of the diamond.
			if edge > 256 {
				continue
			}
			ink := base
			switch {
			case edge > 216:
				ink = rim
			case (x*3+y*5)%11 == 0:
				ink = speck
			}
			doc.Begin(image.Pt(x, y), ink)
			doc.Commit()
		}
	}
	data, err := doc.ExportPNG()
	if err != nil {
		tb.Fatal(err)
	}
	return data
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// authoredClip is a clip's name and frames, in the Sprite Clip Editor's terms.
type authoredClip struct {
	name   string
	frames []spriteformat.Frame
}

func frame4(x, y, w, h, pivotX, pivotY, ticks int) spriteformat.Frame {
	return spriteformat.Frame{
		Source: image.Rect(x, y, x+w, y+h), Pivot: image.Pt(pivotX, pivotY), Ticks: ticks,
	}
}

// withHitbox adds a hitbox to a frame. The swing's is a 24 pixel square whose center is 20 pixels
// in
// front of the pivot, which is 5/8 tile ahead of the hero with a side of 3/4 tile.
func withHitbox(f spriteformat.Frame, name string, r image.Rectangle) spriteformat.Frame {
	f.Hitboxes = append(f.Hitboxes, spriteformat.Hitbox{Name: name, Rect: r})
	return f
}

// withEvents adds events to a frame.
func withEvents(f spriteformat.Frame, names ...string) spriteformat.Frame {
	f.Events = names
	return f
}

// heroClips lists the hero's clips over the tomato sheet. A swing lasts as long as the
// rules' swing, and the dash holds the stretched pose.
var heroClips = []authoredClip{
	{
		"idle",
		[]spriteformat.Frame{frame4(0, 0, 24, 20, 12, 20, 114), frame4(24, 0, 24, 20, 12, 20, 6)},
	},
	{
		"move",
		[]spriteformat.Frame{
			withEvents(frame4(48, 2, 26, 18, 13, 18, 4), "step"),
			frame4(74, 0, 24, 24, 12, 24, 8),
			frame4(0, 0, 24, 20, 12, 20, 4),
		},
	},
	{
		"swing",
		[]spriteformat.Frame{
			frame4(
				48,
				2,
				26,
				18,
				13,
				18,
				4,
			),
			withHitbox(frame4(74, 0, 24, 24, 12, 24, 6), "hit", image.Rect(8, -12, 32, 12)),
			frame4(0, 0, 24, 20, 12, 20, 8),
		},
	},
	{"dash", []spriteformat.Frame{frame4(48, 2, 26, 18, 13, 18, 8)}},
}

// enemyClips builds the clips of enemySheet: a frame's pivot is the middle of its bottom edge.
func enemyClips() []authoredClip {
	rects, _ := sheetBounds()
	var out []authoredClip
	for i, f := range enemySheet {
		r := rects[i]
		fr := spriteformat.Frame{Source: r, Pivot: image.Pt(r.Dx()/2, r.Dy()), Ticks: f.ticks}
		if n := len(out); n > 0 && out[n-1].name == f.clip {
			out[n-1].frames = append(out[n-1].frames, fr)
			continue
		}
		out = append(out, authoredClip{f.clip, []spriteformat.Frame{fr}})
	}
	return out
}

// clipsJSON makes the sidecar for a sheet by adding the clips in the Sprite Clip Editor.
func clipsJSON(tb testing.TB, sheet []byte, clips []authoredClip) []byte {
	tb.Helper()
	var doc spriteeditor.Document
	if ok, err := doc.Open(bytes.NewReader(sheet), nil, nil); err != nil || !ok {
		tb.Fatalf("open the sheet: %v", err)
	}
	for i, c := range clips {
		if err := doc.AddClip(c.name, c.frames[0]); err != nil {
			tb.Fatalf("clip %s: %v", c.name, err)
		}
		for _, f := range c.frames[1:] {
			if err := doc.AddFrame(i, f); err != nil {
				tb.Fatalf("clip %s: %v", c.name, err)
			}
		}
	}
	data, err := doc.Export()
	if err != nil {
		tb.Fatal(err)
	}
	return data
}

// soundSettings are the Sound Maker settings of each cue.
var soundSettings = [cueCount]soundmaker.Settings{
	// The swing is a swish: noise through a band-pass whose cutoff rises.
	cueSwing: {
		Waveform:      soundmaker.Noise,
		StartHz:       440,
		EndHz:         440,
		DurationMS:    110,
		AttackMS:      2,
		ReleaseMS:     60,
		Filter:        soundmaker.Bandpass,
		CutoffStartHz: 600,
		CutoffEndHz:   3000,
		Resonance:     30,
	},
	cueDash: {
		Waveform:   soundmaker.Sine,
		StartHz:    300,
		EndHz:      900,
		DurationMS: 90,
		AttackMS:   2,
		ReleaseMS:  50,
	},
	// The hit is a thud: noise through a low-pass whose cutoff falls.
	cueHit: {
		Waveform:      soundmaker.Noise,
		StartHz:       440,
		EndHz:         440,
		DurationMS:    100,
		AttackMS:      1,
		ReleaseMS:     60,
		Filter:        soundmaker.Lowpass,
		CutoffStartHz: 2500,
		CutoffEndHz:   200,
		Resonance:     10,
	},
	cueDefeated: {
		Waveform:   soundmaker.Triangle,
		StartHz:    500,
		EndHz:      150,
		DurationMS: 220,
		AttackMS:   2,
		ReleaseMS:  140,
	},
	cueHurt: {
		Waveform:   soundmaker.Square,
		StartHz:    160,
		EndHz:      70,
		DurationMS: 250,
		AttackMS:   2,
		ReleaseMS:  150,
	},
	cueWave: {
		Waveform:   soundmaker.Triangle,
		StartHz:    440,
		EndHz:      660,
		DurationMS: 300,
		AttackMS:   10,
		ReleaseMS:  150,
	},
	cueWin: {
		Waveform:   soundmaker.Triangle,
		StartHz:    392,
		EndHz:      784,
		DurationMS: 600,
		AttackMS:   10,
		ReleaseMS:  300,
	},
	cueLose: {
		Waveform:   soundmaker.Sine,
		StartHz:    262,
		EndHz:      65,
		DurationMS: 700,
		AttackMS:   10,
		ReleaseMS:  400,
	},
}

func soundWAV(tb testing.TB, cue int) []byte {
	tb.Helper()
	doc := soundmaker.New()
	if err := doc.Apply(soundSettings[cue]); err != nil {
		tb.Fatalf("%s: %v", cueNames[cue], err)
	}
	data, err := doc.ExportWAV()
	if err != nil {
		tb.Fatalf("%s: %v", cueNames[cue], err)
	}
	return data
}

func TestArtMatchesItsSource(t *testing.T) {
	hero, err := os.ReadFile("assets/hero.png")
	if err != nil {
		t.Fatal(err)
	}
	enemies := enemiesPNG(t)
	want := map[string][]byte{
		"floor.png":    floorPNG(t),
		"enemies.png":  enemies,
		"enemies.json": clipsJSON(t, enemies, enemyClips()),
		"hero.json":    clipsJSON(t, hero, heroClips),
	}
	for cue, name := range cueNames {
		want[filepath.Join("sounds", name+".wav")] = soundWAV(t, cue)
	}
	for name, data := range want {
		path := filepath.Join("assets", name)
		if *updateArt {
			if err := os.WriteFile(path, data, 0o600); err != nil {
				t.Fatal(err)
			}
			continue
		}
		got, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, data) {
			t.Errorf("%s differs from its source; run the test with -update-art", path)
		}
	}
}

// A swing clip authored with the Sprite Clip Editor's events and hitboxes gives the rules the
// window and reach of its hitbox.
func TestSwingFromEditedClip(t *testing.T) {
	sheet, err := os.ReadFile("assets/hero.png")
	if err != nil {
		t.Fatal(err)
	}
	var doc spriteeditor.Document
	if ok, openErr := doc.Open(bytes.NewReader(sheet), nil, nil); openErr != nil || !ok {
		t.Fatalf("open the sheet: %v", openErr)
	}
	frame := frame4(0, 0, 24, 20, 12, 20, 4)
	box := image.Rect(10, -8, 34, 16)
	for _, step := range []error{
		doc.AddClip("swing", frame),
		doc.AddFrame(0, frame4(0, 0, 24, 20, 12, 20, 6)),
		doc.AddHitbox(0, 1, "hit", box),
		doc.AddFrame(0, frame4(0, 0, 24, 20, 12, 20, 8)),
	} {
		if step != nil {
			t.Fatal(step)
		}
	}
	data, err := doc.Export()
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := sprite.Decode(bytes.NewReader(sheet), bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	clip, ok := decoded.Clip("swing")
	if !ok {
		t.Fatal("the decoded sheet has no swing clip")
	}
	got, err := swingOf(clip)
	want, wantErr := arena.SwingFromClip(4, 10, box)
	if err != nil || wantErr != nil || got != want {
		t.Fatalf("swing %+v, %v; want %+v, %v", got, err, want, wantErr)
	}
}
