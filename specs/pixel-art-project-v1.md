# Goje pixel art project, version 1

**Status:** Proposed for M44. See [RFC 0044](../rfcs/0044-m44-pixel-art-and-tile-makers.md).

A pixel art project is one UTF-8 JSON document that holds a layered, animated sprite for the Pixel Art Maker: its canvas, palette, layers, and clips of frames. The editor exports a [version 1 sprite sheet](sprite-sheet-v1.md) from it. A game never reads a project.

```json
{
  "version": 1,
  "width": 24,
  "height": 20,
  "pivotX": 12,
  "pivotY": 20,
  "palette": ["#2a1f3d", "#e04848", "#f4f1eb"],
  "layers": [
    { "name": "body", "visible": true },
    { "name": "shadow", "visible": false }
  ],
  "clips": [
    {
      "name": "idle",
      "frames": [
        { "ticks": 30, "cels": ["iVBORw0KGgo...", ""] },
        { "ticks": 30, "cels": ["iVBORw0KGgo...", ""] }
      ]
    }
  ]
}
```

## The file

- The document is at most 8 MiB including whitespace. The root is one object. Fields are case-sensitive and required, and can appear in any order. Missing, unknown, duplicate, and null fields are invalid at every level. Trailing whitespace is allowed; extra values and other trailing data are not.
- `version` is the JSON integer `1`. All numbers are JSON integers; decimal and exponent spellings are invalid.
- `width` and `height` are 1–512, the size of every cel.
- `pivotX` and `pivotY` are offsets from the upper-left of the canvas. `pivotX` is 0 to `width` and `pivotY` is 0 to `height`. Every exported frame has this pivot.
- `palette` has 0–256 strings of the form `#rrggbb` in lowercase hexadecimal, with no repeats. The order is the order of the swatches. The palette is an authoring aid: pixels hold their colors, not indexes.
- `layers` has 1–16 objects, bottom to top. `name` is 1–32 bytes of UTF-8 text with no control characters, and `visible` is a JSON boolean. Names need not be unique.
- `clips` has 1–32 objects. `name` follows the clip rules of the sprite sheet: 1–32 bytes, a lowercase ASCII letter and then lowercase letters, digits, and underscores, and unique in the document. A clip has 1 or more `frames`, and the document has 1–256 frames in total.
- A frame has `ticks`, 1–3,600, and `cels`, an array with one entry for each layer in the order of `layers`. A cel is the empty string, for a cel with no pixels, or a standard base64 string, with padding and no line breaks, of a PNG of exactly `width` × `height` pixels. The PNG is read as straight-alpha 8-bit RGBA, and its metadata is ignored and not kept.
- A cel is read with the PNG checks of the sprite format: the header is checked before the pixels are allocated, and a PNG may not be more than 1 MiB or have data after its last chunk.
- The decoded size of all cels, `width × height × 4` bytes for each non-empty cel, is at most 64 MiB. A reader adds each cel's size from its header before it decodes any, and refuses the document at the first cel that passes the limit.

A reader returns no partial document on failure, and the open document stays as it was.

## Opening a PNG

A plain PNG that meets the sprite sheet limits opens as a document of that size, with one layer named `layer 1`, one clip named `main`, one frame of 6 ticks, no palette swatches, and the pivot at the bottom center, `width / 2` rounded down and `height`.

## The editing model

- The active layer, frame, and clip, the zoom, the onion skin settings, and a playing clip are view state. They are not in the project file and are not undone.
- A document has a history of at most 64 transactions and 8 MiB of retained change data, evicting the oldest first. The following are one transaction each: a stroke, adding, removing, renaming, moving, and hiding or showing a layer, adding, copying, removing, and moving a frame, adding, renaming, removing, and moving a clip, changing a frame's duration, changing the pivot, and changing the palette. A change that leaves the document as it was is not a transaction and does not discard redo. A removed layer, frame, or clip keeps its cels in its transaction, and counts their allocated bytes against the budget.
- The pencil paints on the active layer's cel in the active frame. The eraser clears it to transparent. Strokes, interpolation, and cancelation are as in [RFC 0011](../rfcs/0011-m10-pixel-art-maker.md).
- Adding a frame appends a transparent frame of the same duration to a clip. Copying a frame inserts a copy of every cel after it. Adding a layer adds a transparent cel to every frame.
- A document has at least one layer, one clip, and one frame in each clip. An operation that would leave less is refused.
- Changing a palette swatch to a new color recolors every pixel of every cel that has the old color, with full alpha, to the new color, and keeps its alpha channel as it was. If the new color is already a swatch, the change is refused. Removing a swatch does not change any pixel.
- Filling the palette from the artwork lists the unique opaque colors of the visible layers of every frame in order of first appearance, going through clips, frames, then layers from the bottom up and pixels in rows, and keeps at most 256. Filling it from a PNG lists the unique colors of the PNG in the same way, ignoring fully transparent pixels. Both replace the palette and are one transaction. A palette downloaded as a PNG is one row of one pixel for each swatch.
- Dirty state compares the document with its last successful open, creation, or project download.
- The cels of an open project hold at most 64 MiB of pixels, as a file may. An edit that would pass it, painting on a transparent cel or copying a frame, is refused.

## Onion skinning

With a count `n` of 0–3 before and after, the view draws the active clip's `n` previous frames and `n` next frames behind the active frame's pixels, the previous ones tinted red and the next ones tinted green, each at one quarter of its alpha, with the farther frames fainter. The frames are those of the active clip only. The first frame has no previous frame and the last has no next frame. Onion skin is not in an export.

## Playing a clip

The editor plays the active clip in a loop at the document's frame durations, 60 ticks a second, from the active frame, flattened with the visible layers. Playing does not change the document and does not enter the history.

## The export

- The export flattens each frame: it draws the visible layers from bottom to top with the "over" operator on straight-alpha 8-bit pixels. Hidden layers are left out.
- Frames are taken clip by clip in the document's order. A frame whose flattened pixels equal those of an earlier frame shares that frame's rectangle.
- The sheet is a grid of `width × height` cells, filled left to right and then top to bottom with the distinct frames, with `columns = min(distinct frames, floor(512 / width))`. The sheet is `columns × width` by `rows × height` pixels, with transparent pixels in unused cells. If it is over 512 pixels on either axis, the export fails naming the axis. The PNG is encoded as in RFC 0011 and fails if it is over 1 MiB.
- The JSON is a version 1 sprite sheet. Each clip has the same name and frames in the same order. Each frame has the rectangle of its cell, `pivotX` and `pivotY` of the document, and its `ticks`. The JSON has no events or hitboxes, and is written by the same encoder as the Sprite Clip Editor's, so it passes `spritecheck` and `sprite.Decode`.
- The same document gives the same PNG and JSON bytes within the same encoder build.
- An export fails as a whole. It leaves the document as it was and does not mark it saved.

## Limits and errors

- File, cel, and decoded limits are above. Counts: 16 layers, 32 clips, 256 frames, 256 swatches, 64 transactions.
- A refused open or import reports the first violated rule as text and does not name or read any other file.
- The editor reads only files the user selects, never uploads them, and never overwrites a source.

## Verification

- Headless tests for each rule above, on native and WebAssembly: flattening against hand-computed pixels, every operation and its undo, the budget, the export layout and its decoding with `sprite.Decode`, the project's round trip, and each class of malformed file.
- A Chromium smoke for each feature of [RFC 0044](../rfcs/0044-m44-pixel-art-and-tile-makers.md), ending with the downloaded sheet and JSON compared with the authored pixels and clips.
