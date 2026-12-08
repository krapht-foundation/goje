# Build the clock, bag and controls of a life sim

A farm, a village, or a shop game has the same few parts: a clock that turns a tick into a time of day, light that follows it, a bag of items with a hotbar, short messages for what just happened, and buttons on the screen for a phone. This guide builds each from a small package, puts them in one scene that is hashed and saved, and tests it with synthetic input. The packages are all Preview in the [stability guide](stability.md), and they were first written for Little Farm, a farm game made outside Goje. The contracts are the [day clock](../specs/daycycle-v1.md), [item bag](../specs/inventory-v1.md), [slot grid](../specs/slots-v1.md), [toast](../specs/toast-v1.md), [touch pad](../specs/touchpad-v1.md), and [lit canvas](../specs/gfx-v1.md) specifications.

| You need | Use |
| --- | --- |
| A day of game minutes counted from ticks, with a label | `engine/daycycle` `Clock` |
| A color that follows the day: tint, wash, sky | `engine/daycycle` `Curve` |
| Every image of a frame darkened or warmed by the light | `engine/gfx` `Painter` |
| Item slots, stacks, and a hotbar | `engine/inventory` `Bag` |
| The hotbar and backpack on screen, with drag and drop | `ui/slots` `Grid` |
| "Picked up a turnip" that fades | `ui/toast` `Queue` |
| Buttons for several fingers | `ui/touchpad` `Pad` |
| A test that two frames are the same picture | `engine/enginetest` `Counter` |

## Run a day

```go
clock, err := daycycle.NewClock(24, 6*60, 26*60) // 24 ticks a minute, from 6 AM to 2 AM.

func (f *Farm) Update(in engine.Input) {
	if f.Clock.Advance(1) { // True when the day has reached its end.
		f.Clock.NewDay() // The game decides what a night does first: save, grow crops, pay.
	}
}
```

All the fields of a `Clock` are plain `int32`s. `End` may be after midnight: 26 hours is two in the morning, and `Hour` and `OfDay` still say 2 and 120. The clock stops at `End` until you call `NewDay`, so a game can show a summary first. At 24 ticks a minute and 60 ticks a second a day from 6 to 2 lasts 8 real minutes. `Label()` is `6:00 AM`, and `AppendLabel(buf[:0])` makes the same text without allocating, for a frame that draws it every tick. A step of 0 or less does nothing, and a huge one stops at `End`, so a fast-forward key may pass any number.

## Light the day

A `Curve` is a handful of keyed colors. Give it the minute of the day and it returns the color, mixed in integers, so it is the same everywhere. It wraps through midnight, so a night color at the first and last keys holds across it.

```go
night := color.NRGBA{R: 88, G: 96, B: 160, A: 255}
light, err := daycycle.NewCurve(
	daycycle.Key{Minute: 0, Color: night},
	daycycle.Key{Minute: 5 * 60, Color: night},
	daycycle.Key{Minute: 7*60 + 30, Color: color.NRGBA{R: 255, G: 236, B: 210, A: 255}},
	daycycle.Key{Minute: 9 * 60, Color: color.NRGBA{R: 255, G: 255, B: 255, A: 255}},
	daycycle.Key{Minute: 18*60 + 30, Color: color.NRGBA{R: 255, G: 208, B: 160, A: 255}},
	daycycle.Key{Minute: 21 * 60, Color: night},
)
```

`light.At(clock.OfDay())` is `{255 255 255 255}` at 9 AM, `{255 240 225 255}` at noon, and `{88 96 160 255}` at midnight. Write each `Key` with field names: an unkeyed literal in another package is a `go vet` complaint. Keys must ascend strictly inside one day, and `NewCurve` returns `daycycle.ErrCurve` when they do not. A curve is one color, so a game that also wants a wash over the night and a sky has one curve for each.

A `gfx.Painter` wraps the frame's canvas and multiplies the tint of every image by one color. Text is made of images too, so the tint reaches it, and `Lit` draws a part of the frame without the tint:

