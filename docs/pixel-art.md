# Draw pixel art in code

A game that draws its own art writes the same few hundred lines before it draws anything: a canvas with a rectangle, a circle, and a line, a way to darken and blend colors, a hash for flecks, an outline, a PNG writer, a packer that makes a sprite sheet and its clip JSON, and a generator of the 47 tiles of an autotile. Three of the twelve games that were written against Goje each had that code, 600 to 700 lines of it, and the sprites themselves were the only part that differed. The package [`art`](../art) is that code. It is [Preview](stability.md), so it may change in a minor release, and its contract is [art-v1](../specs/art-v1.md).

`art` is an authoring tool and not a runtime: a small program of yours draws the art and writes PNG and JSON files, you commit the files, and the game loads them with the [asset manifest](assets.md) and never imports `art`. The browser [Pixel Art Maker](playground.md#draw-pixel-art-in-the-browser) is the other way to the same files, by hand. Use code when the art is made of rules (a grass tile with flecks, 47 road tiles cut from one drawing, ten towers in three tiers), because then a change of the palette or the tile size is one edit and one run.

## A generator

The program below draws a ground tile, a road sheet of 47 tiles, and a slime with two frames. It was compiled and run in a scratch module outside the repository, and `tilecheck -layout square47` and `spritecheck` accepted what it wrote.

```go
// Command gen writes the art of a small game: a ground tile, a sheet of road tiles, and a
// sheet with one animated slime. Run it with go run . from the game's directory.
package main

import (
	"image"
	"image/color"
	"log"

	"github.com/krapht-foundation/goje/art"
	"github.com/krapht-foundation/goje/engine/autotile"
)

func main() {
	grass, dirt, edge := art.Hex(0x5b9a45), art.Hex(0xc9a468), art.Hex(0x6b4f2e)

	// The ground tile is flecked with a darker green wherever the noise is low.
	ground := art.NewPic(16, 16)
	for y := range 16 {
		for x := range 16 {
			c := grass
			if art.Hash(x, y, 1) < 28 {
				c = art.Shade(grass, -14)
			}
			ground.Put(x, y, c)
		}
	}
	check(ground.WritePNG("assets/art/grass.png"))

	// The road: the callback draws one variant. A side that has no road beside it gets an edge.
	road, err := art.Autotile47(16, func(p art.Pic, mask uint8) {
		p.FillRect(0, 0, 16, 16, dirt)
		for _, side := range []struct {
			bit        uint8
			x, y, w, h int
		}{
			{autotile.N, 0, 0, 16, 2}, {autotile.E, 14, 0, 2, 16},
			{autotile.S, 0, 14, 16, 2}, {autotile.W, 0, 0, 2, 16},
		} {
			if mask&side.bit == 0 {
				p.FillRect(side.x, side.y, side.w, side.h, edge)
			}
		}
	})
	check(err)
	check(road.WritePNG("assets/art/road.png"))

	// A slime from rows of characters, in two frames that squash it, with an outline.
	pal := map[byte]color.NRGBA{'g': art.Hex(0x4f8c3d), 'l': art.Hex(0x7bc462), 'e': art.RGB(255, 255, 255)}
	body := art.FromRows([]string{
		"  gggg  ",
		" glllgg ",
		"gllggggg",
		"geegeggg",
		"gggggggg",
	}, pal)
	var frames []art.Pic
	for squash := range 2 {
		f := art.NewPic(12, 8)
		f.Blit(body, 2, 2+squash)
		f.Outline(art.Shade(pal['g'], -70))
		frames = append(frames, f)
	}
	sheet, err := art.Pack(64, art.Clip{Name: "slime", Frames: frames, Pivot: image.Pt(6, 8), Ticks: 20})
	check(err)
	check(sheet.Write("assets/art/slime")) // slime.png and slime.json
}

func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}
```

Each part is one call or two:

- **A picture** is a `Pic`. `art.NewPic(w, h)` makes a transparent one, and `art.FromRows(rows, palette)` draws one from rows of characters, where a space is transparent and every other character is looked up in the palette. A character that the palette lacks panics, so a typo shows when you run the generator and not as a missing pixel.
- **Drawing** is `FillRect`, `FillDisc` (an ellipse inscribed in a box), `Line`, `Put`, `Blit` (copy the opaque pixels of another picture), and `Outline` (a one pixel border on the clear pixels that touch the shape). Every method clips to the picture, so a rectangle that sticks out is not an error. Draw the shape, then the outline, then a shadow under it.
- **Colors** are `color.NRGBA`. `RGB` and `Hex` make them, `Shade(c, -20)` darkens by adding to each channel, and `Mix(a, b, t)` blends in 256 steps, so `t` of 64 is a quarter of the way to `b`.
- **Noise** is `Hash(x, y, salt)`, a number from 0 to 255 that depends only on its arguments. `Hash(x, y, 1) < 28` picks about one pixel in nine, always the same ones, and another salt picks another set. There is no random number generator on purpose: a picture that changed on every run would show up as a changed file in every commit.

## Make a sprite sheet

`art.Pack(width, clips...)` puts the frames of each `Clip` in rows at most `width` pixels wide, with one transparent pixel between frames, and returns the sheet's pixels and the clip JSON. `Sheet.Write("assets/art/slime")` writes `slime.png` and `slime.json`, which is the stem that a [`sheet` asset](assets.md) names. Give each clip a pivot, the point of the frame that sits at the object's position (the feet of a character), and the ticks each frame shows. The packer checks what the loader checks, so a bad clip name, a pivot outside the frame, a missing duration, more than 32 clips or 256 frames, or a sheet wider than 512 pixels is an error from `Pack` and not from the game. The [animation guide](animation.md) shows how a game plays the clips.

## Make an autotile

`art.Autotile47(size, draw)` calls `draw` once for each of the 47 variants of [`engine/autotile`](tilemaps.md#join-terrains-with-an-autotile), with a transparent tile of `size` by `size` pixels and the variant's canonical mask. Bit `autotile.N` of the mask is set when the neighbor to the north is the same terrain, and so on round to `autotile.NW`; a bit that is clear is a side where the terrain ends, so that is where the edge goes, and a clear corner bit beside two set edge bits is an inner corner. The result is the sheet, eight tiles to a row and six rows, in the order and at the places that `autotile.Rect` and `tile.SquareSet` use, so a game finds a cell's tile with `autotile.Variant` and `Rect` and nothing else. The function takes no layout and has no second order.

Save the sheet with `WritePNG`, name it in `goje.json` as `"autotile"` with `"autotileLayout": "square47"` and a `groundSize` equal to `size`, and check it:

```sh
go run github.com/krapht-foundation/goje/cmd/tilecheck -layout square47 assets/art/road.png
```

What the edge looks like is your art. The callback receives the mask and nothing else, so a game that wants a rounded outer corner, a wobbling border, or foam on a shore writes that once as a function of the mask and calls it from `draw`. The sheet of a terrain that fills most of its tile compresses well, but the loader reads at most 64 KiB of PNG for a tile sheet, so a sheet of large tiles needs flat colors.

## Check the output

The same program on any machine gives the same pixels. The PNG bytes also depend on the Go release's `compress/flate`, so they are the same across native, WebAssembly, and linux/amd64 for one release, and a toolchain upgrade can change them. Pin what you need in a test of the generator, and see [Test a Goje game](testing.md) for the commands:

- Hash `Pic.Pix` (and the bounds) to pin the drawing. It changes only when the drawing does.
- Hash the bytes of `PNG()` and of the JSON to pin the files. Re-pin them with the reason beside the constant when a Go upgrade changes them.
- Run `go run . && git diff --stat assets` in the pipeline to see that the committed files are what the generator writes.

## Move an existing generator over

The helpers that games wrote are the same under other names, with three differences. `Put` and `Pixel` replace a `set` and an `at` that clip. `FillDisc` takes the box of the ellipse and decides each pixel with integers, which gave the same pixels as the float version in a tower-defense generator that was moved over as a check, along with the same PNG bytes for its ground, road, and water sheets and for its four sprite sheets. `Mix` takes a `t` from 0 to 256 and not a float from 0 to 1, because a float multiply and add may round differently on arm64 than on amd64, so a hashed picture that blends colors needs the integer form. A generator that mixed with a float `t` changes a pixel here and there when it takes `int(t*256)`: look at the picture, then re-pin it.

## What `art` does not do

It has no sprite drawing of its own (a slime, a tower, a hero are yours), no dithering or palette-reduction tools, no paths or fills of arbitrary shapes, no text, and no sound. For sound see [`audio/synth`](audio.md). It does not read PNG files, because the game's loader does. It does not draw sprite hitboxes or events into the clip JSON, which is the [Sprite Clip Editor](playground.md#author-sprite-clips-in-the-browser)'s job today; a generator that needs them can add them to the JSON it writes.
