# Goje art, version 1

This document is the contract of the `art` package: the pixel picture, the colors and noise, the sprite sheet packer, and the 47-variant autotile sheet generator that a game's art generator uses. The [pixel art guide](../docs/pixel-art.md) shows how to use it. The package is Preview in [the stability tiers](../docs/stability.md).

## Scope and ownership

Goje owns the primitives, the arithmetic of colors and noise, the layout of a packed sheet, the clip JSON it writes, and the layout of an autotile sheet. The game owns what it draws, its palette, which edges and corners an autotile variant shows, and when the generator runs. The package is an authoring tool: a generator calls it and writes PNG and JSON files, and a running game loads those files with `assets`, `sprite`, and `tile` and does not import `art`.

**Where it lives.** `art` is a top-level package, next to `sprite`, `tile`, `font`, and `audio`, and not below one of them. It serves all of them, because a generator draws sprite sheets, tile sheets, a font image, and plain images, and no one of those packages should import a drawing library to decode what it draws. It is the picture counterpart of `audio/synth`, which sits under `audio` because a synthesized sound is an `audio` score or PCM. A pixel picture is an `image.NRGBA`, and the package imports only the standard library, `engine/autotile`, `tile`, and the sprite codec of `internal/spriteformat`, so it reuses the sheet layout and the clip validation instead of restating them. `engine/autotile` is the layout, and `art` calls `autotile.Canonical`, `autotile.Rect`, `autotile.Count`, and `autotile.Columns`; it has no second layout.

The package does not draw a sprite, dither, reduce a palette, rotate, scale, or draw text; it does not read a PNG; and it does not write hitboxes or events into the clip JSON. They are the game's, or another tool's.

## Pic

- `Pic` is `struct{ *image.NRGBA }`, so it is an `image.Image` and its `Pix`, `Rect`, and `Stride` are the standard ones. `NewPic(w, h)` makes a transparent picture with its upper left corner at (0, 0); a negative side is 0. A copy of a `Pic` shares its pixels. The zero `Pic` has no pixels and its methods panic.
- `Put`, `Pixel`, `FillRect`, `FillDisc`, `Line`, `Outline`, and `Blit` clip to the picture. A pixel outside it is not written and reads as `Clear`.
- `FillRect(x, y, w, h, c)` sets the box from (x, y), w wide and h high. A side below 1 sets nothing.
- `FillDisc(x, y, w, h, c)` sets each pixel (px, py) of the box whose center satisfies `dx²·h² + dy²·w² ≤ w²·h²`, where `dx = 2(px−x)+1−w` and `dy = 2(py−y)+1−h`, which is the pixel center `(px+½, py+½)` inside the ellipse inscribed in the box. The test is exact integer arithmetic for boxes up to 32767 pixels on a side. Equal sides draw a circle.
- `Line(x0, y0, x1, y1, c)` sets the pixels of Bresenham's line with both ends, one pixel wide.
- `Outline(c)` sets to `c` each pixel whose alpha is 0 and that has at least one of its four side neighbors with an alpha other than 0 *before the call*.
- `Blit(src, x, y)` copies each pixel of `src` whose alpha is not 0 to (x+sx, y+sy) for the source position (sx, sy) relative to the source's corner. It does not blend.
- `FromRows(rows, pal)` makes a picture as wide as the longest row and as high as `len(rows)`. The byte at column x of row y is the pixel (x, y): a space, and a byte that `pal` maps to `Clear`, are transparent, and every other byte is `pal[byte]`. A byte that is not a space and not a key of `pal` panics, because the rows are code and not input.

## Colors and noise

- `RGB`, `Hex` make an opaque `color.NRGBA`. `Hex(0xRRGGBB)` ignores bits above 24.
- `Shade(c, d)` adds `d` to the red, green, and blue channels, clamps each to 0 to 255, and keeps the alpha.
- `Mix(a, b, t)` clamps `t` to 0 to 256 and gives each channel, alpha included, `(x·(256−t) + y·t + 128) >> 8`. The arithmetic is integer, because a float product and sum can round differently where the CPU fuses them, as arm64 does.
- `Hash(x, y, salt)` is, in `uint32` arithmetic, `h = x·374761393 + y·668265263 + salt·2246822519; h = (h ^ h>>13) · 1274126177; return (h ^ h>>16) & 255`, where each argument is first converted to `uint32`. The result is 0 to 255. It is part of this version: the tests pin five values, and a change to it changes every picture that uses it.

## Sheet

