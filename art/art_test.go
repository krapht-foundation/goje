package art_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"image"
	"image/color"
	"strings"
	"testing"

	"github.com/krapht-foundation/goje/art"
	"github.com/krapht-foundation/goje/engine/autotile"
	"github.com/krapht-foundation/goje/sprite"
	"github.com/krapht-foundation/goje/tile"
)

// rows renders the alpha of a picture as text, # for opaque and . for clear.
func rows(p art.Pic) string {
	var sb strings.Builder
	for y := p.Rect.Min.Y; y < p.Rect.Max.Y; y++ {
		for x := p.Rect.Min.X; x < p.Rect.Max.X; x++ {
			if p.Pixel(x, y).A != 0 {
				sb.WriteByte('#')
			} else {
				sb.WriteByte('.')
			}
		}
		sb.WriteByte('\n')
	}
	return sb.String()
}

func TestPrimitives(t *testing.T) {
	white := art.RGB(255, 255, 255)
	p := art.NewPic(7, 7)
	p.FillDisc(1, 1, 5, 5, white)
	p.Put(-3, 2, white) // Outside: ignored.
	if got, want := rows(
		p,
	), ".......\n..###..\n.#####.\n.#####.\n.#####.\n..###..\n.......\n"; got != want {
		t.Errorf("FillDisc(1, 1, 5, 5):\n%s want\n%s", got, want)
	}
	p.Outline(art.RGB(1, 2, 3))
	if got, want := rows(
		p,
	), "..###..\n.#####.\n#######\n#######\n#######\n.#####.\n..###..\n"; got != want {
		t.Errorf("Outline:\n%s want\n%s", got, want)
	}
	if p.Pixel(0, 0) != art.Clear || p.Pixel(2, 0) != art.RGB(1, 2, 3) {
		t.Error("Outline must color only the clear pixels that touch an opaque one on a side")
	}

	l := art.NewPic(5, 4)
	l.Line(4, 3, 0, 0, white)
	if got, want := rows(l), "#....\n.##..\n...#.\n....#\n"; got != want {
		t.Errorf("Line:\n%s want\n%s", got, want)
	}

	b := art.NewPic(4, 4)
	b.FillRect(-2, 1, 4, 10, white) // Clipped on the left and bottom.
	src := art.NewPic(2, 2)
	src.Put(1, 1, art.RGB(9, 9, 9))
	b.Blit(src, 2, 0)
	if got, want := rows(b), "....\n##.#\n##..\n##..\n"; got != want {
		t.Errorf("FillRect and Blit:\n%s want\n%s", got, want)
	}
	if b.Pixel(3, 1) != art.RGB(9, 9, 9) {
		t.Error("Blit must skip transparent pixels and copy opaque ones")
	}
	b.FillRect(0, 0, 4, 4, white)
	b.Blit(src, 2, 0)
	if b.Pixel(2, 0) != white || b.Pixel(3, 1) != art.RGB(9, 9, 9) {
		t.Error("Blit must leave what is below a transparent pixel and replace it below an opaque one")
	}
}

func TestColors(t *testing.T) {
	a, b := art.RGB(0, 100, 255), art.RGB(255, 100, 0)
	for _, c := range []struct {
		name      string
		got, want color.NRGBA
	}{
		{"hex", art.Hex(0x1234ab), art.RGB(0x12, 0x34, 0xab)},
		{"shade up clamps", art.Shade(a, 30), color.NRGBA{R: 30, G: 130, B: 255, A: 255}},
		{"shade down clamps", art.Shade(color.NRGBA{R: 10, G: 20, B: 30, A: 7}, -15), color.NRGBA{G: 5, B: 15, A: 7}},
		{"mix 0", art.Mix(a, b, 0), a},
		{"mix 256", art.Mix(a, b, 256), b},
		{"mix over range", art.Mix(a, b, 999), b},
		{"mix below range", art.Mix(a, b, -4), a},
		{"mix half", art.Mix(a, b, 128), art.RGB(128, 100, 128)},
		{"mix alpha", art.Mix(art.Clear, a, 128), color.NRGBA{R: 0, G: 50, B: 128, A: 128}},
	} {
		if c.got != c.want {
			t.Errorf("%s = %v, want %v", c.name, c.got, c.want)
		}
	}
}

func TestHash(t *testing.T) {
	// Pinned values: a change of the noise changes every picture that uses it.
	for _, c := range []struct{ x, y, salt, want int }{
		{0, 0, 0, 0}, {1, 0, 0, 214}, {0, 1, 0, 37}, {5, 7, 3, 241}, {-1, -1, 9, 40},
	} {
		if got := art.Hash(c.x, c.y, c.salt); got != c.want {
			t.Errorf("Hash(%d, %d, %d) = %d, want %d", c.x, c.y, c.salt, got, c.want)
		}
	}
	var seen [256]bool
	for i := range 4096 {
		seen[art.Hash(i%64, i/64, 1)] = true
	}
	for v, ok := range seen {
		if !ok {
			t.Fatalf("Hash never gave %d over 4096 cells: the noise is not spread over 0 to 255", v)
		}
	}
}

