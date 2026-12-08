# Goje view, version 1

This document is the contract of the `engine/view` package: a fixed-point follow camera for a flat pixel space, the cells it shows, the drawing of tile layers over them, and the back-to-front order of upright things. The [tile map guide](../docs/tilemaps.md) shows how to use it. The numbers it relies on are in [Fine mathematics, version 1](fine-math-v1.md). The package is Preview in [the stability tiers](../docs/stability.md).

## Scope and ownership

Goje owns the camera's arithmetic, the conversion between the screen and the world, the range of visible cells, the loop that draws tile layers, and the sort. The game owns the target of the camera, the map, the tile art, what stands on the map, and when to call each function. The camera is presentation state: it is not part of a scene's hash unless the game hashes `Camera.Center` on purpose, and no rule of a game needs to read it.

The package does not duplicate `engine.Camera`. `Camera.Engine` returns an `engine.Camera` for the same view, so `Affine`, `Shift`, `Parallax`, `Sees`, `Cull`, `RepeatImage`, and the effects package work unchanged. It has no shake: a shake moves the result of `Engine` and never the camera. It does not rotate. Isometric maps have `engine.Isometric.VisibleCells` and `engine.SortWorldItems`.

## Units and conventions

- The world is a space of pixels with +X to the right and +Y down, as the canvas has it. A game with Y up negates its Y before it calls the camera. The cell `(x, y)` of a `Grid` covers the pixels from `(x×Size, y×Size)` up to `((x+1)×Size, (y+1)×Size)`.
- The camera's position, targets, and conversions are `fixed.Fine` and `fixed.FineVec2`, in world pixels. The package uses no float except in `Engine`, which is for drawing, and `Pixels`, which reads a float from the host. It reads no clock and no random number, and a sweep of the camera has the same hash on every target.
- A tick is one call of `Follow`.

## The camera

- `New(Config)` validates its input and returns `ErrViewport` unless `Width` and `Height` are from 1 to `MaxViewport` (2¹⁶), `ErrZoom` for a nonzero `Zoom` outside `MinZoom` (1/16) to `MaxZoom` (16), `ErrSmooth` for a nonzero `Smooth` below 0 or above 1, `ErrDeadZone` for a negative component or one above `MaxCoord`, and `ErrBounds` for non-empty bounds with a side beyond `MaxCoord` (2²⁴) from the origin. A zero `Zoom` means 1 and a zero `Smooth` means 1. An empty `Bounds` means no bounds. A failed `New` returns no camera, and a failed `SetBounds` or `SetZoom` changes nothing.
- The camera starts at the middle of the bounds, or at the origin without bounds.
- **Clamp.** With bounds, the view's half size is `Width/2÷zoom` by `Height/2÷zoom`. On an axis where the view is at least as large as the bounds, the center is the middle of the bounds. Otherwise the center is limited to the bounds shrunk by the half size on each side. `Snap`, `SetBounds`, and `SetZoom` clamp the center. Writing `Center` directly is allowed and skips the clamp until the next of these calls, or `Follow`.
- **`Follow(target)`** does these steps in this order, on each axis independently: clamp the target as the center is clamped; compute the wanted center, which is the current center when the target lies within the dead zone of it, and otherwise the center that puts the target on the zone's edge; move the center toward the wanted one by the share `Smooth` of the distance, rounded to a unit of 2⁻³², and by one unit instead when the product rounds to zero and the distance does not, so that the camera reaches its target exactly; and clamp the center. A `Smooth` of 1 reaches the wanted center in one call.
- Every product and sum saturates, as in `fixed`, so a target at the end of the `Fine` range moves the camera to the end of its range and not around it. Within the limits above no product comes near saturation.

## Pixels on the screen

