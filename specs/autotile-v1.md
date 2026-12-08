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
- The order is the ascending order of the reduced masks, which is the order of the widely used 47-tile blob sheet. A sheet that uses another order needs a table from its variant to this one, which belongs to the game.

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
