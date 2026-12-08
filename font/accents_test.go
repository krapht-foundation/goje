package font_test

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"

	"github.com/krapht-foundation/goje/font"
	"github.com/krapht-foundation/goje/locale"
)

// The authored font below stands in for a game's own sheet with accented Latin letters. Its
// glyphs are the built-in ones moved down to make room for marks, so the art is a test fixture
// and not a design; what it checks is the format, the layout, and the decoding of UTF-8.
const (
	accentFirst = 0x20
	accentLast  = 0x17f // The end of Latin Extended-A, which holds Turkish ğ, ı, İ, ş, and Ş.
	accentCols  = 16
	accentW     = 6
	accentH     = 12
	accentRise  = 3 // Rows above the built-in glyph, for marks over capitals.
)

type glyphSpec struct {
	base rune
	mark string
}

// accented lists the glyphs that the authored sheet draws besides ASCII. The rest of the range
// is left blank, as a font in progress is.
var accented = map[rune]glyphSpec{
	'à': {'a', "grave"}, 'á': {'a', "acute"}, 'â': {'a', "circumflex"}, 'ç': {'c', "cedilla"},
	'è': {'e', "grave"}, 'é': {'e', "acute"}, 'ê': {'e', "circumflex"}, 'î': {'i', "circumflex"},
	'ï': {'i', "diaeresis"}, 'í': {'i', "acute"}, 'ñ': {'n', "tilde"}, 'ó': {'o', "acute"},
	'ô': {'o', "circumflex"}, 'ö': {'o', "diaeresis"}, 'ú': {'u', "acute"}, 'ù': {'u', "grave"},
	'û': {'u', "circumflex"}, 'ü': {'u', "diaeresis"}, 'É': {'E', "acute"}, 'À': {'A', "grave"},
	'Ç': {'C', "cedilla"}, 'Ñ': {'N', "tilde"}, 'Ö': {'O', "diaeresis"}, 'Ü': {'U', "diaeresis"},
	'¿': {'?', "flip"}, '¡': {'!', "flip"},
	'ı': {'i', "dotless"}, 'İ': {'I', "dot"}, 'ğ': {'g', "breve"}, 'Ğ': {'G', "breve"},
	'ş': {'s', "cedilla"}, 'Ş': {'S', "cedilla"},
}

// marks are texel positions in a cell.
var marks = map[string][][2]int{
	"grave":      {{1, 1}, {2, 2}},
	"acute":      {{3, 1}, {2, 2}},
	"circumflex": {{2, 0}, {1, 1}, {3, 1}},
	"diaeresis": {
		{1, 1},
		{3, 1},
	},
	"tilde":   {{0, 2}, {1, 1}, {2, 1}, {3, 2}},
	"breve":   {{1, 1}, {2, 2}, {3, 1}},
	"dot":     {{2, 1}},
	"cedilla": {{2, accentRise + 7}, {1, accentRise + 8}},
}

// authoredFont returns the PNG and the JSON of a proportional font for U+0020 to U+017F.
func authoredFont(tb testing.TB) (pngData []byte, metadata string) {
	tb.Helper()
	count := accentLast - accentFirst + 1
	rows := (count + accentCols - 1) / accentCols
	sheet := image.NewNRGBA(image.Rect(0, 0, accentCols*accentW, rows*accentH))
	builtin := font.Builtin()
	white := color.NRGBA{255, 255, 255, 255}
	ink := func(r rune, x, y int) bool {
		n := int(r) - 32
		_, _, _, a := builtin.Image().At(n%16*6+x, n/16*9+y).RGBA()
		return a != 0
	}
	advances := make([]int, count)
	for n := range count {
		r := rune(accentFirst + n)
		spec, ok := accented[r]
		if !ok && (r < 33 || r > 126) {
			advances[n] = 4 // A space or a glyph that the sheet leaves blank.
			continue
		}
		if !ok {
			spec = glyphSpec{base: r}
		}
		cx, cy := n%accentCols*accentW, n/accentCols*accentH
		right := 0
		put := func(x, y int) {
			sheet.SetNRGBA(cx+x, cy+y, white)
			right = max(right, x)
		}
		for y := range 9 {
			for x := range 6 {
				switch {
				case !ink(spec.base, x, y):
				case spec.mark == "dotless" && y == 0:
				case spec.mark == "flip":
					put(x, accentRise+6-y)
				default:
					put(x, accentRise+y)
				}
			}
		}
		for _, p := range marks[spec.mark] {
			put(p[0], p[1])
		}
		advances[n] = right + 2
	}
	var buffer bytes.Buffer
	if err := png.Encode(&buffer, sheet); err != nil {
		tb.Fatal(err)
	}
	list := make([]string, count)
	for i, a := range advances {
		list[i] = strconv.Itoa(a)
	}
	return buffer.Bytes(), fmt.Sprintf(
		`{"version":1,"cellWidth":%d,"cellHeight":%d,"baseline":%d,"first":%d,"count":%d,"advances":[%s]}`,
		accentW,
		accentH,
		accentRise+7,
		accentFirst,
		count,
		strings.Join(list, ","),
	)
}

