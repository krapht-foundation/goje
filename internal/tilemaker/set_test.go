package tilemaker_test

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"

	"github.com/krapht-foundation/goje/internal/tilemaker"
	"github.com/krapht-foundation/goje/tile"
)

var (
	green = color.NRGBA{G: 200, A: 255}
	edge  = color.NRGBA{R: 10, G: 20, B: 250, A: 255}
)

// diamondTile is opaque inside the diamond and transparent outside it.
func diamondTile(t *testing.T) []byte {
	t.Helper()
	pixels := image.NewNRGBA(image.Rect(0, 0, tile.Width, tile.Height))
	for y := range tile.Height {
		for x := range tile.Width {
			dx, dy := float64(x)+0.5-16, float64(y)+0.5-8
			if abs(dx)/16+abs(dy)/8 <= 1 {
				pixels.SetNRGBA(x, y, green)
			}
		}
	}
	data, err := tile.EncodePNG(pixels)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func abs(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}

func openDiamondSet(t *testing.T) *tilemaker.Set {
	t.Helper()
	set, err := tilemaker.OpenSet(bytes.NewReader(diamondTile(t)))
	if err != nil {
		t.Fatal(err)
	}
	return set
}

// pixels returns the committed pixels of tile m.
func pixelsOf(t *testing.T, set *tilemaker.Set, m int) tilemaker.Pixels {
	t.Helper()
	if !set.Select(m) {
		t.Fatalf("could not select tile %d", m)
	}
	return set.Active().Snapshot()
}

func TestOpenSet(t *testing.T) {
	single := diamondTile(t)
	set := openDiamondSet(t)
	if set.Dirty() {
		t.Fatal("opened set is dirty")
	}
	want := pixelsOf(t, set, 15)
	for m := range 16 {
		if pixelsOf(t, set, m) != want {
			t.Fatalf("tile %d is not a copy of the opened tile", m)
		}
	}
	// A set PNG keeps each tile apart.
	sheet := image.NewNRGBA(image.Rect(0, 0, 128, 64))
	for m := range 16 {
		sheet.SetNRGBA(
			32*(m%4)+m,
			16*(m/4)+m/2,
			color.NRGBA{R: uint8(m + 1), A: 255},
		) // #nosec G115 -- m < 16.
	}
	data, err := tile.EncodeSet(sheet)
	if err != nil {
		t.Fatal(err)
	}
	set, err = tilemaker.OpenSet(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	for m := range 16 {
		p := pixelsOf(t, set, m)
		i := 4 * ((m/2)*32 + m)
		if p[i] != uint8(m+1) || p[i+3] != 255 { // #nosec G115 -- m < 16.
			t.Fatalf("tile %d lost its pixel", m)
		}
	}
	again, err := set.ExportPNG()
	if err != nil || !bytes.Equal(again, data) {
		t.Fatalf("export differs from the opened set: %v", err)
	}
	for name, input := range map[string][]byte{
		"wrong size":    mustPNG(t, image.NewNRGBA(image.Rect(0, 0, 64, 32))),
		"malformed":     []byte("nope"),
		"trailing data": append(bytes.Clone(data), 0),
		"trailing tile": append(bytes.Clone(single), 0),
		"over limit":    append(bytes.Clone(data), make([]byte, tile.MaxPNGBytes)...),
	} {
		got, err := tilemaker.OpenSet(bytes.NewReader(input))
		if err == nil || got != nil {
			t.Errorf("%s: OpenSet = %v, %v; want refusal", name, got, err)
		}
	}
}

func mustPNG(t *testing.T, pixels *image.NRGBA) []byte {
	t.Helper()
	var out bytes.Buffer
	if err := png.Encode(&out, pixels); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func TestGenerateEdges(t *testing.T) {
	set := openDiamondSet(t)
	interior := pixelsOf(t, set, 15)
	if !set.GenerateEdges(edge) {
		t.Fatal("GenerateEdges refused")
	}
	if pixelsOf(t, set, 15) != interior {
		t.Fatal("tile 15 changed")
	}
	changed := func(m int) (count int) {
		p := pixelsOf(t, set, m)
		for i := 0; i < len(p); i += 4 {
			got, was := [4]byte(p[i:i+4]), [4]byte(interior[i:i+4])
			switch {
			case got == was:
			case was[3] == 0:
				t.Fatalf("tile %d changed a transparent pixel at %d", m, i/4)
			case got != [4]byte{edge.R, edge.G, edge.B, 255}:
				t.Fatalf("tile %d pixel %d = %v, not the edge color", m, i/4, got)
			default:
				count++
			}
		}
		return count
	}
	for m := range 15 {
		if changed(m) == 0 {
			t.Errorf("tile %d has no edge", m)
		}
	}
	// Tile 14 lacks only north, the upper right side, and so changes only that quadrant.
	north := pixelsOf(t, set, 14)
	for i := 0; i < len(north); i += 4 {
		x, y := (i/4)%32, (i/4)/32
		if [4]byte(north[i:i+4]) != [4]byte(interior[i:i+4]) && (x < 16 || y > 8) {
			t.Fatalf("tile 14 changed (%d, %d), outside the upper right side", x, y)
		}
	}
	if at := 4 * (4*32 + 24); north[at] != edge.R || north[at+2] != edge.B {
		t.Fatal("tile 14 has no edge at (24, 4)")
	}
	// One transaction per tile, and the result is deterministic.
	first, err := set.ExportPNG()
	if err != nil {
		t.Fatal(err)
	}
	set.Select(3)
	if !set.Active().Undo() || set.Active().Undo() || set.Active().Snapshot() != interior {
		t.Fatal("generation is not one transaction per tile")
	}
	set.Select(15)
	if set.Active().CanUndo() {
		t.Fatal("tile 15 has history")
	}
	other := openDiamondSet(t)
	other.GenerateEdges(edge)
	if second, err := other.ExportPNG(); err != nil || !bytes.Equal(first, second) {
		t.Fatalf("generation is not deterministic: %v", err)
	}
}

func TestGenerateEdgesRefusedDuringStroke(t *testing.T) {
	set := openDiamondSet(t)
	set.Select(15)
	if !set.Active().Begin(image.Pt(1, 1), red) {
		t.Fatal("could not start stroke")
	}
	if set.GenerateEdges(edge) || set.Select(2) {
		t.Fatal("set changed during a stroke")
	}
	set.Active().Commit()
	if !set.GenerateEdges(edge) {
		t.Fatal("GenerateEdges refused after the stroke")
	}
}

func TestPreview(t *testing.T) {
	for y := range tilemaker.PreviewCells {
		for x := range tilemaker.PreviewCells {
			// The center of a cell's diamond is inside that cell.
			if gx, gy, ok := tilemaker.PreviewCell(16*(x-y+8), 8*(x+y+1)); !ok || gx != x || gy != y {
				t.Fatalf("PreviewCell center of (%d, %d) = (%d, %d, %t)", x, y, gx, gy, ok)
			}
		}
	}
	if _, _, ok := tilemaker.PreviewCell(0, 0); ok {
		t.Fatal("the map corner is a cell")
	}
	set := openDiamondSet(t)
	set.GenerateEdges(edge)
	for _, c := range [][2]int{{1, 1}, {2, 1}, {1, 2}, {2, 2}} {
		set.Toggle(c[0], c[1])
	}
	if set.Toggle(8, 0) || set.Ground(-1, 0) {
		t.Fatal("cell outside the map")
	}
	frame := make([]byte, 4*tilemaker.PreviewWidth*tilemaker.PreviewHeight)
	set.RenderPreview(frame)
	at := func(x, y int) []byte { i := 4 * (y*tilemaker.PreviewWidth + x); return frame[i : i+4] }
	// Cell (1, 1) has ground east and south (mask 6), so its top is an edge; the
	// pixel at the cell's top corner (16, 0) is at (16 * 7 + 16, 8 * 2).
	if got := at(128, 16); got[0] != edge.R || got[2] != edge.B {
		t.Fatalf("top of cell (1, 1) = %v, want the edge color", got)
	}
	if got := at(0, 0); got[3] != 0 {
		t.Fatalf("empty corner = %v, want transparent", got)
	}
	// The middle of the 2 × 2 block is a vertex shared by four interior-facing corners.
	set.Toggle(1, 1)
	set.RenderPreview(frame)
	if got := at(128, 16); got[3] != 0 {
		t.Fatalf("top of the removed cell = %v, want transparent", got)
	}
}

func TestPreviewUsesInteriorTile(t *testing.T) {
	set := openDiamondSet(t)
	set.GenerateEdges(edge)
	for y := range 3 {
		for x := range 3 {
			set.Toggle(x, y)
		}
	}
	frame := make([]byte, 4*tilemaker.PreviewWidth*tilemaker.PreviewHeight)
	set.RenderPreview(frame)
	// Cell (1, 1) is surrounded and shows tile 15, so its center pixel is green.
	i := 4 * (20*tilemaker.PreviewWidth + 16*7 + 16)
	if got := frame[i : i+4]; got[1] != green.G || got[0] != 0 {
		t.Fatalf("interior cell center = %v, want %v", got, green)
	}
}
