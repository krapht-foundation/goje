# Draw a top-down map

A farm, a dungeon, or a side-on level on a square grid needs the same five things: tiles that join along their edges, a camera that follows the hero, a loop that draws only the cells in view, an order that puts a tree behind the hero who walks past it, and a hero who plays the walk clip for the way they face. Four small packages do them, so that a game writes its rules and its art and not the plumbing. They came out of three games that each wrote the same helpers, and all three are [Preview](stability.md), so they may change in a minor release.

| Need | Package | Contract |
| --- | --- | --- |
| Edges and corners between terrains | [`engine/autotile`](../engine/autotile) | [autotile-v1](../specs/autotile-v1.md) |
| A follow camera, the visible cells, a tile grid, and draw order | [`engine/view`](../engine/view) | [view-v1](../specs/view-v1.md) |
| Walk, idle, and use clips by facing | [`sprite/anim`](../sprite/anim) | [anim-v1](../specs/anim-v1.md) |

Every snippet below was compiled and run in a scratch module outside the repository. The map is 48 by 36 cells of 16 pixels with a lake in the middle, and the view is 384 by 216 logical pixels.

## Join terrains with an autotile

A cell has eight neighbors. Give each a bit, clockwise from north, and set the bit when that neighbor is the same terrain. Of the 256 masks only 47 look different, because a corner neighbor changes the tile only when both edges beside it are set: a lake cell with water to the north and east and none at the north-east corner needs an inner corner, but one with no water to the north does not care about the corner at all. `autotile.Reduce` drops the corners that cannot show, and `autotile.Variant` numbers what is left from 0 to 46.

