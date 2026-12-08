# Drive animation from clip data

A sprite clip can carry more than pictures. A frame can name events, such as a footstep, and hold hitboxes, such as the part of a swing that hurts. The [version 2 sprite sheet](../specs/sprite-sheet-v2.md) stores them, and the art then decides what the rules would otherwise hard-code.

## Events

```go
s.player.Step(clip)
for _, name := range s.player.Events() { // Each event arrives once, as its frame starts.
	if name == "step" {
		// Raise dust where the foot lands.
	}
}
```

## Hitboxes

Author events and hitboxes in the [Sprite Clip Editor](playground.md#author-sprite-clips-in-the-browser), which writes a version 2 file only when a frame has one. Open the downloaded pair with `sprite.Decode`, or check it with `go run ./cmd/spritecheck`. `make smoke-hero-clip-roundtrip` strips Hero's `step` event and `hit` hitbox, re-authors both in the editor, checks that the export is byte-identical to the shipped `hero.json`, and plays a scratch Hero built with it on desktop and web.

A hitbox is a rectangle in sheet pixels relative to the frame's pivot. Hero's swing clip puts a `hit` hitbox on the frame where the blade is out. The rules read the active ticks and the reach from it when the game loads:

```go
from, to, ok := swing.Window("hit") // Ticks of one pass in which a frame has the hitbox.
box, _ := swing.Frame(1).Hitbox("hit")
```

To draw a hitbox while editing, place it for the frame's anchor with `box.Place(x, y, scale, flipped)`. A simulation must not read floats from a clip at run time. Convert the box to its fixed-point numbers once, at load, as `arena.SwingFromClip` does, so that every machine gets the same rules.

## State machine

`sprite.Machine` holds a clip for each state and the rules that change state. Rules run in order each tick and the first whose condition holds decides, so order them by priority:

```go
m := sprite.NewMachine()
idle, move := m.Add(idleClip), m.Add(moveClip)
swing := m.Add(swingClip)
m.Rule(sprite.Rule{From: sprite.Any, To: swing, When: attacking})
m.Rule(sprite.Rule{From: swing, To: idle, AfterClip: true}) // Let the swing play through.
m.Rule(sprite.Rule{From: sprite.Any, To: move, When: walking})
m.Rule(sprite.Rule{From: sprite.Any, To: idle})
// Once per simulation update:
m.Step()
frame, _ := m.Frame()
```

Set a rule's `Blend` to keep the frame it leaves on screen for that many ticks. `m.Fade()` returns it with a weight that falls from 1 to 0, and you draw it under the current frame with that fraction of the alpha. `m.Overlay(clip)` plays a clip once over the base, such as a hit flash, and `m.OverlayFrame()` returns its frame until it ends.

Step a machine in `Update`, never in `Draw`, and give each actor its own.

A character with several actions that faces four ways can have its clips found by name, `walk_down` and `walk_left`, and played by `sprite/anim`, as the [tile map guide](tilemaps.md#play-clips-by-action-and-facing) shows.
