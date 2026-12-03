//go:build goje_smoke && cgo && (darwin || linux)

package main

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"time"

	"github.com/krapht-foundation/goje/engine"
	"github.com/krapht-foundation/goje/internal/platform/desktop"
	"github.com/krapht-foundation/goje/platform"
)

// imageSmoke replaces a red 2×2 atlas with a blue 4×4 one on its second tick.
// The scene then draws a source rectangle that only the new size contains.
type imageSmoke struct{ ticks int }

func (*imageSmoke) Enter() error { return nil }
func (*imageSmoke) Exit()        {}

func (s *imageSmoke) Update(tick engine.Tick) (engine.Transition, error) {
	s.ticks++
	if s.ticks != 2 {
		return engine.Transition{}, nil
	}
	if err := tick.SetImage(image.NewNRGBA(image.Rect(0, 0, 1<<20, 1))); err == nil {
		return engine.Transition{}, errors.New("an image above the texture limit was accepted")
	}
	blue := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	for i := 0; i < len(blue.Pix); i += 4 {
		copy(blue.Pix[i:], []byte{0, 0, 255, 255})
	}
	return engine.Transition{}, tick.SetImage(blue)
}

func (s *imageSmoke) Draw(canvas engine.Canvas) {
	source := image.Rect(0, 0, 2, 2)
	if s.ticks >= 2 {
		source = image.Rect(2, 2, 4, 4)
	}
	canvas.Image(source, 0, 0, width, height)
}

func runImageSmoke() error {
	red := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	for i := 0; i < len(red.Pix); i += 4 {
		copy(red.Pix[i:], []byte{255, 0, 0, 255})
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	sawRed, sawBlue := false, false
	desktop.FrameProbe = func(viewport image.Rectangle) error {
		sawRed = sawRed || pixelIs(viewport, width/2, height/2, color.NRGBA{R: 255, A: 255})
		if sawRed && pixelIs(viewport, width/2, height/2, color.NRGBA{B: 255, A: 255}) {
			sawBlue = true
			cancel()
		}
		return nil
	}
	defer func() { desktop.FrameProbe = nil }()
	config := platform.Config{Title: "image smoke", Width: width, Height: height, Image: red}
	if err := platform.Run(ctx, config, func() engine.Scene { return &imageSmoke{} }); err != nil {
		return fmt.Errorf("native image smoke: %w", err)
	}
	if !sawRed || !sawBlue {
		return fmt.Errorf("native image smoke: red %v, then blue %v; want both", sawRed, sawBlue)
	}
	return nil
}
