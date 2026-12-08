# Goje lit canvas and counting canvas, version 1

This document is the contract of two small packages for drawing: `engine/gfx`, which lights a frame with a tint, and `engine/enginetest`, which counts and hashes the draw calls of a frame in a test. The [life-sim guide](../docs/lifesim.md) shows how to use them. Both are Preview in [the stability tiers](../docs/stability.md).

## The Painter

- A `gfx.Painter` is an `engine.Canvas` that forwards to the canvas given to `Begin`. `Begin` sets `Tint` to opaque white and `Calls` to 0.
- `Image` draws with `Tint`: through the canvas's `Image` when `Tint` is opaque white, and through its `ImageTinted` with `Tint` otherwise. `ImageTinted` draws with the product of its tint and `Tint`.
- The product of two colors is taken channel by channel, alpha included, as `(x·y + 127) / 255` in integer arithmetic, the nearest integer to `x·y/255`. Opaque white is the identity.
- `Rect`, `Line`, and `Clear` are not tinted. `Push`, `Pop`, `Layer`, and `Alpha` are the canvas's own. `Calls` counts `Clear`, `Rect`, `Line`, `Image`, and `ImageTinted`.
- `Lit(draw)` calls `draw` with `Tint` set to opaque white and puts the tint back after it returns.
- Text drawn with a `font.Face` is a series of `ImageTinted` calls, so the tint reaches it. A game draws what must not be lit, such as the interface, inside `Lit`.

## The Counter

- An `enginetest.Counter` is an `engine.Canvas` that draws nothing. `Calls` is the number of `Clear`, `Rect`, `Line`, `Image`, and `ImageTinted` calls since `Reset`.
- `Hash` is the 64-bit FNV-1a digest of every call since `Reset`, with a start value of 0: for each call a kind byte from 1 to 8, then the arguments as the bits of the `float32`, `float64`, `uint32`, or integer values, in the order of the call. Push, Pop, and Layer are in it, and so is each channel of a tint. A negative zero is hashed as a zero. Two equal frames have equal hashes, and an empty frame has the hash 0.
- A `Counter` reports `Alpha` 1 and is ready as a zero value.
- The package is for tests and benchmarks and is documented as such: a game draws on the canvas that its host gives it.
