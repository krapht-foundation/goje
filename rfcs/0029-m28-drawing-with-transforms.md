# RFC 0029: M28 — Drawing with transforms

**Status:** Implemented. See [Results](#results).

## Problem and goal

The canvas could draw an axis-aligned image or rectangle and nothing else. A sprite could not turn, flip, or scale about its pivot, a group of shapes could not move as one, and later drawing always painted over earlier drawing. A scene also could not tell how far the clock was between two ticks, so a display that refreshes faster than 60 Hz showed the same state for several frames and then jumped.

M28 adds transforms, groups, layers, and render interpolation to `engine.Canvas`, in both hosts, and uses them in Hero.

## Decisions

| Decision | Direction | Consequence |
| --- | --- | --- |
| Where a transform is applied | On the CPU, when a quad is recorded. `driver.Frame` already writes four corners for every rectangle, line, and image, so it maps those corners through the current transform. | Neither renderer, shader, nor vertex layout changes. The desktop and browser hosts upload the same byte stream, so both draw a turned sprite identically by construction, and a frame with no transform pays one branch. |
| Shape of the API | `Push(gmath.Affine)` starts a group and `Pop()` ends it. There are no separate rotate, flip, or scale methods. | One method covers rotation, flip (a negative scale), scale, and a pivot (a translation to the pivot and the turn, then drawing with the pivot at the origin). It moves rectangles, lines, and images alike, and a line's width follows the transform. |
| Composition | A `Push` inside a `Push` composes, and the inner matrix applies first. | A child is described in its own space, as in any scene graph. |
| Limits | Sixty-four open groups. A matrix with a NaN or an infinity, or a deeper `Push`, is ignored, and its `Pop` is ignored too. A `Pop` with no `Push` is ignored. Every frame starts with no group. | A scene cannot corrupt the frame or crash a host. The cost is a silent no-op, which the documentation states. |
| Layers | `Layer(n)` for `n` from 0 to 31, limited to that range. Higher layers paint over lower ones, and calls on one layer paint in call order. | A scene can draw a shadow or an overlay when it has the data, without sorting its own calls. Layer 0 records straight into the frame, and layers 1 to 31 into their own buffers that are appended in order when the scene returns, so an unused layer costs nothing. |
| Render interpolation | `Alpha() float64` on the canvas, in [0, 1]. The loop reports the part of the elapsed time that did not fill a tick. A scene keeps its previous positions and draws at `Lerp(previous, latest, Alpha())`. Canvases with no clock report 1, which is the latest state. | Both hosts share `driver.Session`, so one change serves both. A scene that ignores `Alpha` draws as before. The cost is a draw that lags the simulation by one tick, which is the usual price of drawing between two states and is stated in the documentation. |
| Adding methods to the interface | The four methods are added to `Canvas` itself. `engine.CanvasDefaults` supplies no-ops and `Alpha` of 1 for a test canvas to embed. | An optional interface would make every scene check for it, and there are two implementers outside tests. |

## What is implemented

- `Push`, `Pop`, `Layer`, and `Alpha` on `engine.Canvas` and `driver.Frame`, and `engine.CanvasDefaults`.
- `loop.Loop.Alpha`, and `driver.Session` setting it on the frame before each draw and finishing the layers after.
- Hero draws its hero, enemies, camera, and swing between the previous and the latest tick, and mirrors the hero's sprite to face the way it last moved.

## Results

- Unit tests give the exact corners of a rotated rectangle, the inner-first composition of nested groups and the restore by `Pop`, a stroke whose width follows a scale, and a flip that mirrors the corners and keeps the texels. They also cover an ignored push and its pop, the depth limit, the order of layers and their clamping, and the range of `Alpha`.
- A test steps a session at 30, 60, 75, 120, 144, and 240 Hz. A scene that draws its tick number interpolated by `Alpha` draws exactly the clock's time, minus one tick, on every frame, whether or not the frame ran an update. At 144 Hz, without interpolation, most frames repeat a state.
- The native and web Hero smokes read pixels and check the mirror. A hero that last moved right shows each pupil to the right of its eye white, and one that moved left shows it to the left. With the condition inverted, the native smoke fails on it.
- Hero's draw hash covers `Push` and `Pop` now, so it changed on purpose. With those two calls ignored, the old hash still holds, so the interpolation leaves the frames at `Alpha` 1 as they were. A test shows that frames at alpha 0, 0.5, and 1 differ.
- On an Apple M4 Pro, recording 1,000 sprites costs 14 ns each plain and 47 ns each when every one has its own `Rotate`, `Translate`, `Push`, and `Pop`, with no allocation. About 20 ns of that is the sine and cosine of the angle.

## Out of scope and unchecked

- Pixel checks cover the mirror. A rotation and a scale are checked as vertex positions and not as pixels on a host, though they share the path the mirror takes.
- Display rates above 60 Hz were simulated with timestamps. No 120 or 144 Hz display was used.
- Hero's enemies are not mirrored, and its dash afterimage and the walls are not interpolated.
- A scene that draws between states must keep its own previous state. The engine does not snapshot it.
