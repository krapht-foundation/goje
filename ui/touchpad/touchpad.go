// Package touchpad is a set of on-screen buttons, such as a D-pad and action buttons, that
// several fingers can press at once. It reads the fingers and the primary press that
// engine.Input reports and gives each button a held state and press and release edges. A
// game reads the pad next to its keys and gamepad, and draws the pad only for players with a
// touch screen. The guide is docs/lifesim.md.
//
// Positions are logical viewport pixels, as in engine.Input. The pad keeps its state in three
// bit sets that depend only on the Input it was given, so a replay that records the Input
// reproduces what the pad reported.
package touchpad

import (
	"image"
	"image/color"

	"github.com/krapht-foundation/goje/engine"
	"github.com/krapht-foundation/goje/font"
	"github.com/krapht-foundation/goje/ui"
)

// MaxButtons is the most buttons a Pad reads. A button after the 32nd never reports anything.
const MaxButtons = 32

// Button is a rectangle with a label. A point is inside when Min <= point < Max on both axes,
// so two buttons that share an edge never both claim a point on it.
type Button struct {
	Rect  image.Rectangle
	Label string
}

// Pad is a set of buttons and what the fingers did to them in the latest tick. Call Update once
// per tick, and read Held, Pressed, and Released after it.
type Pad struct {
	Buttons []Button
	// Active turns true when a finger first touches the screen and stays true. A game draws the
	// pad only when it is true, so a player with a keyboard does not see it, and may set it to
	// show the pad without a touch screen. Until it is true, a press of the primary pointer is
	// ignored, because a desktop host reports a mouse click the same way and the pad is not for
	// the mouse.
	Active bool

	held, pressed, released uint32
}

// Update reads one tick of input. Every button that has a finger inside it is held, however
// many fingers, so a button stays held until the last finger on it lifts or slides away.
//
//   - Pressed is true on the tick a button goes from not held to held: a finger lands on it, or
//     slides onto it from another button or from outside. A second finger on a held button
//     presses nothing.
//   - Released is true on the tick a button goes from held to not held: its last finger lifts,
//     slides off, or vanishes because the window lost focus. A finger that lifts outside every
//     button releases the button it left.
//   - A tap shorter than a tick can reach the game as a primary press and release with no entry
//     in Input.Touches. Such a tap, on a button, is Pressed and Released in the same tick and
//     never Held. A game that reacts to Held alone misses it, so react to Pressed for a button
//     that acts once and to Held for one that repeats.
func (p *Pad) Update(in engine.Input) {
	n := min(len(p.Buttons), MaxButtons)
	var held uint32
	for _, t := range in.Touches {
		if t.Active {
			p.Active = true
			held |= p.hit(t.X, t.Y, n)
		}
	}
	pressed, released := held&^p.held, p.held&^held
	if press := in.PrimaryPress; press.Valid && p.Active {
		tap := p.hit(press.X, press.Y, n) &^ held
		pressed |= tap
		if in.PrimaryRelease.Valid {
			released |= tap
		}
	}
	p.held, p.pressed, p.released = held, pressed, released
}

// hit returns the set of the first n buttons that contain the point. A comparison with a NaN is
// false, so a point that is not a number is on no button, and a point left of a button by less
// than a pixel is not on it.
func (p *Pad) hit(x, y float64, n int) (set uint32) {
	for i, b := range p.Buttons[:n] {
		if x >= float64(b.Rect.Min.X) && x < float64(b.Rect.Max.X) &&
			y >= float64(b.Rect.Min.Y) && y < float64(b.Rect.Max.Y) {
			set |= 1 << i
		}
	}
	return set
}

// Held reports whether a finger is inside button i. An index that names no button is false.
func (p *Pad) Held(i int) bool { return bit(p.held, i) }

// Pressed reports whether button i became held, or was tapped, in the latest Update.
func (p *Pad) Pressed(i int) bool { return bit(p.pressed, i) }

// Released reports whether button i stopped being held, or was tapped, in the latest Update.
func (p *Pad) Released(i int) bool { return bit(p.released, i) }

func bit(set uint32, i int) bool { return i >= 0 && i < MaxButtons && set>>i&1 != 0 }

// Contains reports whether a logical point is on any button of an Active pad, so that a press on
// a button is not also a tap on the world behind it. An inactive pad is not drawn and takes no
// press, so it contains no point and never swallows a tap.
func (p *Pad) Contains(x, y float64) bool {
	return p.Active && p.hit(x, y, min(len(p.Buttons), MaxButtons)) != 0
}

// DefaultStyle returns the look of an on-screen pad: translucent white buttons with white
// labels that brighten while held, and no border. It is a ui.Style, so a game can change any
// field, or draw its own pad from Held and the button rectangles.
func DefaultStyle() ui.Style {
	return ui.Style{
		Fill:      color.NRGBA{R: 255, G: 255, B: 255, A: 60},
		Hot:       color.NRGBA{R: 255, G: 255, B: 255, A: 60},
		Down:      color.NRGBA{R: 255, G: 255, B: 255, A: 130},
		Text:      color.NRGBA{R: 255, G: 255, B: 255, A: 230},
		TextScale: 1,
	}
}

// Draw paints every button with the style's Fill, or its Down color while held, and the label
// centered in it. It draws nothing until the pad is Active.
func (p *Pad) Draw(c engine.Canvas, face font.Face, style ui.Style) {
	if !p.Active {
		return
	}
	for i, b := range p.Buttons[:min(len(p.Buttons), MaxButtons)] {
		button := ui.Button{Bounds: b.Rect, Text: b.Label, Style: style, Down: p.Held(i)}
		button.Draw(c, face)
	}
}
