package ui_test

import (
	"fmt"
	"image"
	"testing"

	"github.com/krapht-foundation/goje/engine"
	"github.com/krapht-foundation/goje/font"
	"github.com/krapht-foundation/goje/ui"
)

// longMenu is 17 rows of 15 pixels in a box of 60 pixels, so 4 rows show.
func longMenu() *ui.Menu {
	items := make([]string, 17)
	for i := range items {
		items[i] = fmt.Sprintf("Row %d", i)
	}
	return &ui.Menu{
		Bounds:    image.Rect(0, 0, 80, 60),
		Items:     items,
		RowHeight: 15,
		Style:     ui.DefaultStyle(),
	}
}

func wheel(units int32, x, y float64) engine.Input {
	return engine.Input{Pointer: pointer(x, y), Wheel: engine.Wheel{Y: units}}
}

func TestMenuRowHeightShowsAWindowAndHitsWholeListItems(t *testing.T) {
	t.Parallel()
	m := longMenu()
	m.Offset = 5
	in := engine.Input{Pointer: pointer(5, 35), PrimaryPress: press(5, 35)}
	if got, _ := m.Update(in); got != 7 || m.Selected != 7 {
		t.Fatalf("a press on the third visible row activated %d, selected %d, want 7", got, m.Selected)
	}
	// The window is 4 rows of 60 pixels, so 5 to 8 show and a point below the box is nothing.
	if got, _ := m.Update(
		engine.Input{Pointer: pointer(5, 61), PrimaryPress: press(5, 61)},
	); got != -1 {
		t.Fatalf("a press below the window activated %d", got)
	}
}

func TestMenuLeftoverPixelsOfARowHeightBelongToNoItem(t *testing.T) {
	t.Parallel()
	m := &ui.Menu{Bounds: image.Rect(0, 0, 80, 40), Items: []string{"a", "b"}, RowHeight: 15}
	if got, _ := m.Update(
		engine.Input{Pointer: pointer(5, 35), PrimaryPress: press(5, 35)},
	); got != -1 {
		t.Fatalf("the leftover pixels activated %d", got)
	}
	if got, _ := m.Update(
		engine.Input{Pointer: pointer(5, 20), PrimaryPress: press(5, 20)},
	); got != 1 {
		t.Fatalf("the second row activated %d", got)
	}
}

func TestMenuScrollsToTheSelection(t *testing.T) {
	t.Parallel()
	m := longMenu()
	down, up := engine.Input{Pressed: engine.KeyArrowDown}, engine.Input{Pressed: engine.KeyArrowUp}
	for range 5 {
		m.Update(down)
	}
	if m.Selected != 5 || m.Offset != 2 {
		t.Fatalf("selected %d at offset %d, want 5 at 2", m.Selected, m.Offset)
	}
	m.Update(up)
	m.Update(up)
	m.Update(up)
	m.Update(up)
	if m.Selected != 1 || m.Offset != 1 {
		t.Fatalf("selected %d at offset %d, want 1 at 1", m.Selected, m.Offset)
	}
	m.Selected = 0
	m.Update(up) // Wraps to the last item.
	if m.Selected != 16 || m.Offset != 13 {
		t.Fatalf("selected %d at offset %d after wrapping, want 16 at 13", m.Selected, m.Offset)
	}
	m.Update(down) // And back to the first.
	if m.Selected != 0 || m.Offset != 0 {
		t.Fatalf("selected %d at offset %d after wrapping down, want 0 at 0", m.Selected, m.Offset)
	}
}

func TestMenuWheelScrollsWithoutPullingTheSelectionBack(t *testing.T) {
	t.Parallel()
	m := longMenu()
	m.Update(engine.Input{Pointer: pointer(5, 5)}) // Selects item 0 under the pointer.
	m.Update(wheel(-3*engine.WheelNotch, 5, 5))
	if m.Offset != 3 || m.Selected != 0 {
		t.Fatalf("three notches gave offset %d, selected %d", m.Offset, m.Selected)
	}
	m.Update(engine.Input{})
	if m.Offset != 3 {
		t.Fatalf("an idle tick pulled the window back to %d", m.Offset)
	}
	m.Update(wheel(engine.WheelNotch, 5, 5)) // Away from the user: earlier rows.
	m.Update(wheel(-engine.WheelNotch, 200, 5))
	outside := wheel(-engine.WheelNotch, 5, 5)
	outside.Pointer.Inside = false
	m.Update(outside)
	if m.Offset != 2 {
		t.Fatalf("offset %d, want 2: a wheel outside the menu must not scroll", m.Offset)
	}
	for range 3 { // Three quarters of a notch each add up to two notches.
		m.Update(wheel(-90, 5, 5))
	}
	if m.Offset != 4 {
		t.Fatalf("fractions gave offset %d, want 4", m.Offset)
	}
	m.Update(wheel(-100*engine.WheelNotch, 5, 5))
	if m.Offset != 13 {
		t.Fatalf("a long scroll stopped at %d, want the last window at 13", m.Offset)
	}
	m.Update(wheel(-engine.WheelNotch-60, 5, 5)) // Pushing against the end.
	m.Update(wheel(60, 5, 5))
	if m.Offset != 13 {
		t.Fatalf("half a notch scrolled back to %d", m.Offset)
	}
	m.Update(wheel(60, 5, 5)) // The overshoot at the edge was forgotten, so this makes a notch.
	if m.Offset != 12 {
		t.Fatalf("a notch after an overshoot gave offset %d, want 12", m.Offset)
	}
}

