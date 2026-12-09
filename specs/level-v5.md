# Goje level JSON, version 5

**Status:** Proposed for the release after v0.3.0. It answers the friction logs of two games built on v0.3.0, a tower-defense game and a roguelike, whose levels needed per-cell terrain and placements on any cell. See [ADR 0004](../decisions/0004-level-data-and-game-rules.md): the level states where things are, and the game decides what they mean.

Version 5 is the [version 4 format](level-v4.md) with two optional additions: a `tiles` array of named per-cell integer grids, and an `anywhere` array of placement kinds that may stand on a wall cell. Everything in versions 1 to 4 about size, rows, coordinates, placements, zones, ground, layers, and rejected input applies unchanged except that the `version` field is `5`.

## Versions and compatibility

- `level.Decode` accepts versions 1 to 5. [Version 6](level-v6.md) adds free-form properties on placements.
- A document that has a `tiles` or an `anywhere` field is a version 5 document. A document of version 1 to 4 with either is rejected with "tiles need version 5" or "anywhere needs version 5", wherever its `version` field sits in the object.
- A version 5 document requires `version`, `rows`, `placements`, and `zones`, as version 4 does. `sight`, `ground`, `layers`, `tiles`, and `anywhere` are optional, and `sight` has the meaning that version 3 gives it.
- A writer writes the lowest version that holds the data: version 5 if the level has a tile layer or an `anywhere` kind, and otherwise what version 4 specifies. A level that uses neither is byte-identical to what earlier releases wrote.
- A reader of version 4 or earlier rejects a version 5 file by its version number and does not misread it.
- A writer that has placement props writes [version 6](level-v6.md) instead, and a version 5 document with a `props` field is rejected with "props need version 6".

## Tile layers

`tiles` holds zero to 8 objects in file order, each with exactly these fields:

| Field | Value |
| --- | --- |
| `name` | 1–32 bytes of ASCII matching `[a-z][a-z0-9_]*`, the shape of a kind, unique among the level's tile layers. Tile layers and the `layers` of version 4 are separate name spaces. |
| `rows` | An array of strings, as many as the level's `rows`, each as many characters as a level row. |

A character of a tile row is a value from 0 to 61: `0` to `9` are 0 to 9, `a` to `z` are 10 to 35, and `A` to `Z` are 36 to 61. Any other character is rejected as `tile layer "NAME": cell (x, y): byte 0xNN is not a tile value`. The characters keep a layer readable and diffable, and one character per cell bounds a layer at 16,384 bytes, so the largest legal level with 8 layers on a 128 × 128 board stays within the 256 KiB limit of every version. A document whose layers, placements, and zones together exceed that limit is rejected as any other level is.

A tile value is data only: the decoder does not draw, move, or enforce anything, and a game decides what each value means. A tile layer covers every cell, walls included, and does not change which cells are walls. A level of floor cells only, with its terrain in a tile layer, is valid.

## Placements on any cell

`anywhere` holds zero to 16 distinct strings, each with the shape of a kind. A placement whose kind is listed may stand on any cell inside the board, including a `#` wall. A placement of any other kind needs a `.` cell as before. The one placement per cell and unique ID rules are unchanged. `anywhere` has no effect on zones, surfaces, or tile layers, which may always cover wall cells.

## The `level` package

- `level.TileLayer` has `Name` and `Rows`. `level.TileRow(values []uint8)` builds a row from values, and a value above `level.MaxTile`, 61, becomes a byte that `Document.Check` rejects. `level.MaxTileLayers` is 8 and `level.MaxAnywhere` is 16.
- `Board.TileLayers()` returns the layer names in file order, `Board.Tiles(name)` returns a `level.Tiles` and whether the layer exists, `Tiles.At(x, y)` returns the value of a cell and `false` outside the board, and `Tiles.Rows()` returns the layer's row strings. `Board.Anywhere()` returns the `anywhere` kinds.
- `level.Document` gains `Tiles []TileLayer` and `Anywhere []string`, and `EncodeDocument` writes them. `Document.Check` applies every rule of reading, including that each layer matches the board's size.
- `level.ValidKind(kind)` reports whether a string has the shape of a kind, and `Board.CheckKinds(placements, zones)` reports the first placement or zone whose kind is not in a list, where an empty list is not checked. A [version 3 project manifest](project-v1.md#version-3) and `levelcheck` use it. `Board.CheckTileLayers(maxima map[string]int)` does the same for tile layers: it reports the first layer that `maxima` does not name and then the first cell, in row order, whose value is above its layer's maximum. A layer that the map names and the level lacks is not an error, and an empty map is not checked. The manifest's `tileLayers` field and `levelcheck -tiles NAME=MAX,...` use it. The format of a level does not change.

## Encoder output

The root fields are written in `version`, `rows`, `placements`, `zones`, `sight`, `ground`, `layers`, `tiles`, `anywhere` order, and only the optional ones that are present. A tile layer is written as `{"name": "NAME", "rows": [` followed by one row per line and `]}`, and the `anywhere` array on one line. The other formatting is the version 4 encoder's. Readers do not require that formatting or field order.

## Editing

The [Level Builder](../docs/levels.md) opens a version 5 level and keeps its tile layers and `anywhere` kinds unchanged through every edit, undo, and export. It does not draw or edit tile layers. It allows a placement of an `anywhere` kind on a wall cell, in an addition, a move, and a change of kind, and refuses any other placement on a wall as it did before.

## Verification

- Unit tests cover every rejection above, the byte round trip of a canonical version 5 file, every value of the alphabet, the largest legal level with 8 tile layers, and that a placement on a wall is accepted for a listed kind only.
- The level fuzz test decodes arbitrary input without a panic and checks that every accepted tile layer holds values from 0 to 61 and that every placement on a wall has a listed kind.
- A Level Builder test opens a version 5 level, edits it, and checks that the export keeps both additions, and that undo restores the exact bytes.

## References

[Version 4](level-v4.md), [version 6](level-v6.md), [ADR 0004](../decisions/0004-level-data-and-game-rules.md), the [`level` package](../level/tiles.go), and the [project manifest](project-v1.md).
