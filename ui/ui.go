// Package ui provides plain HUD and menu widgets drawn on an engine.Canvas
// with a font.Face. Scenes own the widgets, place them with rectangles in
// logical pixels, and call Update once per tick and Draw once per frame.
// See docs/text-and-ui.md for the behavior contract.
package ui

import (
	"image"
	"image/color"
	"math"

	"github.com/krapht-foundation/goje/engine"
	"github.com/krapht-foundation/goje/font"
)

// Style holds the colors and metrics a widget draws with. The zero value
// draws nothing visible; start from DefaultStyle and change fields.
type Style struct {
	Fill   color.NRGBA // Background of panels, buttons, menu items, and meters.
	Hot    color.NRGBA // Background of a hovered button and the selected menu item.
	Down   color.NRGBA // Background of a pressed button.
	Border color.NRGBA
	Text   color.NRGBA
	Bar    color.NRGBA // The filled part of a meter.
	// BorderWidth is drawn inside the bounds; 0 draws no border.
	BorderWidth int
	// TextScale is the integer font scale; values below 1 draw at scale 1.
	TextScale int
	// TextSize, when positive, replaces TextScale with a scale that need not be a whole number, so
	// that text can be sized to fit a box. See font.Face.DrawScaled for what that does to pixels.
	TextSize float32
	// Wrap breaks text that is wider than its widget into lines, at the widget's width less its
	// padding. Without it a long string runs past the edge. A widget that wraps centers or aligns
	// every line, and draws only the lines that fit its height.
	Wrap bool
	// Padding is the gap between the left edge and left-aligned label text.
	Padding int
}

// DefaultStyle returns light text and borders on translucent dark slate.
func DefaultStyle() Style {
	return Style{
		Fill:        color.NRGBA{R: 24, G: 28, B: 40, A: 220},
		Hot:         color.NRGBA{R: 56, G: 72, B: 108, A: 235},
		Down:        color.NRGBA{R: 92, G: 116, B: 168, A: 255},
		Border:      color.NRGBA{R: 196, G: 206, B: 228, A: 255},
		Text:        color.NRGBA{R: 255, G: 255, B: 255, A: 255},
		Bar:         color.NRGBA{R: 96, G: 200, B: 112, A: 255},
		BorderWidth: 1,
		TextScale:   1,
		Padding:     4,
	}
}

// contains is the hit test shared by every widget: a point is inside when
// Min <= p < Max on both axes, so adjacent widgets never both claim a point.
func contains(r image.Rectangle, x, y float64) bool {
	return x >= float64(r.Min.X) && x < float64(r.Max.X) && y >= float64(r.Min.Y) &&
		y < float64(r.Max.Y)
}

func pressInside(r image.Rectangle, press engine.MousePress) bool {
	return press.Valid && contains(r, press.X, press.Y)
}

func pointerInside(r image.Rectangle, pointer engine.Pointer) bool {
	return pointer.Inside && contains(r, pointer.X, pointer.Y)
}

func drawBox(canvas engine.Canvas, r image.Rectangle, fill color.NRGBA, style *Style) {
	x, y, w, h := float32(r.Min.X), float32(r.Min.Y), float32(r.Dx()), float32(r.Dy())
	canvas.Rect(x, y, w, h, fill)
	if b := float32(style.BorderWidth); b > 0 {
		canvas.Rect(x, y, w, b, style.Border)
		canvas.Rect(x, y+h-b, w, b, style.Border)
		canvas.Rect(x, y+b, b, h-2*b, style.Border)
		canvas.Rect(x+w-b, y+b, b, h-2*b, style.Border)
	}
}

// drawText draws text vertically centered in r, horizontally centered or
// starting Padding from the left edge.
func drawText(
	canvas engine.Canvas,
	face font.Face,
	r image.Rectangle,
	text string,
	centered bool,
	style *Style,
) {
	if style.Wrap || style.TextSize > 0 {
		drawScaledText(canvas, face, r, text, centered, style)
		return
	}
	width, height := face.Measure(text, style.TextScale)
	x := r.Min.X + style.Padding
	if centered {
		x = r.Min.X + (r.Dx()-width)/2
	}
	face.Draw(
		canvas,
		text,
		float32(x),
		float32(r.Min.Y+(r.Dy()-height)/2),
		style.TextScale,
		style.Text,
	)
}

// textScale is the font scale a style asks for.
func textScale(style *Style) float32 {
	if style.TextSize > 0 {
		return style.TextSize
	}
	return float32(max(style.TextScale, 1))
}

// drawScaledText is drawText for a style that wraps or sizes its text freely. Wrapped lines sit
// inside the padding, and the block is centered vertically.
func drawScaledText(
	canvas engine.Canvas,
	face font.Face,
	r image.Rectangle,
	text string,
	centered bool,
	style *Style,
) {
	scale := textScale(style)
	align := font.AlignLeft
	if centered {
		align = font.AlignCenter
	}
	if !style.Wrap {
		w, h := face.MeasureScaled(text, scale)
		x := float32(r.Min.X + style.Padding)
		if centered {
			x = float32(r.Min.X) + (float32(r.Dx())-w)/2
		}
		face.DrawScaled(canvas, text, x, float32(r.Min.Y)+(float32(r.Dy())-h)/2, scale, style.Text)
		return
	}
	box := r
	box.Min.X += style.Padding
	box.Max.X -= style.Padding
	face.DrawBlock(canvas, text, font.Block{
		Rect: box, Scale: scale, Align: align, VAlign: font.AlignMiddle, Tint: style.Text,
	})
}

