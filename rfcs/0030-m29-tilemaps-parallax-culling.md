# RFC 0030: M29 — Tilemaps, parallax, and culling

**Status:** Implemented. See [Results](#results).

## Problem and goal

Hero drew its ground by testing every cell of the board against the screen on every frame, and drew every wall and enemy it had. That is fine for a small arena and costs time in proportion to the board. The [ground-art measurements](../docs/ground-art-performance.md) saw it: a dense board submitted 99,864 vertices a frame, and the document said to measure culling before using the path for larger maps. M29 gives scenes the pieces that make a large map cost what its visible part costs, and a way to build layers that scroll at different speeds.

## Decisions

| Decision | Direction | Consequence |
| --- | --- | --- |
| Cells, not chunks | `Isometric.VisibleCells(camera, cols, rows, margin)` returns the range of cells whose centers are inside the viewport grown by a margin. A scene loops over it. | The canvas is immediate: it records vertices again every frame, so a chunk would have nothing to cache, and chunks would add a second structure to keep in step with the board. The range is the smallest box that holds the view's diamond, so it includes some off-screen cells at the corners, which the scene's own test or a margin removes. The roadmap said chunks. This does what the chunks were for. |
| No renderer type | The scene draws each tile as it likes, and the engine gives it the range. | Hero fills a diamond and draws an image, the playground draws only an image, and a different game may draw several layers of art. A callback-driven renderer would fix one of them. |
| Sprite lists | `engine.Cull(dst, items, projection, camera, margin)` appends the visible `WorldItem`s in their order, and `Camera.Sees` tests one point. | The list stays sorted for ordering and picking, and drawing uses a reused slice. The margin is how far the art reaches from its anchor. |
| Parallax | `Camera.Parallax(factor)` returns the camera of a layer, and `engine.RepeatImage` tiles a region over the viewport from an origin. A backdrop passes the layer camera's logical origin to it. | A factor of 1 moves with the world, 0 stays fixed, and between is farther away. A repeated image draws only the copies that touch the viewport. A call that needs more than 65,536 copies draws nothing, so a bad size cannot stall a frame. |

## What is implemented

- `Isometric.VisibleCells`, `Camera.Sees`, `Camera.Parallax`, `engine.Cull`, and `engine.RepeatImage`.
- Hero draws its ground through `VisibleCells` and its walls, enemies, and hero through `Cull`.
- `docs/tilemap-performance.md` records the budget and the benchmark, `BenchmarkTilemap` in `internal/platform/driver`.

## Results

- A randomized test over 300 cameras, zooms, boards, and margins checks every cell whose center is in the grown viewport is inside the range, and that an empty range holds no cell. A far camera sees nothing, and a camera wider than the board sees all of it.
- `Cull` is checked against a direct filter, in order. `Parallax` is checked at factors 1, 0.5, and 0. `RepeatImage` is checked to cover every pixel of the viewport from four origins, including far and negative ones, to draw only copies that touch it, and to draw nothing for sizes that are zero, negative, not a number, infinite, or tiny.
- Hero's frames are unchanged: the hash of every drawing call over 21 frames is the same before and after, so the range and the cull skip only what was skipped.
- Recording the ground of a 480 × 270 view takes 3.4 to 4.3 µs on an Apple M4 Pro for a board of 64 × 64, 256 × 256, or 1,024 × 1,024, against 9.7, 76, and 901 µs when every cell is tested. Under Node WebAssembly it takes 15 to 17 µs against 25, 142, and 2,076 µs. Nothing allocates.

## Out of scope and unchecked

- No game uses `Parallax` or `RepeatImage` yet, and no pixel check of a backdrop ran on either host.
- The benchmark measures recording, not graphics submission or the browser's timing.
- A tile that reaches farther than its margin is dropped at the edge of the screen. The scene chooses the margin.