```go
func (f *Farm) Draw(c engine.Canvas) {
	f.paint.Begin(c) // Resets the tint to opaque white and the call count to 0.
	f.paint.Tint = f.light.At(f.Clock.OfDay())
	f.paint.Image(ground, 0, 0, 16, 16) // The world is lit.
	f.paint.Lit(func() { f.drawHUD() })  // The interface is not.
}
```

`Rect` and `Line` are not tinted, because a wash over the night, such as `Rect(0, 0, w, h, color.NRGBA{R: 20, G: 20, B: 80, A: 54})`, is drawn in the color it means. A tint can only darken or shift an image, as it multiplies, and cannot lighten it. `Painter.Calls` counts the draw calls of the frame, which is what a frame-rate overlay wants.

## Carry things

```go
const (
	Hoe inventory.Item = iota + 1 // The game numbers its items from 1. None is 0.
	Turnip
)

bag, err := inventory.New(12, 4) // 12 slots, the first 4 are the hotbar.
left := bag.Add(Turnip, 8, 20, bag.Hotbar) // Item, count, stack limit, first slot to use.
```

Goje carries no item table. Names, icons, stack limits, and what using an item does belong to your game, which passes the stack limit of an item to `Add`. `Add` returns what did not fit, so `left > 0` is "the backpack is full". It fills a partly full stack before it opens an empty slot, and it never touches a slot before `from`: pass `bag.Hotbar` for a pickup into the backpack and 0 to fill any slot. `Take(item, n)` is all or nothing and drains the last slots first, so the hotbar empties last. `Cycle(1)` and `Select(i)` move the selection, and `Current()` is what the player holds. Bad input does not panic: an item `None`, a negative count, a stack limit of 0 or over 65,535, and an index outside the bag are refused or clamped as the [specification](../specs/inventory-v1.md) says.

## Show the bag

```go
grid := &slots.Grid{
	Origin: image.Pt(10, 20), Cols: 9, Count: len(bag.Slots), Cell: image.Pt(20, 20), Spacing: 2,
	HotbarRows: 1, Gap: 6, // One row of hotbar, then a gap, then the backpack.
	NumberLabels: 9, Drag: true, Style: panelStyle, // A ui.Style, like ui.Button's.
	Icon: func(c engine.Canvas, i int, r image.Rectangle) { drawIcon(c, bag.Slots[i].Item, r) }, // An atlas rectangle.
	Stack: func(i int) int { return int(bag.Slots[i].Count) },
}

grid.Selected = bag.Selected
res := grid.Update(in)             // Once per tick, while the bag screen is open.
if res.Select >= 0 && res.Select < bag.Hotbar { bag.Select(res.Select) }
if res.Moved {                     // A drag from one slot to another: the game decides what that means.
	bag.Slots[res.From], bag.Slots[res.To] = bag.Slots[res.To], bag.Slots[res.From]
}
grid.Navigate(in)                  // Arrow keys, D-pad, and stick; leave it out where the arrows walk.
grid.Draw(c, face)                 // Once per frame.
```

`ui/slots` is the grid that Little Farm drew by hand. It holds no items: it asks the game for an icon and a stack count per slot, reports a press as `Select` and a drop as `Move(From, To)`, and leaves the bag to the game, because whether a drop swaps, merges, splits, or is refused is a rule of the game. Like the toast queue and the pad it is presentation, so keep it out of the hash and the save. The compiled `Example` in the package does the above with a bag.

