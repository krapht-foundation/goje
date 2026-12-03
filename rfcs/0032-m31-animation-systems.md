# RFC 0032: M31 — Animation systems

**Status:** Implemented. See [Results](#results).

## Problem and goal

A sprite clip was a list of pictures. Hero's rules kept the swing's active ticks and its reach as constants, its animation was a `switch` that picked a clip each tick, and a footstep could only be tied to the art by counting ticks in code. The art and the rules could drift apart with nothing to say so. M31 puts events and hitboxes in the clip, adds a state machine for clips, and makes the rules read the swing from the art.

## Decisions

| Decision | Direction | Consequence |
| --- | --- | --- |
| Format | [Sprite sheet version 2](../specs/sprite-sheet-v2.md) adds optional `events` and `hitboxes` to a frame. Hitboxes are rectangles in sheet pixels relative to the pivot. | The data lives with the picture it belongs to, and the strict reader of version 1 keeps its limits and its rejection of unknown fields. |
| Migration | A reader takes versions 1 and 2. A writer writes the lowest version that holds the data. A version 1 file with version 2 fields is invalid, whatever the order of its fields. | An existing file keeps its bytes through the editor, and a file that gains data becomes version 2 with no conversion step. A reader of version 1 refuses a version 2 file, which the spec states. |
| Events | `Player.Events` returns the names of the frame the last `Step` started, and nil otherwise. | Each event arrives once, including the first frame of a clip and the first frame after a loop. |
| Hitbox semantics | The engine stores and places a hitbox and does not give it a meaning. `Clip.Window` returns the ticks in which a hitbox shows. | A game decides that `hit` is a damage box. A simulation converts the box to fixed-point numbers once at load, since it must not read floats from a clip in a tick. |
| Hero's swing | `arena.SwingFromClip` turns the window and the box into the swing, and `arena.NewWithSwing` uses it. The arena's constants for the window and the reach are gone. | The art decides when the swing hits and how far. A box is read as a square of its longer side, centered on the box, at 32 pixels to a tile. |
| State machine | `sprite.Machine` has clips as states and ordered `Rule`s. The first rule whose condition holds decides, even if it keeps the state. | A game orders rules by priority, as a `switch` did. `AfterClip` makes a rule wait for the clip to play through. |
| Blending and layers | A rule's `Blend` keeps the left frame on screen for some ticks with a weight that falls from 1 to 0. `Overlay` plays one clip once over the base. | A pixel-art game can cross-fade or flash, and a game that wants neither sets nothing. The machine returns frames and weights and draws nothing, so `sprite` still owns no renderer. |
| Editor | The Sprite Clip Editor keeps a frame's events and hitboxes when it moves or resizes the frame. Editing them is [M45](0045-m45-clip-editor-and-level-builder.md), which is implemented. | An edit does not silently drop data. |

## What is implemented

- Format version 2 in `internal/spriteformat`, `sprite.Decode`, and the editor's document, with `Frame.Events`, `Frame.Hitboxes`, `Hitbox.Place`, `Frame.Hitbox`, `Clip.Window`, `Player.Events`, `Player.Loops`, and `sprite.Machine`.
- Hero's swing clip has a `hit` hitbox on its second frame, and its move clip has a `step` event on its first. Hero's animation is a machine, and the arena takes its swing from the clip. Footfalls raise dust.
- `specs/sprite-sheet-v2.md` and `docs/animation.md`.

## Results

- Tests decode version 2 with events and hitboxes and read them back, and refuse a version 1 file with either field wherever its `version` sits. They refuse bad names, nine events, empty or huge hitboxes, a hitbox with a missing or unknown field, and a repeated field. `Encode` writes version 1 for a clip with no new data, with no new fields in its bytes, and version 2 otherwise, and a round trip is stable.
- `Player.Events` reports each event once over a looping clip, and `Loops` counts the passes. The machine's tests cover transitions by priority, a rule that keeps the state stopping the search, an unreachable state being ignored, `AfterClip`, the fade weights 1, 0.75, 0.5, 0.25 and then none, and an overlay that plays once. The editor keeps the events and hitboxes of a frame it edits.
- The swing that the shipped clip gives is exactly `arena.DefaultSwing`, which is the window and reach the rules had, so Hero's state hash for the scripted run did not change. A test moves the window and shortens the reach and sees the first hit come later.
- Hero's draw hash changed on purpose, since footfalls add drawing calls. The new value is the same on arm64 and amd64.

## Out of scope and unchecked

- The editor did not add or edit events and hitboxes when M31 landed. M45 added that, and its round trip re-authors Hero's `step` event and `hit` hitbox in the editor and gets the shipped file.
- Nothing uses `Blend` or `Overlay` in a game, so no pixel of a cross-fade or an overlay was checked on a host.
- A hitbox is a rectangle. A rotated or polygonal one is not in the format.
- The new hitbox data was not checked on the web build by a dedicated test. Hero's web smoke plays the version 2 clip file.
