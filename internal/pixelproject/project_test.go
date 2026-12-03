package pixelproject

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"

	"github.com/krapht-foundation/goje/sprite"
)

var (
	red   = color.NRGBA{R: 200, G: 30, B: 30, A: 255}
	blue  = color.NRGBA{R: 20, G: 40, B: 220, A: 255}
	green = color.NRGBA{R: 30, G: 200, B: 60, A: 255}
)

func newProject(t *testing.T, w, h int) *Project {
	t.Helper()
	p, err := New(image.Pt(w, h))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func must(t *testing.T, errs ...error) {
	t.Helper()
	for _, err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
}

// dot paints one pixel on the active cel as one stroke.
func dot(t *testing.T, p *Project, x, y int, ink color.NRGBA) {
	t.Helper()
	if !p.Begin(image.Pt(x, y), ink) || !p.Commit() {
		t.Fatalf("stroke at (%d,%d) did not commit", x, y)
	}
}

func at(t *testing.T, p *Project, frame, x, y int) color.NRGBA {
	t.Helper()
	flat, err := p.Composite(0, frame)
	if err != nil {
		t.Fatal(err)
	}
	o := (y*p.size.X + x) * 4
	return color.NRGBA{R: flat[o], G: flat[o+1], B: flat[o+2], A: flat[o+3]}
}

func TestFlatteningDrawsVisibleLayersBottomToTop(t *testing.T) {
	p := newProject(t, 4, 2)
	dot(t, p, 0, 0, red) // Layer 0.
	must(t, p.AddLayer("top"))
	dot(t, p, 0, 0, blue)
	dot(t, p, 1, 0, green)
	if got := at(t, p, 0, 0, 0); got != blue {
		t.Fatalf("top layer should cover the bottom: %v", got)
	}
	must(t, p.SetLayerVisible(1, false))
	if got := at(t, p, 0, 0, 0); got != red {
		t.Fatalf("hidden layer showed: %v", got)
	}
	if got := at(t, p, 0, 1, 0); got.A != 0 {
		t.Fatalf("hidden layer's pixel showed: %v", got)
	}
	must(t, p.SetLayerVisible(1, true), p.MoveLayer(1, 0))
	if got := at(t, p, 0, 0, 0); got != red {
		t.Fatalf("after the reorder the red layer is on top: %v", got)
	}
	if _, _, layer := p.Active(); layer != 0 {
		t.Fatalf("a moved layer stays active, got layer %d", layer)
	}
}

func TestTranslucentPixelsBlendOver(t *testing.T) {
	under := []byte{200, 100, 0, 255, 0, 0, 0, 0, 50, 50, 50, 128}
	over(under, []byte{0, 0, 200, 128, 10, 20, 30, 128, 250, 250, 250, 0})
	// Half-covered opaque: (0*128 + 200*127) / 255 = 100 rounded; blue = 200*128/255 = 100.
	want := []byte{100, 50, 100, 255, 10, 20, 30, 128, 50, 50, 50, 128}
	if !bytes.Equal(under, want) {
		t.Fatalf("got %v, want %v", under, want)
	}
}

func TestLayerEditsUndoExactlyAndKeepEveryFramesCel(t *testing.T) {
	p := newProject(t, 3, 3)
	must(t, p.AddFrame(0))
	must(t, p.SetActive(0, 1, 0))
	dot(t, p, 2, 2, green)
	must(t, p.SetActive(0, 0, 0))
	dot(t, p, 0, 0, red)
	must(t, p.AddLayer("shadow"))
	dot(t, p, 1, 1, blue)
	before, err := p.Marshal()
	must(t, err)
	must(t, p.RemoveLayer(0))
	if got := p.Layers(); len(got) != 1 || got[0].Name != "shadow" {
		t.Fatalf("layers %v", got)
	}
	if got := at(t, p, 1, 2, 2); got.A != 0 {
		t.Fatal("the removed layer's pixels still show in frame 2")
	}
	if !p.Undo() {
		t.Fatal("no undo for the removal")
	}
	after, err := p.Marshal()
	must(t, err)
	if !bytes.Equal(before, after) {
		t.Fatal("undoing a layer removal did not restore every frame's cel")
	}
	if !p.Redo() || len(p.Layers()) != 1 {
		t.Fatal("redo of the removal")
	}
	if p.RemoveLayer(5) == nil || p.RemoveLayer(0) == nil || len(p.Layers()) != 1 {
		t.Fatal("removed a missing layer or the last layer")
	}
}

func TestStructuralEditsAreRefusedDuringAStroke(t *testing.T) {
	p := newProject(t, 2, 2)
	p.Begin(image.Pt(0, 0), red)
	if err := p.AddLayer("x"); !errors.Is(err, ErrBusy) {
		t.Fatalf("add layer during a stroke: %v", err)
	}
	if _, err := p.ExportSheet(); !errors.Is(err, ErrBusy) {
		t.Fatalf("export during a stroke: %v", err)
	}
	p.Cancel()
	if p.Dirty() {
		t.Fatal("a cancelled stroke left the project dirty")
	}
}

func TestExportDecodesToTheAuthoredClips(t *testing.T) {
	p := newProject(t, 6, 4)
	must(t, p.SetPivot(image.Pt(3, 4)), p.RenameClip(0, "idle"))
	dot(t, p, 0, 0, red) // idle frame 1.
	must(t, p.SetTicks(0, 0, 10), p.AddFrame(0), p.SetTicks(0, 1, 20))
	must(t, p.SetActive(0, 1, 0))
	dot(t, p, 1, 0, blue) // idle frame 2.
	must(t, p.AddClip("walk"))
	must(t, p.SetActive(1, 0, 0))
	dot(t, p, 0, 0, red) // Equal to idle frame 1: shares its rectangle.
	must(t, p.AddFrame(1), p.SetTicks(1, 1, 5))
	must(t, p.SetActive(1, 1, 0))
	dot(t, p, 5, 3, green)
	sheet, err := p.ExportSheet()
	must(t, err)
	decoded, err := sprite.Decode(bytes.NewReader(sheet.PNG), bytes.NewReader(sheet.JSON))
	must(t, err)
	idle, ok := decoded.Clip("idle")
	if !ok || idle.Len() != 2 {
		t.Fatalf("idle clip: %v %d", ok, idle.Len())
	}
	walk, ok := decoded.Clip("walk")
	if !ok || walk.Len() != 2 {
		t.Fatalf("walk clip: %v %d", ok, walk.Len())
	}
	if idle.Frame(0).Source != walk.Frame(0).Source {
		t.Fatal("identical frames did not share a rectangle")
	}
	for i, want := range []int{10, 20} {
		if f := idle.Frame(i); f.Ticks != want || f.Pivot != image.Pt(3, 4) {
			t.Fatalf("idle frame %d: ticks %d pivot %v", i, f.Ticks, f.Pivot)
		}
	}
	if walk.Frame(1).Ticks != 5 {
		t.Fatal("walk duration")
	}
	img := decoded.Image()
	px := func(f sprite.Frame, x, y int) color.NRGBA {
		return color.NRGBAModel.Convert(img.At(f.Source.Min.X+x, f.Source.Min.Y+y)).(color.NRGBA)
	}
	if px(idle.Frame(1), 1, 0) != blue || px(walk.Frame(1), 5, 3) != green ||
		px(idle.Frame(0), 0, 0) != red {
		t.Fatal("a frame's pixels are not where its rectangle says")
	}
	again, err := p.ExportSheet()
	must(t, err)
	if !bytes.Equal(sheet.PNG, again.PNG) || !bytes.Equal(sheet.JSON, again.JSON) {
		t.Fatal("the same project gave different export bytes")
	}
	if p.Dirty() == false {
		t.Fatal("exporting a sheet marked the project saved")
	}
}

func TestAnExportThatDoesNotFitIsRefusedAndChangesNothing(t *testing.T) {
	p := newProject(t, 512, 300)
	for i := range 2 {
		must(t, p.AddFrame(0))
		must(t, p.SetActive(0, i+1, 0))
		dot(t, p, i, 0, red) // Distinct frames: two rows of 300 pixels.
	}
	before, err := p.Marshal()
	must(t, err)
	if _, exportErr := p.ExportSheet(); exportErr == nil ||
		!strings.Contains(exportErr.Error(), "high") {
		t.Fatalf("export of an oversized sheet: %v", exportErr)
	}
	after, err := p.Marshal()
	must(t, err)
	if !bytes.Equal(before, after) || !p.Dirty() {
		t.Fatal("a failed export changed the project")
	}
}

func TestOnionNeighborsStayInTheClip(t *testing.T) {
	p := newProject(t, 2, 2)
	for range 3 {
		must(t, p.AddFrame(0))
	}
	must(t, p.AddClip("other"))
	must(t, p.SetActive(0, 0, 0))
	if got := p.Onion(2); len(got) != 2 || got[0].Offset != 1 || got[1].Offset != 2 {
		t.Fatalf("first frame: %+v", got)
	}
	must(t, p.SetActive(0, 3, 0))
	if got := p.Onion(3); len(got) != 3 || got[0].Offset != -1 || got[2].Offset != -3 {
		t.Fatalf("last frame: %+v", got)
	}
	must(t, p.SetActive(0, 1, 0))
	got := p.Onion(1)
	if len(got) != 2 || got[0].Frame != 0 || got[1].Frame != 2 || got[0].Clip != 0 {
		t.Fatalf("middle frame: %+v", got)
	}
	if p.Onion(0) != nil {
		t.Fatal("zero neighbors asked for")
	}
}

func TestChangingASwatchRecolorsExactlyItsPixelsAndUndoesExactly(t *testing.T) {
	p := newProject(t, 3, 1)
	must(t, p.AddSwatch(red), p.AddSwatch(blue))
	dot(t, p, 0, 0, red)
	must(t, p.AddFrame(0), p.SetActive(0, 1, 0))
	dot(t, p, 1, 0, red)
	dot(t, p, 2, 0, green) // Not a swatch, and unchanged.
	if err := p.AddSwatch(red); err == nil {
		t.Fatal("added a duplicate swatch")
	}
	if err := p.SetSwatch(0, blue); err == nil {
		t.Fatal("recolored to another swatch")
	}
	before, _ := p.Marshal()
	newRed := color.NRGBA{R: 255, G: 0, B: 128, A: 255}
	must(t, p.SetSwatch(0, newRed))
	if at(t, p, 0, 0, 0) != newRed || at(t, p, 1, 1, 0) != newRed || at(t, p, 1, 2, 0) != green {
		t.Fatal("recolor missed a pixel or changed another")
	}
	if p.Palette()[0] != newRed {
		t.Fatal("swatch not changed")
	}
	if !p.Undo() {
		t.Fatal("no undo")
	}
	after, _ := p.Marshal()
	if !bytes.Equal(before, after) {
		t.Fatal("undo did not restore the pixels and the swatch")
	}
}

func TestPaletteFromArtworkAndPNGKeepOrder(t *testing.T) {
	p := newProject(t, 3, 1)
	dot(t, p, 2, 0, green)
	dot(t, p, 0, 0, red)
	dot(t, p, 1, 0, blue)
	must(t, p.FillPaletteFromArtwork())
	if got := p.Palette(); len(got) != 3 || got[0] != red || got[1] != blue || got[2] != green {
		t.Fatalf("palette %v, want red blue green in pixel order", got)
	}
	data, err := p.ExportPalettePNG()
	must(t, err)
	colors, err := ReadPalettePNG(bytes.NewReader(data))
	must(t, err)
	q := newProject(t, 1, 1)
	must(t, q.SetPalette(colors))
	if fmt.Sprint(q.Palette()) != fmt.Sprint(p.Palette()) {
		t.Fatal("the palette PNG did not read back as the same swatches")
	}
	must(t, p.SetPalette(nil))
	if _, err := p.ExportPalettePNG(); err == nil {
		t.Fatal("exported an empty palette")
	}
	if !p.Undo() || len(p.Palette()) != 3 {
		t.Fatal("palette change did not undo")
	}
}

func TestSavedStateIsContentNotHistory(t *testing.T) {
	p := newProject(t, 2, 2)
	if p.Dirty() {
		t.Fatal("a new project is dirty")
	}
	dot(t, p, 0, 0, red)
	if !p.Dirty() {
		t.Fatal("a stroke did not dirty the project")
	}
	dot(t, p, 0, 0, color.NRGBA{}) // Erase it again.
	if p.Dirty() {
		t.Fatal("the same content is clean")
	}
	dot(t, p, 1, 1, blue)
	data, err := p.Marshal()
	must(t, err)
	p.MarkSaved()
	if p.Dirty() || !p.Undo() || !p.Dirty() || !p.Redo() || p.Dirty() {
		t.Fatal("undo and redo around a saved state")
	}
	opened, err := Open(bytes.NewReader(data))
	must(t, err)
	if opened.Dirty() {
		t.Fatal("an opened project is dirty")
	}
}

func TestHistoryKeepsTheLast64Edits(t *testing.T) {
	p := newProject(t, 1, 1)
	for i := byte(1); i <= 65; i++ {
		dot(t, p, 0, 0, color.NRGBA{R: i, A: 255})
	}
	n := 0
	for p.Undo() {
		n++
	}
	if n != 64 || at(t, p, 0, 0, 0).R != 1 {
		t.Fatalf("undid %d edits to red %d", n, at(t, p, 0, 0, 0).R)
	}
}

func TestRemovedFramesCountAgainstTheHistoryBudget(t *testing.T) {
	p := newProject(t, 512, 512)
	var last error
	for i := range 12 {
		must(t, p.AddFrame(0), p.SetActive(0, 1, 0))
		dot(t, p, i, 0, red)
		last = p.RemoveFrame(0, 1)
		must(t, last)
	}
	n := 0
	for p.Undo() {
		n++
	}
	if n >= 36 || n == 0 {
		t.Fatalf("the budget kept %d edits of 1 MiB frames", n)
	}
}

func TestPlainPNGOpensAsOneFrame(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 5, 3))
	img.SetNRGBA(1, 2, color.NRGBA{R: 255, A: 127})
	var buf bytes.Buffer
	must(t, png.Encode(&buf, img))
	p, err := NewFromPNG(&buf)
	must(t, err)
	if p.Size() != image.Pt(5, 3) || len(p.Layers()) != 1 || p.Layers()[0].Name != "layer 1" ||
		len(p.Clips()) != 1 || p.Clips()[0].Name != "main" || p.Clips()[0].Ticks[0] != 6 ||
		p.Pivot() != image.Pt(2, 3) || p.Dirty() {
		t.Fatalf("opened as %v %v %v", p.Size(), p.Layers(), p.Clips())
	}
	if got := at(t, p, 0, 1, 2); got != (color.NRGBA{R: 255, A: 127}) {
		t.Fatalf("alpha lost: %v", got)
	}
}

