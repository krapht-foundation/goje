package font

import (
	"image"
	"image/color"
	"iter"
	"unicode/utf8"

	"github.com/krapht-foundation/goje/engine"
)

// Align places each line of a block between its left and right edges.
type Align uint8

// The horizontal alignments of a block.
const (
	AlignLeft Align = iota
	AlignCenter
	AlignRight
)

// VAlign places the lines of a block between its top and bottom edges.
type VAlign uint8

// The vertical alignments of a block.
const (
	AlignTop VAlign = iota
	AlignMiddle
	AlignBottom
)

// DrawScaled is Draw with a scale that need not be a whole number, for text sized to fit a box
// or to animate. Each glyph cell is drawn scale times its sheet size with nearest-neighbor
// sampling, so a scale that is not a whole number gives glyph pixels of uneven widths. Whole
// numbers keep the pixels crisp. A scale that is not positive and finite draws at scale 1.
func (f Face) DrawScaled(canvas engine.Canvas, text string, x, y, scale float32, tint color.NRGBA) {
	scale = sane(scale)
	for i := 0; ; {
		line, _, next, more := f.nextLine(text, i, 0, scale, false)
		f.drawLine(canvas, line, x, y, scale, tint)
		if !more {
			return
		}
		i, y = next, y+float32(f.cell.Y)*scale
	}
}

// MeasureScaled is Measure for a scale that need not be a whole number.
func (f Face) MeasureScaled(text string, scale float32) (width, height float32) {
	scale = sane(scale)
	lines := 0
	for i := 0; ; lines++ {
		_, w, next, more := f.nextLine(text, i, 0, scale, false)
		width = max(width, w)
		if !more {
			return width, float32(lines+1) * float32(f.cell.Y) * scale
		}
		i = next
	}
}

// Wrap yields the lines that text breaks into when no line may be wider than maxWidth logical
// pixels at the scale, and the width of each. A line breaks after a space or a hyphen, at the last
// one that fits, and a word wider than maxWidth breaks between two runes. Spaces that end a line
// are dropped from it and from its width, and spaces that start a wrapped line are skipped. A
// newline always breaks, and text that ends with one yields a last empty line, as Measure counts
// it. A maxWidth that is not positive turns wrapping off. A glyph wider than maxWidth stands alone
// on a line. Every yielded line is a slice of text, and nothing is allocated.
func (f Face) Wrap(text string, maxWidth, scale float32) iter.Seq2[string, float32] {
	scale = sane(scale)
	return func(yield func(string, float32) bool) {
		for i := 0; ; {
			line, w, next, more := f.nextLine(text, i, maxWidth, scale, true)
			if !yield(line, w) || !more {
				return
			}
			i = next
		}
	}
}

// Block is a box of wrapped, aligned text for DrawBlock.
type Block struct {
	// Rect is the box in logical pixels. Text wraps at its width and stops at its height.
	Rect image.Rectangle
	// Scale is the size of a glyph cell relative to its sheet, as in DrawScaled.
	Scale  float32
	Align  Align
	VAlign VAlign
	Tint   color.NRGBA
	// MaxLines limits the lines drawn when it is positive.
	MaxLines int
}

// DrawBlock wraps text to the width of the block, aligns it, and draws the lines that fit in its
// height, or the first MaxLines of them. It returns how many lines it drew and whether it left
// text out, so that a game can shrink the text, widen the box, or show a scroll cue. Only the
// lines drawn count toward vertical alignment. It allocates nothing.
func (f Face) DrawBlock(canvas engine.Canvas, text string, b Block) (lines int, truncated bool) {
	scale := sane(b.Scale)
	lineHeight := float32(f.cell.Y) * scale
	room := int(float32(b.Rect.Dy()) / lineHeight)
	if b.MaxLines > 0 {
		room = min(room, b.MaxLines)
	}
	width := float32(b.Rect.Dx())
	for i := 0; ; {
		if lines == room {
			return f.drawLines(canvas, text, b, scale, lines), i < len(text)
		}
		_, _, next, more := f.nextLine(text, i, width, scale, true)
		lines++
		if !more {
			return f.drawLines(canvas, text, b, scale, lines), false
		}
		i = next
	}
}

