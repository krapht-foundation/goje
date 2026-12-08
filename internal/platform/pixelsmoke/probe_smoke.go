//go:build goje_smoke && cgo && (darwin || linux)

package main

import (
	"context"
	"errors"
	"fmt"
	"image"
	"log/slog"
	"sync/atomic"
	"time"

	"github.com/go-gl/gl/v3.3-core/gl"

	"github.com/krapht-foundation/goje/engine"
	"github.com/krapht-foundation/goje/internal/platform/desktop"
	"github.com/krapht-foundation/goje/platform"
)

// readFrame copies the GL back buffer's viewport into an image with its top row first. It must be
// called from a frame probe, on the host thread.
func readFrame(viewport image.Rectangle) *image.NRGBA {
	w, h := viewport.Dx(), viewport.Dy()
	raw := make([]uint8, 4*w*h)
	//nolint:gosec // G115: The viewport is inside the GLFW framebuffer's C int bounds.
	gl.ReadPixels(
		int32(viewport.Min.X),
		int32(viewport.Min.Y),
		int32(w),
		int32(h),
		gl.RGBA,
		gl.UNSIGNED_BYTE,
		gl.Ptr(&raw[0]),
	)
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		copy(img.Pix[y*img.Stride:(y+1)*img.Stride], raw[(h-1-y)*4*w:(h-y)*4*w])
	}
	return img
}

// runNative steps through every compared frame in one window. The probe reads each frame that the
// host presented, takes its id from the strip it carries so that a frame drawn before the step
// changed is not mistaken for the next one, and compares it with the reference at the host's scale.
func runNative(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	var want atomic.Int32
	var failures []error
	scale := 0
	desktop.FrameProbe = func(viewport image.Rectangle) error {
		if viewport.Dx()%width != 0 || viewport.Dy()%height != 0 ||
			viewport.Dx()/width != viewport.Dy()/height {
			return fmt.Errorf(
				"the viewport %v is not a whole multiple of %d by %d",
				viewport,
				width,
				height,
			)
		}
		scale = viewport.Dx() / width
		got := readFrame(viewport)
		id, ok := FrameID(got, scale)
		if !ok || id != int(want.Load()) {
			return nil
		}
		if r := Compare(got, reference(id, scale)); !r.Pass() {
			name, step := locate(id)
			failures = append(failures, fmt.Errorf("%s step %d at scale %d: %v", name, step, scale, r))
		} else {
			slog.Info(
				"native frame matches the reference",
				"frame",
				id,
				"scale",
				scale,
				"result",
				r.String(),
			)
		}
		if int(want.Add(1)) == compared {
			cancel()
		}
		return nil
	}
	defer func() { desktop.FrameProbe = nil }()
	err := platform.Run(ctx, config(), func() engine.Scene {
		return &scene{frame: func() int { return int(want.Load()) }}
	})
	if err != nil {
		return err
	}
	if int(want.Load()) != compared {
		return fmt.Errorf("the native pixel smoke compared %d of %d frames", want.Load(), compared)
	}
	if len(failures) > 0 {
		return errors.Join(failures...)
	}
	fmt.Printf(
		"Native pixel smoke passed: %d frames at %d physical pixels per logical pixel\n",
		compared,
		scale,
	)
	return nil
}