func TestMenuScrollAndOffsetStayInRange(t *testing.T) {
	t.Parallel()
	m := longMenu()
	if m.Scroll(-3) != 0 || m.Scroll(99) != 13 || m.Scroll(-1) != 12 {
		t.Fatalf("Scroll left offset %d", m.Offset)
	}
	m.Offset = 1 << 40
	if got, _ := m.Update(
		engine.Input{Pointer: pointer(5, 5), PrimaryPress: press(5, 5)},
	); got != 13 {
		t.Fatalf("an offset past the end made the first row item %d, want 13", got)
	}
	whole := &ui.Menu{Bounds: image.Rect(0, 0, 80, 60), Items: []string{"a", "b", "c"}, Offset: 2}
	if whole.Scroll(5) != 0 {
		t.Fatal("a menu that shows every item scrolled")
	}
	var empty ui.Menu
	empty.RowHeight = 15
	if empty.Scroll(3) != 0 {
		t.Fatal("an empty menu scrolled")
	}
	empty.Update(wheel(-120, 0, 0))
}

func TestMenuDrawsOnlyTheWindowAndABarWhenItScrolls(t *testing.T) {
	t.Parallel()
	face := font.Builtin()
	m := longMenu()
	m.Offset = 13
	r := &recorder{}
	m.Draw(r, face)
	// The box, a border, and the bar; the border width is 1 so the box is two rects.
	bar := r.rects[len(r.rects)-1]
	if bar.tint != m.Style.Border || bar.w != 2 || bar.x != 77 {
		t.Fatalf("the last rect is %+v, want the bar at the right edge", bar)
	}
	if bar.y+bar.h != 59 {
		t.Fatalf("the bar of the last window ends at %v, want 59", bar.y+bar.h)
	}
	m.Offset = 0
	r.reset()
	m.Draw(r, face)
	if top := r.rects[len(r.rects)-1]; top.y != 1 {
		t.Fatalf("the bar of the first window starts at %v, want 1", top.y)
	}
	// Four labels of five glyphs each.
	if len(r.glyphs) != 4*5 {
		t.Fatalf("%d glyphs drawn, want 20", len(r.glyphs))
	}
	// A menu that holds all its rows draws no bar, with or without RowHeight.
	for _, h := range []int{0, 15} {
		fits := &ui.Menu{
			Bounds:    image.Rect(0, 0, 80, 60),
			Items:     []string{"a", "b", "c"},
			RowHeight: h,
			Style:     m.Style,
		}
		r.reset()
		fits.Draw(r, face)
		for _, got := range r.rects {
			if got.w == 2 && got.tint == m.Style.Border {
				t.Fatalf("RowHeight %d: a menu that fits drew a bar %+v", h, got)
			}
		}
	}
}

func TestMenuDrawItemReplacesTheLabel(t *testing.T) {
	t.Parallel()
	m := longMenu()
	m.Selected = 1
	var rows []image.Rectangle
	var items []int
	m.DrawItem = func(_ engine.Canvas, _ font.Face, item int, r image.Rectangle, selected bool) {
		items = append(items, item)
		rows = append(rows, r)
		if selected != (item == 1) {
			t.Errorf("item %d selected = %v", item, selected)
		}
	}
	m.Icon = func(engine.Canvas, int, image.Rectangle) { t.Error("Icon was called with DrawItem set") }
	r := &recorder{}
	m.Draw(r, font.Builtin())
	if len(items) != 4 || items[0] != 0 || items[3] != 3 || rows[2] != image.Rect(0, 30, 80, 45) {
		t.Fatalf("DrawItem was called for %v with rows %v", items, rows)
	}
	if len(r.glyphs) != 0 {
		t.Fatalf("the labels were drawn as well: %d glyphs", len(r.glyphs))
	}
}

