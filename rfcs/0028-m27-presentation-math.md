# RFC 0028: M27 — Presentation math

**Status:** Implemented, except for render interpolation, which moves to M28. See [Results](#results).

## Problem and goal

[Phase 4 of the roadmap](../ROADMAP.md#phase-4-math-foundation-proposed) gave the simulation exact vectors, angles, and random numbers. Drawing has none of that. The camera and the isometric projection pass four loose `float64` values around, and each function that needs an angle or a vector writes its own: Hero keeps a private `vec` type, normalizes and rotates by hand in its swing effect, and clamps its camera with `math.Min` and `math.Max`. A ground position, an unzoomed projected position, and a logical viewport position are all a pair of `float64`, so a mix-up compiles and draws in the wrong place.

M27 gives presentation code one vocabulary. Its outcome is the `engine/gmath` package, typed conversions through the camera and the projection, and Hero's drawing moved onto them with no change to any frame.

## Decisions

| Decision | Direction | Consequence |
| --- | --- | --- |
| Where it lives | A new package, `engine/gmath`, that uses `float64` and the standard library's `math`. `engine` imports it for the typed conversions. | The simulation packages never import it, so the line that [docs/math.md](../docs/math.md) draws between simulation and presentation is also a package boundary. `float64` matches what `Camera`, `Isometric`, and `WorldItem` already use, and the canvas converts to `float32` once, at the edge. |
| Transforms | `Affine`, a 2D affine transform, the top two rows of a 3×3 matrix, with `Then`, `Apply`, `ApplyDir`, `Inverse`, and `Det`. Not a 4×4 matrix. | A camera, an isometric ground, and a sprite's placement are all affine, and so is a view turned by a quarter turn. A 4×4 matrix would be for a true 3D view, which nothing in Goje has. The roadmap listed one, and I left it out until a consumer exists. |
| Composition order | One method, `Then`, which applies the receiver first. | `Scale(2, 2).Then(Rotate(a)).Then(Translate(x, y))` reads in the order the steps happen, which a matrix multiplication written right to left does not. |
| Coordinate spaces | `Point[S]`, a pair tagged with an empty type, and the spaces `Ground`, `Projected`, and `Logical`. | A ground position cannot be passed where a viewport position is wanted. The tag costs nothing at run time. Conversions are `Isometric.ProjectPoint`, `UnprojectPoint`, `Camera.ToLogicalPoint`, and `ToProjectedPoint`. The untyped functions stay for the code that already uses them. |
| Beyond 2:1 | `Isometric` already takes any half-width and half-height, so 2:1, true isometric (√3:1), and a straight-down diamond (1:1) all work. A turned view composes a rotation before `Isometric.Affine`. | No new type. Tests cover all three ratios and a quarter-turned view, with round trips. |
| Interpolation and easing | `Lerp` (exact at both ends), `InverseLerp`, `Remap`, `Clamp`, `Wrap`, `Smoothstep`, `Smootherstep`, an `Easing` type with the ease-in curves `Quad`, `Cubic`, `Sine`, `Expo`, `Back`, `Elastic`, and `Bounce`, and `Out` and `InOut` built from them. | The names and semantics match the `fixed` package, so a value moves from the simulation to the screen with the same words. |
| Curves and smoothing | `QuadBezier`, `CubicBezier`, `Damp` (an exponential approach that does not depend on the frame rate), and `SmoothDamp` (a critically damped spring that eases in and out and does not overshoot). | These are the two ways a camera or a bar usually follows a target. |
| Color | `LerpColor`, blending in premultiplied alpha, and `ToHSV` and `FromHSV`. | A fade to a transparent color keeps its hue and has no dark fringe. The blend is on the sRGB values, as an editor's gradient is, and the documentation says so. |

## What is implemented

- `Vec2` and `Vec3` with the usual arithmetic, `Dot`, `Cross`, `Len`, `Normalize`, `Lerp`, and for `Vec2`, `Perp`, `Rotate`, `Angle`, and `FromAngle`.
- `Affine`, `Identity`, `Translate`, `Scale`, `Rotate`, and `Transform`, a position, a rotation, and a scale that becomes an `Affine`.
- `Point[S]` and the three spaces, `Isometric.Affine`, `Camera.Affine`, and the four typed conversions.
- The scalar, curve, easing, and color functions above.

## Results

- Every conversion round-trips in a test, at three projection ratios, three elevations, and a spread of points, and the typed and untyped functions give the same numbers. The view as one matrix, `projection.Affine().Then(camera.Affine())`, agrees with the methods, and its inverse picks the ground point under a logical point.
- `Affine.Inverse` is tested on translations, rotations, scales, a flip, and a general matrix, and refuses to invert a matrix that flattens the plane.
- Every easing curve starts at 0 and ends at 1. The curves that stay inside [0, 1] never fall, and `Back`, `Elastic`, and `Bounce` leave it where they should. `Damp` reaches the same value after one step or 144. `SmoothDamp` does not overshoot at 30, 60, or 144 Hz and follows nearly the same path at 30 and 120 Hz.
- Hero's drawing now uses `gmath` for its camera clamp, its projection, and its swing's normalize and rotate, and no longer has its own `vec` type. A test hashes every drawing call, with its exact arguments, over 21 frames of the scripted run. The hash is the same before and after the change, which shows that no frame moved by one bit. It is also the same on arm64, amd64, and WebAssembly.
- Hero's camera follow still uses its own per-tick step. `Lerp` computes `a(1−t)+bt`, which can differ from `a+(b−a)t` in the last bit, so changing it would change the frames for no benefit.
- Render interpolation is not done. A scene's `Draw` has no way to know how far the clock is between two ticks, so smoothing at a display rate above 60 Hz needs a change to the scene interface and to both hosts. It moves to [M28](../ROADMAP.md#phase-5-rendering-and-animation-proposed) with the canvas transforms.
- Unchecked: the playground and the outpost still draw with the untyped functions, and no pixel check of the web build of the new code ran beyond the Hero smoke.

## Out of scope

A 4×4 matrix and a 3D camera, a transform stack in the canvas (M28), render interpolation (M28), a color space other than sRGB, and moving the playground's drawing onto the typed conversions.
