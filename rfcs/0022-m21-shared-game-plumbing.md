# RFC 0022: M21 — Shared game plumbing

**Status:** Implemented. `platform.Pack` is in [`platform/pack.go`](../platform/pack.go), and Beacon, Hero, and the outpost use it. The font defect is fixed; see [Results](#results).

## Problem and goal

[M20](0021-m20-action-hero.md) said it would move into the engine only the code that games prove reusable, and it moved none. It did leave two concrete findings.

First, games build their launch image by hand. Beacon and Hero stack a ground tile, a sprite sheet, and the built-in font into one `image.NRGBA`, copy each with `draw.Draw`, and move each sprite clip and the font to its new place with `InAtlas`. The outpost appends the font below an existing image, and the courtyard places a sprite sheet beside its tile. The copies have drifted: Hero leaves a two-pixel transparent gap between images after a quad drawn at a fractional scale sampled its neighbor's edge texels, the outpost and the courtyard leave one pixel, and Beacon leaves none. The fix is easy to forget in the next game.

Second, Hero's browser build showed thin marks after some strings, such as `WAVE 1/3`. A hypothesis that the cause is the atlas gap or fractional text positions did not remove them, so the cause is unknown. Any game that draws text in the browser may show them.

M21 adds one small packing API and moves the games that stack images onto it, and finds and fixes the cause of the thin marks. It adds no gameplay, tool, or platform.

## Decisions for review

| Decision | Recommendation | Alternative and tradeoff |
| --- | --- | --- |
| Where packing lives | A function in `platform`, next to `Config.Image`, which is what the packed image is for: `Pack(images ...image.Image) (*image.NRGBA, []image.Point)`. It stacks the images top to bottom with a two-pixel transparent gap and returns where each one starts. | A new `atlas` package. It would be the right size for a texture-atlas packer, but nobody needs a packer yet, and a package for one function adds an import every game must learn. |
| Layout | Keep stacking in one column. Callers already offset their clips and font with `InAtlas`, so the return value is the offsets they need. | Shelf or rectangle packing for a smaller image. The launch image is a few hundred pixels tall, so a better layout would save nothing and make offsets harder to predict. |
| Existing games | Move Beacon, Hero, and the outpost onto `Pack` in the same change, so the gap fix reaches them and no copy of the stacking code remains. The courtyard keeps its side-by-side layout, because its project assets and tests address fixed coordinates. | Add `Pack` and leave the callers, which keeps the duplication. Or move the courtyard too, which would change coordinates that authored files rely on. |
| The font defect | Reproduce it in a small web build, find the cause, and fix it where it lives, whether that is the font, the canvas, or the WebGL host. | Accept it as a browser quirk. Text is part of every game's HUD, so a mark after each string is a visible defect. |

## Proposed design

`Pack` returns an image just large enough for its inputs and the gaps, with each input copied at its returned offset. It does not scale, rotate, or reorder, so the offsets are predictable and a caller that adds an image gets one more offset at the end.

Each game keeps its own list of images and clips and calls `Pack` once while loading. Where a game hard-codes a pixel position that depends on the old layout, such as a probe in a smoke, the position moves with the layout and the smoke is updated in the same change.

For the font defect, first reproduce it with the smallest page that draws one string, then change one variable at a time: the font image's edges, the quad's size and position, the texture filter and wrap mode, and premultiplied alpha. The fix goes where the cause is, with a test or smoke that fails without it.

## Delivery and acceptance

| Slice | Exit check |
| --- | --- |
| Packing | Unit tests cover the offsets, the gap, the size, an image whose bounds do not start at the origin, and a transparent gap that stays transparent. |
| Migration | Beacon, Hero, and the outpost build their launch images with `Pack`. Their existing tests and smokes pass, and a drawn frame of each is pixel-identical to the frame before the change, except where the gap now separates two images. |
| Font defect | A recorded cause, and a check in the browser smoke that draws a string and finds no stray marks beside it. |
| Regression | `make check`, the race tests, `make test-wasm`, and the existing smokes still pass. |

## Out of scope

Rectangle packing, runtime atlases, mipmaps, texture compression, a sprite batcher, new engine APIs for tests such as an inspectable `engine.Transition`, new editors, and release work. Anything the font investigation finds outside the font and the web host goes into a list and is fixed only if it blocks the exit checks.

## Results

- `Pack` stacks images with a two-pixel gap and no trailing gap. Beacon, Hero, and the outpost call it, and the stacking code is gone from all three. The courtyard keeps its side-by-side layout. Their tests and the Beacon, Hero, playground, and outpost smokes pass on desktop and in Chromium.
- The thin marks came from WebGL multisampling, which the browser enables by default. Where a quad's edge covers only part of a pixel, the pixel is shaded at its center, which lies outside the quad, so a glyph drawn at a fractional scale sampled the neighboring glyph's edge column in the font image. The marks appeared only when the page's scale was not a whole number, such as 800 pixels for a 480-pixel game, and never on desktop, which does not multisample. The fix is `"antialias": false` when the browser host creates its context. The atlas gap and integer text positions never helped, because the sample was outside the quad.
- The Hero smoke now checks that the wave label at the top right holds only its text and background colors on a 1.67× page. It fails when multisampling is on, which was confirmed by building both ways.

## Next milestone

M22 lets someone start their own game with one command. See [RFC 0023](0023-m22-start-your-own-game.md).