// Panel is a filled, bordered rectangle behind other widgets.
type Panel struct {
	Bounds image.Rectangle
	Style  Style
}

// Contains reports whether a logical point is inside the panel.
func (p *Panel) Contains(x, y float64) bool { return contains(p.Bounds, x, y) }

// Draw paints the panel.
func (p *Panel) Draw(canvas engine.Canvas) { drawBox(canvas, p.Bounds, p.Style.Fill, &p.Style) }

// Label is one or more lines of text, vertically centered and Padding from the
// left edge of its bounds. It draws no background.
type Label struct {
	Bounds image.Rectangle
	Text   string
	Style  Style
}

// Contains reports whether a logical point is inside the label.
func (l *Label) Contains(x, y float64) bool { return contains(l.Bounds, x, y) }

// Draw paints the text.
func (l *Label) Draw(canvas engine.Canvas, face font.Face) {
	drawText(canvas, face, l.Bounds, l.Text, false, &l.Style)
}

// Button is a box with centered text that is clicked by a primary press, or
// by the south face button of a gamepad while the pointer is over it.
type Button struct {
	Bounds image.Rectangle
	Text   string
	Style  Style
	// Hot is true while the pointer is inside. Down is true while the primary
	// button, or the south face button after a gamepad click, stays held after a
	// press inside, wherever the pointer moves. Update sets both; they select
	// the fill that Draw uses.
	Hot, Down bool
	pad       padEdges
}

// Contains reports whether a logical point is inside the button.
func (b *Button) Contains(x, y float64) bool { return contains(b.Bounds, x, y) }

// Update reads one tick of input and reports whether a primary press landed
// inside the button this tick, or the south face button of a gamepad was
// pressed while the pointer was inside.
func (b *Button) Update(in engine.Input) (clicked bool) {
	pressed, held := b.pad.next(&in)
	b.Hot = pointerInside(b.Bounds, in.Pointer)
	clicked = pressInside(b.Bounds, in.PrimaryPress) || (b.Hot && pressed&padSouth != 0)
	b.Down = (b.Down || clicked) && (in.PrimaryHeld || held&padSouth != 0)
	return clicked
}

// Draw paints the box with the Down, Hot, or Fill color, in that priority,
// and the centered text.
func (b *Button) Draw(canvas engine.Canvas, face font.Face) {
	fill := b.Style.Fill
	switch {
	case b.Down:
		fill = b.Style.Down
	case b.Hot:
		fill = b.Style.Hot
	}
	drawBox(canvas, b.Bounds, fill, &b.Style)
	drawText(canvas, face, b.Bounds, b.Text, true, &b.Style)
}

// Menu is a vertical list of items that divide its bounds into equal rows of
// Bounds.Dy() / len(Items) pixels; leftover pixels at the bottom belong to no
// item. Selected is the highlighted item, which the scene may set. With
// RowHeight a menu has rows of a fixed height and scrolls when its items do not
// fit; with Icon or DrawItem a row holds more than a label.
type Menu struct {
	Bounds   image.Rectangle
	Items    []string
	Selected int
	Style    Style
	Keys     MenuKeys
	// RowHeight is the height of a row. At 0 the rows divide Bounds.Dy() equally among the items. A
	// positive value fixes the height, and a menu with more rows than Bounds.Dy() holds shows a
	// window of them that scrolls, as Offset and Scroll describe.
	RowHeight int
	// Offset is the first visible item of a scrolling menu. A value out of range acts as the nearest
	// edge. Update scrolls to show the selection when it changes and by the mouse wheel over the
	// menu, and Scroll scrolls by hand.
	Offset int
	// ActivateOnRelease makes a primary press or a tap only select the item under it, and the
	// release activate it, when the release is over the item that was pressed. A press that is
	// released elsewhere, outside the menu, or after a drag that DragScroll took, activates
	// nothing, and so does a gesture that a second finger joined. The zero value activates on
	// the press tick. Enter and the gamepad are not affected.
	ActivateOnRelease bool
	// DragScroll lets a press inside the menu followed by a move of at least DragScrollDistance
	// pixels up or down scroll the rows with the pointer or the first finger: the rows follow it
	// without inertia, and moving it back restores the rows. Drag stops at the first and the
	// last item. Such a drag is not a tap, so it never activates on release. With DragScroll
	// but without ActivateOnRelease the press itself still activates, so a menu that scrolls by
	// touch sets both. A second finger cancels the gesture. The zero value has no drag scrolling.
	DragScroll bool
	// Icon, when set, draws the icon of an item into a square at the left of its row, as tall as
	// the row less the padding on both sides. The label is then centered in the rest of the row.
	Icon func(canvas engine.Canvas, item int, r image.Rectangle)
	// DrawItem, when set, draws every visible row itself, in place of the label and the Icon, after
	// the menu draws the row's highlight. r is the whole row, and selected says whether it is the
	// selected one. A level card or a settings row with a value draws its content here.
	DrawItem func(canvas engine.Canvas, face font.Face, item int, r image.Rectangle, selected bool)
	pointer  engine.Pointer
	pad      padEdges
	repeater engine.Repeater
	press    menuPress
	wheel    int32 // Wheel units that did not yet make a whole notch.
	seen     int   // The selection that scrolling last followed, plus one.
}

