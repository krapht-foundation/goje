package main

import (
	"fmt"
	"image"

	"github.com/krapht-foundation/goje/engine"
	"github.com/krapht-foundation/goje/engine/flow"
	"github.com/krapht-foundation/goje/font"
)

// title is the first screen: the best score and how to start.
type title struct {
	session *session
	face    font.Face
	size    image.Point
	play    flow.Factory
}

func (*title) Enter() error { return nil }

func (*title) Exit() {}

// Update starts the level when the player confirms.
func (t *title) Update(tick engine.Tick) (flow.Result, error) {
	if confirmed(tick.Input) {
		return flow.Replace(t.play), nil
	}
	return flow.Result{}, nil
}

// Draw records the title screen.
func (t *title) Draw(canvas engine.Canvas) {
	canvas.Clear(background)
	top := image.Rect(0, 0, t.size.X, t.size.Y/2)
	t.face.DrawBlock(canvas, "Tomato Run", font.Block{
		Rect: top, Scale: 4, Align: font.AlignCenter, VAlign: font.AlignBottom, Tint: titleColor,
	})
	bottom := image.Rect(0, t.size.Y/2, t.size.X, t.size.Y)
	text := fmt.Sprintf("Best score: %d\n\nPress Enter or tap to start", t.session.best)
	t.face.DrawBlock(canvas, text, font.Block{
		Rect: bottom.Inset(cell), Scale: 2, Align: font.AlignCenter, VAlign: font.AlignTop, Tint: gold,
	})
}

// confirmed reports whether the player pressed Enter or tapped.
func confirmed(in engine.Input) bool {
	return in.Pressed.Has(engine.KeyEnter) || in.PrimaryPress.Valid
}
