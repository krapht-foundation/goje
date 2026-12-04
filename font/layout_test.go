package font_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/krapht-foundation/goje/font"
)

type wrapped struct {
	text  string
	width float32
}

func wrap(face font.Face, text string, maxWidth, scale float32) []wrapped {
	var out []wrapped
	for line, w := range face.Wrap(text, maxWidth, scale) {
		out = append(out, wrapped{line, w})
	}
	return out
}

func TestWrapBreaksAtSpacesAndHyphensAndHardBreaksLongWords(t *testing.T) {
	face := font.Builtin() // Every glyph advances 6 pixels.
	for name, c := range map[string]struct {
		text     string
		maxWidth float32
		scale    float32
		want     []wrapped
	}{
		"fits":              {"hello", 30, 1, []wrapped{{"hello", 30}}},
		"words":             {"hello world foo", 66, 1, []wrapped{{"hello world", 66}, {"foo", 18}}},
		"drops spaces":      {"ab   cd", 12, 1, []wrapped{{"ab", 12}, {"cd", 12}}},
		"leading spaces":    {"  ab", 60, 1, []wrapped{{"  ab", 24}}},
		"newline":           {"a\nbb\n\nc", 600, 1, []wrapped{{"a", 6}, {"bb", 12}, {"", 0}, {"c", 6}}},
		"trailing newline":  {"a\n", 600, 1, []wrapped{{"a", 6}, {"", 0}}},
		"empty":             {"", 60, 1, []wrapped{{"", 0}}},
		"hyphen":            {"well-known", 36, 1, []wrapped{{"well-", 30}, {"known", 30}}},
		"long word":         {"abcdefghij", 24, 1, []wrapped{{"abcd", 24}, {"efgh", 24}, {"ij", 12}}},
		"long word in line": {"ab cdefghij", 24, 1, []wrapped{{"ab", 12}, {"cdef", 24}, {"ghij", 24}}},
		"no limit":          {"a b c d e f", 0, 1, []wrapped{{"a b c d e f", 66}}},
		"negative limit":    {"a b", -5, 1, []wrapped{{"a b", 18}}},
		"scale":             {"ab cd", 24, 2, []wrapped{{"ab", 24}, {"cd", 24}}},
		"bad scale":         {"ab cd", 12, 0, []wrapped{{"ab", 12}, {"cd", 12}}},
		"glyph wider":       {"abc", 3, 1, []wrapped{{"a", 6}, {"b", 6}, {"c", 6}}},
		"multibyte":         {"é é", 6, 1, []wrapped{{"é", 6}, {"é", 6}}},
	} {
		if got := wrap(face, c.text, c.maxWidth, c.scale); !slices.Equal(got, c.want) {
			t.Errorf("%s: %q wraps to %v, want %v", name, c.text, got, c.want)
		}
	}
}

func TestEveryWrappedLineFitsAndNoTextIsLost(t *testing.T) {
	face := font.Builtin()
	const text = "The quick brown fox jumps over the lazy dog, again and again - well-known pangrams everywhere!"
	for width := float32(6); width < 400; width += 7 {
		var joined []string
		for line, w := range face.Wrap(text, width, 1) {
			if w > width && len([]rune(line)) > 1 {
				t.Fatalf("width %v: line %q is %v wide", width, line, w)
			}
			joined = append(joined, line)
		}
		// The words survive in order, with only spaces dropped at the breaks.
		got := strings.Join(strings.Fields(strings.Join(joined, "")), "")
		if want := strings.Join(strings.Fields(text), ""); got != want {
			t.Fatalf("width %v lost text: %q", width, got)
		}
	}
}

