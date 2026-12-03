# RFC 0045: M45 — Sprite Clip Editor and Level Builder

**Status:** Implemented. See [Results](#results). The formats and behavior are in [the level version 4 specification](../specs/level-v4.md), [the prefab library specification](../specs/prefab-library-v1.md), and [the clip editing specification](../specs/clip-editing-m45.md).

## Problem and goal

[M31](0032-m31-animation-systems.md) added events and hitboxes to the sprite sheet, and [M36](0036-m36-slopes-platforms-and-moving-ground.md) added ground with height, but neither can be authored. Hero's swing hitbox was written by a generator, and the terrace's ramp, stair, ledge, and lift are Go constants. A level has terrain, placements, zones, and a sight radius, and nothing in it says how high the ground is. A level with 40 placements of one guard post, each with a wall and a lamp zone, is drawn 40 times, and nothing groups the parts of a level that belong together.

The goal is that a developer can add a hitbox and an event to a clip in the Sprite Clip Editor, and the ground, layers, and a reusable group of objects to a level in the Level Builder, with no hand edit, and that a game's collision and combat follow the files. The roadmap's evidence is a level and a clip authored only in the editors that drive a game's collision and combat.

## What the milestone adds

- **Events and hitboxes in the Sprite Clip Editor.** A frame's events are added, renamed, and removed, and its hitboxes are drawn over the frame, moved, resized, named, and removed, in numbers and with the pointer. The editor already keeps them when it moves a frame, and a file that gains one becomes [version 2](../specs/sprite-sheet-v2.md) with no conversion.
- **Level version 4.** A level can have `ground`, surfaces with a kind, a footprint in cells, a low and a high height, and a one-way flag, which are the surfaces of [`collide.Ground`](../engine/collide). It can have `layers`, named groups, and any placement, zone, or surface can name its layer. A version 1, 2, or 3 file is unchanged and still read, and a writer writes the lowest version that holds the data.
- **Ground in the Level Builder.** A **Ground** panel draws, edits, and deletes surfaces as undoable actions, as the **Zones** panel does for zones, and shows each surface's kind and heights in text and shape.
- **Layers in the Level Builder.** A **Layers** panel adds, renames, and removes layers, chooses the layer that new objects join, and shows or hides a layer's objects in the editor. Hiding is a view and is never exported.
- **Prefabs.** A prefab library is a file of named groups of placements, zones, and surfaces with positions relative to one corner. The Level Builder captures a rectangle of a level into a prefab, stamps a prefab at a cell, and opens and downloads a library, so one library serves many levels.
- **Game helpers.** `Board.Surfaces`, `Board.Layers`, and a `Layer` on each object, and `collide.LevelGround`, which gives a game the ground of a level the way `collide.FromLevel` gives it the walls and zones.
- **The terrace from a level.** The terrace fixture builds its ground from a version 4 level that was authored in the Level Builder, and Hero's swing is checked against a clip that was authored in the Sprite Clip Editor.

## Decisions

| Decision | Direction | Consequence |
| --- | --- | --- |
| The level format | Version 4 is version 3 with optional `sight`, `ground`, and `layers`, and an optional `layer` on placements, zones, and surfaces. The required fields are those of version 2. | One more version and no restructuring. A level that uses none of the new data keeps its bytes. |
| Compatibility | A reader reads versions 1 to 4. A version 1, 2, or 3 file with a version 4 field is invalid, wherever its `version` sits. A writer writes the lowest version that holds the data. | The migration is the writer: opening a level and exporting it changes the version only when the level gained version 4 data. There is no step to run. |
| Heights | A surface has `low` and `high` in whole projected pixels, 0 to 32,767, as in M36. A flat surface has equal heights and a ramp has `high` above `low`. | A level file states what `collide.Ground` needs and nothing it has to compute. |
| Surfaces are tile-aligned | A surface is a rectangle of cells. | It matches zones and the editor's grid. A ramp that does not start on a tile edge is not authorable, as it was not in M36. |
| Layers | A layer is a name. An object names at most one layer. The decoder checks names and does not give them a meaning. | A game can load or skip a group, such as a hazard layer, and draw a surface in the color of its layer. |
| Prefabs are not in the level | A prefab library is its own file, and stamping copies its objects into the level with new IDs. The level keeps no link to the prefab. | A level is plain data that every reader of version 4 understands, and editing a prefab does not change levels that used it. A change to many copies is not automated. |
| What a prefab holds | A rectangle of 1 to 64 cells on each axis with placements, zones, and surfaces inside it. | A prefab is a small piece of a level, and its objects need no walls. Terrain is not part of a prefab. |
| Stamping | A stamp is one undoable action that adds every object or none. It is refused if an object would leave the board, a placement would land on a wall or an occupied cell, a limit would pass, or a layer cannot be added. | A failed stamp changes nothing. |
| Hitbox editing | A hitbox is a name and a rectangle relative to the pivot, and a frame has at most 8, as in version 2. The editor edits them in sheet pixels. | The editor writes what the format holds and no more. |
| Evidence | The terrace fixture reads its ground from `levels/terrace.json`, a version 4 level that the Level Builder authored from its bare terrain, and a scratch Hero build plays a swing clip that the Sprite Clip Editor authored. | The new data drives collision and combat in running games on desktop and web. |

## Plan

1. [`specs/level-v4.md`](../specs/level-v4.md), [`specs/prefab-library-v1.md`](../specs/prefab-library-v1.md), and [`specs/clip-editing-m45.md`](../specs/clip-editing-m45.md): the formats, the limits, the editor rules, and the errors.
2. `level` and `collide`: version 4 decoding and encoding, `Surface`, `Board.Surfaces`, `Board.Layers`, the `Layer` fields, and `collide.LevelGround`, with the rejection tests of the earlier versions extended and the fuzz test covering the new fields. `levelcheck` reports the version and the counts, and `projectcheck` accepts a version 4 level.
3. The Level Builder core in `internal/leveleditor`: surfaces, layers, the prefab library, capture and stamp, all in the history, with tests.
4. The Level Builder page: the three panels, and a Chromium smoke for each feature.
5. The Sprite Clip Editor core and page: events and hitboxes, and a Chromium smoke.
6. The terrace from a level, and the round trips: author the terrace level and a swing clip in Chromium, check the files, and play them in scratch builds on desktop and web.
7. The guide updates in `docs/levels.md`, `docs/animation.md`, and `docs/playground.md`, and the ROADMAP.

## Evidence required

- **Level.** Every rejection of version 4 is tested: a surface that is not well formed, outside the board, with a repeated ID, with heights that break its kind, or too many surfaces; a layer that is repeated, malformed, or over 16; an object that names a missing layer; and each version 4 field in a version 1, 2, or 3 file. A canonical version 4 file round trips byte for byte. A level that uses no new data encodes to the bytes that earlier releases wrote. The fuzz test decodes arbitrary input without a panic and re-encodes what decodes to a level that decodes the same.
- **Ground.** `collide.LevelGround` gives the same ground as building it by hand from the same surfaces, and the terrace's state hash with its ground read from the level equals the hash with the ground built by constants.
- **Level Builder.** Each of ground, layers, and prefabs has a Chromium smoke: draw, edit, and delete a surface with undo and redo; add, rename, hide, and remove a layer; capture a region, download the library, open it in another level, stamp it, refuse a stamp that does not fit, and undo it. The export of each equals the expected bytes.
- **Sprite Clip Editor.** A smoke adds events and hitboxes to a frame by keyboard and by pointer, edits and removes them with undo and redo, exports version 2, and reopens it. A file with none stays version 1 and keeps its bytes.
- **A game.** A scratch playground built with the terrace level from the Level Builder runs the terrace's smoke: the scout climbs the ramp and the stair, reaches the one-way ledge, and rides the lift. A scratch Hero built with the swing clip from the Sprite Clip Editor swings through its authored window, and the arena's swing equals the one the clip gives. Both run on native OpenGL and in Chromium WebGL.
- Every M1 to M44 test and pinned hash is unchanged.

## Results

- `level` reads and writes version 4, with `Surface`, `Document`, `EncodeDocument`, `Board.Surfaces`, `Board.Layers`, `Board.Version`, and a `Layer` on placements and zones. Tests cover each rejection of the evidence list, the byte round trip of a canonical file, the lowest-version rule, and each version 4 field in versions 2 and 3 with `version` first and last. The fuzz test covers the new fields. `collide.LevelGround` is compared with a ground built by hand.
- `terrace` builds its ground from `cmd/playground/levels/terrace.json`. A test compares that ground with the old constants by surface and by support probes. `make smoke-terrace-roundtrip` authors the file in Chromium from bare terrain, checks that the export is byte-identical to the committed file, and plays it on desktop and web.
- The Level Builder has **Ground**, **Layers**, and **Prefabs** panels. `make smoke-level-ground`, `smoke-level-layers`, and `smoke-level-prefabs` cover them, including a refused stamp and undo. They also check that a version 1 to 3 level keeps its bytes.
- The Sprite Clip Editor adds, edits, and removes events and hitboxes. `make smoke-sprite-clip-events` covers keyboard, pointer, undo, and export, and `make smoke-hero-clip-roundtrip` re-authors Hero's `step` event and `hit` hitbox and plays the export, which is byte-identical to the shipped file, on desktop and web.
- The prefab library codec is in package `level` and not in the editor, so that it reuses the strict reader. `levelcheck` and `projectcheck` report the version and the counts.
- The shipped `courtyard.json` is not in the encoder's canonical formatting, so the byte-preservation checks use files that are.

## Risks and open questions

- **The Level Builder is already the largest editor.** Three panels more means more state in one page. The cores carry the rules in Go, and each panel is a view of one core.
- **Prefabs without a link.** A designer who edits a prefab does not update the levels that used it. A level format that kept instances is a larger change, and nothing in the roadmap needs it yet.
- **Surfaces overlap.** M36 lets surfaces overlap and takes the highest. The editor shows overlaps and does not forbid them, so an author can build ground that is hard to read. A warning is a possible follow-up.
- **Layers without a rule.** A layer has no effect on collision, so a hidden layer is only a view. A game that wants more writes it itself.
- **Hitbox drawing by pointer is an interaction that browsers differ on.** Numeric fields are always available, and the smoke covers both.
- **One terrace.** Only one game reads a version 4 ground, and its rules are M36's. A second game would show whether the format is enough.

## Not checked

- The pointer-drawn hitbox is clamped to sheet pixels, while the numeric fields allow the full range of the format.
- The Level Builder was exercised in Chromium only.

## Out of scope

- Prefab instances kept in a level, nested prefabs, and prefabs of terrain.
- Sloped ground that is not tile-aligned, diagonal and curved ramps, and moving ground in the level: platforms stay game code.
- Layer rules for collision, draw order, or locking.
- Rotated or polygonal hitboxes, and changing a hitbox from frame to frame by interpolation.
- Hot reload of a level or a clip in a running game: M47.
