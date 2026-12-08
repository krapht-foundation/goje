# Goje clips by action and facing, version 1

This document is the contract of the `sprite/anim` package: a set of clips found by name for each action and facing of a character, and an animator that plays and draws them. The [tile map guide](../docs/tilemaps.md#play-clips-by-action-and-facing) shows how to use it. The package is Preview in [the stability tiers](../docs/stability.md).

## Scope and ownership

Goje owns the lookup of clips by the naming rule below and the choice of the clip each tick. The sprite sheet format, the playback of one clip, and the frames stay with [package `sprite`](sprite-sheet-v2.md), which this package calls and does not change. The game owns the art, the numbering of its actions, and which action and facing a character has each tick. The package is a separate package because it draws through `engine.Canvas`, which package `sprite` does not import, and because the naming rule is a convention of this package and not part of the sheet format.

An animator is presentation state. It reads the character's state and the simulation never reads it, so it is not part of a scene's hash.

## Naming

- The facings are `Down`, `Left`, `Right`, and `Up`, with the suffixes `down`, `left`, `right`, and `up`. `NumDirs` is 4. `Dir.String` returns the suffix and `unknown` for another value.
- `Load(sheet, at, actions...)` looks up, for each action and each facing, the clip `<action>_<suffix>`, and when there is none, the clip `<action>` for an action that looks the same every way. The action's number is its position in the list. `at` is the offset of the sheet in the launch image, and every clip is moved by it with `Clip.InAtlas`.
- `Load` returns `ErrNoSheet` for a nil sheet, and an error that wraps `ErrNoClip` and names the first missing `<action>_<suffix>` and the plain name when neither exists. It returns no set on failure. An empty list of actions gives an empty set. `Set.Len` is the number of actions.

## Playing

- `Animator{Set: s}` is ready to use, and its zero value has no set. `Play(action, dir)` selects the clip of the action and facing for the tick and advances it by one tick, with `sprite.Player.Step`: a different clip starts on its first frame and a repeated one consumes a tick and loops after its last frame. A change of facing is a different clip.
- An action outside the set, a facing of `NumDirs` or more, and a nil set clear playback, as `sprite.Player.Step` does for an empty clip. `Draw` and `Frame` then report nothing, until the next valid `Play`. No call panics.
- `Draw(c, x, y)` calls `c.Image` once with the current frame's source and its destination at scale 1, from `Frame.Destination`, so that the frame's pivot is on `(x, y)`. It draws nothing before the first valid `Play`. `Frame` returns the current frame and `Events` the event names of the frame that the latest `Play` entered, and nil otherwise, as `sprite.Player.Events` does.
- Call `Play` once per simulation tick, never from `Draw`.

## Verification

The package's tests pin the lookup of every facing and the fallback with a sheet offset, the errors of `Load`, the advance, the restart on a turn, the loop, and the events across ticks, the clearing for each invalid argument and for a zero animator, and that `Play` and `Draw` allocate nothing.
