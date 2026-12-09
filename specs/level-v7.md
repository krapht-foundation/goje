# Goje level JSON, version 7

**Status:** Proposed for the release after v0.5.0. It answers a finding of a physics puzzle game ported to v0.5.0: the game needed a level title, which version 6 allows only on a placement, so the title rode on the one sling placement and a level with two slings, or none, had no title. See [ADR 0004](../decisions/0004-level-data-and-game-rules.md): the level states where things are and the data that belongs to it, and the game decides what they mean.

Version 7 is the [version 6 format](level-v6.md) with one optional addition: a `props` object on the document root. Everything in versions 1 to 6 about size, rows, coordinates, placements and their props, zones, ground, layers, tile layers, `anywhere`, and rejected input applies unchanged except that the `version` field is `7`.

## Versions and compatibility

- `level.Decode` accepts versions 1 to 7.
- A document with a root `props` field is a version 7 document. A document of version 1 to 6 with one is rejected with "level props need version 7", wherever its `version` field sits in the object.
- A version 7 document requires `version`, `rows`, `placements`, and `zones`, as versions 4 to 6 do. Its optional root fields have the meaning that earlier versions give them, and the placement `props` of [version 6](level-v6.md) are valid in it. A version 7 document need not use root `props`, but a writer does not write one that does not.
- A writer writes the lowest version that holds the data: version 7 if the level has root props, and otherwise what version 6 specifies. A level without root props is byte-identical to what v0.5.0 wrote and keeps its version number.
- A reader of version 6 or earlier rejects a version 7 file by its version number and does not misread it. There is nothing to convert: a level of version 1 to 6 is a valid level that has no root props.

## Props

The root `props` object has the rules of a [placement's `props`](level-v6.md#props) without change: 1 to 8 entries, an empty object rejected, a key of the shape of a kind and unique, and an integer, a string, or a boolean as the value, with the same ranges and the same ASCII restriction on strings. The same decoder code reads both, so the limits cannot differ. An error names the field: `level: props: prop "par": a number is a 32-bit integer`.

Root props are data only. The decoder does not know which keys a game uses, does not enforce or draw anything, and the props have no effect on cells, placements, IDs, zones, or layers. The document limit of 256 KiB applies as before.

## Encoder output

The root `props` is written last, after `anywhere`, as `,\n  "props": {"par": 3, "title": "Warm up"}` on one line with its keys in byte order, the format that placement props use. `level.NewProps` and the decoder put the keys in that order, so the same props give the same bytes whatever order the file or the caller listed them in. Readers do not require that formatting or the key order.

## The `level` package

- `level.Document` gains `Props`, and `level.Board` gains `Props()`, which returns the level's own props and the zero `Props` when there are none. `level.EncodeDocument` writes version 7 when `Document.Props` is not the zero `Props`.
- `Board.CheckLevelProps(declared map[string]string)` checks the root props against the keys and types ("int", "string", "bool") that a [project manifest](project-v1.md#declared-props) declares as `levelProps`, and `Board.CheckPlacementProps(declared map[string]map[string]string)` does so for the placements of each kind.
- A [prefab](prefab-library-v1.md) is a set of placements and carries no props of either kind. Capturing a prefab from a version 7 level changes nothing in the level.

## Editing

The [Level Builder](../docs/levels.md) opens a version 7 level and keeps the root props unchanged through each edit, move, change of kind, deletion with undo, and export, so a level that it opens and exports without edits has the same bytes. It does not show or edit them. They are edited in the JSON file or written from code.

## Verification

- Unit tests cover each rejection above, the byte round trip of a canonical version 7 file, that a level without root props keeps its version and bytes, and the check of declared keys and types.
- The level fuzz test decodes arbitrary input without a panic, checks that no accepted level of version 6 or earlier has root props and none has more than 8, and seeds a version 7 document.
- A Level Builder test checks that opening and exporting a version 7 level gives the same bytes, and that a move, an undo, and a prefab capture keep the props.

## References

[Version 6](level-v6.md), [ADR 0004](../decisions/0004-level-data-and-game-rules.md), the [project manifest](project-v1.md), and the [level guide](../docs/levels.md#give-the-level-its-own-props).
