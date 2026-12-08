# Goje project manifest, version 1

A project is a directory containing `goje.json`, one or, from [version 3](#version-3), several [level](level-v1.md) [documents](level-v5.md), and one [ground tile PNG](../docs/playground.md#validate-custom-ground-art). The [M7 RFC](../rfcs/0008-m7-game-projects.md) defines how games use these files together.

```json
{
  "version": 1,
  "level": "levels/arena.json",
  "ground": "art/stone.png"
}
```

`goje.json` is a single UTF-8 JSON object of at most 4 KiB, including whitespace. It requires these case-sensitive fields in any order:

| Field | Value |
| --- | --- |
| `version` | The JSON integer `1`. Other integer versions are unsupported; decimal and exponent forms are invalid. |
| `level` | Relative path to the level JSON document. |
| `ground` | Relative path to the ground PNG. |

A version 1 or version 2 manifest may also have the optional field `groundSize`, described [below](#ground-size), and a version 2 manifest may have `autotileLayout`, described in the [tile set specification](tile-set-v1.md#square-layout). Missing, duplicate, unknown, and null fields are invalid. Trailing whitespace is allowed; trailing values and other data are not.

Paths are case-sensitive, at most 128 bytes, and relative to the manifest directory. Use `/` between components. Each component starts with a lowercase ASCII letter or digit; the rest may also include `_` and `-`. The final component ends in `.json` for `level` or `.png` for `ground`. Component names, excluding the final extension, cannot be `con`, `prn`, `aux`, `nul`, `com1` through `com9`, or `lpt1` through `lpt9`. Absolute paths, empty and dot segments, backslashes, drive prefixes, and URL syntax are invalid. Readers reject invalid paths rather than normalizing them. Use the exact spelling on disk, including when authoring on a case-insensitive filesystem.

## Loading and ownership

`project.Load` receives an already rooted `fs.FS`, validates the manifest and both paths, then opens the referenced regular files and delegates to the level and tile decoders. The level is limited to 256 KiB. The ground tile is exactly the [ground size](#ground-size), 32 × 16 pixels by default, and limited to 64 KiB. The loader does not enumerate the directory, mutate files, or fetch URLs. It returns no partial project on failure. Placement meaning and scene creation remain the game's responsibility.

The supplied filesystem must enforce its own root boundary. An embedded filesystem is suitable for desktop and web builds. The native `projectcheck PROJECT_DIR` uses `os.Root` for the selected directory: in-root relative symlinks are allowed, while absolute and escaping symlinks are rejected. Validate a stable directory; native validation does not isolate hostile mounts or promise a snapshot while another process changes the tree.

## Ground size

`groundSize` is an object with the fields `width` and `height`, both required and in any order, which declares the size of the ground PNG in pixels:

```json
{
  "version": 1,
  "level": "levels/arena.json",
  "ground": "art/stone.png",
  "groundSize": { "width": 32, "height": 32 }
}
```

- Each side is a JSON integer from 1 to 256. Decimal and exponent forms, strings, null, zero, and negative numbers are invalid, as are missing, duplicate, and unknown fields in the object.
- Without `groundSize` the size is 32 × 16, the size of the isometric diamond that the Tile Maker draws, so a manifest without the field reads as before. A game with square cells declares its own size, such as 32 × 32.
- `project.Load` decodes the ground with `tile.DecodeSized` and the declared size, so a PNG of another size is rejected with an error that names both sizes. It returns the size as `Project.GroundSize`, which is 32 × 16 when the field is absent.
- A manifest that declares a size other than 32 × 16 and has an `autotile` is invalid, because the [tile set](tile-set-v1.md) is made of 32 × 16 tiles, unless it also has the [`autotileLayout`](tile-set-v1.md#square-layout) field, which makes the tiles of the set the ground size. Declaring 32 × 16 explicitly is the same as omitting the field.
- The Tile Maker and `tile.Decode` stay 32 × 16. `tilecheck -size WIDTHxHEIGHT` checks a PNG against another size, and with `-layout square47` it reads the tile size from the sheet when `-size` is absent, and `projectcheck` names a declared size that is not the default.

## Version 2

Version 2 adds an optional `autotile` path to a [tile set](tile-set-v1.md), and a reader of version 2 reads this version too. See [the tile set specification](tile-set-v1.md#manifest-version-2).

## Version 3

Version 3 adds four optional fields, and a reader of version 3 reads versions 1 and 2 too. A reader of version 2 or earlier rejects a version 3 manifest by its version number. A manifest that does not use them stays version 1 or 2 and is unchanged.

| Field | Value |
| --- | --- |
| `levels` | An array of 1 to 16 distinct relative paths to level JSON documents, each as a `level` path is, in the order a game lists them. |
| `placementKinds` | An array of 1 to 32 distinct placement kinds that the game uses, each with the shape of a kind. |
| `zoneKinds` | An array of 1 to 32 distinct zone kinds that the game uses. |
| `tileLayers` | An object of 1 to 8 members, each a [tile layer](level-v5.md) name and the largest value, a JSON integer from 0 to 61, that a cell of that layer may hold. |

- A version 3 manifest has `level` or `levels`, not both, and requires `ground` as before. With neither it is rejected as `missing field "level" or "levels"`. `level` keeps its meaning in every version, so a manifest with one `level` loads and reports errors exactly as before, and a version 1 or 2 manifest with `levels`, `placementKinds`, or `zoneKinds` is rejected as `field "NAME" needs project version 3`.
- An empty array, a repeated or malformed entry, a non-string entry, a repeated field, and more entries than the limit are invalid, wherever each sits in the object. The 4 KiB limit of the file applies, and 16 paths of 128 bytes fit in it.
- `project.Load` decodes every level, in order, and returns them as `Project.Levels`, each a `project.LoadedLevel` with its `Path` and `Board`. `Project.Level` is the first. A manifest with `level` has one entry. A level that fails is reported as `levels[i]: ...`, or as `level: ...` for a manifest with `level`, and `Load` returns no partial project.
- When `placementKinds` or `zoneKinds` is present, `Load` checks every level with `Board.CheckKinds`: a placement or zone of another kind is reported as `levels[i]: "PATH": placement ID N: kind "KIND" is not one of the declared placement kinds`. A list that is absent is not checked. `Project.PlacementKinds` and `Project.ZoneKinds` return the lists, nil when absent. The decoder itself stays free of a game's kinds, as [ADR 0004](../decisions/0004-level-data-and-game-rules.md) says, so a level outside a project is checked with `levelcheck -placements KIND,... -zones KIND,...`.
- When `tileLayers` is present, `Load` checks every level with `Board.CheckTileLayers`: a tile layer that the object does not name is reported as `levels[i]: "PATH": tile layer "NAME" is not one of the declared tile layers`, and the first cell above its layer's maximum, in row order, as `levels[i]: "PATH": tile layer "NAME": cell (X, Y) is V, above the declared maximum M`. A declared layer that a level lacks is not an error, and a level without tile layers always passes. A name that is not a kind identifier, a name listed twice, a maximum that is not a whole number from 0 to 61 (a decimal, an exponent form, a string, or a negative number), an empty object, more than 8 members, a repeated field, and a value that is not an object are invalid, and so is the field in a manifest of version 1 or 2, as `field "tileLayers" needs project version 3`. A reader of version 2 or earlier refuses every version 3 manifest by its version number, so a manifest without `tileLayers` and every existing file are unchanged, and a reader that does not know this field refuses a manifest that has it as an unknown field. `Project.TileLayers` returns the map, nil when absent. The decoder stays free of a game's values, as with the kinds, so a level outside a project is checked with `levelcheck -tiles NAME=MAX,...`.
- `projectcheck` validates every level and reports each. `levelcheck -project PROJECT_DIR` checks the levels, and `levelcheck -project PROJECT_DIR LEVEL.json` checks one file, against the declared kinds and tile layers. A relative `LEVEL.json` is read from `PROJECT_DIR` first, and from the working directory when `PROJECT_DIR` has no such file; an absolute path is read as it is.
- The tests cover each rejection above, each rejection of `tileLayers`, the check of every level against it, the order and paths of the levels, that a single `level` manifest of every version loads as before, and a fuzz test of `project.Load` with arbitrary manifests that checks it never accepts more than 16 levels or a level that breaks a declared kind.