func authoredFace(tb testing.TB) font.Face {
	tb.Helper()
	data, metadata := authoredFont(tb)
	face, err := font.Decode(bytes.NewReader(data), strings.NewReader(metadata))
	if err != nil {
		tb.Fatal(err)
	}
	return face
}

// localeTable has four languages whose text has accents: French and Spanish with the usual
// ones, Turkish with the dotted and dotless i, and Indonesian, which is ASCII, beside them.
const localeTable = `{"version":1,"default":"en","locales":{
 "en":{"menu.resume":"Resume the game","hud.hint":"Press Escape to pause, then choose where to go next.","hud.wave":"Wave {0} of {1}"},
 "fr":{"menu.resume":"Reprendre la partie","hud.hint":"Appuyez sur Échap pour mettre en pause, puis choisissez où aller. Ça démarre à côté de l'île, près du château.","hud.wave":"Vague {0} sur {1}"},
 "es":{"menu.resume":"Reanudar la partida","hud.hint":"¡Pulsa Esc para pausar! ¿Dónde quieres ir después? El niño está sentado junto al camión, así que no te preocupes.","hud.wave":"Oleada {0} de {1}"},
 "id":{"menu.resume":"Lanjutkan permainan","hud.hint":"Tekan Esc untuk jeda, lalu pilih tujuan berikutnya di peta.","hud.wave":"Gelombang {0} dari {1}"},
 "tr":{"menu.resume":"Oyuna devam et","hud.hint":"Duraklatmak için Esc tuşuna bas, ardından ışık ve ağaç gibi yerleri seç. İstanbul'a ğ ve ş ile ulaşırsın.","hud.wave":"Dalga {0} / {1}"}}}`

func localeStrings(tb testing.TB) map[string][]string {
	tb.Helper()
	table, err := locale.Decode(strings.NewReader(localeTable))
	if err != nil {
		tb.Fatal(err)
	}
	out := map[string][]string{}
	for _, tag := range table.Locales() {
		for _, key := range []string{"menu.resume", "hud.hint"} {
			out[tag] = append(out[tag], table.Get(tag, key))
		}
		out[tag] = append(out[tag], table.Format(tag, "hud.wave", "3", "5"))
	}
	return out
}

func TestAccentedFontIsAcceptedByTheDecoder(t *testing.T) {
	face := authoredFace(t)
	if face.First() != accentFirst || face.Count() != accentLast-accentFirst+1 || face.Monospaced() {
		t.Fatalf(
			"face covers %#x with %d glyphs, monospaced %t",
			face.First(),
			face.Count(),
			face.Monospaced(),
		)
	}
	if bounds := face.Image().
		Bounds(); bounds.Dx() > font.MaxPNGAxis ||
		bounds.Dy() > font.MaxPNGAxis {
		t.Fatalf("sheet %v exceeds the %d pixel axis", bounds, font.MaxPNGAxis)
	}
}

// TestAccentedTextDrawsEveryRuneOnceWithItsOwnGlyph is the check that UTF-8 text reaches the
// right cells: each rune is one glyph, no accented letter falls back to '?', and the advances
// add up to what Measure reports.
func TestAccentedTextDrawsEveryRuneOnceWithItsOwnGlyph(t *testing.T) {
	face := authoredFace(t)
	for tag, texts := range localeStrings(t) {
		for _, text := range texts {
			for _, scale := range []int{1, 3} {
				var rec recorder
				face.Draw(&rec, text, 0, 0, scale, red)
				runes := []rune(text)
				if len(rec.calls) != len(runes) {
					t.Fatalf("%s %q: %d glyphs drawn for %d runes", tag, text, len(rec.calls), len(runes))
				}
				x := float32(0)
				for i, r := range runes {
					n := int(r - face.First())
					want := image.Pt(n%accentCols*accentW, n/accentCols*accentH)
					if got := rec.calls[i].source.Min; got != want {
						t.Fatalf("%s %q: rune %q drew the cell at %v, want %v", tag, text, r, got, want)
					}
					if rec.calls[i].x != x {
						t.Fatalf("%s %q: rune %q at x %v, want %v", tag, text, r, rec.calls[i].x, x)
					}
					x += float32(advance(t, face, r) * scale)
				}
				if width, _ := face.Measure(text, scale); float32(width) != x {
					t.Fatalf("%s %q: Measure width %d, advances sum to %v", tag, text, width, x)
				}
			}
		}
	}
}

