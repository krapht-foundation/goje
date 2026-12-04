package ui_test

import (
	"image"
	"slices"
	"testing"

	"github.com/krapht-foundation/goje/font"
	"github.com/krapht-foundation/goje/ui"
)

func TestColumnAndRowDivideTheSpace(t *testing.T) {
	t.Parallel()
	r := image.Rect(10, 20, 110, 220)
	got := ui.Column(r, 4, ui.Fixed(30), ui.Flex(1), ui.Fixed(20), ui.Flex(3))
	// 200 − 12 of gaps − 50 fixed leaves 138 for weights 1 and 3: 34 and 103, and the odd pixel
	// goes first.
	want := []image.Rectangle{
		image.Rect(
			10,
			20,
			110,
			50,
		),
		image.Rect(10, 54, 110, 89),
		image.Rect(10, 93, 110, 113),
		image.Rect(10, 117, 110, 220),
	}
	if !slices.Equal(got, want) {
		t.Errorf("column = %v, want %v", got, want)
	}
	row := ui.Row(r, 0, ui.Flex(1), ui.Flex(1), ui.Flex(1))
	if row[0].Dx()+row[1].Dx()+row[2].Dx() != 100 || row[0].Dy() != 200 ||
		row[1].Min.X != row[0].Max.X {
		t.Errorf("row = %v", row)
	}
}

func TestLayoutNeverLeavesItsRectangle(t *testing.T) {
	t.Parallel()
	r := image.Rect(0, 0, 50, 50)
	for _, parts := range [][]ui.Part{
		{ui.Fixed(30), ui.Fixed(30), ui.Flex(1)},
		{ui.Fixed(-5), ui.Flex(-2), ui.Flex(0)},
		{},
	} {
		for _, rect := range append(ui.Column(r, 3, parts...), ui.Row(r, 3, parts...)...) {
			if !rect.In(r) && !rect.Empty() {
				t.Errorf("%v is outside %v for %v", rect, r, parts)
			}
		}
	}
	if got := ui.Column(r, 3, ui.Fixed(-5), ui.Flex(0)); got[0].Dy() != 0 || got[1].Dy() != 0 {
		t.Errorf("unusable parts got space: %v", got)
	}
}

func TestWrappedTextStaysInsideItsWidgetAndSplitsLines(t *testing.T) {
	t.Parallel()
	face := font.Builtin() // 6 pixel advance, 8 pixel lines.
	style := ui.DefaultStyle()
	style.Wrap = true
	style.Padding = 4
	b := ui.Button{
		Bounds: image.Rect(0, 0, 80, 60),
		Text:   "Lanjutkan permainan yang tersimpan",
		Style:  style,
	}
	r := &recorder{}
	b.Draw(r, face)
	if len(r.glyphs) == 0 {
		t.Fatal("drew no text")
	}
	lines := map[float32]bool{}
	for _, g := range r.glyphs {
		if g.x < 4 || g.x+g.w > 76 || g.y < 0 || g.y+g.h > 60 {
			t.Fatalf("glyph %+v is outside the padded button", g)
		}
		lines[g.y] = true
	}
	if len(lines) < 3 {
		t.Errorf("a 72 pixel line holds 12 glyphs; the text drew on %d lines", len(lines))
	}
	// Unwrapped, the same text runs past the right edge. That is what Wrap prevents.
	style.Wrap = false
	b.Style = style
	r.reset()
	b.Draw(r, face)
	last := r.glyphs[len(r.glyphs)-1]
	if last.x+last.w <= 80 {
		t.Error("the unwrapped text fit, so the test does not show wrapping")
	}
}

func TestTextSizeScalesGlyphsFreely(t *testing.T) {
	t.Parallel()
	style := ui.DefaultStyle()
	style.TextSize = 1.5
	l := ui.Label{Bounds: image.Rect(0, 0, 100, 40), Text: "ab", Style: style}
	r := &recorder{}
	l.Draw(r, font.Builtin())
	if len(r.glyphs) != 2 || r.glyphs[0].w != 9 || r.glyphs[0].h != 13.5 {
		t.Errorf("glyphs = %+v, want 9 × 13.5 cells", r.glyphs)
	}
}

func TestMenuFitGrowsRowsToHoldWrappedItems(t *testing.T) {
	t.Parallel()
	face := font.Builtin()
	style := ui.DefaultStyle()
	style.Wrap = true
	style.Padding = 4
	m := ui.Menu{
		Bounds: image.Rect(10, 10, 90, 20),
		Items:  []string{"Mulai", "Lanjutkan permainan yang tersimpan", "Keluar"},
		Style:  style,
	}
	m.Fit(face)
	// 72 pixels hold 12 glyphs, so the long item wraps to 4 lines of 9 pixels, plus 4 above and
	// below.
	if got, want := m.Bounds.Dy(), 3*(4*9+8); got != want || m.Bounds.Min.Y != 10 {
		t.Errorf("fitted to height %d from %d, want %d", got, m.Bounds.Min.Y, want)
	}
	r := &recorder{}
	m.Draw(r, face)
	for _, g := range r.glyphs {
		if g.y < 10 || g.y+g.h > float32(m.Bounds.Max.Y) {
			t.Fatalf("glyph %+v is outside the fitted menu %v", g, m.Bounds)
		}
	}
	style.Wrap = false
	m.Style = style
	m.Fit(face)
	if got := m.Bounds.Dy(); got != 3*(9+8) {
		t.Errorf("without wrapping each row is one line: height %d", got)
	}
}