- `Offset` is where the world origin lands in the viewport, in whole logical pixels: `round(Width/2 − Center.X×zoom)` and likewise for Y, where `round(f)` is `floor(f + 1/2)`. A world point `p` is drawn at `p×zoom + offset`.
- `Engine` returns an `engine.Camera` with the viewport's size, the zoom as a float, and a center chosen so that `ToLogical` equals the screen position above, to float rounding. At zoom 1 the center is a whole pixel plus half the viewport.
- `ToScreen(p)` is `p×zoom + offset` in fixed point. `ToWorld(x, y)` is `(screen − offset)÷zoom`. They are inverses to within a few units of 2⁻³² for the zooms 1/2, 3/2, and 2, and exact at zoom 1.
- `VisibleRect` is the rectangle of whole world pixels from `floor(−offset÷zoom)` to `ceil((Width − offset)÷zoom)`, and likewise for Y. At zoom 1 it is exactly the viewport; at another zoom it is at most one pixel larger than the view on a side and never smaller.
- `Pixels(v)` is `round(v×16)÷16` as a `Fine`, with ties rounded away from zero, with NaN as 0 and a value beyond ±`MaxCoord` limited to it. It turns a pointer's float into a value that is the same on every target.

## Grid

- A `Grid` has `Cols`, `Rows`, and `Size`. With a field below 1 it has no cells: `Visible` returns the empty rectangle, `Draw` draws nothing, and `CellAt` reports false.
- `Visible(cam, margin)` is the half-open range of cells that have at least one pixel in `VisibleRect` grown by `margin` pixels on every side, intersected with `(0, 0)` to `(Cols, Rows)`. A negative margin is 0 and one above `MaxCoord` is limited to it. It is empty when no cell is in view.
- `Draw(c, cells, layers...)` intersects `cells` with the grid, then for each layer in the order given, draws each cell of the range row by row, left to right, with `c.Image(source, x×Size, y×Size, Size, Size)` where `source` is what the layer returns, skipping cells for which it returns false. It draws in world pixels and leaves the transform to the caller. It allocates nothing of its own.
- `CellAt(p)` is `(floor(p.X)÷Size, floor(p.Y)÷Size)`, rounded toward negative infinity, and reports whether the cell is inside the grid.

## Order

- An `Order` is a list of `Item{Key, Kind, Index}`. `Add` appends, `Reset` empties and keeps the storage, `Sort` orders by ascending `Key` with a **stable** sort, `Items` returns the list, and `Len` its length. Keys compare as integers, so the extremes of `int` do not wrap.
- Items with one key keep the order in which they were added. A game adds from the simulation's tables in their own order, which a replay reproduces, and so two frames of one state draw the same picture.

## Cost

Measured on an Apple M4 Pro with Go 1.27, natively and in WebAssembly under Node. None allocates.

| Operation | Native | WebAssembly |
| --- | --- | --- |
| `Follow`, with a dead zone and bounds | 29 ns | 125 ns |
| `Grid.Visible` | 23 ns | 109 ns |
| `Grid.Draw`, two layers, 25 by 15 cells, a no-op canvas | 1.5 µs | 6.8 µs |
| `Order`: 256 adds and a sort | 10 µs | 33 µs |

## Limits

- The camera does not rotate, shake, or follow a path; it follows a point. A path is the [`engine/curve`](curve-v1.md) package's job.
- A tile fills its cell. A prop taller than its cell is drawn through an `Order`.
- The stable sort is O(n log² n) in the worst case, which is fine for the hundreds of things a screen shows. A game with thousands sorts a culled list.

## Verification

The package's tests pin the validation, the ease and the clamp to their exact values, the dead zone, extreme targets, the agreement of `Engine`, `Offset`, `VisibleRect`, and `ToScreen` over 2,000 random cameras at zooms from 1/16 to 16, the inverse conversions, `Pixels`, `Visible` against a brute-force search over 3,000 random cameras and margins, the order and clamp of `Draw`, `CellAt` on and beyond the edges, the stability of the sort against a reference, the absence of allocation, and an FNV-1a hash of a 4,000-tick sweep with a dead zone, bounds, and zoom 3/2. The hash is checked natively, on linux/amd64, and in WebAssembly.