- Icons are atlas rectangles, so the grid calls `Icon` with the slot's rectangle and the game draws the icon into it, with `Image` and `ImageTinted`. It draws the border, the fill, the number label at the upper left, and the count at the bottom right, one digit at a time, so drawing builds no string. A count above 99 shows `99+`, and the count of a slot with one item is not drawn.
- A press, or a tap of the first finger, on a slot selects it. `At(x, y)` is the slot under a point, or -1, for a game that wants to tell a tap on the bag from a tap on the world, and `Rect(i)` is where slot `i` is.
- A drag starts after the pointer has moved 4 pixels with the button held. The dragged icon follows the pointer, and a release over another slot reports the move. A release anywhere else cancels it. A game that does not want drag leaves `Drag` off, and the grid only selects.
- A list longer than the screen scrolls: set `Count` to the whole list and `Rows` to the rows that show, and `Offset` is the first visible row. Slot numbers stay the positions in the whole list, so `Icon`, `Stack`, and a reported `Move` need no mapping. `ScrollWheel(in)` scrolls a row per wheel notch while the pointer is over the grid, `Scroll(rows)` scrolls by hand, and `Step` scrolls to keep the selection visible. A game that sets `Selected` calls `Reveal`. A grid that scrolls draws a 2-pixel bar in the `Border` color in the column right of its `Bounds`, with a length and place that show the window over the rows, and no bar when every row shows; leave that column free. The wheel scrolls over the grid, and the bar is not a drag target.
- To drag between grids, such as a backpack and worn slots, put them in a `slots.Group{Grids: []*slots.Grid{backpack, worn}}` and call `group.Update(in)` and `group.Draw(canvas, face)` instead of the grids'. The result is a `Ref` of grid and slot for `Select`, `From`, and `To`, so `res.From.Grid == 0 && res.To.Grid == 1` is a move from the backpack to the worn slots, and the game decides whether the item fits there. The dragged icon is drawn once, above both grids.
- `Step(dx, dy)` and `Navigate(in)` move the selection with the arrow keys, the D-pad, and the left stick, one slot for each press, stopping at the edges. Bad numbers do not panic: a grid with no slots, a count or a selection below 0 or past the end, a `Cols` of 0, and a point that is NaN or infinite select and hit nothing, as the [specification](../specs/slots-v1.md) lists.

## Tell the player

```go
toasts := toast.New(90) // Each message shows for 90 ticks and fades over the last quarter.

toasts.Add("The backpack is full") // A repeat of the newest message restarts its timer.
toasts.Step()                      // Once per tick, in Update.

for i := range toasts.Len() { // In Draw, oldest first.
	text, alpha := toasts.At(i)
	face.Draw(c, text, 4, float32(20+10*i), 1, color.NRGBA{R: 255, G: 255, B: 255, A: alpha})
}
```

The queue shows at most 4 messages and drops the oldest, counts ticks and not seconds, and allocates nothing. It is presentation: keep it out of your hash and your save.

## Control by touch

```go
pad := &touchpad.Pad{Buttons: []touchpad.Button{
	padLeft:  {Rect: image.Rect(4, 150, 28, 174), Label: "<"},
	padRight: {Rect: image.Rect(32, 150, 56, 174), Label: ">"},
	padPick:  {Rect: image.Rect(290, 150, 314, 174), Label: "GET"},
}}

pad.Update(in) // Once per tick, before reading it.
if pad.Pressed(padPick) { /* act once */ }
if pad.Held(padRight)   { /* walk while held */ }
pad.Draw(c, face, touchpad.DefaultStyle()) // Draws nothing until a finger has touched the screen.
```

`engine.Input` lists up to five fingers, and the first finger to land alone also drives the pointer. The pad reads them all, so a player can hold two directions and an action button together. A button is **held** while at least one finger is inside it. It is **pressed** on the tick it goes from not held to held, and **released** on the tick it goes back. A finger that slides from one button to the next releases the first and presses the second, which is what a D-pad wants. A second finger on a held button presses nothing, and the button stays held until the last finger leaves it. A finger that lifts outside every button releases the button it left.

