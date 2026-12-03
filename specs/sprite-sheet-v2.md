# Goje sprite sheet, version 2

**Status:** Accepted for M31. See [RFC 0032](../rfcs/0032-m31-animation-systems.md).

Version 2 adds events and hitboxes to the frames of the [version 1 sprite sheet](sprite-sheet-v1.md). Everything else about the asset is as version 1 defines it: one PNG, one UTF-8 JSON document, the same limits, the same strict field rules, and the same loading through `sprite.Decode`.

```json
{
  "version": 2,
  "clips": [
    {
      "name": "swing",
      "frames": [
        { "x": 0, "y": 0, "width": 24, "height": 20, "pivotX": 12, "pivotY": 20, "ticks": 4 },
        {
          "x": 74, "y": 0, "width": 24, "height": 24, "pivotX": 12, "pivotY": 24, "ticks": 6,
          "events": ["whoosh"],
          "hitboxes": [{ "name": "hit", "x": 8, "y": -12, "width": 24, "height": 24 }]
        }
      ]
    }
  ]
}
```

## What is new

- `events` is an array of at most 8 names. A name follows the rules of a clip name: 1–32 bytes, a lowercase ASCII letter and then lowercase letters, digits, and underscores. Names may repeat. A reader reports each name once, when playback enters the frame, including the first frame of a clip and the first frame again after a loop.
- `hitboxes` is an array of at most 8 objects, each with `name` (the same rules as an event name), `x`, `y`, `width`, and `height`, all JSON integers. The rectangle is in sheet pixels relative to the frame's pivot, with +x to the right and +y down as the art is drawn, so `x` and `y` may be negative. `width` and `height` are 1–4,096, and `x` and `y` are within ±4,096. What a name means is the game's choice. Mirroring a frame mirrors its hitboxes about the pivot.
- Both fields are optional on a frame. A missing field is the same as an empty array. Unknown fields, duplicates, and nulls are invalid, as in version 1.

## Compatibility and migration

- A reader of version 2 reads version 1 and version 2. A version 1 file has no events or hitboxes.
- A version 1 file that has an `events` or `hitboxes` field is invalid, wherever the `version` field sits in the object.
- A writer writes the lowest version that holds the data: version 1 when no frame has an event or a hitbox, and version 2 otherwise. A version 1 file that the Sprite Clip Editor opens and saves unchanged keeps its bytes. A file that gains data becomes version 2, which is the whole migration. There is nothing to convert by hand.
- The Sprite Clip Editor keeps a frame's events and hitboxes when it moves or resizes the frame. It adds, edits, and removes them as the [clip editing specification](clip-editing-m45.md) describes.
- A reader of version 1 refuses a version 2 file. Games that must run on an older Goje keep their files at version 1 by not using the new fields.

## Using the data

`sprite.Player.Events` returns the events of the frame that the last `Step` started. `sprite.Frame.Hitbox` finds a hitbox by name, `sprite.Hitbox.Place` puts it in logical pixels for a sprite anchored at a point, and `sprite.Clip.Window` returns the ticks of one pass of a clip in which a frame has a hitbox of a name, so that an attack's active ticks come from the art. `sprite.Machine` changes a clip by rules, with a fade between clips and a one-shot overlay. The [animation guide](../docs/animation.md) shows each.