func TestMenuIconIsASquareAtTheLeftAndTheLabelFollows(t *testing.T) {
	t.Parallel()
	m := longMenu()
	m.Items = m.Items[:2]
	m.Style.Padding = 3
	var icons []image.Rectangle
	m.Icon = func(_ engine.Canvas, item int, r image.Rectangle) { icons = append(icons, r) }
	r := &recorder{}
	m.Draw(r, font.Builtin())
	// Rows of 15 pixels with 3 of padding leave 9, after the border of 1 and the padding.
	if len(icons) != 2 || icons[1] != image.Rect(4, 18, 13, 27) {
		t.Fatalf("icons %v, want the second at (4,18)-(13,27)", icons)
	}
	for _, g := range r.glyphs {
		if g.x < 16 {
			t.Fatalf("a glyph at %v overlaps the icon column", g.x)
		}
	}
	// A row too short for an icon draws the label and no icon.
	m.RowHeight, icons = 6, icons[:0]
	m.Draw(r, font.Builtin())
	if len(icons) != 0 {
		t.Fatalf("an icon was drawn into a row without room: %v", icons)
	}
}

func TestMenuWithoutTheNewFieldsDrawsAsItDid(t *testing.T) {
	t.Parallel()
	m := ui.Menu{
		Bounds:   image.Rect(0, 0, 50, 32),
		Items:    []string{"Start", "Load", "Quit"},
		Style:    ui.DefaultStyle(),
		Selected: 1,
	}
	r := &recorder{}
	m.Draw(r, font.Builtin())
	// The border and the fill of the box, the highlight of the second row, and the glyphs.
	if len(r.rects) != 6 || r.rects[5] != (rect{1, 10, 48, 10, m.Style.Hot}) ||
		len(r.glyphs) != 5+4+4 {
		t.Fatalf("rects %+v and %d glyphs", r.rects, len(r.glyphs))
	}
}

func TestMenuFitUsesRowHeight(t *testing.T) {
	t.Parallel()
	m := longMenu()
	m.Fit(font.Builtin())
	if m.Bounds.Dy() != 17*15 {
		t.Fatalf("fitted to %d, want %d", m.Bounds.Dy(), 17*15)
	}
}

// touchMenu is longMenu with both touch options on, at offset 6 so that it can scroll either way.
func touchMenu() *ui.Menu {
	m := longMenu()
	m.ActivateOnRelease, m.DragScroll, m.Offset = true, true, 6
	return m
}

// down, move, and up are the inputs of a finger or button at one position.
func down(x, y float64) engine.Input {
	return engine.Input{Pointer: pointer(x, y), PrimaryPress: press(x, y), PrimaryHeld: true}
}

func move(y float64) engine.Input {
	return engine.Input{Pointer: pointer(5, y), PrimaryHeld: true}
}

func up(x, y float64) engine.Input {
	return engine.Input{Pointer: pointer(x, y), PrimaryRelease: press(x, y)}
}

func TestMenuActivatesOnReleaseOverThePressedItem(t *testing.T) {
	t.Parallel()
	m := touchMenu()
	if got, _ := m.Update(down(5, 20)); got != -1 || m.Selected != 7 {
		t.Fatalf("the press activated %d and selected %d, want -1 and 7", got, m.Selected)
	}
	if got, _ := m.Update(up(5, 20)); got != 7 {
		t.Fatalf("the release activated %d, want 7", got)
	}
	// A tap whose press and release come in one tick still activates.
	in := down(5, 35)
	in.PrimaryHeld, in.PrimaryRelease = false, press(5, 35)
	if got, _ := m.Update(in); got != 8 {
		t.Fatalf("a one-tick tap activated %d, want 8", got)
	}
}

func TestMenuReleaseElsewhereActivatesNothing(t *testing.T) {
	t.Parallel()
	for name, end := range map[string]engine.Input{
		"another row": up(5, 50),
		"outside":     up(200, 20),
		"focus lost":  {Pointer: pointer(5, 20)},
	} {
		m := touchMenu()
		m.Update(down(5, 20))
		got, _ := m.Update(end)
		if got != -1 {
			t.Fatalf("%s: activated %d", name, got)
		}
		// The gesture is over, so a stray release later activates nothing either.
		if got, _ := m.Update(up(5, 20)); got != -1 {
			t.Fatalf("%s: a later release activated %d", name, got)
		}
	}
	// A press outside the menu that is released over a row activates nothing.
	m := touchMenu()
	m.Update(down(200, 20))
	if got, _ := m.Update(up(5, 20)); got != -1 {
		t.Fatalf("a press outside activated %d on release", got)
	}
}

