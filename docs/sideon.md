# Make a side-on platformer

This guide is for a game seen from the side, where the hero runs along ground that rises and falls, jumps, and lands on ledges. Goje's packages were shaped by games on a ground plane, so a side view needs a few conventions, which this guide gives. Every snippet was compiled, and the level and the loop were run in a scratch project; the drawing code was not run.

## Choose the lane

Collision and dynamics describe a ground plane, X and Y in tiles, and a height Z in pixels. A side view uses the plane as a strip:

- **X is the horizontal axis of the screen**, in tiles. A level's columns are its length.
- **Z is the vertical axis of the screen**, in pixels. Gravity acts on Z, and a jump is a velocity along Z.
- **Y is one lane.** Nothing moves along Y, and every body stays inside the same row of the level. The rows of a level are depth that a side view does not use.

The simplest level has one row, which the [level format](../specs/level-v1.md) allows: 1 to 128 rows of 1 to 128 columns. A level of one row is 40 columns long and one tile deep, and the lane is row 0. A level with more rows works the same way if every surface and zone covers the lane's row, for example by spanning all rows, and no body is given a velocity along Y. Footprints should be less than one tile deep so that a body stays in its row.

The ground tile is 32 pixels square for such a game, so declare it with [`groundSize`](topdown.md#draw-ground-in-tiles-that-fit-your-cells), and let one tile be 32 pixels in X and in height. That matches `dynamics.Config.PixelsPerTile`, which is 32 by default.

## Know the units

A speed along X is in tiles per tick, and a speed along Z is in pixels per tick, both as `fixed.Fine`. Define one pixel along X once, and write every speed in pixels:

```go
const (
	cell = 32                   // Pixels per tile, the default of dynamics.Config.PixelsPerTile.
	px   = fixed.FineOne / cell // One pixel along X, in tiles.
)

runSpeed := px * 5 / 2             // 2.5 pixels per tick along X.
jumpSpeed := fixed.FineOne * 98 / 10 // 9.8 pixels per tick along Z.
```

Writing `fixed.FineOne * 5 / 2` for a run speed compiles and moves the hero 32 times too fast. The [dynamics guide](dynamics.md#know-the-units) has the whole table.

## Describe the ground in the level

A level document states where the ground is and how high. The game decides what it means. Write one from code with `level.EncodeDocument`, which validates it and returns the bytes, or draw it in the [Level Builder](levels.md#draw-ground):

```go
func levelBytes() ([]byte, error) {
	return level.EncodeDocument(level.Document{
		Rows: []string{"#" + strings.Repeat(".", 38) + "#"}, // One row: the lane.
		Ground: []level.Surface{
			{ID: 1, Kind: level.SurfaceFlat, X: 0, W: 40, H: 1},                                  // The floor.
			{ID: 2, Kind: level.SurfaceRampPosX, X: 6, W: 4, H: 1, Low: 0, High: 64},             // A ramp up.
			{ID: 3, Kind: level.SurfaceFlat, X: 10, W: 4, H: 1, Low: 64, High: 64},               // A plateau.
			{ID: 4, Kind: level.SurfaceFlat, X: 20, W: 5, H: 1, Low: 96, High: 96, OneWay: true}, // A ledge.
		},
		Zones: []level.Zone{
			{ID: 1, Kind: "goal", Role: level.RoleTrigger, X: 37, W: 1, H: 1, Bottom: 0, Top: 96},
		},
		Placements: []level.Placement{{ID: 1, Kind: "player", X: 2, Y: 0}},
	})
}
```

Save the result as the project's level. `projectcheck` accepted it with a ground tile declared by `groundSize`, and printed `valid project (level version 4, 40 × 1 cells, 4 surfaces, 0 layers, ground 32 × 32 pixels (declared by groundSize), no autotile set)`.

- **Flat ground and slopes.** A `flat` surface has one height. A ramp rises from `Low` to `High` toward its kind's direction, `ramp_pos_x` rising toward +X and `ramp_neg_x` toward −X. A body stands on the highest height under its footprint, as [the dynamics guide](dynamics.md#add-ground) describes, and with a step height it walks up a ramp and follows it down.
- **One-way ledges.** A surface with `OneWay` set is jumped up through and stood on, and a body can drop through it with `Space.DropThrough`.
- **The floor.** The implicit floor, `Config.Floor`, holds a body up but is not a surface, and [`Ground.Support`](dynamics.md#add-ground) does not see it. A level that probes the ground, for an enemy that turns at a ledge, needs a flat surface at height 0 across the level, as surface 1 here.
- **Walls.** A `#` cell is a wall. `collide.FromLevel` gives walls the vertical extent you pass, which should be taller than any jump, for example `collide.Interval{Bottom: 0, Top: 1024}`.
- **Thick platforms.** A surface never blocks, so a platform drawn only as a surface can be walked through from below. A slab that blocks needs a zone with the role `solid` and a `Bottom` and `Top`; see [the dynamics guide](dynamics.md#add-ground).
- **Moving ground.** A lift or a moving platform is not a surface. It is a body of infinite mass that the game moves with `SetVelocity` each tick, and it carries what stands on it. The level only says where it starts, with a placement.
- **Heights of objects.** A placement has a cell and no height. The game stands it on the ground at its cell, with `Ground.Support` as in the next section, and puts it higher if it needs to. A zone carries its own `Bottom` and `Top`, so a coin that floats above a ledge is a trigger zone at that height.

## Build the space

Load the level, make the world and the ground from it, and make a space with gravity along Z:

```go
func box(x fixed.Fine, w, d int) fixed.Rect { // A footprint of w by d pixels around x tiles, in row 0.
	cx, cy := x.Num(), fixed.One/2
	hw, hd := fixed.FromInt(w).Div(fixed.FromInt(2*cell)), fixed.FromInt(d).Div(fixed.FromInt(2*cell))
	return fixed.Rect{
		Min: fixed.Vec2{X: cx.Sub(hw), Y: cy.Sub(hd)},
		Max: fixed.Vec2{X: cx.Add(hw), Y: cy.Add(hd)},
	}
}

board, err := level.Decode(bytes.NewReader(data))
if err != nil {
	return err
}
world, err := collide.FromLevel(board, collide.Interval{Bottom: 0, Top: 1024})
if err != nil {
	return err
}
ground, err := collide.LevelGround(board)
if err != nil {
	return err
}
space, err := dynamics.NewSpace(world, ground, dynamics.Config{
	Gravity:    -fixed.FineOne * 2 / 5, // 0.4 pixels per tick squared, along Z.
	StepHeight: 8,                      // Pixels the hero climbs without jumping.
})
if err != nil {
	return err
}
for p := range board.Placements() {
	x := fixed.FineFromInt(p.X) + fixed.FineOne/2
	sup, _ := ground.Support(box(x, 20, 20), fixed.FineFromInt(1024), false) // The ground at its cell.
	bottom := int32(sup.Height >> fixed.FineFrac)
	err := space.Add(dynamics.BodyDef{
		ID: uint64(p.ID), Mass: fixed.FineOne,
		Shape: collide.Shape{
			Footprint: box(x, 20, 20),
			Vertical:  collide.Interval{Bottom: bottom, Top: bottom + 28},
		},
	})
	if err != nil {
		return err
	}
}
```

Each tick, give the hero the run speed and keep its vertical velocity, then step:

```go
b, _ := space.Body(1)
if err := space.SetVelocity(1, dynamics.Vec3{X: px * 5 / 2, Z: b.Velocity.Z}); err != nil {
	return err
}
if err := space.Step(); err != nil {
	return err
}
```

In a run of 400 ticks the hero walked along the floor, up the ramp onto the plateau at height 64, and walked off its edge back to the floor. `SetVelocity` replaces all three components, so passing `b.Velocity.Z` keeps gravity working.

## Draw it

A side view draws a body at its X in pixels and at the baseline of the level minus its height. Take both from the body, as plain integers, and draw them with a `view.Camera` that follows the hero, as the [top-down guide](topdown.md#scroll-with-a-camera) and the [tile map guide](tilemaps.md#follow-the-hero-with-a-camera) show. The camera's Y runs down like the canvas's, so pass the screen y below as the target's Y:

```go
x := int(b.Position.X / px)           // Pixels from the left edge of the level.
y := groundLine - int(b.Z>>fixed.FineFrac) // Screen y of its feet; groundLine is the screen y of height 0.
```

`b.Position.X` is in tiles, so dividing it by `px` gives pixels, and `b.Z` is already in pixels. A ramp's height under a cell is not a formula to rewrite in the drawing code: read it from the ground, so that the art follows exactly what the bodies stand on.

## Where the rest is

- Jumping, coyote time, standing on a crate or a lift, stomping an enemy, and pushing a crate: [Add motion and physics to your game](dynamics.md#read-contacts).
- A level document with a surface, a zone, a layer, and a placement: [Write a level from code](levels.md#write-a-level-from-code).
- A backdrop that scrolls with parallax: [Draw a repeating backdrop](runtime.md#draw-a-repeating-backdrop).
- Following the hero, drawing a tiled level, and playing a walk clip by facing: [Draw a top-down map](tilemaps.md), whose camera and tile grid serve a side view too.
- Recording and checking a run: [Record, replay, save, and load](replays.md).
