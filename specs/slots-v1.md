# Goje slot grid, version 1

This document is the contract of the `ui/slots` package: a grid of item slots for a hotbar and a backpack. The [life-sim guide](../docs/lifesim.md#show-the-bag) shows how to use it, and the package is Preview in [the stability tiers](../docs/stability.md). It was lifted from the hotbar and backpack of Little Farm, a farm game made outside Goje.

## Scope and ownership

Goje owns the layout of the slots, hit testing, what a press, a drag, and the arrow keys do, and the look of a slot. The game owns the items: which item is in a slot, its icon, its stack count, and what a move means, whether a swap, a merge, or a refusal. A `Grid` never holds an item. It holds presentation state only, which is the selection it was given, a drag in progress, and the last pointer position, so a game keeps it out of its hash and its saved state, and a replay that records the `Input` reproduces what the grid reported.

## Layout

- A `Grid` has `Count` slots numbered from 0 row by row, `Cols` to a row, each `Cell` pixels, with `Spacing` pixels between neighbours. `Cols` below 1 is 1, a negative `Spacing` is 0, and a `Count` below 1 means no slots. A cell with no area has no slots: nothing is drawn and nothing is hit.
- The first `HotbarRows` rows are the hotbar. When `HotbarRows` is above 0, `Gap` pixels are added between the hotbar and the rows after it, so a hotbar of one row and a backpack below it are one grid. A negative `Gap` is 0. With `HotbarRows` or `Gap` at 0 the rows are evenly spaced.
- `Rect(i)` is the bounds of slot `i`, and the empty rectangle for an `i` outside 0 to `Count-1`. `At(x, y)` is the slot under a logical point, or -1. A point is inside a slot when `Min <= point < Max` on both axes, as for every `ui` widget, so the spacing, the gap, the empty cells of a last, partial row, a NaN, an infinity, and any point outside the grid give -1. `At` and `Rect` agree on every pixel.

## Scrolling

- `Rows` is the number of rows shown at once. At 0, or at the number of rows `Count` needs or more, every row is shown and nothing scrolls. A smaller value makes the grid a window of `Rows` rows over the list, and `Offset` is the first visible row. An `Offset` out of range acts as the nearest edge, and `Scroll`, `ScrollWheel`, and `Reveal` store a value in range.
- Slot numbers are the positions in the whole list, so `Icon`, `Stack`, `Result.Select`, `Result.From` and `To`, `Selected`, `Rect`, `At`, and `Step` use the same numbers at every offset. `Rect(i)` of a slot outside the window is the empty rectangle, `At` never returns one, and `At` agrees with `Rect` on every pixel at every offset, also with a `Gap` below the last row. `Draw` visits only the visible slots. `HotbarRows` counts the leading visible rows, so a scrolling grid is usually not a hotbar.
- `Bounds()` is the rectangle of the visible slots and what lies between them, and the empty rectangle for a grid without slots.
- `Scroll(rows)` moves the window by rows, stops at the first and the last row, and returns the new `Offset`. `Step` calls `Reveal`, which scrolls by the fewest rows that show `Selected`, so stepping with the keys or the pad follows the selection. A game that sets `Selected` itself calls `Reveal` after.
- `ScrollWheel(in)` reads `in.Wheel.Y` only while the pointer is inside the viewport and over `Bounds()`, so two grids scroll independently. `engine.WheelNotch` units, one notch, are one row, and positive values, which are scrolling away from the user, show earlier rows. A smooth device's fractions are kept from tick to tick, and the fraction is dropped when a notch makes no row move because the window is at its edge.
- `Draw` paints a scroll bar only when the grid scrolls: a rectangle 2 pixels wide in `Style.Border` whose left edge is `Bounds().Max.X+1`, so that it covers no slot. Its height is `Bounds().Dy()*Rows/rows`, at least 1, and its top is `Bounds().Min.Y` plus `(Bounds().Dy()-height)*offset/(rows-Rows)`, in integers. It is drawn after the slots and before the dragged icon, takes no input, and a grid that shows every row draws no bar.
- The hovered slot is found on every `Update`, not only when the pointer moves, because scrolling puts another slot under a pointer that rests.
- A drag keeps its source slot when scrolling moves the source out of the window. The dragged icon is drawn at the size of `Cell`, and a drop over a visible slot reports the move with whole-list numbers.

## Groups

A `Group` holds grids, `Grids`, that share one drag, such as a backpack and the worn slots, and its `Update` and `Draw` replace those of the grids. A grid keeps its own selection, scrolling, and `Navigate`; the grids must not overlap.

- `Group.Update(in)` returns a `GroupResult` with `Select`, `Moved`, `From`, and `To`, where each slot is a `Ref` of `Grid`, the position in `Grids`, and `Slot`, the number in that grid. No slot is the `Ref` of -1 and -1. A press selects in the grid that it hits, as `Grid.Update` does.
- A drag starts only in a grid with `Drag` on, and ends over a slot of any grid, including a grid without `Drag` and the dragged grid itself. `Moved` is true when the drop is on a slot other than the dragged one, and then `From` and `To` name them; the game decides what the move means. A drop outside every grid, over a gap, or on the dragged slot is no move, and so is a drag that lost its button.
- `Group.Dragging()` returns the dragged `Ref` and true while a drag runs. `Group.Draw` paints every grid and then the dragged icon once, above all of them, through the `Icon` of the grid it came from.
- A group allocates nothing in `Update` or `Draw`.

## Input

`Update(in)` returns a `Result` with `Select`, `Moved`, `From`, and `To`. It reads only the pointer fields of `engine.Input`: the first finger drives them as the mouse does, so a tap is a press and a release, and the other fingers are ignored. A press that lands on no slot changes nothing, and `Update` with no input returns `Select` -1 and `Moved` false.

- A primary press on a slot selects it at once: `Selected` becomes the slot and `Result.Select` reports it. A tap shorter than a tick, with a press and a release in one `Input`, selects and does nothing more.
- With `Drag` on, a press on a slot also records the slot and the press position. When the pointer, with the primary button held, is `DragDistance`, 4 pixels, or more from the press position, a drag starts, and `Dragging` returns the dragged slot and true. A movement below that is a click.
- A release during a drag over another slot is a move: `Moved` is true and `From` and `To` name the slots. The game applies it, because the grid does not know the items. A release over the dragged slot, over a gap, or outside the grid, and a drag whose button was lost without a release edge, such as at a focus change, end the drag with no move. A new press ends a drag that was somehow still running before it starts its own.
- The pointer's position decides the hovered slot, which draws like the selected one without its border.
- `Step(dx, dy)` moves `Selected` by columns and rows and returns it. It stops at the edges and does not wrap, and moving down from a column that a partial last row lacks lands on the last slot. A selection outside the grid first becomes 0. It returns -1 for a grid without slots.
- `Navigate(in)` is `Step` driven by the arrow keys that went down in `in.Pressed` and by the D-pad and left stick of every connected gamepad, with one step for a press. A stick leaning 64 of 127 or more counts as a direction, once per lean. The first call only records a direction that is already held, so the press that opened a screen does not move the selection. It returns the new selection, or -1 when nothing moved. It is separate from `Update`, so a game can keep the arrows for walking while the grid is only a hotbar.

## Drawing

`Draw(canvas, face)` paints every slot, then the dragged icon at the pointer.

- A slot is its border, then a fill. A selected slot uses `Style.Hot` and a `Style.Text` border, a hovered slot `Style.Hot`, and any other `Style.Fill` and `Style.Border`. `Style.BorderWidth` is the border and may be 0, and `Style.TextScale` is the scale of the numbers.
- `Icon(canvas, slot, rect)` draws the item of a slot into the whole slot. It is the game's, usually one atlas rectangle, and a nil `Icon` draws none. It is not called for the slot being dragged. During a drag it is called once more with the dragged slot and a rectangle of the same size centered on the pointer.
- `Stack(slot)` returns the stack count. A count of 1 or less draws nothing, and a count of 2 to 99 draws at the bottom right as digits. A larger count draws `99+`, so that a huge count never runs out of its slot, which must therefore be wide enough for three glyphs and the border. A nil `Stack` draws no counts.
- The first `NumberLabels` slots draw their one-based number at the upper left, in `Style.Border`.
- Numbers are drawn one digit at a time from constant strings, so drawing builds no string.
- `Update`, `Navigate`, and `Draw` allocate nothing, and `Draw` makes a constant number of calls for a given grid, so a benchmark of it measures the code and not the GPU.

## Limits

A grid is as large as the game makes it: `Draw` visits `Count` slots, so a game that shows 1,024 slots pays for 1,024. Dragging is for one primary pointer. A stack split, a tooltip, and a second selection are the game's. A hotbar and a backpack in different places are two grids, and a `Group` lets items move between them.

## Verification

- `go test ./ui/slots` compares `At` with `Rect` on every pixel of several layouts, including a two-row hotbar, no spacing, a partial last row, negative values, and a hotbar of every row. It tests an empty grid, a negative count, `Cols` of 0, a zero-sized cell, a negative, huge, NaN, and infinite index or point, a click, a tap, a press in a gap, five fingers with and without a primary press, every drag outcome, `Navigate` with keys, D-pad, and stick, the glyph count and position of each stack count, number labels, the difference between a plain, a selected, and a hovered slot, and zero allocations. The same tests pass as WebAssembly.
- The scrolling tests cover the window mapping and `At` against `Rect` on every pixel at several offsets with a gap, an offset below 0 and beyond the end, a window of every row, more rows than exist, and a grid without slots, the edges of `Scroll`, the wheel over and away from the grid, in notches and in fractions with the edge rule, `Step` and `Reveal`, a click and a drop with whole-list numbers, a drag whose source scrolled away, the hover after a scroll, the scroll bar at the top, the middle, and the end and its absence without scrolling, and that `Draw` visits only the window. The group tests cover a move each way and inside one grid, drops that are no move, a grid without `Drag` as source and as target, a scrolled source, the draw order of the dragged icon, and zero allocations.
- `Example` is a compiled use of a grid with a bag and a drag.

## References

[The life-sim guide](../docs/lifesim.md), [the text and HUD guide](../docs/text-and-ui.md), [the toast contract](toast-v1.md), and [the touch pad contract](touchpad-v1.md).