// Contains reports whether a logical point is inside the menu.
func (m *Menu) Contains(x, y float64) bool { return contains(m.Bounds, x, y) }

// Update reads one tick of input. Arrow Up and Arrow Down presses move the
// selection and wrap around, as do the up and down directions of a gamepad's
// D-pad or left stick, the pointer selects the item under it when it moves,
// and Enter, a gamepad's south face button, or a primary press on an item
// activates it. It returns the activated item, or -1, and whether Escape or a
// gamepad's east face button was pressed. A press wins over Enter in the same
// tick. A menu without items activates nothing. Keys changes the keyboard
// keys and makes a held arrow repeat; its zero value is the keys above.
func (m *Menu) Update(in engine.Input) (activated int, cancelled bool) {
	pad, _ := m.pad.next(&in)
	keyUp, keyDown, keyAccept, keyCancel := m.Keys.step(&m.repeater, &in)
	activated = -1
	cancelled = keyCancel || pad&padEast != 0
	count := len(m.Items)
	if count == 0 {
		return activated, cancelled
	}
	m.Selected = min(max(m.Selected, 0), count-1)
	m.scrollWheel(&in)
	if keyUp || pad&padUp != 0 {
		m.Selected = (m.Selected + count - 1) % count
	}
	if keyDown || pad&padDown != 0 {
		m.Selected = (m.Selected + 1) % count
	}
	released := m.gesture(&in)
	// Hover only on movement, so a resting pointer does not undo arrow keys.
	if in.Pointer != m.pointer {
		m.pointer = in.Pointer
		if item := m.item(
			in.Pointer.X,
			in.Pointer.Y,
		); in.Pointer.Inside && item >= 0 && !m.press.dragging &&
			!released.dragged {
			m.Selected = item
		}
	}
	if keyAccept || pad&padSouth != 0 {
		activated = m.Selected
	}
	if in.PrimaryPress.Valid {
		if item := m.item(in.PrimaryPress.X, in.PrimaryPress.Y); item >= 0 {
			m.Selected = item
			if !m.ActivateOnRelease {
				activated = item
			}
		}
	}
	if released.item >= 0 {
		activated = released.item
	}
	m.follow()
	return activated, cancelled
}

// Gamepad inputs that widgets act on, as bits of a padEdges state.
const (
	padUp uint8 = 1 << iota
	padDown
	padSouth
	padEast
)

// stickStep is how far, of 127, the left stick must lean to count as a
// direction. Each lean past it is one step, however long it is held.
const stickStep = 64

// padEdges turns the gamepad state of each tick into press edges, which Input
// does not carry for pads. It ORs every connected pad. The first update only
// records the state, so a button still held from before the widget was made,
// such as the press that opened a menu, does not act on it.
type padEdges struct {
	held   uint8
	primed bool
}

// next returns the inputs that went down this tick and those that are down.
func (p *padEdges) next(in *engine.Input) (pressed, held uint8) {
	for _, pad := range in.Gamepads {
		if pad.Buttons.Has(engine.GamepadUp) || pad.LeftY <= -stickStep {
			held |= padUp
		}
		if pad.Buttons.Has(engine.GamepadDown) || pad.LeftY >= stickStep {
			held |= padDown
		}
		if pad.Buttons.Has(engine.GamepadSouth) {
			held |= padSouth
		}
		if pad.Buttons.Has(engine.GamepadEast) {
			held |= padEast
		}
	}
	if p.primed {
		pressed = held &^ p.held
	}
	p.held, p.primed = held, true
	return pressed, held
}

// Meter is a horizontal bar filled from the left by Fraction, such as health.
type Meter struct {
	Bounds image.Rectangle
	// Fraction is clamped to 0–1; NaN draws an empty bar.
	Fraction float64
	Style    Style
}

// Contains reports whether a logical point is inside the meter.
func (m *Meter) Contains(x, y float64) bool { return contains(m.Bounds, x, y) }

// Draw paints the bordered background and the filled part inside the border.
func (m *Meter) Draw(canvas engine.Canvas) {
	drawBox(canvas, m.Bounds, m.Style.Fill, &m.Style)
	inner := m.Bounds.Inset(max(m.Style.BorderWidth, 0))
	fraction := m.Fraction
	if math.IsNaN(fraction) {
		fraction = 0
	}
	width := float32(inner.Dx()) * float32(min(max(fraction, 0), 1))
	canvas.Rect(float32(inner.Min.X), float32(inner.Min.Y), width, float32(inner.Dy()), m.Style.Bar)
}