// drawLines draws the first n lines of the block and returns n.
func (f Face) drawLines(canvas engine.Canvas, text string, b Block, scale float32, n int) int {
	lineHeight := float32(f.cell.Y) * scale
	y := float32(b.Rect.Min.Y)
	switch free := float32(b.Rect.Dy()) - float32(n)*lineHeight; b.VAlign {
	case AlignMiddle:
		y += free / 2
	case AlignBottom:
		y += free
	case AlignTop:
	}
	for i, drawn := 0, 0; drawn < n; drawn++ {
		line, w, next, _ := f.nextLine(text, i, float32(b.Rect.Dx()), scale, true)
		x := float32(b.Rect.Min.X)
		switch free := float32(b.Rect.Dx()) - w; b.Align {
		case AlignCenter:
			x += free / 2
		case AlignRight:
			x += free
		case AlignLeft:
		}
		f.drawLine(canvas, line, x, y, scale, b.Tint)
		i, y = next, y+lineHeight
	}
	return n
}

// sane returns a scale that Draw may use.
func sane(scale float32) float32 {
	if scale > 0 && scale < 1e6 {
		return scale
	}
	return 1
}

// drawLine draws one line of text, with no newlines in it.
func (f Face) drawLine(canvas engine.Canvas, line string, x, y, scale float32, tint color.NRGBA) {
	width, height := float32(f.cell.X)*scale, float32(f.cell.Y)*scale
	for i := 0; i < len(line); {
		r, size := utf8.DecodeRuneInString(line[i:])
		i += size
		glyph := f.glyph(r, size)
		if glyph >= 0 {
			corner := f.origin.Add(image.Pt(glyph%f.columns*f.cell.X, glyph/f.columns*f.cell.Y))
			canvas.ImageTinted(
				image.Rectangle{Min: corner, Max: corner.Add(f.cell)},
				x,
				y,
				width,
				height,
				tint,
			)
		}
		x += float32(f.advance(glyph)) * scale
	}
}

// nextLine finds the line of text that starts at byte i. It returns the line without its trailing
// spaces when trim is set, the line's width, where the next line starts, and whether there is a
// next line. A
// maxWidth that is not positive never wraps.
func (f Face) nextLine(
	text string,
	i int,
	maxWidth, scale float32,
	trim bool,
) (line string, width float32, next int, more bool) {
	start := i
	var w float32 // Advance of text[start:i], spaces included.
	breakAt := -1 // Where a wrap may happen: after a space or hyphen.
	trimmed := func(end int) (string, float32) {
		s := text[start:end]
		for trim && s != "" && s[len(s)-1] == ' ' {
			s = s[:len(s)-1]
		}
		return s, f.width(s, scale)
	}
	for i < len(text) {
		r, size := utf8.DecodeRuneInString(text[i:])
		if r == '\n' {
			line, width = trimmed(i)
			return line, width, i + size, true
		}
		adv := float32(f.advance(f.glyph(r, size))) * scale
		if maxWidth > 0 && r != ' ' && w+adv > maxWidth && i > start {
			end := i
			if breakAt > start {
				end = breakAt
			}
			line, width = trimmed(end)
			next = end
			for next < len(text) && text[next] == ' ' {
				next++
			}
			return line, width, next, true
		}
		w += adv
		i += size
		if r == ' ' || r == '-' {
			breakAt = i
		}
	}
	line, width = trimmed(len(text))
	return line, width, len(text), false
}

// width is the total advance of a line at a scale.
func (f Face) width(line string, scale float32) float32 {
	var w float32
	for i := 0; i < len(line); {
		r, size := utf8.DecodeRuneInString(line[i:])
		i += size
		w += float32(f.advance(f.glyph(r, size))) * scale
	}
	return w
}
