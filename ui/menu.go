package ui

import (
	"image"
	"math"

	"github.com/krapht-foundation/goje/engine"
	"github.com/krapht-foundation/goje/font"
)

// visible is the number of rows that show at once: every item, or with a RowHeight as many as
// Bounds holds, at least one.
func (m *Menu) visible() int {
	n := len(m.Items)
	if m.RowHeight > 0 {
		return min(n, max(m.Bounds.Dy()/m.RowHeight, 1))
	}
	return n
}

// offset is Offset limited to the values that start a full window.
func (m *Menu) offset() int { return min(max(m.Offset, 0), len(m.Items)-m.visible()) }

func (m *Menu) rowHeight() int {
	if m.RowHeight > 0 {
		return m.RowHeight
	}
	return max(m.Bounds.Dy()/len(m.Items), 1)
}

// item returns the item at a logical point, or -1.
func (m *Menu) item(x, y float64) int {
	if len(m.Items) == 0 || !contains(m.Bounds, x, y) {
		return -1
	}
	if row := int(y-float64(m.Bounds.Min.Y)) / m.rowHeight(); row < m.visible() {
		return row + m.offset()
	}
	return -1
}

// Scroll moves the window of a menu that has more rows than it shows by rows rows, which may be
// negative, stops at the first and the last item, and returns the new Offset. It does nothing
// for a menu that shows every item.
func (m *Menu) Scroll(rows int) int {
	m.Offset = min(max(m.offset()+rows, 0), len(m.Items)-m.visible())
	return m.Offset
}

// scrollWheel scrolls one row per notch of the wheel while the pointer is over the menu, and
// keeps the fractions of a smooth wheel. Scrolling away from the user shows earlier rows.
func (m *Menu) scrollWheel(in *engine.Input) {
	if in.Wheel.Y == 0 || !in.Pointer.Inside || !contains(m.Bounds, in.Pointer.X, in.Pointer.Y) {
		return
	}
	m.wheel += in.Wheel.Y
	rows := m.wheel / engine.WheelNotch
	m.wheel -= rows * engine.WheelNotch
	before := m.offset()
	if after := m.Scroll(-int(rows)); rows != 0 && after == before {
		m.wheel = 0 // At an edge, a leftover fraction is not a debt.
	}
}

// follow scrolls to the selected item when the selection is not the one that scrolling last
// followed, so that the wheel can scroll the selection out of view and it stays out until it
// changes.
func (m *Menu) follow() {
	if m.seen == m.Selected+1 {
		return
	}
	m.seen = m.Selected + 1
	off, vis := m.offset(), m.visible()
	if m.Selected < off {
		off = m.Selected
	} else if m.Selected >= off+vis {
		off = m.Selected - vis + 1
	}
	m.Offset = off
}

// Fit sets the menu's height so that every row holds the tallest of its items, wrapped at the
// menu's width when the style wraps, with Padding above and below, or RowHeight when that is
// set. Every item is then visible. Call it after the items or their language change, with the
// face that will draw them. The top edge stays where it is.
func (m *Menu) Fit(face font.Face) {
	scale := textScale(&m.Style)
	width := float32(m.Bounds.Dx() - 2*m.Style.Padding)
	if !m.Style.Wrap {
		width = 0
	}
	lines := 1
	for _, text := range m.Items {
		n := 0
		for range face.Wrap(text, width, scale) {
			n++
		}
		lines = max(lines, n)
	}
	row := int(math.Ceil(float64(float32(lines*face.LineHeight())*scale))) + 2*m.Style.Padding
	if m.RowHeight > 0 {
		row = m.RowHeight
	}
	m.Bounds.Max.Y = m.Bounds.Min.Y + row*max(len(m.Items), 1)
}

