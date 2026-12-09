# Goje prefab library, version 1

**Status:** Proposed for M45. See [RFC 0045](../rfcs/0045-m45-clip-editor-and-level-builder.md).

A prefab library is one UTF-8 JSON file of named groups of placements, zones, and ground surfaces, with positions relative to a corner. The Level Builder captures a rectangle of a level into a prefab and stamps a prefab into a level. A library is an authoring file: a [level](level-v4.md) never refers to one, and a game never reads one.

```json
{
  "version": 1,
  "prefabs": [
    {
      "name": "guard_post",
      "width": 3,
      "height": 2,
      "placements": [{ "kind": "guard", "x": 1, "y": 1 }],
      "zones": [{ "kind": "alarm", "role": "trigger", "x": 0, "y": 0, "w": 3, "h": 2, "bottom": 0, "top": 32 }],
      "ground": [{ "kind": "flat", "x": 0, "y": 0, "w": 3, "h": 1, "low": 8, "high": 8, "one_way": false, "layer": "ledge" }]
    }
  ]
}
```

## The file

- The document is at most 256 KiB including whitespace, and one JSON object. Fields are case-sensitive and required unless this document says optional, in any order. Missing, unknown, duplicate, and null fields are invalid at every level. Numbers are JSON integers. Trailing whitespace is allowed and other trailing data is not.
- `version` is the JSON integer `1`. `prefabs` holds 0 to 64 prefabs. A prefab `name` is 1–32 bytes of ASCII matching `[a-z][a-z0-9_]*` and is unique in the library.
- `width` and `height` are 1–64, the size in cells of the rectangle the prefab covers.
- `placements`, `zones`, and `ground` each hold 0 to 256 objects in file order, with the fields of [version 4](level-v4.md) except that there is no `id` and that `x` and `y` are relative to the prefab's upper-left cell. A placement has `kind`, `x`, and `y`. A zone has `kind`, `role`, `x`, `y`, `w`, `h`, `bottom`, and `top`. A surface has `kind`, `x`, `y`, `w`, `h`, `low`, `high`, and `one_way`. Each may have `layer`, a layer name of the shape that version 4 gives.
- Every object lies inside `[0, width) × [0, height)`: a placement's cell, and the whole rectangle of a zone or surface. The other rules of an object are those of version 4: kinds, roles, heights, ramp and flat rules. Two placements of a prefab do not share a cell.
- A prefab has at least one object.
- A prefab placement has no `props`, the field that [version 6](level-v6.md) gives a level's placement, and `Prefab.Check` rejects a placement that has them.

A reader returns no partial library on failure. `level.DecodePrefabs` reads a library, `level.EncodePrefabs` writes it, and `Prefab.Check` and `level.CheckPrefabs` apply these rules to typed data. The encoder writes each object on its own line and an empty array as `[]`, so the same content gives the same bytes.

## Capture

`Capture(name, rectangle)` makes a prefab from a level. It takes every placement whose cell is inside the rectangle and every zone and surface whose whole rectangle is inside it, in the level's order, with positions relative to the rectangle's upper-left cell and their layers. An object that is only partly inside is left out. The rectangle must be inside the board, at most 64 cells on each side, and must hold at least one object. The name must be new in the library. Capture adds the prefab to the library, as one undoable action whose undo removes the prefab again from the library that was open when it ran. A level's terrain, IDs, sight radius, and the layers that no captured object names are not captured.

## Stamp

`Stamp(name, x, y)` adds a prefab's objects to the level with the prefab's upper-left cell at `(x, y)`. It is one undoable action that adds every object or none:

- Every object must be inside the board after moving. A placement must land on a walkable cell that no placement occupies.
- Placements, zones, and surfaces take IDs one above the largest ID of their kind in the level, in the order of the prefab, which is `1` when the level has none. IDs are never reused within one stamp.
- The level may not pass 1,024 placements, 1,024 zones, or 1,024 surfaces.
- A layer that an object names and the level lacks is added to the level's layers, after the existing ones, in the order of first use, unless that would pass 16 layers. A prefab layer that the level has is used as it is.
- A stamp that breaks a rule is refused with the first rule it breaks, and the level and its history are unchanged.

## The library in the editor

The Level Builder opens a library file, lists its prefabs with their sizes and counts, and downloads the library with the same bytes for the same content. A library has its own dirty state. A prefab can be removed from the library, which is one action that does not touch any level. Opening a level keeps the library of the session. Opening a library replaces the one in the editor, with the discard prompt of the other files when it has unsaved changes.

## Verification

Unit tests cover every rejection above, the byte round trip of a canonical library, capture of whole and partial objects, stamping on a board with walls and placements, each refusal, ID allocation, layer addition and its limit, and undo and redo of both. A Chromium smoke captures a region in one level, downloads the library, opens it in another, stamps it, and compares the export.

## References

[RFC 0045](../rfcs/0045-m45-clip-editor-and-level-builder.md) and [level version 4](level-v4.md).
