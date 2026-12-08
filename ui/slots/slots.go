// Package slots is a grid of item slots for a hotbar and a backpack: a highlighted selection, an
// icon and a stack count in each slot, number labels, hit testing, selection by click or tap,
// drag and drop between slots, and keyboard and gamepad stepping. The guide is docs/lifesim.md
// and the contract is specs/slots-v1.md.
//
// A Grid holds only presentation state: the selection it was given, a drag in progress, and the
// last pointer position. It never holds items. The game owns the bag, so it answers the Icon and
// Count callbacks, applies a reported Move itself, and keeps the Grid out of its hash and its
// snapshot. Update and Draw allocate nothing.
package slots

import (
	"image"
	"image/color"

	"github.com/krapht-foundation/goje/engine"
	"github.com/krapht-foundation/goje/font"
	"github.com/krapht-foundation/goje/ui"
)

// DragDistance is how far, in logical pixels, the pointer must move from the press before a press
// on a slot becomes a drag. A shorter movement is a click or a tap.
const DragDistance = 4

// MaxShown is the largest stack count drawn in full. A larger count draws as "99+", so that a
// huge count never runs out of its slot.
const MaxShown = 99

// stickStep is how far, of 127, the left stick must lean to step the selection, as in ui.Menu.
const stickStep = 64

const (
	edgeUp uint8 = 1 << iota
	edgeDown
	edgeLeft
	edgeRight
)

var digits = [10]string{"0", "1", "2", "3", "4", "5", "6", "7", "8", "9"}

// Grid is a rows-by-columns arrangement of Count slots numbered row by row from 0. Fill in the
// fields and call Update once per tick and Draw once per frame.
type Grid struct {
	// Origin is the upper-left corner of the first slot.
	Origin image.Point
	// Cols is the number of slots in a row. A value below 1 is 1.
	Cols int
	// Count is the number of slots. A value below 1 means no slots: nothing draws and nothing is hit.
	Count int
	// Cell is the size of one slot. A slot with no area is never drawn or hit.
	Cell image.Point
	// Spacing is the space between neighbouring slots. A negative value is 0.
	Spacing int
	// HotbarRows is the number of leading rows that form the hotbar, and Gap is the extra space
	// between them and the rows after them. With either at 0, the rows are evenly spaced.
	HotbarRows, Gap int
	// NumberLabels is how many leading slots show their one-based number at the upper left. A
	// hotbar of nine slots uses 9.
	NumberLabels int
	// Selected is the highlighted slot. The game sets it, usually from its bag, and Update and
	// Step change it. A value outside 0 to Count-1 highlights nothing.
	Selected int
	// Drag turns on drag and drop between slots.
	Drag bool
	// Style gives the colors. Fill is an empty slot, Hot is the selected and the hovered slot,
	// Border is the slot border and the number labels, and Text is the border of the selected slot
	// and the stack counts. TextScale is the scale of the labels.
	Style ui.Style
	// Icon draws the item in slot i into r, which is the whole slot. It is not called for a slot
	// that is being dragged, and its drawing is the game's: usually one atlas rectangle. A nil
	// Icon draws no icons.
	Icon func(canvas engine.Canvas, slot int, r image.Rectangle)
	// Stack returns the stack count of slot i. A count of 1 or less draws nothing. A nil Stack
	// draws no counts.
	Stack func(slot int) int

	hot      int // The hovered slot plus one, so that the zero value is no slot.
	from     int // The slot a press started on plus one, or 0.
	dragging bool
	pressX   float64
	pressY   float64
	pointer  engine.Pointer
	held     uint8
	primed   bool
}

// Result is what one Update saw.
type Result struct {
	// Select is the slot that a press selected this tick, or -1.
	Select int
	// Moved is true when a drag ended on another slot. From and To are then the two slots, and
	// the game decides whether to swap, merge, or refuse. Both are -1 otherwise.
	Moved    bool
	From, To int
}

func (g *Grid) cols() int { return max(g.Cols, 1) }

func (g *Grid) pitch() (px, py int) {
	s := max(g.Spacing, 0)
	return g.Cell.X + s, g.Cell.Y + s
}

// gap is the extra space after the hotbar rows; a negative Gap is 0.
func (g *Grid) gap() int { return max(g.Gap, 0) }

func (g *Grid) rows() int {
	if g.Count < 1 {
		return 0
	}
	return (g.Count + g.cols() - 1) / g.cols()
}

