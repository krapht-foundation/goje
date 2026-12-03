//go:build goje_smoke && cgo && (darwin || linux)

package main

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"
	"time"

	"github.com/krapht-foundation/goje/internal/platform/desktop"
	"github.com/krapht-foundation/goje/platform"
	"github.com/krapht-foundation/goje/tile"
)

// runAutotileSmoke checks that an authored-level ground cell on the edge of the
// walkable region shows the set's tile for its mask, and a cell in the middle
// shows the interior tile. The expected pixels come from the project's set.
func runAutotileSmoke() error {
	loaded, err := loadAuthored(authoredFiles)
	if err != nil {
		return err
	}
	if loaded.autotile == nil {
		return errors.New("the project has no autotile set")
	}
	scene := loaded.factory()().(*authoredCourtyard)
	if err := scene.Enter(); err != nil {
		return err
	}
	// Row 0 has nothing to the north, so cell (6, 0) is tile 14. Cell (2, 5) has
	// ground on every side, so it is tile 15.
	edge, interior := loaded.autotile[14], loaded.autotile[15]
	probes, err := autotileProbes(loaded, scene, edge, interior)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	passed := false
	desktop.FrameProbe = func(viewport image.Rectangle) error {
		passed = passed || (pixelIs(viewport, probes[0].x, probes[0].y, probes[0].want) &&
			pixelIs(viewport, probes[1].x, probes[1].y, probes[1].want))
		if passed {
			cancel()
		}
		return nil
	}
	defer func() { desktop.FrameProbe = nil }()
	if err := platform.Run(ctx, loaded.config(), loaded.factory()); err != nil {
		return fmt.Errorf("native autotile smoke: %w", err)
	}
	if !passed {
		return fmt.Errorf(
			"native autotile smoke: the edge and interior cells did not show the set's tiles (%+v)",
			probes,
		)
	}
	return nil
}

type autotileProbe struct {
	x, y int
	want color.NRGBA
}

// autotileProbes places one pixel on screen for the edge cell and for the
// interior cell. The grid is drawn over the ground along the diamond sides and
// hides the edge lines, so the probe is the pixel (16, 4) inside the diamond,
// which the Tile Maker smoke marks in tile 14 and leaves plain in tile 15.
func autotileProbes(
	loaded authoredProject,
	scene *authoredCourtyard,
	edge, interior image.Rectangle,
) ([2]autotileProbe, error) {
	const ox, oy = 16, 4
	at := func(region image.Rectangle) color.NRGBA {
		return color.NRGBAModel.Convert(loaded.atlas.At(region.Min.X+ox, region.Min.Y+oy)).(color.NRGBA)
	}
	cell := func(x, y int) (int, int) {
		px, py := courtyardProjection.Project(float64(x)+0.5, float64(y)+0.5, 0)
		lx, ly := scene.camera.ToLogical(px, py)
		return int(math.Floor(lx)) - tile.Width/2 + ox, int(math.Floor(ly)) - tile.Height/2 + oy
	}
	e, i := at(edge), at(interior)
	if e.A != 255 || i.A != 255 || e == i {
		return [2]autotileProbe{}, fmt.Errorf(
			"the edge and interior tiles must differ at (%d, %d): %v and %v",
			ox,
			oy,
			e,
			i,
		)
	}
	ex, ey := cell(6, 0)
	ix, iy := cell(2, 5)
	return [2]autotileProbe{{ex, ey, e}, {ix, iy, i}}, nil
}