func TestMeasureScaledAgreesWithMeasure(t *testing.T) {
	face := font.Builtin()
	for _, text := range []string{"", "a", "hello\nworld!", "x\n\ny ", "é?"} {
		w, h := face.Measure(text, 3)
		fw, fh := face.MeasureScaled(text, 3)
		if float32(w) != fw || float32(h) != fh {
			t.Errorf("%q: Measure %d×%d, MeasureScaled %v×%v", text, w, h, fw, fh)
		}
	}
	if w, h := face.MeasureScaled("ab\nc", 1.5); w != 18 || h != 27 {
		t.Errorf("1.5 scale measures %v×%v, want 18×27", w, h)
	}
}

func TestDrawScaledDrawsFractionalCells(t *testing.T) {
	r := &recorder{}
	font.Builtin().DrawScaled(r, "ab", 10, 20, 1.5, red)
	if len(r.calls) != 2 || r.calls[0].w != 9 || r.calls[0].h != 13.5 || r.calls[1].x != 19 ||
		r.calls[1].y != 20 {
		t.Errorf("calls = %+v", r.calls)
	}
}

func TestDrawBlockAlignsAndTruncates(t *testing.T) {
	face := font.Builtin()
	block := font.Block{Scale: 1, Tint: red}
	block.Rect.Max.X, block.Rect.Max.Y = 60, 40
	xs := func(b font.Block, text string) (xs, ys []float32, lines int, cut bool) {
		r := &recorder{}
		lines, cut = face.DrawBlock(r, text, b)
		for _, c := range r.calls {
			xs, ys = append(xs, c.x), append(ys, c.y)
		}
		return xs, ys, lines, cut
	}
	// "ab cd" at width 60 is one 30 pixel line.
	for align, want := range map[font.Align]float32{font.AlignLeft: 0, font.AlignCenter: 15, font.AlignRight: 30} {
		b := block
		b.Align = align
		if x, _, _, _ := xs(b, "ab cd"); x[0] != want {
			t.Errorf("align %d starts at %v, want %v", align, x[0], want)
		}
	}
	for valign, want := range map[font.VAlign]float32{font.AlignTop: 0, font.AlignMiddle: 15.5, font.AlignBottom: 31} {
		b := block
		b.VAlign = valign
		if _, y, _, _ := xs(b, "ab"); y[0] != want {
			t.Errorf("valign %d starts at %v, want %v", valign, y[0], want)
		}
	}
	// Four lines of 9 pixels fit in 40 pixels and a fifth does not: the box holds four.
	long := strings.Repeat("abcdefghij ", 6) // Wraps to one word per line at width 60.
	if _, _, lines, cut := xs(block, long); lines != 4 || !cut {
		t.Errorf("drew %d lines, cut %v; want 4 and true", lines, cut)
	}
	b := block
	b.MaxLines = 2
	if _, ys, lines, cut := xs(b, long); lines != 2 || !cut || ys[len(ys)-1] != 9 {
		t.Errorf("MaxLines 2 drew %d lines, cut %v, last y %v", lines, cut, ys[len(ys)-1])
	}
	if _, _, lines, cut := xs(block, "short"); lines != 1 || cut {
		t.Errorf("short text drew %d lines, cut %v", lines, cut)
	}
	b.Rect.Max.Y = 4 // Not even one line of 9 fits.
	if x, _, lines, cut := xs(b, "text"); len(x) != 0 || lines != 0 || !cut {
		t.Errorf("a box too short for a line drew %d lines, cut %v", lines, cut)
	}
}

func TestWrappingAndBlocksAllocateNothing(t *testing.T) {
	face := font.Builtin()
	r := &discard{}
	b := font.Block{Scale: 2, Align: font.AlignCenter, VAlign: font.AlignMiddle}
	b.Rect.Max.X, b.Rect.Max.Y = 120, 80
	const text = "a fairly long sentence that must wrap over several lines in this box"
	if n := testing.AllocsPerRun(20, func() {
		face.DrawBlock(r, text, b)
		for range face.Wrap(text, 100, 1) {
		}
		face.MeasureScaled(text, 1.5)
	}); n != 0 {
		t.Errorf("allocations = %v, want 0", n)
	}
}
