# Goje touch pad, version 1

This document is the contract of the `ui/touchpad` package: on-screen buttons that several fingers can press. The [life-sim guide](../docs/lifesim.md) shows how to use it. The package is Preview in [the stability tiers](../docs/stability.md). The input it reads is described in [the runtime specification](runtime-m1.md) and in the comment of `engine.Input`.

## Scope and ownership

Goje owns the reading of fingers into button states and the drawing of the buttons. The game owns the layout, the labels, which buttons exist, what they do, and whether the pad is shown. The pad adds no input to the simulation: it is a function of the `engine.Input` of each tick, which a recording stores, so a replay reproduces what it reported.

## Reading a tick

- A `Pad` has `Buttons`, each a rectangle and a label, and `Active`. Only the first 32 buttons are read. A point is inside a button when `Min ≤ point < Max` on both axes, compared as `float64`, so a point left of or above a button by any amount is outside, and a NaN is outside everything.
- `Update(in)` makes `Active` true when any entry of `in.Touches` is active. A button is **held** when at least one active finger is inside it, however many.
- A button is **pressed** when it is held and was not held after the previous `Update`. A finger that slides onto it, from another button or from outside, presses it, and a second finger on a held button does not.
- A button is **released** when it is not held and was held after the previous `Update`: its last finger lifted, slid off, or vanished, as when the window loses focus.
- **A tap shorter than a tick.** `engine.Input` may carry a primary press for a finger that has no entry in `Touches` when the tick samples. When the pad is `Active`, such a press inside a button that is not held presses it. When the same tick also carries a primary release, the button is also released. So a tap is pressed and released in one tick and never held. A primary press while the pad is not `Active` is ignored, because a mouse click reports the same fields.
- `Held`, `Pressed`, and `Released` return false for an index that names no button, and `Contains` reports whether a point is inside any of the first 32 buttons.

## Drawing

`Draw(canvas, face, style)` draws nothing while the pad is not `Active`. Otherwise it draws each button as a `ui.Button` with the style, the `Down` color while the button is held, and the label centered. `DefaultStyle` is translucent white with white labels. The pad draws only rectangles and text and allocates nothing.

## Not in this version

A virtual joystick, a button that repeats, a button that needs a long press, a layout that adapts to the screen, and haptics. A game that wants a stick reads `Touches` itself.