func TestFromRows(t *testing.T) {
	red := art.RGB(200, 0, 0)
	p := art.FromRows([]string{"R.R", " R", "..."}, map[byte]color.NRGBA{'R': red, '.': art.Clear})
	if p.Rect.Dx() != 3 || p.Rect.Dy() != 3 {
		t.Fatalf("size = %v, want 3 × 3", p.Rect)
	}
	if got, want := rows(p), "#.#\n.#.\n...\n"; got != want {
		t.Errorf("rows:\n%s want\n%s", got, want)
	}
	defer func() {
		if recover() == nil {
			t.Error("a character that is not in the palette must panic")
		}
	}()
	art.FromRows([]string{"RX"}, map[byte]color.NRGBA{'R': red})
}

func TestAutotile47Layout(t *testing.T) {
	const size = 5
	// Each tile is filled with the mask it is asked for, so that the position of every
	// variant in the sheet is checked against autotile.Rect and autotile.Variant.
	calls := 0
	sheet, err := art.Autotile47(size, func(p art.Pic, mask uint8) {
		if v := autotile.Variant(mask); v != calls {
			t.Errorf("call %d got the mask %d of variant %d", calls, mask, v)
		}
		if p.Pixel(0, 0).A != 0 {
			t.Error("the tile must start clear")
		}
		calls++
		p.FillRect(0, 0, size, size, color.NRGBA{R: mask, A: 255})
	})
	if err != nil || calls != autotile.Count {
		t.Fatalf("Autotile47 = %v after %d calls, want nil after %d", err, calls, autotile.Count)
	}
	if got, want := sheet.Rect, image.Rect(0, 0, autotile.Columns*size, 6*size); got != want {
		t.Fatalf("sheet is %v, want %v", got, want)
	}
	for v := range autotile.Count {
		mask, _ := autotile.Canonical(v)
		r := autotile.Rect(v, size)
		for _, pt := range []image.Point{r.Min, r.Max.Sub(image.Pt(1, 1))} {
			if got := sheet.Pixel(pt.X, pt.Y); got.R != mask || got.A != 255 {
				t.Errorf("variant %d at %v is %v, want mask %d", v, pt, got, mask)
			}
		}
	}
	if sheet.Pixel(autotile.Columns*size-1, 6*size-1).A != 0 {
		t.Error("the 48th place must stay clear")
	}

	// The loader that games use must accept the PNG.
	data, err := sheet.PNG()
	if err != nil {
		t.Fatal(err)
	}
	set, err := tile.DecodeSquareSet(bytes.NewReader(data), size, size)
	if err != nil {
		t.Fatalf("tile.DecodeSquareSet: %v", err)
	}
	if set.Variant(46) != autotile.Rect(46, size) {
		t.Errorf(
			"SquareSet places variant 46 at %v, Rect at %v",
			set.Variant(46),
			autotile.Rect(46, size),
		)
	}
	for _, bad := range []int{0, -1, art.MaxTile + 1} {
		if _, err := art.Autotile47(bad, func(art.Pic, uint8) {}); err == nil {
			t.Errorf("Autotile47(%d) must fail", bad)
		}
	}
}

func TestPackRoundTrip(t *testing.T) {
	frame := func(w, h int, c color.NRGBA) art.Pic {
		p := art.NewPic(w, h)
		p.FillRect(0, 0, w, h, c)
		return p
	}
	red, green, blue := art.RGB(255, 0, 0), art.RGB(0, 255, 0), art.RGB(0, 0, 255)
	sheet, err := art.Pack(
		20,
		art.Clip{
			Name:   "walk",
			Frames: []art.Pic{frame(8, 6, red), frame(8, 6, green)},
			Pivot:  image.Pt(4, 6),
			Ticks:  5,
		},
		art.Clip{Name: "idle", Frames: []art.Pic{frame(10, 9, blue)}, Pivot: image.Pt(5, 9), Ticks: 60},
	)
	if err != nil {
		t.Fatal(err)
	}
	// Two 8-wide frames and a gutter fill 17 of 20 pixels, so the 10-wide frame starts a row
	// below the 6-high ones, after another gutter.
	if got, want := sheet.Image.Rect, image.Rect(0, 0, 20, 7+9); got != want {
		t.Fatalf("sheet is %v, want %v", got, want)
	}
	data, err := sheet.Image.PNG()
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := sprite.Decode(bytes.NewReader(data), bytes.NewReader(sheet.JSON))
	if err != nil {
		t.Fatalf("sprite.Decode: %v\n%s", err, sheet.JSON)
	}
	for _, c := range []struct {
		name  string
		i     int
		src   image.Rectangle
		pivot image.Point
		ticks int
		color color.NRGBA
	}{
		{"walk", 0, image.Rect(0, 0, 8, 6), image.Pt(4, 6), 5, red},
		{"walk", 1, image.Rect(9, 0, 17, 6), image.Pt(4, 6), 5, green},
		{"idle", 0, image.Rect(0, 7, 10, 16), image.Pt(5, 9), 60, blue},
	} {
		clip, ok := loaded.Clip(c.name)
		if !ok {
			t.Fatalf("no clip %q", c.name)
		}
		f := clip.Frame(c.i)
		if f.Source != c.src || f.Pivot != c.pivot || f.Ticks != c.ticks {
			t.Errorf(
				"%s[%d] = %v pivot %v ticks %d, want %v %v %d",
				c.name,
				c.i,
				f.Source,
				f.Pivot,
				f.Ticks,
				c.src,
				c.pivot,
				c.ticks,
			)
		}
		if got := sheet.Image.Pixel(f.Source.Min.X, f.Source.Min.Y); got != c.color {
			t.Errorf("%s[%d] starts with %v, want %v", c.name, c.i, got, c.color)
		}
	}
}