// advance is the advance of a glyph, read through the one-glyph measure.
func advance(t *testing.T, face font.Face, r rune) int {
	t.Helper()
	width, _ := face.Measure(string(r), 1)
	return width
}

// TestAccentedWrapNeverSplitsARune wraps every string at many widths, with widths that force a
// break inside an accented word, and checks that no line breaks a rune, none is wider than the
// box unless a single glyph is, and no rune is lost.
func TestAccentedWrapNeverSplitsARune(t *testing.T) {
	face := authoredFace(t)
	for tag, texts := range localeStrings(t) {
		for _, text := range texts {
			for _, scale := range []float32{1, 2, 1.5} {
				for maxWidth := float32(7); maxWidth < 220; maxWidth += 11 {
					var all []rune
					for line, width := range face.Wrap(text, maxWidth, scale) {
						if !utf8.ValidString(line) {
							t.Fatalf("%s %q at %v: line %q is not valid UTF-8", tag, text, maxWidth, line)
						}
						if measured, _ := face.MeasureScaled(line, scale); measured != width {
							t.Fatalf("%s %q: line %q width %v, measured %v", tag, text, line, width, measured)
						}
						if width > maxWidth && utf8.RuneCountInString(line) > 1 {
							t.Fatalf("%s %q: line %q is %v wide in a box of %v", tag, text, line, width, maxWidth)
						}
						all = append(all, []rune(strings.ReplaceAll(line, " ", ""))...)
					}
					want := []rune(strings.ReplaceAll(text, " ", ""))
					if !slices.Equal(all, want) {
						t.Fatalf(
							"%s at %v: wrapped runes %q, want %q",
							tag,
							maxWidth,
							string(all),
							string(want),
						)
					}
				}
			}
		}
	}
}

// TestTurkishDottedAndDotlessAreDistinct checks the four i glyphs against one another, and the
// case mapping that Turkish text needs, which the font does not do: strings.ToUpper maps i to
// I, and only unicode.TurkishCase maps it to İ.
func TestTurkishDottedAndDotlessAreDistinct(t *testing.T) {
	face := authoredFace(t)
	cell := func(r rune) []color.NRGBA {
		n := int(r - face.First())
		x, y := n%accentCols*accentW, n/accentCols*accentH
		pixels := make([]color.NRGBA, 0, accentW*accentH)
		for dy := range accentH {
			for dx := range accentW {
				pixels = append(pixels, color.NRGBAModel.Convert(face.Image().At(x+dx, y+dy)).(color.NRGBA))
			}
		}
		return pixels
	}
	for _, pair := range []string{"iı", "iI", "Iİ", "ıI", "ıİ", "ie", "éè", "én", "gğ", "sş", "cç", "uü", "oö", "?¿", "!¡"} {
		a, size := utf8.DecodeRuneInString(pair)
		b, _ := utf8.DecodeRuneInString(pair[size:])
		if slices.Equal(cell(a), cell(b)) {
			t.Errorf("glyphs %q and %q have the same pixels", a, b)
		}
	}
	if got := strings.ToUpperSpecial(unicode.TurkishCase, "ışık iğne"); got != "IŞIK İĞNE" {
		t.Fatalf("Turkish upper case = %q", got)
	}
	if got := strings.ToUpper("iğne"); got != "IĞNE" {
		t.Fatalf(
			"default upper case = %q: it drops the dot, which is why Turkish text needs unicode.TurkishCase",
			got,
		)
	}
	var rec recorder
	face.Draw(&rec, strings.ToUpperSpecial(unicode.TurkishCase, "iğne"), 0, 0, 1, red)
	if n := int(
		'İ' - face.First(),
	); rec.calls[0].source.Min != image.Pt(
		n%accentCols*accentW,
		n/accentCols*accentH,
	) {
		t.Fatalf("upper case of i drew %v, not the cell of İ", rec.calls[0].source.Min)
	}
}

func BenchmarkWrapLocaleParagraph(b *testing.B) {
	face := authoredFace(b)
	text := localeStrings(b)["fr"][1]
	b.ReportAllocs()
	for b.Loop() {
		for range face.Wrap(text, 90, 1) {
		}
	}
}