func TestProjectRoundTripsAndKeepsExportBytes(t *testing.T) {
	p := sample(t)
	data, err := p.Marshal()
	must(t, err)
	q, err := Open(bytes.NewReader(data))
	must(t, err)
	again, err := q.Marshal()
	must(t, err)
	if !bytes.Equal(data, again) {
		t.Fatal("the project did not round trip")
	}
	a, err := p.ExportSheet()
	must(t, err)
	b, err := q.ExportSheet()
	must(t, err)
	if !bytes.Equal(a.PNG, b.PNG) || !bytes.Equal(a.JSON, b.JSON) {
		t.Fatal("the reopened project exports other bytes")
	}
	if q.Palette()[1] != blue || q.Layers()[1].Visible || q.Layers()[1].Name != "shadow ✓" {
		t.Fatalf("palette %v layers %v", q.Palette(), q.Layers())
	}
}

func sample(t *testing.T) *Project {
	t.Helper()
	p := newProject(t, 4, 4)
	must(t, p.AddLayer("shadow ✓"), p.SetLayerVisible(1, false), p.AddSwatch(red), p.AddSwatch(blue))
	must(t, p.SetActive(0, 0, 0))
	dot(t, p, 1, 1, red)
	must(t, p.AddFrame(0), p.SetActive(0, 1, 1))
	dot(t, p, 2, 2, blue)
	return p
}

