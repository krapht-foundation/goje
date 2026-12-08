# Goje autotile, version 1

This document is the contract of the `engine/autotile` package: the choice of a tile variant for a cell of a square grid from the eight cells around it. The [tile map guide](../docs/tilemaps.md) shows how to use it. The package is Preview in [the stability tiers](../docs/stability.md).

## Scope and ownership

Goje owns the mask, the reduction of a mask, the numbering of the 47 variants, and the position of a variant in a sheet. The game owns which cells are the terrain, what lies beyond the map, the art of the sheet, and when a variant is computed again. The package has no float, no clock, no random number, and calls nothing but the predicate that its caller passes. It does not read or write a file and has no format of its own: a sheet is an ordinary image.

The four-neighbor, 16-variant mask for isometric diamonds is `tile.Mask` and [the tile set](tile-set-v1.md); this package is the square, corner-aware version. The two do not share numbers.

## The mask

- A mask is a `uint8`. Its bits are the neighbors, clockwise from north: N is 1, NE is 2, E is 4, SE is 8, S is 16, SW is 32, W is 64, and NW is 128. North is the cell with `y-1`, east is `x+1`, south is `y+1`, and west is `x-1`, so +y goes down the screen, as in the canvas.
- A bit is set when that neighbor is the same terrain as the cell. The cell itself is never asked.
- `Mask(same, x, y)` calls `same` exactly eight times, in the order of the bits, for the cells `(x, y-1)`, `(x+1, y-1)`, `(x+1, y)`, `(x+1, y+1)`, `(x, y+1)`, `(x-1, y+1)`, `(x-1, y)`, and `(x-1, y-1)`. It calls it for cells outside the map too, so `same` decides what lies beyond the edge.
- `GridMask(cells, cols, x, y, edge)` is the same mask over a flat grid that holds its cells row by row, so the cell `(x, y)` is `cells[y*cols+x]` and the number of rows is `len(cells)/cols`. A neighbor outside the grid counts as `edge`. With `cols` below 1 every neighbor is outside. The cell `(x, y)` may itself be outside the grid, and a coordinate near the largest `int` does not wrap.
- **The edge of the map is a choice of the game.** `true` makes the terrain run on beyond the map, so a lake, a hedge, or a wall shows no border at the map's edge. `false` ends the terrain at the map's edge, so the border is drawn there. There is no default: every call states it.

## Reduction and numbering

- A corner bit does not change how a tile looks unless both edge bits beside it are set. `Reduce` clears NE unless N and E are set, SE unless S and E are set, SW unless S and W are set, and NW unless N and W are set. It is idempotent.
- Of the 256 masks, 47 are their own reduction. Every mask reduces to one of them, so the 256 masks fall into exactly 47 classes.
- `Variant(m)` is the position of `Reduce(m)` in the ascending list of those 47 masks. Variant 0 is the isolated cell and variant 46 is a cell surrounded on all eight sides. `Count` is 47. `Canonical(i)` is the reduced mask of variant `i`, and reports false for `i` outside 0 to 46.
- The numbering is part of this version. A change to it is a change of version, because every sheet drawn for it would be wrong.

| Variant | Mask | Neighbors set |
| --- | --- | --- |
| 0 | 0 | none |
| 1 | 1 | N |
| 2 | 4 | E |
| 3 | 5 | N, E |
| 4 | 7 | N, NE, E |
| 5 | 16 | S |
| 6 | 17 | N, S |
| 7 | 20 | E, S |
| 8 | 21 | N, E, S |
| 9 | 23 | N, NE, E, S |
| 10 | 28 | E, SE, S |
| 11 | 29 | N, E, SE, S |
| 12 | 31 | N, NE, E, SE, S |
| 13 | 64 | W |
| 14 | 65 | N, W |
| 15 | 68 | E, W |
| 16 | 69 | N, E, W |
| 17 | 71 | N, NE, E, W |
| 18 | 80 | S, W |
| 19 | 81 | N, S, W |
| 20 | 84 | E, S, W |
| 21 | 85 | N, E, S, W |
| 22 | 87 | N, NE, E, S, W |
| 23 | 92 | E, SE, S, W |
| 24 | 93 | N, E, SE, S, W |
| 25 | 95 | N, NE, E, SE, S, W |
| 26 | 112 | S, SW, W |
| 27 | 113 | N, S, SW, W |
| 28 | 116 | E, S, SW, W |
| 29 | 117 | N, E, S, SW, W |
| 30 | 119 | N, NE, E, S, SW, W |
| 31 | 124 | E, SE, S, SW, W |
| 32 | 125 | N, E, SE, S, SW, W |
| 33 | 127 | N, NE, E, SE, S, SW, W |
| 34 | 193 | N, W, NW |
| 35 | 197 | N, E, W, NW |
| 36 | 199 | N, NE, E, W, NW |
| 37 | 209 | N, S, W, NW |
| 38 | 213 | N, E, S, W, NW |
| 39 | 215 | N, NE, E, S, W, NW |
| 40 | 221 | N, E, SE, S, W, NW |
| 41 | 223 | N, NE, E, SE, S, W, NW |
| 42 | 241 | N, S, SW, W, NW |
| 43 | 245 | N, E, S, SW, W, NW |
| 44 | 247 | N, NE, E, S, SW, W, NW |
| 45 | 253 | N, E, SE, S, SW, W, NW |
| 46 | 255 | N, NE, E, SE, S, SW, W, NW |

## The sheet

