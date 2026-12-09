package art_test

import (
	"fmt"
	"image"
	"image/color"

	"github.com/krapht-foundation/goje/art"
	"github.com/krapht-foundation/goje/engine/autotile"
)

// A generator draws a sprite from rows of characters, outlines it, and packs two frames into a
// sheet. Pack returns the pixels and the clip JSON that package sprite decodes; Write saves
// them as NAME.png and NAME.json.
func Example() {
	body, eye := art.Hex(0x4f8c3d), art.RGB(255, 255, 255)
	frame := func(blink bool) art.Pic {
		p := art.NewPic(8, 6) // The picture has a margin of one pixel for the outline.
		p.Blit(art.FromRows([]string{
			" gggg ",
			"gggggg",
			"gegegg",
			"gggggg",
		}, map[byte]color.NRGBA{'g': body, 'e': eye}), 1, 1)
		if blink {
			p.FillRect(2, 3, 4, 1, body)
		}
		p.Outline(art.Shade(body, -60))
		return p
	}
	sheet, err := art.Pack(32, art.Clip{
		Name: "slime", Frames: []art.Pic{frame(false), frame(true)}, Pivot: image.Pt(4, 6), Ticks: 30,
	})
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(sheet.Image.Rect)
	fmt.Println(string(sheet.JSON))

	// A 47-variant sheet: the callback gets the canonical neighbor mask of each variant, and
	// here it cuts the edge that has no neighbor. The sheet is 8 tiles wide and 6 high.
	terrain, err := art.Autotile47(8, func(p art.Pic, mask uint8) {
		p.FillRect(0, 0, 8, 8, art.Hex(0xc9a468))
		if mask&autotile.N == 0 {
			p.FillRect(0, 0, 8, 1, art.Hex(0x6b4f2e))
		}
	})
	fmt.Println(terrain.Rect, err)
	// Output:
	// (0,0)-(32,6)
	// {"version":1,"clips":[{"name":"slime","frames":[{"x":0,"y":0,"width":8,"height":6,"pivotX":4,"pivotY":6,"ticks":30},{"x":9,"y":0,"width":8,"height":6,"pivotX":4,"pivotY":6,"ticks":30}]}]}
	// (0,0)-(64,48) <nil>
}
