# Move and collide in your game

Goje's collision packages answer one question: can this body move there? They use ground coordinates and exact integer arithmetic, so a game gets the same result on desktop and in the browser. They do not route units, steer crowds, or simulate physics. A set of moving bodies can block each other, and a world can be built from a level you drew in the Level Builder. See the [behavior specification](../specs/collision-m12.md) for the full rules.

## Try it

Run the yard fixture, where the scout walks freely through a version 2 level with a deck and a doorway:

```sh
GOJE_PLAYGROUND=yard make run-desktop
```

In the browser, start `make serve-web` and open `http://127.0.0.1:8080/?fixture=yard`. Move with the arrow keys or **WASD**, and press **R** to restart. Walk into the wall and keep holding a direction to slide along it. Walk through the gap at the north end to light the doorway lamp. Walk into the southern part of the board to pass beneath the raised deck, which does not block the scout because it sits above it. The magenta outline is the footprint that collision uses.

## Use the packages

Positions are `fixed.Num` values in 1/256 tile, and heights are whole projected pixels, the same unit as `engine.WorldItem.Elevation`. Build the world once for a scene from your own data, then move bodies each tick.

```go
tile := func(x, y int) fixed.Rect {
	return fixed.Rect{
		Min: fixed.Vec2{X: fixed.FromInt(x), Y: fixed.FromInt(y)},
		Max: fixed.Vec2{X: fixed.FromInt(x + 1), Y: fixed.FromInt(y + 1)},
	}
}
wall := collide.Shape{ID: 1, Footprint: tile(4, 1), Vertical: collide.Interval{Bottom: 0, Top: 32}}
door := collide.Shape{ID: 1, Footprint: tile(4, 0), Vertical: collide.Interval{Bottom: 0, Top: 32}}
world, err := collide.New(9, 7, []collide.Shape{wall}, []collide.Shape{door})
if err != nil {
	return err
}
tracker := collide.NewTracker(world)

// Each tick: move, then ask what changed.
result, err := world.Move(scout, dx, dy)
if err != nil {
	return err
}
scout = result.Body
events = tracker.Update(events[:0], []collide.Shape{scout})
```

