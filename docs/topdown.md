# Make a top-down game

This guide is for a game on a square grid, seen from above, with a camera that scrolls over a level larger than the screen. Goje's packages were first shaped by isometric games, but nothing in the simulation requires a projection. A flat game needs a few conventions and a few short recipes, which this guide gives. Every snippet was compiled, and the ones that can run headlessly were run.

## Choose the vertical ranges once

Collision is three-dimensional in name only. A shape has a footprint on the ground and a vertical extent, `collide.Interval{Bottom, Top}`, and a body is blocked only by solids whose extent overlaps its own. In a level, a zone's `bottom` and `top` are the same thing. Both are whole projected pixels, which means nothing for a flat game, so pick one range and use it everywhere:

```go
var (
	wallHeight = collide.Interval{Bottom: 0, Top: 32} // walls, doors, and zones
	bodyHeight = collide.Interval{Bottom: 0, Top: 16} // the hero, enemies, and pickups
)
```

- A body passes through every solid whose range does not overlap its own. A body at `Bottom: 40` walks through a wall that spans 0 to 32, so give every body the same low range and every wall the same taller one.
- The range is half open. `Interval{Bottom: 0, Top: 32}` covers 0 up to, but not including, 32, so a body at 0 to 16 and a wall at 16 to 32 do not touch.
- A zero `Interval` is empty and overlaps nothing, so `collide.New` refuses a shape that leaves `Vertical` unset.
- A level's zones need `0 <= bottom < top <= 1024`. Draw them at 0 to 32 in the [Level Builder](levels.md#draw-zones), and pass the same range to `collide.LevelShapes` for the walls.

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

`project.Load` then requires the ground PNG to be exactly that size and returns it as `Project.GroundSize`. Check a PNG alone with `go run github.com/krapht-foundation/goje/cmd/tilecheck -size 32x32 assets/floor.png`. Draw a 32 by 32 tile in any pixel art editor, because the Tile Maker only makes 32 by 16 tiles. A manifest without `groundSize` is unchanged, so an isometric game keeps the default. The autotile set is made of 32 by 16 tiles, so a manifest cannot have both an `autotile` and another size; a top-down game uses the plain tile.

## Scroll with a camera

`engine.Camera` pans and zooms any pixel space, flat or isometric. At `Zoom: 1` with its center in the middle of the view, `canvas.Push(cam.Affine())` moves everything drawn inside the group by the scroll, so a flat world draws in level pixels.

Compute the camera as plain integers, from the hero's position, and clamp it to the level. This is the top-left corner of the view in level pixels, for a level at least as large as the view:

```go
const cell, viewW, viewH = 32, 640, 360

func camera(x, y fixed.Num, columns, rows int) (left, top int) {
	px, py := int(x)*cell>>fixed.Frac, int(y)*cell>>fixed.Frac // cells in 1/256 to pixels
	return min(max(px-viewW/2, 0), columns*cell-viewW), min(max(py-viewH/2, 0), rows*cell-viewH)
}
```

Goje has no helper that lists the visible cells, so write the loop over the cell range yourself. Draw only what the view can show:

```go
func drawGround(c engine.Canvas, left, top, columns, rows int, ground image.Rectangle, size image.Point) {
	cam := engine.Camera{
		CenterX: float64(left + viewW/2), CenterY: float64(top + viewH/2),
		Width: viewW, Height: viewH, Zoom: 1,
	}
	c.Push(cam.Affine())
	for y := top / cell; y <= min((top+viewH)/cell, rows-1); y++ {
		for x := left / cell; x <= min((left+viewW)/cell, columns-1); x++ {
			// size is Project.GroundSize: the tile covers a cell when it is declared as the cell size.
			c.Image(ground, float32(x*cell), float32(y*cell), float32(size.X), float32(size.Y))
		}
	}
	c.Pop()
}
```

The loop may include one extra row and column at the far edges. [Large-map drawing](tilemap-performance.md) explains why this matters for big levels.

## Turn a click or tap into a cell

A pointer press arrives in logical viewport pixels. Add the camera's corner to get level pixels, and divide by the cell size:

```go
func cellAt(left, top int, p engine.MousePress) (x, y int) {
	return (left + int(p.X)) / cell, (top + int(p.Y)) / cell
}
```

Call it from `Update` only when `tick.Input.PrimaryPress.Valid` is true, with the camera of that tick's state, and hand the cell to a router such as `grid.Router.AppendRoute`. A press is valid only inside the view, so `p.X` and `p.Y` are never negative and `int` truncation is the floor.

Pointer coordinates are recorded exactly, and the [replay guide](replays.md#make-a-scene-replayable) says that converting them to a cell with floating-point arithmetic is fine. `Camera.ToProjected` and its other methods are plain `float64`, so they are fine in that sense too. The limit comes from the [math guide](math.md): some compilers fuse a multiply and an add into one operation, and a position that lies exactly on a cell edge could round to the other side of it on a target that fuses differently. An integer camera has no such edge, so use it in the simulation, and keep `Camera`'s methods for drawing, as in `drawGround` above.

## Draw in y order

In a top-down view, an actor lower on the screen is in front. `engine.SortWorldItems` and `engine.PickWorld` serve isometric worlds only. For a flat game, sort a slice of your own. Keep it apart from the simulation's slice, so that sorting does not change the order the rules use:

```go
func drawActors(c engine.Canvas, actors, order []actor) []actor {
	order = append(order[:0], actors...)
	slices.SortStableFunc(order, func(a, b actor) int { return cmp.Compare(a.y, b.y) })
	for _, a := range order {
		drawFrame(c, a.f, a.x, a.y, a.flip)
	}
	return order // Keep the slice for the next frame, so a frame allocates nothing.
}
```

`y` is each actor's feet in level pixels. A stable sort keeps actors that stand at one height in the same order from frame to frame.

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

`Then` applies the first transform first, so the sprite is mirrored about its own pivot and then moved to `(x, y)`. Alternatively, author a clip for each facing in the [clip editor](playground.md#author-sprite-clips-in-the-browser) and choose the clip from the direction the actor last moved. Clips cost sheet space but allow art that is not symmetric, such as a held sword.

## Where the rest is

- Walls, trigger pickups, and doors that open: [Move and collide in your game](collision.md#build-a-world-from-a-level).
- Sprites and animation: [Play an animated sprite](runtime.md#play-an-animated-sprite), and [animation data](animation.md).
- Sound and music: [Play sounds](audio.md).
- The HUD and text: [Text and UI](text-and-ui.md).
- A frame rate and other development overlays: [Show a frame rate while developing](runtime.md#show-a-frame-rate-while-developing).
- Testing a scene without a window: [Test your scene](runtime.md#test-your-scene).
- A game seen from the side: [Make a side-on platformer](sideon.md).
