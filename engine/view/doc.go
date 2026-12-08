// Package view draws a flat world, seen from above or from the side, through a camera that
// follows a target: the follow camera, the visible range of cells, the tile grid draw, and the
// draw order of upright things.
//
// Everything that a game's rules may read is integer or [fixed.Fine] arithmetic, so a camera
// that a replay reproduces has the same position on every target. The camera is a presentation
// object, though: it is not part of a scene's state hash unless the game hashes it on purpose.
// A float appears only in [Camera.Engine], the bridge to the canvas.
//
//   - [Camera] follows a point in world pixels with smoothing, an optional dead zone, and a
//     clamp to the world, and converts between the screen and the world. It does not duplicate
//     engine.Camera, whose float methods it feeds through [Camera.Engine].
//   - [Grid] lists the cells that the camera shows and draws layers of tiles in them without
//     allocating.
//   - [Order] sorts upright things such as actors, trees, and walls from back to front.
//
// The isometric counterparts are engine.Isometric.VisibleCells and engine.SortWorldItems. See
// the tile maps guide, docs/tilemaps.md, and the specification, specs/view-v1.md.
package view
