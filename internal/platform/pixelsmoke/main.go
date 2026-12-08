// Command pixelsmoke is the fixture of scripts/smoke-pixels.mjs and of the native pixel smoke. It
// draws fixed pictures of the engine's transforms, scrolling backdrops, effects, and blended
// clips, and compares what a host puts on the screen with a reference that this package renders
// in software; see soft.go and compare.go for the model and its tolerance.
//
// With -compare FILE ID SCALE it compares a screenshot with the reference and exits 1 when it
// differs. With no arguments it runs on the host: in the browser the page chooses the frame by
// the fragment of its URL, and a native build made with the goje_smoke tag steps through every
// frame itself.
package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"image"
	"image/png"
	"log"
	"log/slog"
	"os"
	"strconv"
)

// reference renders the compared frame id at s physical pixels per logical pixel.
func reference(id, s int) *image.NRGBA {
	c := newSoft(atlasOnce(), s)
	draw(c, id, &bench{})
	return c.img
}

func readPNG(path string) (*image.NRGBA, error) {
	data, err := os.ReadFile(path) //nolint:gosec // G304: The smoke script names its own screenshot.
	if err != nil {
		return nil, fmt.Errorf("read screenshot: %w", err)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("decode screenshot: %w", err)
	}
	out := image.NewNRGBA(img.Bounds())
	for y := out.Rect.Min.Y; y < out.Rect.Max.Y; y++ {
		for x := out.Rect.Min.X; x < out.Rect.Max.X; x++ {
			out.Set(x, y, img.At(x, y))
		}
	}
	return out, nil
}

func main() {
	compare := flag.Bool("compare", false, "compare the screenshot FILE with frame ID at scale SCALE")
	flag.Parse()
	if !*compare {
		if err := run(context.Background()); err != nil {
			log.Fatal(err)
		}
		return
	}
	if flag.NArg() != 3 {
		log.Fatal("usage: pixelsmoke -compare FILE ID SCALE")
	}
	id, err1 := strconv.Atoi(flag.Arg(1))
	s, err2 := strconv.Atoi(flag.Arg(2))
	got, err3 := readPNG(flag.Arg(0))
	if err := errors.Join(err1, err2, err3); err != nil || id < 0 || id >= compared || s < 1 {
		log.Fatalf("bad arguments: %v", err)
	}
	r := Compare(got, reference(id, s))
	if !r.Pass() {
		log.Fatal(r)
	}
	slog.Info("frame matches the reference", "frame", id, "scale", s, "result", r.String())
}
