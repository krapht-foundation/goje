# Goje level JSON, version 4

**Status:** Proposed for M45. See [RFC 0045](../rfcs/0045-m45-clip-editor-and-level-builder.md).

Version 4 is the [version 2 format](level-v2.md) with a required `zones` array and these optional additions: the `sight` object of [version 3](level-v3.md), a `ground` array of surfaces with height, and a `layers` array of group names, and an optional `layer` field on placements, zones, and surfaces. Everything in versions 1 to 3 about size, rows, coordinates, placements, zones, and rejected input applies unchanged except that the `version` field is `4`. As in [ADR 0004](../decisions/0004-level-data-and-game-rules.md), the level states where things are and how high, and the game decides what they mean.

## Versions and compatibility

- `level.Decode` accepts versions 1 to 4. [Version 5](level-v5.md) adds tile layers and placements on any cell.
- A document that has a `ground` array, a `layers` array, or a `layer` field on any object is a version 4 document. A document of version 1, 2, or 3 with any of them is rejected with "NAME needs version 4", where NAME is `ground`, `layers`, or `layer`, wherever its `version` field sits in the object.
- A version 4 document requires `version`, `rows`, `placements`, and `zones`. `sight`, `ground`, and `layers` are optional. A version 4 document may have a `sight` object, which has the meaning that version 3 gives it, including the rule that a `sight_block` zone is a trigger.
- A writer writes the lowest version that holds the data: version 4 if the level has any surface, any layer, or any object with a layer; otherwise version 3 if it has a sight radius; otherwise version 2 if it has a zone; otherwise version 1. A level that uses none of the new data is byte-identical to what earlier releases wrote.
- There is nothing to convert by hand. A version 1, 2, or 3 file is a valid level with no ground and no layers, and the Level Builder opens it and exports the lowest version that holds what the level then has, so the version changes only when an author adds version 4 data.
- A reader of version 3 or earlier rejects a version 4 file by its version number and does not misread it.

## Ground

`ground` holds zero to 1,024 surface objects in file order. Each requires these fields:

| Field | Value |
| --- | --- |
| `id` | A unique integer among surfaces, from 1 to 4,294,967,295. Surfaces have their own ID space. |
| `kind` | One of `flat`, `ramp_pos_x`, `ramp_neg_x`, `ramp_pos_y`, `ramp_neg_y`, as the surface kinds of [M36](terrain-m36.md#surfaces-and-ground). |
| `x`, `y` | The zero-based column and row of the surface's first cell. |
| `w`, `h` | The width and height in cells, each at least 1. The rectangle `[x, x+w) × [y, y+h)` must lie inside the board. |
| `low`, `high` | The heights in whole projected pixels, 0 to 32,767. A `flat` surface requires `high` equal to `low`. A ramp requires `high` greater than `low`. |
| `one_way` | A JSON boolean. A one-way surface is jumped up through and stood on, as in M36. |

A ramp rises from `low` at the low edge of its rectangle to `high` at the high edge along its axis, as M36 defines. Surfaces may overlap each other, zones, walls, and placements, and a `#` cell stays terrain whatever surfaces cover it. A surface is data only: the decoder does not move, draw, or enforce anything. Surface objects reject missing, duplicated, and unknown fields, as every other object does.

## Layers

- `layers` holds zero to 16 strings in file order. A layer name is 1–32 bytes of ASCII matching `[a-z][a-z0-9_]*`, the shape of a kind, and is unique in the level.
- `layer` on a placement, a zone, or a surface is a string that must name an entry of `layers`. A missing `layer` means no layer. A level with `layer` fields requires the `layers` array that names them, and one with `layers` need not use every name.
- A layer has no effect on how the decoder reads or the engine moves anything. A game may load or draw by layer.

## The `level` package

- `Board.Surfaces()` iterates the surfaces in file order. `level.Surface` has `ID`, `Kind`, `X`, `Y`, `W`, `H`, `Low`, `High`, `OneWay`, and `Layer`. `Board.Layers()` returns the layer names in file order. `Placement` and `Zone` gain a `Layer` string, which is empty for none.
- `level.Document` collects the rows, placements, zones, sight radius, surfaces, and layers of a level, and `level.EncodeDocument(doc)` writes it. `Encode` and `EncodeSight` remain, and give what they gave before. `Document.Check` applies every rule of reading to typed data, so an editor refuses what a reader would.
- `Board.Version()` returns the version field of the document that `Decode` read, so a tool can report it.
- `collide.LevelGround(board)` returns the `collide.Ground` of the board's surfaces with the footprints of their cells, or nil when there are none. It uses the surface's ID as the ground's ID. It returns the error of `collide.NewGround` for a surface that ground refuses, which a decoded level cannot have.

## Encoder output

The root fields are written in `version`, `rows`, `placements`, `zones`, `sight`, `ground`, `layers` order, and only the optional ones that are present. The zones array is written even when it is empty. Each surface is written on one line with fields in `id`, `kind`, `x`, `y`, `w`, `h`, `low`, `high`, `one_way` order, followed by `layer` when it is set. A placement or zone with a layer has `layer` as its last field. The layers array is written on one line. The other formatting is the version 2 encoder's. Readers do not require that formatting or field order.

## Editing

The [Level Builder](../docs/levels.md) opens versions 1 to 4 and keeps what it does not touch. Its **Ground** panel draws, edits, and deletes surfaces, its **Layers** panel adds, renames, and removes layers and chooses the layer that new objects join, and its **Prefabs** panel captures and stamps [prefabs](prefab-library-v1.md). Each is one undoable action. Renaming a layer renames it on every object that names it. Removing a layer is refused while an object names it. Showing or hiding a layer is a view and is not exported. Export reports a level that a reader would reject, with the rule, and does not write it.

## Verification

- Unit tests cover every rejection above, the byte round trip of a canonical version 4 file, the bytes of versions 1 to 3 that the writers still write, and the largest legal level with surfaces and layers.
- The level fuzz test decodes arbitrary input without a panic and re-encodes whatever decodes to a document that decodes to the same data.
- `collide.LevelGround` is compared with a ground built by hand from the same surfaces.
- Chromium smokes for each panel of the Level Builder, and a round trip that plays the exported terrace level on desktop and web.

## References

[RFC 0045](../rfcs/0045-m45-clip-editor-and-level-builder.md), [version 2](level-v2.md), [version 3](level-v3.md), [M36 terrain](terrain-m36.md), and the [`level` package](../level/level.go).