func TestMalformedProjectsAreRefused(t *testing.T) {
	good, err := sample(t).Marshal()
	must(t, err)
	var doc map[string]any
	must(t, json.Unmarshal(good, &doc))
	edit := func(f func(m map[string]any)) []byte {
		var m map[string]any
		must(t, json.Unmarshal(good, &m))
		f(m)
		out, err := json.Marshal(m)
		must(t, err)
		return out
	}
	frame0 := func(m map[string]any) map[string]any {
		return m["clips"].([]any)[0].(map[string]any)["frames"].([]any)[0].(map[string]any)
	}
	cases := map[string][]byte{
		"truncated":     good[:len(good)/2],
		"trailing":      append(bytes.Clone(good), []byte(` {}`)...),
		"wrong version": edit(func(m map[string]any) { m["version"] = 2 }),
		"unknown field": edit(func(m map[string]any) { m["extra"] = 1 }),
		"missing field": edit(func(m map[string]any) { delete(m, "palette") }),
		"null":          edit(func(m map[string]any) { m["pivotX"] = nil }),
		"decimal":       []byte(strings.Replace(string(good), `"width":4`, `"width":4.0`, 1)),
		"duplicate": []byte(
			strings.Replace(string(good), `"version":1`, `"version":1,"version":1`, 1),
		),
		"width 0":       edit(func(m map[string]any) { m["width"] = 0 }),
		"width 513":     edit(func(m map[string]any) { m["width"] = 513 }),
		"pivot outside": edit(func(m map[string]any) { m["pivotX"] = 5 }),
		"bad swatch":    edit(func(m map[string]any) { m["palette"] = []any{"#FFAA00"} }),
		"repeat swatch": edit(func(m map[string]any) { m["palette"] = []any{"#ffaa00", "#ffaa00"} }),
		"no layers":     edit(func(m map[string]any) { m["layers"] = []any{} }),
		"no clips":      edit(func(m map[string]any) { m["clips"] = []any{} }),
		"too few cels":  edit(func(m map[string]any) { frame0(m)["cels"] = []any{""} }),
		"bad ticks":     edit(func(m map[string]any) { frame0(m)["ticks"] = 0 }),
		"bad clip name": edit(
			func(m map[string]any) { m["clips"].([]any)[0].(map[string]any)["name"] = "Idle" },
		),
		"bad base64": edit(func(m map[string]any) { frame0(m)["cels"] = []any{"!!", ""} }),
		"not a png": edit(func(m map[string]any) {
			frame0(m)["cels"] = []any{base64.StdEncoding.EncodeToString([]byte("nope")), ""}
		}),
		"control in name": edit(
			func(m map[string]any) { m["layers"].([]any)[0].(map[string]any)["name"] = "a\x07" },
		),
	}
	for name, data := range cases {
		if p, err := Open(bytes.NewReader(data)); err == nil || p != nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if _, err := Open(bytes.NewReader(good)); err != nil {
		t.Fatal(err)
	}
}

func TestACelOfTheWrongSizeAndTooMuchPixelDataAreRefused(t *testing.T) {
	cel := func(w, h int) string {
		var buf bytes.Buffer
		must(t, png.Encode(&buf, image.NewNRGBA(image.Rect(0, 0, w, h))))
		return base64.StdEncoding.EncodeToString(buf.Bytes())
	}
	file := func(w, h, frames int, celText string) []byte {
		var b strings.Builder
		fmt.Fprintf(
			&b,
			`{"version":1,"width":%d,"height":%d,"pivotX":0,"pivotY":0,"palette":[],"layers":[{"name":"a","visible":true}],"clips":[{"name":"main","frames":[`,
			w,
			h,
		)
		for i := range frames {
			if i > 0 {
				b.WriteByte(',')
			}
			fmt.Fprintf(&b, `{"ticks":1,"cels":["%s"]}`, celText)
		}
		b.WriteString(`]}]}`)
		return []byte(b.String())
	}
	if _, err := Open(bytes.NewReader(file(4, 4, 1, cel(5, 4)))); err == nil {
		t.Fatal("accepted a cel of another size")
	}
	// 65 cels of 1 MiB decoded each pass 64 MiB; each PNG is a few hundred bytes.
	if _, err := Open(bytes.NewReader(file(512, 512, 65, cel(512, 512)))); err == nil ||
		!strings.Contains(err.Error(), "bytes of pixels") {
		t.Fatalf("accepted too much pixel data: %v", err)
	}
	if _, err := Open(bytes.NewReader(file(512, 512, 64, cel(512, 512)))); err != nil {
		t.Fatalf("refused exactly 64 MiB: %v", err)
	}
}

func TestEveryOperationHasABoundedName(t *testing.T) {
	p := newProject(t, 2, 2)
	for _, bad := range []string{"", strings.Repeat("a", 33), "a\nb", "\xff"} {
		if p.AddLayer(bad) == nil || p.RenameLayer(0, bad) == nil {
			t.Errorf("layer name %q accepted", bad)
		}
	}
	for _, bad := range []string{"", "Walk", "1x", "a-b", "main"} {
		if p.AddClip(bad) == nil {
			t.Errorf("clip name %q accepted", bad)
		}
	}
	for range MaxLayers - 1 {
		must(t, p.AddLayer("l"))
	}
	if p.AddLayer("l") == nil {
		t.Fatal("a 17th layer")
	}
	if p.SetPivot(image.Pt(3, 0)) == nil || p.SetTicks(0, 0, 0) == nil ||
		p.SetTicks(0, 0, 3601) == nil {
		t.Fatal("out-of-range pivot or ticks accepted")
	}
}