func TestMenuDragScrollsFromAnItemWithoutActivating(t *testing.T) {
	t.Parallel()
	m := touchMenu()
	m.Update(down(5, 50)) // On row 3 of the window.
	// A move shorter than the threshold does not scroll.
	m.Update(move(50 - ui.DragScrollDistance + 1))
	if m.Offset != 6 {
		t.Fatalf("Offset %d after a short move, want 6", m.Offset)
	}
	// Two rows up shows two later rows.
	m.Update(move(20))
	if m.Offset != 8 {
		t.Fatalf("Offset %d after dragging two rows up, want 8", m.Offset)
	}
	// Moving back restores the rows, and the drag is from the press, not from the last tick.
	m.Update(move(50))
	if m.Offset != 6 {
		t.Fatalf("Offset %d after dragging back, want 6", m.Offset)
	}
	m.Update(move(20))
	if got, _ := m.Update(up(5, 20)); got != -1 {
		t.Fatalf("a drag that scrolled activated %d", got)
	}
	if m.Offset != 8 || m.Selected != 9 {
		t.Fatalf("Offset %d and Selected %d after the release, want 8 and 9", m.Offset, m.Selected)
	}
	// Hovering on the release tick must not scroll the selection into view against the drag.
	if got, _ := m.Update(engine.Input{Pointer: pointer(5, 20)}); got != -1 || m.Offset != 8 {
		t.Fatalf("a resting pointer changed Offset to %d or activated %d", m.Offset, got)
	}
}

func TestMenuDragStopsAtTheEnds(t *testing.T) {
	t.Parallel()
	m := touchMenu()
	m.Update(down(5, 50))
	m.Update(move(-500))
	if m.Offset != 13 { // 17 items, 4 visible.
		t.Fatalf("Offset %d after a long drag up, want 13", m.Offset)
	}
	m.Update(move(500))
	if m.Offset != 0 {
		t.Fatalf("Offset %d after a long drag down, want 0", m.Offset)
	}
	// The finger leaving the viewport keeps the rows where they were.
	m.Update(move(20))
	at := m.Offset
	m.Update(engine.Input{PrimaryHeld: true})
	if m.Offset != at {
		t.Fatalf("Offset %d after the pointer left, want %d", m.Offset, at)
	}
}

func TestMenuMoreFingersCancelTheGesture(t *testing.T) {
	t.Parallel()
	for _, fingers := range []int{2, engine.MaxTouches} {
		m := touchMenu()
		m.Update(down(5, 20))
		in := move(20)
		for i := range fingers {
			in.Touches[i] = engine.Touch{ID: uint32(i + 1), X: 5, Y: 20, Active: true}
		}
		m.Update(in)
		m.Update(move(-100))
		if m.Offset != 6 {
			t.Fatalf("%d fingers: Offset %d after the gesture was cancelled, want 6", fingers, m.Offset)
		}
		if got, _ := m.Update(up(5, 20)); got != -1 {
			t.Fatalf("%d fingers: a cancelled gesture activated %d", fingers, got)
		}
	}
}

func TestMenuZeroOptionsKeepPressActivationAndNoDrag(t *testing.T) {
	t.Parallel()
	m := longMenu()
	m.Offset = 6
	if got, _ := m.Update(down(5, 20)); got != 7 {
		t.Fatalf("the press activated %d, want 7", got)
	}
	m.Update(move(-500))
	if got, _ := m.Update(up(5, 20)); got != -1 || m.Offset != 6 {
		t.Fatalf("the release activated %d or Offset became %d", got, m.Offset)
	}
	// DragScroll alone keeps the press activation.
	m = longMenu()
	m.DragScroll, m.Offset = true, 6
	if got, _ := m.Update(down(5, 20)); got != 7 {
		t.Fatalf("DragScroll alone: the press activated %d, want 7", got)
	}
}

func TestMenuDragAtTheEndKeepsThePressedSelection(t *testing.T) {
	t.Parallel()
	m := touchMenu()
	m.Offset = 12
	m.Update(down(5, 50)) // Item 15.
	m.Update(move(20))    // The window stops at 13, so item 14 is under the finger.
	if m.Offset != 13 || m.Selected != 15 {
		t.Fatalf("Offset %d and Selected %d, want 13 and 15", m.Offset, m.Selected)
	}
}