- `Pack(width, clips...)` places the frames in clip order, frame order, from the left and the top. A frame goes at the current x; when `x + frame width` is more than `width`, the row ends and the next frame goes at x = 0 and at y = the previous row's y + its tallest frame + 1. After each frame x advances by the frame's width plus 1, so the frames of a row have one transparent pixel between them and the rows too. The sheet is `width` wide and as high as the last row ends. A frame wider than `width` is an error that wraps `ErrSize`. Sheets are packed by `Blit`, so a pixel of alpha 0 does not appear in the sheet.
- The JSON is `{"version":1,"clips":[…]}` as `internal/spriteformat.Encode` writes it, with one frame record for each frame: `x`, `y`, `width`, `height` of its place in the sheet, the clip's `pivotX` and `pivotY`, and its `ticks`. The bytes are compact and have no trailing newline. `Pack` validates with the loader's own rules: a clip name of 1 to 32 lowercase letters, digits, or underscores that starts with a letter, no duplicate name, at least one clip and one frame in each, at most 32 clips and 256 frames, a pivot from the frame's corner to its far edge, and 1 to 3600 ticks. It also gives `ErrSize` for a sheet more than 512 pixels on a side, the loader's limit. A `Pic` without pixels is an error.
- `Sheet.Write(base)` writes `base.png` and `base.json` with mode 0644, and creates the directory of `base` with mode 0750 if it is missing. It writes the PNG first.

## Autotile

- `Autotile47(size, draw)` makes a sheet of `autotile.Columns × size` by `tile.SquareRows × size` pixels. For each variant `v` from 0 to 46, in order, it clears one `size × size` tile, calls `draw(tile, mask)` with `mask` from `autotile.Canonical(v)`, and copies the tile to `autotile.Rect(v, size)`. The tile is the same `Pic` on each call and is valid only during the call. The copy is exact, not a `Blit`, so a pixel that `draw` leaves with alpha 0 is written as alpha 0 and a semi-transparent pixel keeps its value. The 48th place of the sixth row stays transparent.
- A `size` below 1 or above `MaxTile` (256, the largest ground size of `project`) gives `ErrSize` and calls `draw` never.
- The mask has the bits of [autotile-v1](autotile-v1.md): the canonical mask of a variant has a corner bit only when both edges beside it are set, so a `draw` that cuts an inner corner for "both edges set and the corner clear" sees every case. The sheet that results is accepted by `tilecheck -layout square47` and by `tile.DecodeSquareSet` when its PNG is within 64 KiB.

## PNG

`Pic.PNG()` encodes the picture with `image/png` at `png.BestCompression` and returns the bytes. `WritePNG(path)` writes them with mode 0644 and creates the directory of the path with mode 0750. The bytes are a function of the pixels and of the Go release's `compress/flate`: the encoder is Go code with no assembly, so they are the same on every target for one release. A new release of Go can change them, and then the pins of the bytes in a generator's tests are re-pinned, while a pin of the pixels is not.

## Determinism

Nothing in the package reads a clock, a random number, a map's iteration order, or a float. `FillDisc` and `Mix` are integer on purpose. A generator that uses the package alone gives the same pixels, the same JSON bytes, and, for one Go release, the same PNG bytes on every target. The tests pin the pixels and bytes of a generated terrain sheet and sprite sheet, and run natively, in WebAssembly, and on linux/amd64.

## Compatibility with the generators it replaces

A generator of `goje-games/tower-defense` that was moved over in a scratch copy wrote byte-identical PNG files for its ground, road, and water, and byte-identical PNG and JSON for its four sprite sheets (tower, enemy, prop, and icon), after its `pix.go` and sheet code were replaced by this package. The two differences that a generator must know are `Mix`, which takes steps of 256 and not a float, and `FromRows`, which panics on an unknown byte where the older code skipped it. Nothing in a game's files changes unless the game is regenerated.

## Errors and limits

- `ErrSize` is wrapped by the size errors of `Pack` and `Autotile47`. Every other error is the encoder's, the loader's validation, or a file error.
- A picture is limited by memory, and a sheet by the loader: 512 pixels on a side and 1 MiB of PNG for a sprite sheet, 64 KiB for a tile sheet.

## Verification

The tests pin the primitives on small pictures, the colors including their clamps, five values of `Hash` and its spread over 0 to 255, `FromRows` and its panic, the layout of `Autotile47` against `autotile.Rect` and `autotile.Variant` and through `tile.DecodeSquareSet`, the sheet of `Pack` through `sprite.Decode`, every refusal, and the hashes of a generated terrain sheet, sprite sheet, and clip JSON. They run natively, in WebAssembly, and on linux/amd64. What the tests cannot show is how the art looks.

## References

- [Draw pixel art in code](../docs/pixel-art.md)
- [Autotile specification](autotile-v1.md), [sprite sheet specification](sprite-sheet-v2.md), and [tile set specification](tile-set-v1.md)
- Implementation: `art/art.go`, `art/sheet.go`
