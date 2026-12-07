# Goje tile set, version 1, and project manifest version 2

**Status:** Proposed for M44. See [RFC 0044](../rfcs/0044-m44-pixel-art-and-tile-makers.md).

A tile set is one PNG of 16 ground tiles, one for each combination of the four neighbors of a cell that are ground. A game picks the tile for a cell from what lies next to it, so the ground has an edge where it ends. The [project manifest](project-v1.md) names the set in version 2.

## The tile set PNG

- The PNG is exactly 128 × 64 pixels and at most 64 KiB encoded, including ancillary chunks, and has no data after its last chunk. It holds 16 tiles of 32 × 16 pixels in 4 columns and 4 rows. Transparency is permitted, and the source's color model and alpha are kept.
- Tile `m`, for `m` from 0 to 15, is the rectangle with its upper-left corner at `(32 × (m mod 4), 16 × (m div 4))`.
- `m` is the mask of the cell: the sum of 1 if the cell north of it is ground, 2 if the cell to the east is, 4 if the cell to the south is, and 8 if the cell to the west is. North is the cell with `y - 1`, east is `x + 1`, south is `y + 1`, and west is `x - 1`, in the grid of the level, whose +x goes down and to the right on the screen in the [isometric view](world-view-m2.md). Tile 15 is a cell in the middle of ground, and tile 0 is a cell with no ground beside it.
- On the 32 × 16 diamond that a tile is drawn on, north (`y - 1`) is the upper right side, east (`x + 1`) is the lower right side, south (`y + 1`) is the lower left side, and west (`x - 1`) is the upper left side. A neighbor that is not ground leaves its side as an edge.
- A cell outside the level is not ground. Which cells are ground is the game's choice. The reference games use the walkable cells.
- Diagonal neighbors are not used.

## The code

- `tile.DecodeSet(r)` reads the PNG with the checks above, before it allocates pixels, and returns no partial set on failure. `tile.EncodeSet(image)` writes one, refusing another size, as `tile.EncodePNG` does for a tile.
- `Set.Image()` returns the read-only PNG pixels, and `Set.Variant(mask)` returns the rectangle of a tile in them, for a mask of 0 to 15 and the zero rectangle for another value.
- `tile.Mask(ground func(x, y int) bool, x, y int) uint8` returns the mask of a cell. It calls `ground` for the four neighbors only, and so for cells outside the level too.

## Manifest version 2

- A version 2 manifest is the [version 1](project-v1.md) object with one more optional field, `autotile`, the relative path of a tile set PNG. The path follows the rules of `ground`: its final component ends in `.png`.
- A reader reads versions 1 and 2. A version 1 manifest that has an `autotile` field is invalid, wherever the `version` field sits in the object. Missing, duplicate, unknown, and null fields are invalid as before, and the file is still at most 4 KiB.
- `ground` is still required. It is the tile that a tool that does not read sets shows, and a game that does not use sets can ignore `autotile`.
- A manifest with an `autotile` has the default 32 × 16 ground: it is invalid if it also declares a different [`groundSize`](project-v1.md#ground-size).
- A writer writes the lowest version that holds the data: version 1 without `autotile`, version 2 with it.
- `project.Load` reads the set with `tile.DecodeSet` when the field is present, and returns it as `Project.Autotile`, which is nil when the field is absent. It returns no partial project on failure.
- `projectcheck` reports whether the project has a set.

## The Tile Maker's set mode

- A set document holds 16 tiles, an active tile, and a history for each tile. Open reads a set PNG, and a plain 32 × 16 tile opens as 16 copies of that tile. A candidate is checked before it replaces the document, and the discard prompt of the Tile Maker applies.
- Generating edges takes the interior tile, which is tile 15, and an edge color. It sets every other tile to a copy of the interior tile and then, for each side that the mask lacks, draws the line of that side of the diamond in the edge color over the pixels of the copy that are not transparent. The diamond's corners are the pixels top `(16, 0)`, right `(31, 8)`, bottom `(16, 15)`, and left `(0, 8)`. A side's line is drawn between the two corners that bound it with the Tile Maker's line algorithm: top to right for north, right to bottom for east, bottom to left for south, and left to top for west. Generating is deterministic, is one transaction for each tile it changes, and is refused while a stroke is active.
- The preview is a map of 8 × 8 cells that the user toggles between ground and not ground. It draws each ground cell with the tile for its mask, on the isometric diamond layout of the reference games, and it is view state that is not saved.
- Download writes the 128 × 64 PNG. The Tile Maker's single tile mode and its output are unchanged.

## Limits and errors

- A set that is another size, over 64 KiB, or has data after the PNG is refused with an error that names the limit. A refused open leaves the document as it was.
- A manifest with `autotile` and version 1, an `autotile` path that breaks the path rules, and a set file that is missing or is not a regular file are invalid.

## Verification

- Tests of `tile.Mask` on a board with an edge, a corner, a pillar, and an island, with ground outside the level counted as not ground, and of the set's decoding and encoding on native and WebAssembly, with every malformed size.
- Tests of the manifest in both versions, the refusal of `autotile` in version 1, and `projectcheck` on both.
- Edge generation tests on the tile's pixels, including that no transparent pixel changes and that tile 15 is the interior tile.
- A Chromium smoke of the Tile Maker's set mode, and a round trip that draws the playground's ground from a downloaded set on native OpenGL and Chromium WebGL.
