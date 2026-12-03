package main

import (
	"bytes"
	"flag"
	"image"
	"image/color"
	"io/fs"
	"os"
	"testing"
	"testing/fstest"

	"github.com/krapht-foundation/goje/engine"
	"github.com/krapht-foundation/goje/internal/tilemaker"
	"github.com/krapht-foundation/goje/tile"
)

var updateFixtures = flag.Bool("update", false, "rewrite testdata/autotile art from the tile tools")

var (
	fixtureGround = color.NRGBA{G: 200, A: 255}
	fixtureEdge   = color.NRGBA{R: 255, A: 255}
)

// fixtureArt builds the fixture's ground tile and set the way the Tile Maker
// does: open the plain tile as 16 copies, generate edges, and export.
func fixtureArt(t *testing.T) (ground, set []byte) {
	t.Helper()
	pixels := image.NewNRGBA(image.Rect(0, 0, tile.Width, tile.Height))
	for y := range tile.Height {
		for x := range tile.Width {
			if abs(2*x+1-tile.Width)+2*abs(2*y+1-tile.Height) <= tile.Width {
				pixels.SetNRGBA(x, y, fixtureGround)
			}
		}
	}
	ground, err := tile.EncodePNG(pixels)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := tilemaker.OpenSet(bytes.NewReader(ground))
	if err != nil {
		t.Fatal(err)
	}
	doc.GenerateEdges(fixtureEdge)
	set, err = doc.ExportPNG()
	if err != nil {
		t.Fatal(err)
	}
	return ground, set
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// imageCalls records the atlas regions that the ground draws.
type imageCalls struct {
	engine.Canvas
	regions []image.Rectangle
}

func (*imageCalls) Clear(color.NRGBA)                         {}
func (*imageCalls) Line(_, _, _, _, _ float32, _ color.NRGBA) {}
func (c *imageCalls) Image(source image.Rectangle, _, _, _, _ float32) {
	c.regions = append(c.regions, source)
}

func TestAuthoredGroundUsesAutotileSet(t *testing.T) {
	ground, set := fixtureArt(t)
	for name, want := range map[string][]byte{"ground.png": ground, "set.png": set} {
		path := "testdata/autotile/art/" + name
		if *updateFixtures {
			if err := os.WriteFile(path, want, 0o600); err != nil {
				t.Fatal(err)
			}
		}
		got, err := os.ReadFile(path)
		if err != nil || !bytes.Equal(got, want) {
			t.Fatalf("%s does not match the tile tools' output (run go test -update): %v", path, err)
		}
	}
	root := fstest.MapFS{}
	for _, name := range []string{"art/tomato.png", "art/tomato.json"} {
		data, err := fs.ReadFile(authoredFiles, name)
		if err != nil {
			t.Fatal(err)
		}
		root[name] = &fstest.MapFile{Data: data}
	}
	fixture := os.DirFS("testdata/autotile")
	for _, name := range []string{"goje.json", "levels/small.json", "art/ground.png", "art/set.png"} {
		data, err := fs.ReadFile(fixture, name)
		if err != nil {
			t.Fatal(err)
		}
		root[name] = &fstest.MapFile{Data: data}
	}
	loaded, err := loadAuthored(root)
	if err != nil {
		t.Fatal(err)
	}
	scene := loaded.factory()().(*authoredCourtyard)
	if err := scene.Enter(); err != nil {
		t.Fatal(err)
	}
	var calls imageCalls
	scene.drawGround(&calls, 1)
	// Ground cells are the 11 walkable ones, in row-major order.
	if len(calls.regions) != 11 {
		t.Fatalf("drew %d ground cells, want 11", len(calls.regions))
	}
	// The top corner (16, 0) lies on the north side's line.
	probe := func(region image.Rectangle) color.NRGBA {
		return color.NRGBAModel.Convert(loaded.atlas.At(region.Min.X+16, region.Min.Y)).(color.NRGBA)
	}
	// Cell (0, 0) has ground east and south, so it is tile 6 with a north edge.
	if got := probe(calls.regions[0]); got != fixtureEdge {
		t.Fatalf("corner cell top = %v, want the edge color", got)
	}
	// Cell (1, 1) has ground on all four sides: the interior tile.
	if got := probe(calls.regions[5]); got != fixtureGround {
		t.Fatalf("interior cell top = %v, want the ground color", got)
	}
	if calls.regions[0] == calls.regions[5] ||
		calls.regions[0].Size() != image.Pt(tile.Width, tile.Height) {
		t.Fatalf("regions = %v and %v", calls.regions[0], calls.regions[5])
	}
}

func TestAuthoredGroundWithoutSetIsUnchanged(t *testing.T) {
	loaded, err := loadAuthored(authoredFiles)
	if err != nil {
		t.Fatal(err)
	}
	scene := loaded.factory()().(*authoredCourtyard)
	if err := scene.Enter(); err != nil {
		t.Fatal(err)
	}
	var calls imageCalls
	scene.drawGround(&calls, 1)
	if len(calls.regions) == 0 {
		t.Fatal("no ground drawn")
	}
	for _, region := range calls.regions {
		if region != groundRegion {
			t.Fatalf("ground region = %v, want %v", region, groundRegion)
		}
	}
}