- A sheet holds the 47 tiles in variant order, `Columns` (8) to a row, from the left and from the top. Variant `i` is in column `i mod 8` and row `i div 8`. The last place of the sixth row is empty. A sheet of tiles of `size` pixels is `8×size` wide and `6×size` high.
- `Rect(v, size)` is the rectangle of variant `v` in a sheet that starts at the origin: `(size×(v mod 8), size×(v div 8))` to one tile further on each axis. It is the zero rectangle for `v` outside 0 to 46 or a `size` below 1. A caller adds the sheet's offset in the launch image.
- The order is the ascending order of the reduced masks. A sheet that uses another order needs a table from its variant to this one, which belongs to the game. `Canonical(i)` gives the mask that a tool needs to build such a table.

## Other published sheets

This section records a comparison with published 47-tile blob layouts. It was made by reading the sources named here, in December 2026; the game that wrote the package did not draw or load any of these sheets, so what follows is a statement about numbers, not about art.

- **The masks are the cr31 indexes.** The [cr31 blob tileset](http://www.boristhebrave.com/permanent/24/06/cr31/stagecast/wang/blob.html) (Guy Walker's Stagecast, mirrored by Boris the Brave) weights north 1, north-east 2, east 4, south-east 8, south 16, south-west 32, west 64, and north-west 128, and reduces a corner away unless both edges beside it are set. These are this package's bits and `Reduce`, and the 47 indexes it lists, 0, 1, 4, 5, 7, 16, 17, and so on to 255, are the 47 masks of the table above.
- **The ascending, eight-column order is the same as** the sheet that the [Blobsmith autotile wirer](https://github.com/leobaray/blobsmith-autotile-wirer) for Godot 4 expects: its README says that tile `i` of the ascending list of canonical masks is at column `i % 8` and row `i / 8`, and a Godot 4.7 test on its companion page puts the all-neighbors tile, variant 46, at column 6 and row 5. A write-up on layout detection ([TerrainForge](https://deforestpeg.itch.io/terrainforge/devlog/1607442/why-your-47-tile-blob-sheet-does-not-line-up-with-the-tutorial-and-how-to-tell-which-layout-you-have)) calls the sheet that is 8 cells wide and ordered by ascending cr31 index the standard one that many packs ship. Those are reports by third parties that the authors of this package did not reproduce.
- **The cr31 packed 8 × 6 sheet differs.** cr31 also publishes a sheet that fits the 47 tiles and one copy of tile 255 into 6 rows of 8, found by a computer search, and a 7 × 7 sheet with three copies of tile 0. Both exist as pictures with the index printed on each tile. The first row of the 8 × 6 picture is the masks 20, 68, 92, 112, 28, 124, 116, 80, so it is not in ascending order. The table gives the variant of this package for each cell of that picture, read from the printed indexes and checked to hold the 47 reduced masks and no other:

```text
 7 15 23 26 10 31 28 18
 8 20 22 40 33 46 42  6
11 29 21 25 44 39 37  1
 9 38 19 12 45 32 27  5
 3 16 24 30 41 46 43 14
 0  2 17 34  4 36 35 13
```

  To draw this package's sheet from a sheet in that layout, copy the tile at row `r` and column `c` of the picture to the place of the variant that the table has there. The second 46 is the duplicate of tile 255. The 7 × 7 sheet was not transcribed.
- **A tool that numbers from another side differs.** A widely read [article on autotile formats](https://thepowertobringlight.blogspot.com/2016/11/autotiles-formats-and-algorithms.html) starts its bits at west and runs clockwise (west 1, north-west 2, north 4, and so on), then orders the 47 filtered codes ascending. Its code is the code of this package rotated left by two bits, so its order is not this one. A mask `t` in that article's numbering is a mask `t>>2 | t<<6` of this package, so the conversion is to rotate it right by two bits before calling `Variant`; the tile it names is then looked up in that tool's own order, which is the ascending order of its own codes.
- **Not compared.** Godot 4's terrain system has no fixed sheet: each tile of a `TileSet` carries its own peering bits, so any order works once it is wired, and the wirer above wires the ascending one. The Godot 3 "3x3 minimal" template is a 12 × 4 sheet; no source that gives its order as text was found, so it was not compared. RPG Maker XP and VX autotiles are made of quarter tiles that an importer assembles, so their order does not apply. Tiled has no fixed 47-tile sheet that was found. A game that uses one of these needs its own table.

## Whole maps

`Variants(dst, cells, cols, edge)` writes `Variant(GridMask(cells, cols, x, y, edge))` for every cell, row by row. It returns `ErrSize` and writes nothing when `cols` is below 1, when `len(cells)` is not a multiple of `cols`, or when `len(dst)` is not `len(cells)`. An empty grid is valid. A cell that is not the terrain gets a variant too, which the game ignores. `Variants` allocates nothing.

## Hash

The package keeps no state a game hashes. The variants of a map are a pure function of its terrain and the `edge` choice, so a game that computes them at load and after a change need not hash them. The tests pin the variants of a seeded 64 by 64 map, with both choices of `edge`, with an FNV-1a hash that is the same on every target.

## Limits

- Square cells and one terrain at a time. A map with several terrains computes one grid of booleans for each terrain that has edges.
- No transitions between two different terrains in one tile: lay the edge tile of the upper terrain over the base tile of the lower one.
- The variants are computed for the whole map; recomputing the nine cells around a changed cell is the game's loop over `GridMask`.

## Verification

The package's tests pin that the 256 masks fall into 47 classes in the order above, that `Canonical` is the inverse of `Variant` on reduced masks, the order of the calls of `Mask`, that `GridMask` equals `Mask` over every cell of and around a grid with both choices of `edge`, the corners of a small map, every refused size, the rectangles of a sheet, the absence of allocation, and the hash of a seeded sweep. They run natively, on linux/amd64, and in WebAssembly.
