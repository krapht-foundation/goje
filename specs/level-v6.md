# Goje level JSON, version 6

**Status:** Proposed for the release after v0.4.0. It answers one friction log, a physics puzzle game built on v0.4.0 whose placements needed a material, a rotation, and a health that it carried in the kind string (`wood_4x1`, `glass_1x3`) and the file name. A second report, of a farm game, shows the same pressure from the other side: it carried per-cell facts in zone names and a side table. See [ADR 0004](../decisions/0004-level-data-and-game-rules.md): the level states where things are, and the game decides what they mean.

Version 6 is the [version 5 format](level-v5.md) with one optional addition: a `props` object on a placement. Everything in versions 1 to 5 about size, rows, coordinates, placements, zones, ground, layers, tile layers, `anywhere`, and rejected input applies unchanged except that the `version` field is `6`.

## Versions and compatibility

- `level.Decode` accepts versions 1 to 6.
- A document in which any placement has a `props` field is a version 6 document. A document of version 1 to 5 with one is rejected with "props need version 6", wherever its `version` field sits in the object.
- A version 6 document requires `version`, `rows`, `placements`, and `zones`, as version 4 and 5 do. Its optional root fields have the meaning that earlier versions give them. A version 6 document need not use `props`, but a writer does not write one that does not.
- A writer writes the lowest version that holds the data: version 6 if any placement has props, and otherwise what version 5 specifies. A level with no props is byte-identical to what earlier releases wrote and keeps its version number.
- A reader of version 5 or earlier rejects a version 6 file by its version number and does not misread it. There is nothing to convert: a level of version 1 to 5 is a valid level whose placements have no props.

## Props

`props` is an optional field of a placement, after `layer` when a writer writes both. It is a JSON object of 1 to 8 entries. An empty object is rejected, so that a level has one spelling of "no props", which is the absence of the field.

| Part | Rule |
| --- | --- |
| Key | 1–32 bytes of ASCII matching `[a-z][a-z0-9_]*`, the shape of a kind. A key appears once in an object. |
| Integer value | A JSON integer from -2,147,483,648 to 2,147,483,647, written in decimal without a fraction or an exponent. A number with a fraction, an exponent, or a value outside the range is rejected. |
| String value | 0–64 bytes, each a printable ASCII byte from 0x20 to 0x7e other than `"` and `\`, so a string never needs an escape. |
| Boolean value | `true` or `false`. |

Any other value, which is `null`, an array, or an object, is rejected. Floats are excluded so that a value is exact and a level hashes the same on every target, as [fine math](fine-math-v1.md) and the rest of Goje require. A game that needs a fraction stores an integer in a unit it defines.

Errors name the placement by its ID when the placement object has an `id` before `props`, which every Goje writer produces, and otherwise by its position in the array: `placement ID 7: props: prop "hp": a number is a 32-bit integer`. The messages for a duplicate key, a bad key, a bad string, a value of another type, an empty object, and more than 8 entries each name the rule.

A prop is data only: the decoder does not know which keys a game uses, as it does not know which kinds it uses, and does not enforce or draw anything. A game that needs a key checks for it when it loads the level. Props have no effect on cells, occupancy, IDs, layers, or `anywhere`.

Zones, surfaces, and tile layers have no props. The reports of two games give no case for them: the farm game encoded terrain in zone kinds and asked for a tile layer, which version 5 added, and the puzzle game's needs were all per object. A game that needs data on a zone can use a placement inside it, and a later version can add `props` to zones if a game shows the need.

The document limit of 256 KiB applies as before. At the limit of 8 props of 32-byte keys and 64-byte strings a placement takes about 900 bytes, so a level that uses props on all 1,024 placements at their largest is rejected for size, as any level over the limit is.

## Encoder output

A placement with props is written on one line as `{"id": N, "kind": "K", "x": X, "y": Y, "props": {"a": 1, "b": "text", "c": true}}`, with `layer` before `props` when set. Keys are written in byte order. `level.NewProps` and the decoder both put props into that order, so the same props give the same bytes whatever order the file or the caller listed them in. Integers are written in decimal, strings between quotes without escapes, and booleans as `true` and `false`. The other formatting is the version 5 encoder's. Readers do not require that formatting or the key order.

## The `level` package

- `level.Props` holds a placement's properties and is comparable, so `level.Placement` stays comparable too. The zero `Props` has none. `level.NewProps(entries map[string]any)` returns the `Props` of keys that map to an `int`, a `string`, or a `bool`, and returns an error for any other value, a bad key, an out-of-range integer, a bad string, or more than `level.MaxProps` entries. No entries give the zero `Props`.
- `Props.Len()` returns the number of entries. `Props.Int(key)`, `Props.Text(key)`, and `Props.Bool(key)` return the value and whether the key holds a value of that type. `Props.All()` yields every key and value in key order, the value being an `int`, a `string`, or a `bool`.
- `level.Placement` gains `Props`. `level.MaxProps` is 8, `level.MaxPropText` is 64, and `level.MinPropInt` and `level.MaxPropInt` are the 32-bit bounds.
- `level.EncodeDocument` writes version 6 when a placement of `Document.Placements` has props, and `Document.Check` needs no new rule because a `Props` is valid by construction.
- A [prefab](prefab-library-v1.md) does not carry props, and `Prefab.Check` rejects a placement that has them.

## Editing

The [Level Builder](../docs/levels.md) opens a version 6 level and keeps every placement's props unchanged through each edit, move, change of kind, deletion with undo, and export, so a level that it opens and exports without edits has the same bytes. It does not show or edit props: they are edited in the JSON file or written from code. A prefab captured from a level leaves props out. `levelcheck`, `projectcheck`, and `project.Load` report a props problem as the decoder does. A game's own keys are checked against a declaration in `goje.json`, which the [project manifest](project-v1.md#declared-props) adds in a later release and which needs no change of this format.

## Generated levels

A game that generates its map, such as a dungeon floor from a seed, has no need for a level file or a tile layer for it: the cells are game state, which the game describes with `statefields` (`statefields.Uint16s` for 16-bit cells) so that the hash, the save, and the desync list agree. The [level guide](../docs/levels.md#generate-a-floor-at-run-time) gives the recipe. The format does not change for it.

## Verification

- Unit tests cover every rejection above, the byte round trip of a canonical version 6 file, that a level without props keeps its version and bytes, that file order does not change the written order, the limits of each value type, and that the error names the placement ID.
- The level fuzz tests decode arbitrary input without a panic, check that no accepted level of an older version has props and none has more than 8, and re-encode whatever decodes to a document that decodes to the same placements.
- Tests of `levelcheck` and `project.Load` check that a broken prop is reported with the placement's ID. A Level Builder test checks that opening and exporting a version 6 level gives the same bytes, and that a move, a change of kind, and an undo keep the props.

## Later versions

[Version 7](level-v7.md) adds a `props` object on the document root, for data that belongs to the level, such as a title. A version 6 reader rejects it by its version number.

## References

[Version 5](level-v5.md), [ADR 0004](../decisions/0004-level-data-and-game-rules.md), the [`level` package](../level/props.go), the [project manifest](project-v1.md), and the [level guide](../docs/levels.md#give-a-placement-properties).