// Rect returns the bounds of slot i, or the empty rectangle for an i outside 0 to Count-1.
func (g *Grid) Rect(i int) image.Rectangle {
	if i < 0 || i >= g.Count || g.Cell.X < 1 || g.Cell.Y < 1 {
		return image.Rectangle{}
	}
	px, py := g.pitch()
	row, col := i/g.cols(), i%g.cols()
	y := g.Origin.Y + row*py
	if g.HotbarRows > 0 && row >= g.HotbarRows {
		y += g.gap()
	}
	x := g.Origin.X + col*px
	return image.Rect(x, y, x+g.Cell.X, y+g.Cell.Y)
}

// At returns the slot under a logical point, or -1. The spacing and the gap belong to no slot, and
// a point is inside a slot when Min <= point < Max on both axes, as for every ui widget.
func (g *Grid) At(x, y float64) int {
	if g.Count < 1 || g.Cell.X < 1 || g.Cell.Y < 1 {
		return -1
	}
	px, py := g.pitch()
	lx, ly := x-float64(g.Origin.X), y-float64(g.Origin.Y)
	// The negated comparisons also reject NaN, and the upper bounds keep the integer
	// conversions below in range for any finite input.
	if !(lx >= 0 && ly >= 0) || lx >= float64(g.cols()*px) || ly >= float64(g.rows()*py+g.gap()) {
		return -1
	}
	col, cx := int(lx)/px, int(lx)%px
	iy := int(ly)
	if hot := g.HotbarRows * py; g.HotbarRows > 0 && iy >= hot {
		if iy < hot+g.gap() {
			return -1
		}
		iy -= g.gap()
	}
	row, cy := iy/py, iy%py
	if cx >= g.Cell.X || cy >= g.Cell.Y {
		return -1
	}
	if i := row*g.cols() + col; i < g.Count {
		return i
	}
	return -1
}

// Step moves the selection by dx columns and dy rows and returns the new selection. It stops at
// the edges of the grid and does not wrap. Moving down from a column that the last, partial row
// lacks lands on the last slot. A selection outside the grid first becomes slot 0. A grid
// without slots returns -1.
func (g *Grid) Step(dx, dy int) int {
	if g.Count < 1 {
		return -1
	}
	cols := g.cols()
	s := min(max(g.Selected, 0), g.Count-1)
	row, col := s/cols, min(max(s%cols+dx, 0), cols-1)
	row = min(max(row+dy, 0), g.rows()-1)
	g.Selected = min(row*cols+col, g.Count-1)
	return g.Selected
}

// Navigate steps the selection with the arrow keys that went down this tick and with the D-pad and
// left stick of every connected gamepad, one step for each press, and returns the new selection
// or -1 when nothing moved. It is separate from Update so that a game can use the arrows for
// something else while the grid is only a hotbar. Its gamepad state is the grid's own, so the
// first call after the grid is made only records a direction that is already held.
func (g *Grid) Navigate(in engine.Input) int {
	var held uint8
	for _, pad := range in.Gamepads {
		if pad.Buttons.Has(engine.GamepadUp) || pad.LeftY <= -stickStep {
			held |= edgeUp
		}
		if pad.Buttons.Has(engine.GamepadDown) || pad.LeftY >= stickStep {
			held |= edgeDown
		}
		if pad.Buttons.Has(engine.GamepadLeft) || pad.LeftX <= -stickStep {
			held |= edgeLeft
		}
		if pad.Buttons.Has(engine.GamepadRight) || pad.LeftX >= stickStep {
			held |= edgeRight
		}
	}
	var pressed uint8
	if g.primed {
		pressed = held &^ g.held
	}
	g.held, g.primed = held, true
	dx, dy := 0, 0
	if in.Pressed.Has(engine.KeyArrowLeft) || pressed&edgeLeft != 0 {
		dx--
	}
	if in.Pressed.Has(engine.KeyArrowRight) || pressed&edgeRight != 0 {
		dx++
	}
	if in.Pressed.Has(engine.KeyArrowUp) || pressed&edgeUp != 0 {
		dy--
	}
	if in.Pressed.Has(engine.KeyArrowDown) || pressed&edgeDown != 0 {
		dy++
	}
	if (dx == 0 && dy == 0) || g.Count < 1 {
		return -1
	}
	return g.Step(dx, dy)
}

// Dragging returns the slot that is being dragged and true while a drag is in progress.
func (g *Grid) Dragging() (slot int, ok bool) { return g.from - 1, g.dragging }