- A body is blocked only by solids whose vertical extent overlaps its own. Give a bridge a deck that starts above your characters' heads and they walk beneath it.
- A flat game, such as a top-down dungeon, picks one range for walls and one for bodies, for example 0 to 32 and 0 to 16. The [top-down guide](topdown.md#choose-the-vertical-ranges-once) explains the convention and the hole that a body above a wall falls through.
- `Move` stops the body flush against what blocks it and reports the contact for each axis. A step that lands exactly flush is not blocked.
- Keep per-tick speed in your game. Convert to drawing positions with `Num.Float64` at the end of the tick; never feed floats back into the simulation.
- Reuse the `events` and result buffers between ticks. After they have grown, a tick allocates nothing.
- Build a new `World` and `Tracker` when a scene restarts or its walls change.
- To save a game, store `tracker.AppendOverlaps(nil)` with the rest of its state. After loading, build the new tracker and call `Restore` with those pairs, so bodies that were already inside a trigger report no entry again.

## A few moving boxes without a world

A `World` is built from solids that stay where they are, so it does not suit boxes that move every tick, such as the pipes of a side-scroller. For a handful of them, test each pair directly. `fixed.Rect.Overlaps` says whether two rectangles share any point, and `collide.Separation(a, b)` takes two shapes and returns the unit normal and the depth to pull them apart, for a push-out. Both are pure functions that keep no state.

```go
if bird.Overlaps(pipe) {
	return endRun()
}
normal, depth, ok := collide.Separation(birdShape, pipeShape)
```

## Block other bodies

A `World` never changes, so moving bodies live in a separate `collide.Bodies` set. Give each body a nonzero ID, `Set` it once, and move it with `World.MoveAmong`, which stops it flush against walls and against the other bodies. It does not store the result, so call `Set` with the moved body afterward.

```go
bodies, err := collide.NewBodies(9, 7)
if err != nil {
	return err
}
// Move in a fixed order, such as ascending ID, so every run gives the same result.
for i := range units {
	result, err := world.MoveAmong(bodies, units[i], dx[i], dy[i])
	if err != nil {
		return err
	}
	units[i] = result.Body
	if err := bodies.Set(units[i]); err != nil {
		return err
	}
	if result.X.Body != 0 {
		// Another body stopped this unit along X.
	}
}
```

- The mover ignores its own entry. A body that starts overlapping another body returns `ErrEmbedded`, so place bodies apart.
- Bodies that move earlier in the order win contested space. That is a deliberate bias, not a fairness rule; if your game needs another one, it is game code.
- `bodies.Overlaps` finds the bodies near a point, in ascending ID order, for targeting and area checks. `Remove` takes a body out.
- Aim with `Vec2.WithLength`, which scales a vector to a length with integer arithmetic and rounds each component to the nearest unit: a bolt can fly toward a target on a line that is not one of the compass directions, and still replay exactly.

Goje does not decide what happens when units jam. The [skirmish](../specs/skirmish-m13.md) shows one policy in game code: wait, ask for a new route around the other units, and give up after three tries.

## Round shapes, layers, and queries

A shape has a `Kind`. A `Box` fills its footprint, a `Circle` is the disc inside a square footprint, and a `Capsule` is a long rectangle with a half disc on each end, always lined up with an axis. The footprint is still the bounding rectangle, so a round shape must lie inside the board by its footprint. A shape with a footprint that does not suit its kind, such as a circle that is not square, is refused with `ErrInvalid`. The [M34 specification](../specs/queries-m34.md) has the exact geometry.

`Layer` and `Mask` say what a shape interacts with. Two shapes interact when each one's layer shares a bit with the other's mask. A zero layer is layer 1 and a zero mask is every layer, so shapes that set neither behave as before. A game gives each team a layer and masks out its own team in a bolt, so the bolt flies through its friends and stops at walls and enemies. Layers apply to moves, triggers, and every query below.

```go
const team1, team2 = 2, 4
bolt := collide.Shape{
	ID: 50, Footprint: footprint, Vertical: collide.Interval{Bottom: 8, Top: 12},
	Kind: collide.Circle, Layer: team1, Mask: ^uint32(team1),
}

// Where does the bolt stop on its way? A straight line, not X and then Y.
hit, ok, err := world.Sweep(bodies, bolt, delta)
if ok && hit.Source == collide.Body {
	damage(hit.ID)
}

// What does the first ray from the hero meet, ignoring triggers?
hit, ok, err = world.Raycast(bodies, collide.Ray{
	Origin: hero, Delta: aim, Vertical: collide.Interval{Bottom: 0, Top: 20},
})

// Which enemies does the swing's box touch?
hits, err = world.Query(hits[:0], bodies, collide.Shape{
	Footprint: box, Vertical: heroVertical, Mask: enemyLayer,
})
```

- `Query` finds every solid, then every body, then every trigger that a shape overlaps, in ascending ID order within each group. `Point` is `Query` for one 1/256 tile cell.
- `Raycast` and `Sweep` return the first solid or body that a straight move enters. `Hit.Fraction` is how far along the move the hit is, in units of 1/65536 of the move, rounded toward the start, so the point it names is never inside the shape. `Fraction.Of(delta)` gives that point as a distance. `Hit.Normal` is the unit vector of the surface that was entered, and a zero normal with fraction 0 means the cast started inside the shape.
- A rounded shape costs more than a box in a cast. A disc or capsule entry needs a square root in 128 bits, and in the [round scene of the benchmark](collision-performance.md#round-pillars-and-capsule-bodies) a cast against round pillars took about twice as long as against boxes natively, 62 ns against 32 ns, and 1.5 times as long in WebAssembly. A whole tick of movement, events, and casts took 1.6 times as long natively. Neither is near a frame's budget at 2,048 bodies.
- `Hit.Normal` of a cast against a curve is a unit vector of 1/256 resolution. In a test of 1,900 sweeps of circles against circles and capsules, it differed from the floating-point normal at the exact moment of contact by at most 0.0027 radian, 0.15 degree. A body placed with `Fraction.Of` stands within 1.4 units of the curve and, because `Of` truncates each axis, can overlap it by under one unit, so a game that tests overlap strictly should back off by a unit.
- A cast that only grazes a face or ends exactly on it does not hit. Casts are at most 256 tiles long on each axis.
- `Sweep` follows the line and reports a hit but does not move anything. `Move` still slides, one axis at a time. A body slides along a curve one axis at a time too, so it can catch on a surface at 45 degrees. Use the normal from a cast if you need a smooth slide.
- All of them allocate nothing once your result slices have grown.

## Build a world from a level

A version 2 [level](../specs/level-v2.md) can hold solid and trigger zones that you draw in the [Level Builder](levels.md#draw-zones). `collide.LevelShapes(board, wall)` returns one solid for each `#` cell, at the height you choose, and one solid or trigger for each zone. Add shapes of your own, then call `collide.New`, or call `collide.FromLevel(board, wall)` if the level is all you need.

```go
solids, triggers, err := collide.LevelShapes(board, collide.Interval{Bottom: 0, Top: 32})
if err != nil {
	return err
}
world, err := collide.New(width, height, solids, triggers)
```

A zone keeps its own ID, so read `board.Zones()` to find out which ID is the deck and which is the door, by `Kind`. Do not rely on the numbers: they change when an author adds or deletes zones. A wall cell has the ID `collide.WallID(width, x, y)`.

### Keep IDs apart

An ID must be unique within its list: `collide.New` refuses two solids with one ID, or two triggers with one ID, with an error such as `duplicate trigger ID 2`. `LevelShapes` assigns them like this:

- A wall cell is a solid with the ID `collide.WallID(width, x, y)`, which is `collide.WallIDBase + y*width + x`. `WallIDBase` is `1<<32`, above every zone ID, so a wall never clashes with a zone.
- A zone keeps the ID it has in the level, an integer from 1 to 4,294,967,295. A zone with the role `trigger` is a trigger, and a zone with the role `solid` is a solid, so the level's zones share the ID space of the shapes your game adds.

A game that adds triggers for pickups, or solids of its own, must give them IDs that no zone of the level uses, for example numbers below 100 while the level's zones start at 101. Pick the split once and write it in a comment next to the constants, because a clash appears only when the level and the code meet.

### Open a door

A `World` is immutable, so opening a door replaces it. Draw the door as a solid zone in the Level Builder. At load, build two worlds: one with every solid, and one without the door's. Play with the first, and when the last key is taken, build a new `Tracker` for the second and carry the overlaps across, so that a body already standing in a trigger reports no entry again:

```go
var doorID uint64
for z := range board.Zones() {
	if z.Kind == "door" {
		doorID = uint64(z.ID)
	}
}
closed, err := collide.New(width, height, solids, triggers)
if err != nil {
	return err
}
open, err := collide.New(width, height,
	slices.DeleteFunc(slices.Clone(solids), func(s collide.Shape) bool { return s.ID == doorID }), triggers)
if err != nil {
	return err
}

// When the last key is taken:
overlaps := tracker.AppendOverlaps(nil)
world, tracker = open, collide.NewTracker(open)
if err := tracker.Restore(overlaps); err != nil {
	return err
}
```

Draw the door only while `world` is `closed`. Both worlds share the triggers, so `Restore` accepts every pair. Keep both worlds in the scene, built once, and not in the `StateHash`: the hash needs only whether the door is open.

A `World` cannot change during a tick. The [measurements](collision-performance.md) show the cost of 2,048 moving bodies and of a 128 against 128 fight on both targets.
