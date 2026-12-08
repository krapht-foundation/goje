# Goje project manifest, version 1

A project is a directory containing `goje.json`, one [v1](level-v1.md) or [v2](level-v2.md) level, and one [ground tile PNG](../docs/playground.md#validate-custom-ground-art). The [M7 RFC](../rfcs/0008-m7-game-projects.md) defines how games use these files together.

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
- The Tile Maker and `tile.Decode` stay 32 × 16. `tilecheck -size WIDTHxHEIGHT` checks a PNG against another size, and `projectcheck` names a declared size that is not the default.

## Version 2

Version 2 adds an optional `autotile` path to a [tile set](tile-set-v1.md), and a reader of version 2 reads this version too. See [the tile set specification](tile-set-v1.md#manifest-version-2).