The numbers follow the ascending value of the reduced mask. The bit weights and the 47 reduced masks are those of the [cr31 blob tileset](http://www.boristhebrave.com/permanent/24/06/cr31/stagecast/wang/blob.html) (north 1, north-east 2, east 4, and so on clockwise to north-west 128), so a sheet of 47 tiles that is ordered by that tile index, eight to a row, needs no table. Sheets that are packed another way do, and so do tools that number the neighbors from another side: [the specification](../specs/autotile-v1.md#other-published-sheets) says which sheets match and gives the table for the cr31 packed sheet. Draw the sheet with eight tiles in a row, left to right and top to bottom, so that variant `i` is in column `i % 8` and row `i / 8`. The last cell of the sixth row stays empty:

```text
  0  1  2  3  4  5  6  7
  8  9 10 11 12 13 14 15
 16 17 18 19 20 21 22 23
 24 25 26 27 28 29 30 31
 32 33 34 35 36 37 38 39
 40 41 42 43 44 45 46  -
```

Each variant is the picture of the cell and its eight neighbors. Six of them, with the middle cell in the middle:

```text
0: isolated     1: north        3: N, E         12: not west    35: N, E, W, NW 46: all
...             .#.             .#.             .##             ##.             ###
.#.             .#.             .##             .##             ###             ###
...             ...             ...             .##             ...             ###
```

A `#` is a neighbor of the same terrain, and the middle `#` is the cell itself. In 35 the corner is the north-west one, and it is present because both edges beside it are. `autotile.Rect(v, size)` gives the rectangle of variant `v` in a sheet of square tiles of that size, so a 16-pixel sheet is 128 by 96 pixels. The specification lists the mask of every variant. A sheet that someone else drew in another order needs a 47-entry table from their variant to yours, which is the game's own.

Compute the variants of a map once, when it loads, and again around a cell that changes. The terrain is a flat grid of booleans, and `Variants` fills a slice of the same length:

```go
shore := make([]uint8, len(water))
if err := autotile.Variants(shore, water, cols, true); err != nil {
	return err
}
```

The `true` says what lies **beyond the edge of the map**. A lake, a hedge, or a wall that runs off the map should continue, so that its border is not drawn at the map's edge. Pass `false` when the terrain ends where the map does. A grid whose length is not a multiple of its width returns `autotile.ErrSize`. For a terrain that is not a boolean grid, ask your own data with `autotile.Mask(same func(x, y int) bool, x, y int)`, which calls `same` for the eight neighbors only, including cells outside the map, and `autotile.GridMask` does the same for one cell of a flat grid.

A variant is meaningful for a cell that is the terrain. Draw the terrain's base tile under every cell and the edge tile over the cells where the terrain is, as the lake layer in the example below does.

### Square maps and the isometric tile set

`tile.Mask` and the manifest's `autotile` field alone serve isometric diamonds: the set is 16 tiles of 32 by 16 pixels chosen by the four edge neighbors, and `projectcheck` refuses an `autotile` next to a `groundSize` other than 32 by 16. A square game declares the other layout. In a version 2 manifest, `"autotileLayout": "square47"` says that the `autotile` PNG is the 47-variant sheet of this package, made of tiles of the declared `groundSize` in 8 columns and 6 rows, so 256 by 192 pixels for 32 by 32 tiles:

```json
{
  "version": 2,
  "level": "levels/field.json",
  "ground": "art/grass.png",
  "groundSize": { "width": 32, "height": 32 },
  "autotile": "art/shore.png",
  "autotileLayout": "square47"
}
```

`project.Load` checks the sheet's size and its 64 KiB limit as it does for any tile PNG and returns it as `Project.AutotileSquare`, a `tile.SquareSet`, and `projectcheck` reports it. `Variant(v)` of the set gives the rectangle of variant `v` in `Image()`, with the numbering of `autotile.Variant`:

```go
set := loaded.AutotileSquare
rect := set.Variant(int(shore[i])) // The tile to draw for cell i, in set.Image().
```

Check a sheet before it ships with `go run github.com/krapht-foundation/goje/cmd/tilecheck -layout square47 art/shore.png`. The command expects a PNG of 8 by 6 tiles and takes the tile size from the sheet, so a 16 × 16 ground needs no flag. Pass `-size 32x32` to require a tile size: the sheet must then be 256 × 192 pixels. A sheet whose size is not a whole number of tiles is refused with a request for `-size`. To make the check part of `goje assets -check`, list the sheet in your `assets.json` with the [`autotile` kind](assets.md#write-the-manifest), which also packs it into the atlas. A level can hold the terrain that picks the variants: a version 5 [tile layer](levels.md#use-tile-layers) gives each cell a small integer, and a game turns the cells of one value into the `same` function or the flat grid that `autotile.Variants` reads.

A project has one sheet, so a game with several terrains, or one that does not use the manifest, adds the sheets to the asset bundle as images, as [the asset guide](assets.md) describes, and asks the bundle where each landed in the launch image:

```go
at, _ := bundle.At("shore")                      // Where the sheet starts in the launch image.
rect := autotile.Rect(int(shore[i]), 16).Add(at) // The tile to draw for cell i.
```

The Tile Maker does not draw the 47-variant sheet: it makes 32 by 16 tiles and the 16-tile isometric set, and its generator of edges draws diamonds. Draw the square sheet in a pixel art editor, or generate it with `autotile.Canonical`, which gives the mask that each variant shows.

For a fence or a wall that needs only edges and no inner corners, `tile.Mask` works on any grid, and a 16-tile sheet is cheaper to draw. Use `autotile` where an inner corner matters: shores, paths, and the edge of a hedge.

The [Example of `autotile`](../engine/autotile/example_test.go) computes the variant of every cell of a small lake with `Variants` and finds a variant's rectangle in a sheet with `Rect`.

## Follow the hero with a camera

`view.Camera` keeps the world pixel at the middle of the viewport in fixed point. It follows a target with smoothing, an optional dead zone, and a clamp to the map, and converts between the screen and the world. The world's Y runs down, as the canvas does; a side-on game with Y up negates its Y before it calls the camera.

```go
cam, err := view.New(view.Config{
	Width: 384, Height: 216, Bounds: image.Rect(0, 0, 48*16, 36*16),
	Smooth: fixed.FineFromRatio(1, 8), DeadZone: image.Pt(16, 8),
})
```

- `Follow(target)` is called once per simulation tick with the hero's position in world pixels, as a `fixed.FineVec2`. The camera covers `Smooth` of the remaining distance a tick, and the target may move inside the dead zone, half of which is the number of pixels you give, without the camera stirring. A smoothing of 1/8 eases in a few ticks, and the default of 1 puts the camera on the target.
- `Snap(target)` puts the camera on the target at once, as after a door or a load. `SetBounds` and `SetZoom` change the map or the scale, and they return an error for a value outside the limits and change nothing.
- A map smaller than the view on an axis is centered on that axis, and a target outside the map is clamped before the ease, so the camera settles at the map's edge and not short of it.
- There is no shake. Shake the picture, not the camera, as the next section shows, so that a shake never reaches a replay.

The camera is a presentation object. Call `Follow` from the scene's `Update`, or from a presentation step that runs once per `Update`, and keep the camera out of the state hash unless you hash it on purpose.

### How it works with `engine.Camera`

`engine.Camera` is the float transform of the canvas: it maps pixels, composes with `Affine`, and has `Shift`, `Parallax`, `Sees`, `Cull`, and `RepeatImage`. `view.Camera` does not copy any of that. `cam.Engine()` returns an `engine.Camera` for the same view, and everything that takes one works:

```go
c.Push(cam.Engine().Shift(shakeX, shakeY).Affine()) // The world scrolls by the camera and shakes.
// ... draw the world in pixels ...
c.Pop()
```

`Engine` rounds the draw offset to a whole logical pixel, so pixel art does not swim while the camera eases. `Offset()`, `VisibleRect()`, `ToScreen`, and `ToWorld` use the same rounded offset, so what is drawn, culled, and picked agree. The `engine.Camera` is for drawing: pass the camera of the `effects` package to `Particles.Draw`, a parallax layer to `Parallax`, and a backdrop to `RepeatImage`. The fixed-point `Center` is what rules and replays may read.

### Turn a click into a cell

A pointer press arrives as a float in logical pixels. `view.Pixels` rounds it to 1/16 pixel in fixed point, so the host's float noise is gone, and `ToWorld` and `Grid.CellAt` finish the job with integers:

```go
world := cam.ToWorld(view.Pixels(p.X), view.Pixels(p.Y))
x, y, ok := grid.CellAt(world) // The cell, and whether it is inside the map.
```

The [Example of `view`](../engine/view/example_test.go) puts the camera, the cell under the pointer, the visible range, the draw of a layer, and the draw order of upright things in one short test.

## Draw only the cells in view

A `view.Grid` is the shape of the map: `Cols`, `Rows`, and the `Size` of a cell in pixels. `Visible(cam, margin)` returns the half-open range of cells that any pixel of the view touches, grown by `margin` pixels for art that reaches beyond its cell, and clipped to the map. `Draw` paints layers of tiles over that range:

```go
grid := view.Grid{Cols: 48, Rows: 36, Size: 16}
ground := func(x, y int) (image.Rectangle, bool) { return image.Rect(0, 0, 16, 16), true }
edge := func(x, y int) (image.Rectangle, bool) {
	if !water[y*cols+x] {
		return image.Rectangle{}, false // Nothing on this layer in this cell.
	}
	return autotile.Rect(int(shore[y*cols+x]), 16).Add(shoreAt), true // shoreAt: where the sheet starts in the launch image.
}
c.Push(cam.Engine().Affine())
grid.Draw(c, grid.Visible(cam, 16), ground, edge)
c.Pop()
```

Each layer is a `view.Tile`: a function from a cell to the rectangle of the launch image to draw there, and whether to draw at all. A layer draws completely before the next, so the second paints over the first. Every tile is drawn at the size of a cell. A prop taller than a cell, such as a tree, goes through the draw order below and not through a layer. A tile function is called for each visible cell of its layer on every frame, so read a table in it and allocate nothing. In the example the view shows 553 of the 1,728 cells, which is what a canvas call costs the GPU. A frame of this loop costs about 1.5 µs natively and 6.8 µs under WebAssembly (Apple M4 Pro, Go 1.27, Node), and allocates nothing.

`VisibleRect()` is the same idea in pixels, for culling objects that are not cells. At a zoom other than 1 it can be one pixel larger than the view on a side, never smaller.

## Draw things that stand up in order

On a flat map, what stands lower on the screen is in front. `view.Order` is a list that a frame fills, sorts, and draws. It is the flat-map counterpart of `engine.SortWorldItems`, which is for isometric worlds. The key is the height of the thing's feet in world pixels. `Kind` and `Index` are yours, to find what to draw:

```go
order.Reset()
order.Add(tree.Y, kindTree, i) // For each thing in view, in the order of the simulation's tables.
order.Add(hero.Y, kindActor, 0)
order.Sort()
for _, it := range order.Items() {
	switch it.Kind { /* draw it */ }
}
```

The sort is stable, so things at one height keep the order in which they were added, and two frames of the same state draw the same picture on every target. Add things in the order of your simulation's own tables, which a replay reproduces, and do not add from a map. The list keeps its storage between frames, so a frame allocates nothing after the first few. Sorting 256 things costs about 10 µs natively and 33 µs under WebAssembly, and a screen rarely has so many in view: add only what `VisibleRect` and a margin let through.

## Play clips by action and facing

A character that faces four ways has a clip for each action and direction. Name them `<action>_down`, `_left`, `_right`, and `_up` in the sprite sheet, or `<action>` alone for an action that looks the same every way, such as `sleep`. `anim.Load` finds them once, when the game loads, and returns an error that names a missing clip:

```go
set, err := anim.Load(sheet, at, "idle", "walk") // Action 0 is "idle" and action 1 is "walk".
hero := anim.Animator{Set: set}
```

Call `Play(action, dir)` once per simulation tick from the character's state, never from `Draw`, and `Draw(c, x, y)` paints the current frame with its pivot on the point. A change of action or direction restarts the clip, so a hero who turns starts the new walk on its first frame. `Events` reports the frame's events once, such as a footstep to play a sound, and `Frame` returns the frame for a game that draws it mirrored. An action number outside the set clears playback, and the animator draws nothing until the next valid call.

The animator is a layer over `sprite.Player` and needs the canvas, which is why it is its own package and not a part of `sprite`, whose format it does not change. Number the actions in an enumeration in your game so that `hero.Play(actWalk, dir)` reads well.

## Put it together

One frame, in the order a top-down game draws, is the camera step in `Update`, then in `Draw`: the ground layers, the things that stand up sorted by their feet, and the front layers such as tree tops:

```go
func (s *scene) Draw(c engine.Canvas) {
	cam := s.cam.Engine().Shift(s.shake.X, s.shake.Y)
	c.Push(cam.Affine())
	s.grid.Draw(c, s.grid.Visible(s.cam, 16), s.ground, s.shore)
	s.order.Reset()
	for i := range s.trees {
		s.order.Add(s.trees[i].Y, kindTree, i)
	}
	s.order.Add(int(s.hero.Y>>fixed.Frac), kindHero, 0)
	s.order.Sort()
	for _, it := range s.order.Items() {
		s.drawThing(c, it)
	}
	c.Pop()
}
```

The scratch program printed, for the 48 by 36 map with the hero at (400, 300) after 60 ticks of `Follow`:

```text
variant of a lake cell: 46 of 47
visible pixels: (192,184)-(576,400)
visible cells: (11,10)-(37,26) images drawn: 553 of 1728
the middle of the screen is cell 24 18 true
draw order: [{280 1 0} {300 0 0} {300 0 1}]
walking left shows (32,0)-(48,24)
```

## What it does not do

- **Bigger tiles and shaped maps.** A `Grid` is square cells, one size, and every tile fills its cell. Staggered rows, hexagons, and tiles that overlap their neighbors are not covered, and isometric maps have `engine.Isometric` and its [large-map guide](tilemap-performance.md).
- **Tile animation and tint.** A tile function can return another rectangle for each frame, which animates water at the cost of a lookup. For a tint, such as the light of night, draw through a canvas wrapper that calls `ImageTinted`.
- **Eight facings and mirroring.** The animator has four directions. Mirror with the push shown in [the top-down guide](topdown.md#face-left-and-right).
- **A level format with tile layers.** A level has `.` and `#` cells, zones, and placements, so a game carries its terrain in zones or in its own data. The autotile variants are computed from that data, not stored in the level.
- **Camera zoom and rotation beyond a scale.** The zoom is from 1/16 to 16 and the camera does not rotate. Screen shake and flash are in [effects](effects.md).

The [top-down guide](topdown.md) covers collision ranges and picking, the [side-on guide](sideon.md) covers a platformer, and the [path guide](paths.md) covers a camera that glides along a curve.
