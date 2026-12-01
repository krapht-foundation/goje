package driver

import (
	"fmt"
	"image"
	"testing"

	"github.com/krapht-foundation/goje/engine"
)

// BenchmarkTilemap records the ground of a square board, as Hero draws it: one quad for each
// walkable cell the camera can show. "scan" tests every cell of the board, which is what a
// renderer does without VisibleCells, and "range" visits only the cells in that range.
func BenchmarkTilemap(b *testing.B) {
	p := engine.Isometric{HalfTileWidth: 16, HalfTileHeight: 8}
	source := image.Rect(0, 0, 32, 16)
	const margin = 48
	for _, size := range []int{64, 256, 1024} {
		cam := engine.Camera{Width: 480, Height: 270, Zoom: 2}
		cam.CenterX, cam.CenterY = p.Project(float64(size)/2, float64(size)/2, 0)
		for _, mode := range []string{"scan", "range"} {
			b.Run(fmt.Sprintf("%dx%d/%s", size, size, mode), func(b *testing.B) {
				f := Frame{imageSize: image.Pt(32, 16)}
				b.ReportAllocs()
				var quads int
				for range b.N {
					f.reset()
					cells := image.Rect(0, 0, size, size)
					if mode == "range" {
						cells = p.VisibleCells(cam, size, size, margin)
					}
					for cy := cells.Min.Y; cy < cells.Max.Y; cy++ {
						for cx := cells.Min.X; cx < cells.Max.X; cx++ {
							px, py := p.Project(float64(cx)+0.5, float64(cy)+0.5, 0)
							x, y := cam.ToLogical(px, py)
							if cam.Sees(x, y, margin) {
								f.Image(source, float32(x)-32, float32(y)-16, 64, 32)
							}
						}
					}
					quads = len(f.Vertices) / (6 * VertexStride)
				}
				b.ReportMetric(float64(quads), "quads")
			})
		}
	}
}
