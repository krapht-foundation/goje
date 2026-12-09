# Make a top-down game

This guide is for a game on a square grid, seen from above, with a camera that scrolls over a level larger than the screen. Goje's packages were first shaped by isometric games, but nothing in the simulation requires a projection. A flat game needs a few conventions and a few short recipes, which this guide gives. Every snippet was compiled, and the ones that can run headlessly were run.

To start with a title, a pause menu, three save slots, a settings screen that rebinds the keys, a walk through a room with walls and pickups, and a test that pins a hash of a run, write the [template](first-game.md#start-from-a-template-for-a-genre) with `goje new -template topdown my-game`. It is one screen wide and has no camera; this guide shows what to add when the room grows. The camera, the visible cells, the draw order, and the clips by facing are in [`engine/view`](tilemaps.md), [`engine/autotile`](tilemaps.md#join-terrains-with-an-autotile), and [`sprite/anim`](tilemaps.md#play-clips-by-action-and-facing), with the [tile map guide](tilemaps.md).

## Choose the vertical ranges once

Collision is three-dimensional in name only. A shape has a footprint on the ground and a vertical extent, `collide.Interval{Bottom, Top}`, and a body is blocked only by solids whose extent overlaps its own. In a level, a zone's `bottom` and `top` are the same thing. Both are whole projected pixels, which means nothing for a flat game, so pick one range and use it everywhere:

```go
var (
	wallHeight = collide.Interval{Bottom: 0, Top: 32} // walls, and solids that you add by hand
	bodyHeight = collide.Interval{Bottom: 0, Top: 16} // the hero, enemies, and pickups
)
```

- A body passes through every solid whose range does not overlap its own. A body at `Bottom: 40` walks through a wall that spans 0 to 32, so give every body the same low range and every wall the same taller one.
- The range is half open. `Interval{Bottom: 0, Top: 32}` covers 0 up to, but not including, 32, so a body at 0 to 16 and a wall at 16 to 32 do not touch.
- A zero `Interval` is empty and overlaps nothing, so `collide.New` refuses a shape that leaves `Vertical` unset.
- A level's zones need `0 <= bottom < top <= 1024` in every version of the format, because a zone always has an extent and the format cannot leave it out. A flat game gives every zone the full extent: `Bottom: level.FlatBottom, Top: level.FlatTop`, which is 0 and 1024, typed into **Bottom** and **Top** in the [Level Builder](levels.md#draw-zones). That extent overlaps every body whose range lies inside it, so the zone's meaning never depends on height, and the only range left to choose is the one of the bodies and the walls above. Keep that range below 1,024.
- The walls have no extent in a level, because a `#` cell says nothing about height. `collide.LevelShapes(board, wallHeight)` gives them the one range that you pass.

## Draw ground in tiles that fit your cells

The ground tile is 32 by 16 pixels unless the project says otherwise, which suits an isometric game and is what the Tile Maker draws. A game with square cells declares the size of its own ground PNG in `goje.json`, with the optional `groundSize` field, whose sides are whole numbers from 1 to 256:

```json
{
  "version": 1,
  "level": "levels/room.json",
  "ground": "art/floor.png",
  "groundSize": { "width": 32, "height": 32 }
}
```

`project.Load` then requires the ground PNG to be exactly that size and returns it as `Project.GroundSize`. Check a PNG alone with `go run github.com/krapht-foundation/goje/cmd/tilecheck -size 32x32 assets/floor.png`. Draw a 32 by 32 tile in any pixel art editor, because the Tile Maker only makes 32 by 16 tiles. A manifest without `groundSize` is unchanged, so an isometric game keeps the default. The manifest's `autotile` set is made of 32 by 16 diamonds by default, so a manifest cannot have both an `autotile` and another size unless it adds `"autotileLayout": "square47"`. That declares the 47-variant sheet of [`engine/autotile`](tilemaps.md#join-terrains-with-an-autotile) for edges and corners, made of tiles of the declared size in 8 columns and 6 rows, and `project.Load` returns it as `Project.AutotileSquare`. The [tile map guide](tilemaps.md#square-maps-and-the-isometric-tile-set) shows the manifest.

To check a square 47-variant sheet, add `-layout square47` and give the size of one tile: `go run github.com/krapht-foundation/goje/cmd/tilecheck -size 32x32 -layout square47 assets/shore.png` expects a PNG of 8 by 6 tiles, 256 by 192 pixels.

## Scroll with a camera

`view.Camera` in [`engine/view`](../engine/view) follows a point in level pixels, eases toward it, and stays inside the level. It does its arithmetic in fixed point, so a replay reproduces it. At zoom 1 with a whole-pixel offset, `Engine()` returns an `engine.Camera` whose `Affine` moves everything drawn inside a `Push` by the scroll, so a flat world draws in level pixels. The [tile map guide](tilemaps.md#follow-the-hero-with-a-camera) explains the options and how the two cameras work together.

```go
const cell, viewW, viewH = 32, 640, 360

func newCamera(columns, rows int) (*view.Camera, error) {
	return view.New(view.Config{
		Width: viewW, Height: viewH, Bounds: image.Rect(0, 0, columns*cell, rows*cell),
		Smooth: fixed.FineFromRatio(1, 8), // Ease a little every tick, and clamp to the level.
	})
}

func follow(cam *view.Camera, hero fixed.Vec2) { // The hero is in cells, as in the simulation.
	cam.Follow(fixed.FineVec2{X: hero.X.Fine() * cell, Y: hero.Y.Fine() * cell})
}
```

Call `follow` once per tick. A level smaller than the view on an axis is centered on it. Draw only the cells in view with a `view.Grid`, which lists the visible range and draws layers of tiles in it:

```go
func drawGround(c engine.Canvas, cam *view.Camera, grid view.Grid, ground image.Rectangle) {
	c.Push(cam.Engine().Affine())
	grid.Draw(c, grid.Visible(cam, 0), func(x, y int) (image.Rectangle, bool) { return ground, true })
	c.Pop()
}
```

`grid` is `view.Grid{Cols: columns, Rows: rows, Size: cell}`, and the tile covers a cell when the project declares its size as the cell size. [Large-map drawing](tilemap-performance.md) explains why this matters for big levels. For edges and corners between terrains, such as a shore or a path, see [autotiles on a square grid](tilemaps.md#join-terrains-with-an-autotile).

## Turn a click or tap into a cell

A pointer press arrives in logical viewport pixels. The camera maps it to a level pixel and the grid to a cell:

```go
func cellAt(cam *view.Camera, grid view.Grid, p engine.MousePress) (x, y int, ok bool) {
	return grid.CellAt(cam.ToWorld(view.Pixels(p.X), view.Pixels(p.Y)))
}
```

Call it from `Update` only when `tick.Input.PrimaryPress.Valid` is true, with the camera of that tick's state, and hand the cell to a router such as `grid.Router.AppendRoute`. `view.Pixels` rounds the host's float to 1/16 pixel, so the rest is fixed point, and `ok` is false for a press outside the level.

Pointer coordinates are recorded exactly, and the [replay guide](replays.md#make-a-scene-replayable) says that converting them to a cell with floating-point arithmetic is fine. The limit comes from the [math guide](math.md): some compilers fuse a multiply and an add into one operation, and a position that lies exactly on a cell edge could round to the other side of it on a target that fuses differently. The fixed-point camera has no such edge, so use it in the simulation, and keep `engine.Camera`'s float methods for drawing.

## Draw in y order

In a top-down view, an actor lower on the screen is in front. `engine.SortWorldItems` and `engine.PickWorld` serve isometric worlds only. For a flat game, fill a `view.Order` each frame with the height of each thing's feet in level pixels, sort it, and draw its items. It is separate from the simulation's slices, so that sorting does not change the order the rules use, and it allocates nothing after its first frames:

```go
func drawActors(c engine.Canvas, actors []actor, order *view.Order) {
	order.Reset()
	for i, a := range actors {
		order.Add(a.y, 0, i) // y is each actor's feet in level pixels.
	}
	order.Sort()
	for _, it := range order.Items() {
		_ = actors[it.Index] // Draw it.
	}
}
```

The sort is stable, so actors that stand at one height keep the order in which they were added from frame to frame. The [tile map guide](tilemaps.md#draw-things-that-stand-up-in-order) has the details.

For many actors, an alternative is to give each one a layer from its row with `Canvas.Layer`, which the host sorts for you. Layers run from 0 to 31 and a higher layer paints over a lower one whatever the order of the calls, so spread the rows over the layers and leave the highest for the HUD, for example `c.Layer(1 + int(y)*29/(rows*cell))`.

## Face left and right

`Frame.Destination` has no flip argument. Draw the frame mirrored by pushing a negative scale about the actor's anchor and drawing the frame with its pivot at the origin:

```go
func drawFrame(c engine.Canvas, f sprite.Frame, x, y float32, flip bool) {
	if !flip {
		dx, dy, w, h := f.Destination(x, y, 1)
		c.Image(f.Source, dx, dy, w, h)
		return
	}
	c.Push(gmath.Scale(-1, 1).Then(gmath.Translate(float64(x), float64(y))))
	dx, dy, w, h := f.Destination(0, 0, 1)
	c.Image(f.Source, dx, dy, w, h)
	c.Pop()
}
```

`Then` applies the first transform first, so the sprite is mirrored about its own pivot and then moved to `(x, y)`. Alternatively, author a clip for each facing in the [clip editor](playground.md#author-sprite-clips-in-the-browser) and choose the clip from the direction the actor last moved, which [`sprite/anim`](tilemaps.md#play-clips-by-action-and-facing) does by name. Clips cost sheet space but allow art that is not symmetric, such as a held sword.

## Where the rest is

- Walls, trigger pickups, and doors that open: [Move and collide in your game](collision.md#build-a-world-from-a-level).
- Tiles, camera, culling, draw order, and clips by facing: [Draw a top-down map](tilemaps.md).
- Sprites and animation: [Play an animated sprite](runtime.md#play-an-animated-sprite), and [animation data](animation.md).
- Sound and music: [Play sounds](audio.md).
- The HUD and text: [Text and UI](text-and-ui.md).
- The frame rate, timings, and state hash on a key: [Show a frame rate while developing](runtime.md#show-a-frame-rate-while-developing).
- Testing a scene without a window: [Test your scene](runtime.md#test-your-scene).
- A game seen from the side: [Make a side-on platformer](sideon.md).
