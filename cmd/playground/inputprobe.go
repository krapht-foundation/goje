//go:build !goje_smoke && !goje_bench

package main

import (
	"image/color"

	"github.com/krapht-foundation/goje/engine"
)

// The input probe draws the live engine.Input with rectangles only, so that
// scripts/smoke-input.mjs can check touch and gamepad input in canvas pixels.
// Its layout and colors are part of that smoke's contract.
var (
	probeBackground = color.NRGBA{R: 20, G: 28, B: 41, A: 255}
	probePointer    = color.NRGBA{R: 255, G: 255, B: 255, A: 255}
	// probeTouches colors the touches by their order in Input.Touches.
	probeTouches = [engine.MaxTouches]color.NRGBA{
		{R: 255, G: 64, B: 64, A: 255},
		{R: 64, G: 255, B: 64, A: 255},
		{R: 64, G: 128, B: 255, A: 255},
		{R: 255, G: 255, B: 64, A: 255},
		{R: 255, G: 64, B: 255, A: 255},
	}
	probePad      = color.NRGBA{R: 60, G: 60, B: 90, A: 255}
	probeStick    = color.NRGBA{R: 255, G: 160, B: 0, A: 255}
	probeButtonUp = color.NRGBA{R: 40, G: 40, B: 60, A: 255}
	probeButtonDn = color.NRGBA{R: 0, G: 255, B: 255, A: 255}
)

const (
	// Each pad slot has a panel at x = 4 + 80 × slot: a 40 × 40 stick box at
	// y 112 whose center moves the 6 × 6 stick dot up to 17 pixels, and 16
	// button squares of 6 × 6 in two rows of eight at y 160 and 168, 8 pixels apart.
	probePadX, probePadStride  = 4, 80
	probeStickY, probeStickBox = 112, 40
	probeButtonsY              = 160
)

var (
	probeRepeat = color.NRGBA{R: 255, G: 128, B: 0, A: 255}
	probeWheel  = color.NRGBA{R: 200, G: 100, B: 255, A: 255}
	probeZoom   = color.NRGBA{R: 0, G: 200, B: 120, A: 255}
)

type inputProbe struct {
	in engine.Input
	// The accumulators below are cleared by the R key.
	repeater engine.Repeater
	repeats  int     // Repeat events of the E key, which count its press.
	wheel    [2]int  // The sum of Input.Wheel in units.
	zoom     float64 // The product of the pinch scales, or 0 before the first pinch.
	touches  [engine.MaxTouches]engine.Touch
}

func newInputProbe() engine.Scene { return &inputProbe{} }

func (*inputProbe) Enter() error { return nil }

func (*inputProbe) Exit() {}

func (p *inputProbe) Update(tick engine.Tick) (engine.Transition, error) {
	p.in = tick.Input
	_, more := p.repeater.Step(&p.in)
	if more.Has(engine.KeyE) {
		p.repeats++
	}
	p.wheel[0] += int(p.in.Wheel.X)
	p.wheel[1] += int(p.in.Wheel.Y)
	if scale, _, _, ok := engine.Pinch(&p.touches, &p.in.Touches); ok {
		if p.zoom == 0 {
			p.zoom = 1
		}
		p.zoom *= scale
	}
	p.touches = p.in.Touches
	if p.in.Pressed.Has(engine.KeyR) {
		p.repeats, p.wheel, p.zoom = 0, [2]int{}, 0
	}
	return engine.Transition{}, nil
}

// drawMore draws the input that is not a pad: the MoreKeys E, Backspace, Equal,
// and Minus as 6 × 6 squares at y 186, the repeat count of E as 3 × 4 bars at
// y 194 every 4 pixels, the wheel as a 6 × 6 marker around (307, 60) that moves
// 10 pixels per notch up to 10 sideways and 40 up or down, and the pinch zoom as
// a bar at y 178 that is 20 pixels long at scale 1.
func (p *inputProbe) drawMore(canvas engine.Canvas) {
	for i, key := range [...]engine.MoreKeys{engine.KeyE, engine.KeyBackspace, engine.KeyEqual, engine.KeyMinus} {
		fill := probeButtonUp
		if p.in.MoreHeld.Has(key) {
			fill = probeButtonDn
		}
		canvas.Rect(float32(4+8*i), 186, 6, 6, fill)
	}
	for i := range min(p.repeats, 40) {
		canvas.Rect(float32(60+4*i), 194, 3, 4, probeRepeat)
	}
	if p.wheel != [2]int{} {
		x := float32(max(-10, min(10, p.wheel[0]*10/engine.WheelNotch)))
		y := float32(max(-40, min(40, p.wheel[1]*10/engine.WheelNotch)))
		canvas.Rect(307+x-3, 60-y-3, 6, 6, probeWheel)
	}
	if p.zoom != 0 {
		canvas.Rect(4, 178, float32(min(20*p.zoom, 300)), 4, probeZoom)
	}
}

func (p *inputProbe) Draw(canvas engine.Canvas) {
	canvas.Clear(probeBackground)
	if pointer := p.in.Pointer; pointer.Inside {
		// A 12 × 12 square around the pointer, which a touch marker covers
		// only in the middle.
		canvas.Rect(float32(pointer.X)-6, float32(pointer.Y)-6, 12, 12, probePointer)
	}
	for i, touch := range p.in.Touches {
		if touch.Active {
			canvas.Rect(float32(touch.X)-3, float32(touch.Y)-3, 6, 6, probeTouches[i])
		}
	}
	for slot, pad := range p.in.Gamepads {
		if !pad.Connected {
			continue
		}
		x := float32(probePadX + probePadStride*slot)
		canvas.Rect(x, probeStickY, probeStickBox, probeStickBox, probePad)
		center := float32(probeStickBox / 2)
		canvas.Rect(
			x+center-3+float32(pad.LeftX)*17/127,
			probeStickY+center-3+float32(pad.LeftY)*17/127,
			6,
			6,
			probeStick,
		)
		for bit := range 16 {
			fill := probeButtonUp
			if pad.Buttons.Has(1 << bit) {
				fill = probeButtonDn
			}
			canvas.Rect(x+float32(bit%8*8), float32(probeButtonsY+bit/8*8), 6, 6, fill)
		}
	}
	p.drawMore(canvas)
}
