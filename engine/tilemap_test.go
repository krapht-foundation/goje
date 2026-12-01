package engine_test

import (
	"image"
	"math"
	"math/rand/v2"
	"testing"

	"github.com/krapht-foundation/goje/engine"
)

type imageLog struct {
	engine.Canvas
	rects []image.Rectangle
}

func (l *imageLog) Image(_ image.Rectangle, x, y, w, h float32) {
	l.rects = append(l.rects, image.Rect(int(x), int(y), int(x+w), int(y+h)))
}

func TestVisibleCellsHoldEveryCellTheViewShows(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	for range 300 {
		p := engine.Isometric{
			HalfTileWidth:  float64(4 + r.IntN(30)),
			HalfTileHeight: float64(2 + r.IntN(16)),
		}
		cam := engine.Camera{
			CenterX: r.Float64()*2000 - 1000,
			CenterY: r.Float64()*1000 - 200,
			Width: float64(
				100 + r.IntN(500),
			),
			Height: float64(100 + r.IntN(300)),
			Zoom:   0.5 + r.Float64()*3,
		}
		cols, rows := 1+r.IntN(80), 1+r.IntN(80)
		margin := float64(r.IntN(80))
		got := p.VisibleCells(cam, cols, rows, margin)
		inside := 0
		for y := range rows {
			for x := range cols {
				px, py := p.Project(float64(x)+0.5, float64(y)+0.5, 0)
				lx, ly := cam.ToLogical(px, py)
				seen := lx >= -margin && lx <= cam.Width+margin && ly >= -margin && ly <= cam.Height+margin
				if seen && !image.Pt(x, y).In(got) {
					t.Fatalf("cell (%d, %d) is on screen but outside %v for %+v %+v", x, y, got, p, cam)
				}
				if image.Pt(x, y).In(got) {
					inside++
				}
			}
		}
		if got.Empty() != (inside == 0) {
			t.Fatalf("range %v holds %d cells", got, inside)
		}
	}
}

func TestVisibleCellsOfAFarCameraIsEmptyAndOfAWideOneIsTheBoard(t *testing.T) {
	p := engine.Isometric{HalfTileWidth: 16, HalfTileHeight: 8}
	far := engine.Camera{CenterX: 1e6, CenterY: 1e6, Width: 480, Height: 270, Zoom: 2}
	if got := p.VisibleCells(far, 50, 50, 20); !got.Empty() {
		t.Errorf("a camera far from the board sees %v", got)
	}
	wide := engine.Camera{Width: 1e5, Height: 1e5, Zoom: 1}
	if got := p.VisibleCells(wide, 7, 9, 0); got != image.Rect(0, 0, 7, 9) {
		t.Errorf("a camera wider than the board sees %v", got)
	}
}

func TestCullKeepsTheVisibleItemsInOrder(t *testing.T) {
	p := engine.Isometric{HalfTileWidth: 16, HalfTileHeight: 8}
	cam := engine.Camera{Width: 480, Height: 270, Zoom: 2}
	items := make([]engine.WorldItem, 0, 400)
	var want []engine.WorldItem
	for i := range 400 {
		it := engine.WorldItem{
			ID:        uint64(i),
			GroundX:   float64(i%20) * 3,
			GroundY:   float64(i/20) * 3,
			Elevation: float64(i % 7),
		}
		items = append(items, it)
		x, y := cam.ToLogical(it.ProjectedAnchor(p))
		if x+30 > 0 && x-30 < 480 && y+30 > 0 && y-30 < 270 {
			want = append(want, it)
		}
	}
	got := engine.Cull(nil, items, p, cam, 30)
	if len(got) == 0 || len(got) == len(items) || len(got) != len(want) {
		t.Fatalf("kept %d of %d, want %d", len(got), len(items), len(want))
	}
	for i := range got {
		if got[i] != want[i] {
			t.Fatalf("item %d is %v, want %v", i, got[i], want[i])
		}
	}
}

func TestParallaxFollowsTheCameraByItsFactor(t *testing.T) {
	cam := engine.Camera{CenterX: 100, CenterY: -40, Width: 480, Height: 270, Zoom: 2}
	for _, c := range []struct{ factor, dx float64 }{{1, 400}, {0.5, 200}, {0, 0}} {
		layer := cam.Parallax(c.factor)
		x0, _ := layer.ToLogical(0, 0)
		moved := cam
		moved.CenterX += 200 // The camera pans by 200 projected pixels, which is 400 logical ones.
		x1, _ := moved.Parallax(c.factor).ToLogical(0, 0)
		if got := x0 - x1; math.Abs(got-c.dx) > 1e-9 {
			t.Errorf("factor %v moved the layer %v pixels, want %v", c.factor, got, c.dx)
		}
	}
}

func TestRepeatImageCoversTheViewportWithOnlyTheCopiesThatTouchIt(t *testing.T) {
	cam := engine.Camera{Width: 100, Height: 60, Zoom: 1}
	for _, origin := range [][2]float64{{0, 0}, {30, 20}, {-70, -25}, {1234, -9876}} {
		log := &imageLog{}
		engine.RepeatImage(log, cam, image.Rect(0, 0, 8, 8), origin[0], origin[1], 32, 16)
		covered := make(map[image.Point]bool)
		for _, r := range log.rects {
			if !r.Overlaps(image.Rect(0, 0, 100, 60)) {
				t.Errorf("origin %v drew %v, which misses the viewport", origin, r)
			}
			if r.Dx() != 32 || r.Dy() != 16 || math.Mod(float64(r.Min.X)-origin[0], 32) != 0 ||
				math.Mod(float64(r.Min.Y)-origin[1], 16) != 0 {
				t.Errorf("origin %v drew %v, which is off the grid", origin, r)
			}
			for y := max(r.Min.Y, 0); y < min(r.Max.Y, 60); y++ {
				for x := max(r.Min.X, 0); x < min(r.Max.X, 100); x++ {
					covered[image.Pt(x, y)] = true
				}
			}
		}
		if len(covered) != 100*60 {
			t.Errorf("origin %v covered %d of 6000 pixels", origin, len(covered))
		}
	}
}

func TestRepeatImageIgnoresASizeItCannotUse(t *testing.T) {
	cam := engine.Camera{Width: 100, Height: 60, Zoom: 1}
	for _, size := range [][2]float64{{0, 8}, {-8, 8}, {math.NaN(), 8}, {math.Inf(1), 8}, {0.001, 0.001}} {
		log := &imageLog{}
		engine.RepeatImage(log, cam, image.Rect(0, 0, 8, 8), 0, 0, size[0], size[1])
		if len(log.rects) != 0 {
			t.Errorf("size %v drew %d copies", size, len(log.rects))
		}
	}
}
