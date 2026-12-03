# Editing events and hitboxes in the Sprite Clip Editor

**Status:** Proposed for M45. See [RFC 0045](../rfcs/0045-m45-clip-editor-and-level-builder.md).

This is the behavior the [Sprite Clip Editor](../docs/playground.md#author-sprite-clips-in-the-browser) adds for the events and hitboxes of the [version 2 sprite sheet](sprite-sheet-v2.md). The format, its limits, and its names do not change.

## Events

- A frame has up to 8 events. An event is a name of 1–32 bytes: a lowercase ASCII letter and then lowercase letters, digits, and underscores. Names may repeat.
- The editor adds an event to the selected frame, renames it, removes it, and moves it earlier or later in the frame's list. A name that breaks the rule or a ninth event is refused with the rule.

## Hitboxes

- A frame has up to 8 hitboxes. A hitbox has a name, with the rule of an event name, and a rectangle in sheet pixels relative to the frame's pivot, with +x to the right and +y down. `width` and `height` are 1–4,096, and `x` and `y` are within ±4,096. Names may repeat.
- The editor adds a hitbox to the selected frame with a default rectangle that is the frame's rectangle, edits its name and its four numbers, and removes it. A value out of range is refused with the rule.
- The page draws the frame's hitboxes over it, in a color and with the name as text, and the selected one with a handle at each corner. The pointer draws a new hitbox by dragging on the frame, moves the selected one by dragging inside it, and resizes it by dragging a corner. The arrow keys move the selected hitbox by one pixel, and Shift with an arrow resizes it by one pixel. Every drag is one edit, and Escape cancels it.
- A hitbox may extend outside the frame's rectangle, since it is relative to the pivot and what it means is the game's choice.

## Edits and history

- Adding, renaming, removing, and moving an event, and adding, changing, and removing a hitbox, are each one action that **Undo** and **Redo** step through, and make the document unsaved.
- Duplicating a frame copies its events and hitboxes. Moving and resizing a frame keep them, as before. Deleting a frame deletes them.
- Export writes the lowest version that holds the data: version 1 when no frame has an event or a hitbox, which keeps the bytes of a version 1 file that was opened and saved unchanged, and version 2 otherwise. A file with none of them is not changed by this feature.
- The page shows each frame's events and hitboxes in text, so that no information depends on the drawing.

## Verification

- Headless tests of the document: every edit and its undo, the limits and names, duplication, the version chosen on export, and that a version 1 file keeps its bytes.
- A Chromium smoke adds events and hitboxes by keyboard and by pointer, edits and removes them with undo and redo, exports, reopens the download, and checks the file with `spritecheck`.
- A scratch Hero built with a swing clip that the editor authored: the arena's swing equals the one `arena.SwingFromClip` gives for that clip, and a smoke plays it on desktop and web.

## References

[RFC 0045](../rfcs/0045-m45-clip-editor-and-level-builder.md), [sprite sheet version 2](sprite-sheet-v2.md), and [RFC 0032](../rfcs/0032-m31-animation-systems.md).