func TestPackRejects(t *testing.T) {
	f := art.NewPic(8, 8)
	for _, c := range []struct {
		name  string
		width int
		clip  art.Clip
	}{
		{"frame wider than the sheet", 4, art.Clip{Name: "a", Frames: []art.Pic{f}, Ticks: 1}},
		{"no ticks", 16, art.Clip{Name: "a", Frames: []art.Pic{f}}},
		{"bad name", 16, art.Clip{Name: "A b", Frames: []art.Pic{f}, Ticks: 1}},
		{"pivot outside", 16, art.Clip{Name: "a", Frames: []art.Pic{f}, Pivot: image.Pt(9, 0), Ticks: 1}},
		{"no frames", 16, art.Clip{Name: "a", Ticks: 1}},
		{"no pixels", 16, art.Clip{Name: "a", Frames: []art.Pic{{}}, Ticks: 1}},
		{"sheet over 512", 513, art.Clip{Name: "a", Frames: []art.Pic{f}, Ticks: 1}},
	} {
		if _, err := art.Pack(c.width, c.clip); err == nil {
			t.Errorf("%s: Pack must fail", c.name)
		}
	}
	if _, err := art.Pack(16); err == nil {
		t.Error("Pack without clips must fail")
	}
}

// generate draws a small terrain sheet and a sprite sheet with the noise and the primitives.
// It must give the same bytes on every target.
func generate(t *testing.T) (terrain []byte, sprites art.Sheet) {
	t.Helper()
	dirt, edge := art.Hex(0xc9a468), art.Hex(0x6b4f2e)
	sheet, err := art.Autotile47(16, func(p art.Pic, mask uint8) {
		for y := range 16 {
			for x := range 16 {
				c := dirt
				if art.Hash(x, y, 7) < 40 {
					c = art.Shade(dirt, -18)
				}
				p.Put(x, y, c)
			}
		}
		if mask&autotile.N == 0 {
			p.FillRect(0, 0, 16, 2, edge)
		}
		if mask&autotile.E == 0 {
			p.FillRect(14, 0, 2, 16, edge)
		}
		if mask&autotile.S == 0 {
			p.FillRect(0, 14, 16, 2, edge)
		}
		if mask&autotile.W == 0 {
			p.FillRect(0, 0, 2, 16, edge)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	terrain, err = sheet.PNG()
	if err != nil {
		t.Fatal(err)
	}
	frames := make([]art.Pic, 0, 2)
	for i := range 2 {
		p := art.NewPic(12, 12)
		p.FillDisc(1, 2+i, 10, 8, art.Mix(art.Hex(0xe85a8a), art.Hex(0xf2f2f2), 64*i))
		p.Line(0, 11, 11, 11, edge)
		p.Outline(art.RGB(20, 20, 30))
		frames = append(frames, p)
	}
	sprites, err = art.Pack(
		64,
		art.Clip{Name: "blob", Frames: frames, Pivot: image.Pt(6, 12), Ticks: 20},
	)
	if err != nil {
		t.Fatal(err)
	}
	return terrain, sprites
}

func sum(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:8]) }

// The pinned hashes are the same on native, WebAssembly, and linux/amd64. The pixel hash is
// the one that must never change for a given drawing; the PNG hash also moves with the Go
// release's compress/flate, and is re-pinned when a toolchain upgrade changes it.
func TestGolden(t *testing.T) {
	terrain, sprites := generate(t)
	spritesPNG, err := sprites.Image.PNG()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ name, got, want string }{
		{"terrain PNG", sum(terrain), "7ad3900643277ecf"},
		{"sprites PNG", sum(spritesPNG), "a54d3b827b8c93de"},
		{"sprites JSON", sum(sprites.JSON), "597d27b1cfcfe1d7"},
	} {
		if c.got != c.want {
			t.Errorf("%s hash = %s, want %s", c.name, c.got, c.want)
		}
	}
	again, _ := generate(t)
	if !bytes.Equal(again, terrain) {
		t.Error("two runs gave different bytes")
	}
}