A tap shorter than one tick can arrive only as a primary press and release, with no finger in `Touches`. The pad turns it into a button that is pressed and released in the same tick and never held, so react to `Pressed` for a button that acts once. `Active` becomes true at the first finger, and you can set it yourself to show the pad without a touch screen, such as on a key. Until then a primary press is ignored, because a mouse click reports the same fields. `Contains(x, y)` tells a tap on a button from a tap on the world behind it. Call `Update` once every tick, even when another scene is on top, or a button can look held when you return. A virtual stick is not included: read `Input.Touches` yourself for one.

## Hash it, save it, replay it

The clock and the bag are the state, so they go in the scene's hash and its saved game. The pad, the toasts, and the tint are presentation, and the `Input` that a [recording](replays.md) stores already holds every finger.

```go
func (f *Farm) StateHash() uint64 { return f.Clock.Hash() ^ f.Bag.Hash()*0x9e3779b97f4a7c15 }

func (f *Farm) Snapshot() ([]byte, error) {
	data, err := f.Clock.AppendBinary(nil) // 24 bytes: six little-endian int32 fields.
	if err != nil {
		return nil, err
	}
	return f.Bag.AppendBinary(data) // 6 + 4 bytes per slot.
}
```

`UnmarshalBinary` on each type reads its encoding back and returns an error, changing nothing, for bytes that no valid clock or bag could produce: a rate of 0, a minute outside the day, a stack with an item and no count. A restore that decodes into new values first and swaps them in leaves the scene untouched when the file is damaged. The encodings are fixed by the specifications, so a save written today reads later.

## Test it

A `enginetest.Counter` is a canvas that draws nothing and hashes every call, so "did the light change the frame" is two lines, and a benchmark of your `Draw` measures your code and not a GPU:

```go
var morning, noon enginetest.Counter
farm.Draw(&morning)
for range 24 * 60 * 3 { // Three game hours.
	farm.Update(engine.Input{})
}
farm.Draw(&noon)
if morning.Calls != noon.Calls || morning.Hash() == noon.Hash() { /* the tint did not change the frame */ }
```

`Counter` is test support, not for a shipped game. A pad is tested with synthetic input: put a finger in `Input.Touches[0]`, and add `PrimaryPress` and `PrimaryRelease` for a tap that the touches do not show.

```go
var in engine.Input
in.Touches[0] = engine.Touch{ID: 1, X: 40, Y: 160, Active: true} // On the right button.
farm.Update(in)  // Pressed: the hotbar moves to slot 1.
farm.Update(in)  // Held, not pressed again.
in.Touches[0].X = 16 // Slide onto the left button: it is pressed, the right one is released.
farm.Update(in)
```

The [Example of `inventory`](../engine/inventory/example_test.go) adds, takes, cycles, and saves a bag, and the [Example of `daycycle`](../engine/daycycle/example_test.go) runs a clock and reads the light curve at its minutes.

## Costs and limits

Measured on an Apple M4 Pro, natively and as WebAssembly under Node, with no allocation in any of them:

| Call | Native | WebAssembly |
| --- | --- | --- |
| `Clock.Advance` | 4.9 ns | 5.1 ns |
| `Curve.At` with 10 keys | 6.0 ns | 15.8 ns |
| `Clock.Hash` | 9.2 ns | 32 ns |
| `Bag.Add` and `Take` of 25 items in 36 slots | 31 ns | 106 ns |
| `Pad.Update` with 5 fingers and 9 buttons | 39 ns | 78 ns |
| `Pad.Draw` of 3 buttons | 413 ns | 998 ns |
| `Painter.ImageTinted` with a tint | 6.2 ns | 24 ns |

- A bag has at most 1,024 slots and a stack at most 65,535. A pad reads 32 buttons.
- A clock counts whole minutes, so a game that wants the sun to move more smoothly than once a minute draws between keys with the tick: the minute and `Clock.Tick` over `PerMinute` are a fraction of a minute.
- A slot grid draws at most `Count` slots, so a bag of 1,024 slots draws 1,024. It owns no items, no stack split, and no tooltip: those are the game's.