// Draw paints the menu box and each visible item as a row with centered text, the selected one
// with the Hot color. A menu that scrolls also draws a bar at its right edge, in the Border
// color, whose length and place show the window over the items.
func (m *Menu) Draw(canvas engine.Canvas, face font.Face) {
	drawBox(canvas, m.Bounds, m.Style.Fill, &m.Style)
	if len(m.Items) == 0 {
		return
	}
	height, off, vis := m.rowHeight(), m.offset(), m.visible()
	for i := off; i < off+vis; i++ {
		y := m.Bounds.Min.Y + (i-off)*height
		row := image.Rect(m.Bounds.Min.X, y, m.Bounds.Max.X, y+height)
		if i == m.Selected {
			// Keep the highlight inside the menu's border.
			r := row.Intersect(m.Bounds.Inset(max(m.Style.BorderWidth, 0)))
			canvas.Rect(float32(r.Min.X), float32(r.Min.Y), float32(r.Dx()), float32(r.Dy()), m.Style.Hot)
		}
		switch {
		case m.DrawItem != nil:
			m.DrawItem(canvas, face, i, row, i == m.Selected)
		case m.Icon != nil:
			pad := max(m.Style.Padding, 0)
			side := height - 2*pad
			x := row.Min.X + max(m.Style.BorderWidth, 0) + pad
			if side > 0 {
				m.Icon(canvas, i, image.Rect(x, y+pad, x+side, y+pad+side))
			}
			row.Min.X = x + max(side, 0) + pad
			drawText(canvas, face, row, m.Items[i], true, &m.Style)
		default:
			drawText(canvas, face, row, m.Items[i], true, &m.Style)
		}
	}
	if vis < len(m.Items) {
		m.drawBar(canvas, off, vis)
	}
}

// drawBar paints the scroll bar inside the border, at the right edge.
func (m *Menu) drawBar(canvas engine.Canvas, off, vis int) {
	inner := m.Bounds.Inset(max(m.Style.BorderWidth, 0))
	n, h := len(m.Items), min(vis*m.rowHeight(), inner.Dy())
	thumb := max(h*vis/n, 1)
	top := inner.Min.Y + (h-thumb)*off/(n-vis)
	canvas.Rect(float32(inner.Max.X-2), float32(top), 2, float32(thumb), m.Style.Border)
}

// DragScrollDistance is how far, in logical pixels, a press on a Menu with DragScroll must move up
// or down before it scrolls the rows and stops being a tap.
const DragScrollDistance = 6

// menuPress is the pointer gesture in progress: a press inside the menu that has not been
// released, with the state that drag scrolling needs.
type menuPress struct {
	active   bool
	dragging bool
	item     int     // The item under the press, or -1.
	y        float64 // The press position.
	offset   int     // Offset at the press.
}

// menuRelease is what the gesture of one tick ended in: the item a release activates, or -1, and
// whether the gesture was a drag.
type menuRelease struct {
	item    int
	dragged bool
}

// gesture follows a press from its tick to its release for ActivateOnRelease and DragScroll. A
// short tap can bring the press and the release in one tick. A second finger or a lost focus
// (a tick with the button up and no release edge) cancels the gesture.
func (m *Menu) gesture(in *engine.Input) (r menuRelease) {
	r.item = -1
	if !m.ActivateOnRelease && !m.DragScroll {
		return r
	}
	if in.PrimaryPress.Valid {
		m.press = menuPress{}
		if contains(m.Bounds, in.PrimaryPress.X, in.PrimaryPress.Y) {
			m.press = menuPress{
				active: true, item: m.item(in.PrimaryPress.X, in.PrimaryPress.Y),
				y: in.PrimaryPress.Y, offset: m.offset(),
			}
		}
	}
	if !m.press.active {
		return r
	}
	if in.Touches[1].Active || (!in.PrimaryHeld && !in.PrimaryRelease.Valid) {
		m.press = menuPress{}
		return r
	}
	if m.DragScroll && in.PrimaryHeld && in.Pointer.Inside {
		dy := in.Pointer.Y - m.press.y
		if m.press.dragging || math.Abs(dy) >= DragScrollDistance {
			m.press.dragging = true
			m.Offset = min(
				max(m.press.offset-int(dy/float64(m.rowHeight())), 0),
				len(m.Items)-m.visible(),
			)
		}
	}
	if in.PrimaryRelease.Valid {
		r.dragged = m.press.dragging
		if !r.dragged && m.ActivateOnRelease && m.press.item >= 0 &&
			m.item(in.PrimaryRelease.X, in.PrimaryRelease.Y) == m.press.item {
			r.item = m.press.item
		}
		m.press = menuPress{}
	}
	return r
}