// Update reads one tick of input from the pointer, which the first finger drives like the mouse,
// so a tap selects as a click does. A press on a slot selects it. With Drag on, a press that then
// moves DragDistance or more starts a drag, and releasing over another slot reports a Move.
// Releasing anywhere else, on the same slot, or after the button was lost to a focus change
// cancels the drag. Other fingers are ignored. A press in a gap or outside the grid changes
// nothing, and a press that lands on a slot ends a drag that was somehow still running.
func (g *Grid) Update(in engine.Input) Result {
	res := Result{Select: -1, From: -1, To: -1}
	if in.Pointer != g.pointer {
		g.pointer = in.Pointer
		g.hot = 0
		if in.Pointer.Inside {
			g.hot = g.At(in.Pointer.X, in.Pointer.Y) + 1
		}
	}
	if in.PrimaryPress.Valid {
		g.dragging, g.from = false, 0
		if i := g.At(in.PrimaryPress.X, in.PrimaryPress.Y); i >= 0 {
			g.Selected, res.Select = i, i
			if g.Drag {
				g.from = i + 1
				g.pressX, g.pressY = in.PrimaryPress.X, in.PrimaryPress.Y
			}
		}
	}
	if g.from != 0 && !g.dragging && in.PrimaryHeld && in.Pointer.Inside {
		dx, dy := in.Pointer.X-g.pressX, in.Pointer.Y-g.pressY
		g.dragging = dx*dx+dy*dy >= DragDistance*DragDistance
	}
	if g.from != 0 && in.PrimaryRelease.Valid {
		if i := g.At(in.PrimaryRelease.X, in.PrimaryRelease.Y); g.dragging && i >= 0 && i != g.from-1 {
			res.Moved, res.From, res.To = true, g.from-1, i
		}
		g.dragging, g.from = false, 0
	} else if g.from != 0 && !in.PrimaryHeld && !in.PrimaryPress.Valid {
		g.dragging, g.from = false, 0
	}
	return res
}

// Draw paints every slot, then the dragged icon at the pointer.
func (g *Grid) Draw(canvas engine.Canvas, face font.Face) {
	scale := max(g.Style.TextScale, 1)
	for i := range max(g.Count, 0) {
		r := g.Rect(i)
		if r.Empty() {
			return
		}
		st := g.Style
		fill := st.Fill
		switch i {
		case g.Selected:
			fill, st.Border = st.Hot, st.Text
		case g.hot - 1:
			fill = st.Hot
		}
		bw := max(st.BorderWidth, 0)
		canvas.Rect(float32(r.Min.X), float32(r.Min.Y), float32(r.Dx()), float32(r.Dy()), st.Border)
		if inner := r.Inset(bw); !inner.Empty() {
			canvas.Rect(
				float32(inner.Min.X),
				float32(inner.Min.Y),
				float32(inner.Dx()),
				float32(inner.Dy()),
				fill,
			)
		}
		if i < g.NumberLabels {
			drawNumber(canvas, face, i+1, r.Min.X+bw+1, r.Min.Y+bw+1, false, scale, g.Style.Border)
		}
		if g.Icon != nil && (!g.dragging || i != g.from-1) {
			g.Icon(canvas, i, r)
		}
		if g.Stack == nil {
			continue
		}
		if n := g.Stack(i); n > 1 {
			_, h := face.Measure("0", scale)
			right, y := r.Max.X-bw-1, r.Max.Y-bw-1-h
			if n > MaxShown {
				w, _ := face.Measure("+", scale)
				right -= w
				face.Draw(canvas, "+", float32(right), float32(y), scale, g.Style.Text)
			}
			drawNumber(canvas, face, n, right, y, true, scale, g.Style.Text)
		}
	}
	if g.dragging && g.Icon != nil && g.pointer.Inside {
		if r := g.Rect(g.from - 1); !r.Empty() {
			x, y := int(g.pointer.X)-r.Dx()/2, int(g.pointer.Y)-r.Dy()/2
			g.Icon(canvas, g.from-1, image.Rect(x, y, x+r.Dx(), y+r.Dy()))
		}
	}
}

// drawNumber draws n, limited to MaxShown, one digit at a time, so that no string is built. x is
// the left edge, or the right edge when right is true.
func drawNumber(
	canvas engine.Canvas, face font.Face, n, x, y int, right bool, scale int, tint color.NRGBA,
) {
	var ds [2]int // MaxShown has two digits.
	k := 0
	for v := min(n, MaxShown); v > 0; v /= 10 {
		k++
		ds[len(ds)-k] = v % 10
	}
	ds2 := ds[len(ds)-k:] // Most significant first.
	if right {
		for _, d := range ds2 {
			dw, _ := face.Measure(digits[d], scale)
			x -= dw
		}
	}
	for _, d := range ds2 {
		face.Draw(canvas, digits[d], float32(x), float32(y), scale, tint)
		dw, _ := face.Measure(digits[d], scale)
		x += dw
	}
}
