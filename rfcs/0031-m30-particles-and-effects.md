# RFC 0031: M30 — Particles and effects

**Status:** Implemented. See [Results](#results).

## Problem and goal

Hero's hits had a sound and a heart that emptied, and nothing else. A scene had no particles, no screen shake, and no flash, and a game that wrote them itself would be tempted to take a random number from its simulation, or to read a particle's position in a rule, and so break its replays. M30 gives scenes those effects and a rule that keeps them out of the simulation.

## Decisions

| Decision | Direction | Consequence |
| --- | --- | --- |
| The rule | An effect only draws. It has its own `rng.Rand`, its own clock stepped by the scene, and no access to any rule. The simulation packages must not import `engine/effects` or `engine/gmath`. | The rule is the import graph, so it is checked by a test and not by review. The test in `engine/fixed` already banned the standard library's trigonometry and randomness from those packages, and now bans these two. A scene feeds an effect from the events a simulation reports and never reads one back. |
| Particles | A fixed-size pool of structs, `Emit(Burst, at)`, `Step(dt)`, `Draw(canvas, camera)`. Each particle is a square that changes size and color over its life. A full pool drops the rest of a burst. | Nothing allocates after the pool exists, and a frame's cost has an upper bound. A burst carries its own physics, so one pool holds sparks, smoke, and dust. Textured particles are not included, since a square covers the effects Hero needs. |
| Positions | Unzoomed projected pixels, converted by the camera when drawn. | A particle follows the camera and the isometric view with no conversion by the scene. A scene converts a ground position once, when it emits. |
| Interpolation | Particles keep their previous position and draw between the two by `Canvas.Alpha()`. | They stay smooth above 60 Hz, as M28 set out. |
| Shake | `Shake` holds a trauma from 0 to 1 that decays by itself, and `Offset(limit)` is a smooth wobble that grows with the square of the trauma. `Camera.Shift` applies it. | A small hit is a tremor and a big one a lurch. The offset depends only on the trauma and the time accumulated by `Step`, so drawing twice gives one picture. |
| Flash | `Flash` covers the viewport with a color that fades out linearly. A scene draws it last. | It needs no layer. A scene that wants a flash under its HUD draws it before the HUD. |

## What is implemented

- `engine/effects` with `Particles`, `Burst`, `Shake`, and `Flash`, and `Camera.Shift` in `engine`.
- Hero emits sparks and shakes the camera when a swing hits, a puff when an enemy falls, dust when the hero dashes, and a red flash and a stronger shake when the hero is hurt.
- `docs/effects.md`, with the rule, the budget, and the measurements.

## Results

- Tests start a burst into a pool of 30 and check the cap, the life-out, and reuse. A burst with no count, a negative count, no life, a NaN, or an infinite arc, and a NaN position, start nothing. Motion matches the formulas for constant velocity, for gravity, and for drag. One seed gives one picture and two seeds give two. Drawing scales by the zoom, fades, interpolates by `Alpha`, and skips particles that are off screen. A shake is limited to its trauma, decays to nothing, and scales with the square. A flash fades linearly and covers the viewport.
- Hero's state hash for the scripted run is the same as before the effects, and `TestDrawingNeverChangesTheGame` still passes, so a drawn effect did not change a state hash. The draw hash changed on purpose, since the effects add drawing calls, and the new value is the same on arm64, amd64, and WebAssembly.
- A test checks that the scripted run starts particles, a shake, and a flash.
- Stepping and drawing 5,000 particles takes 0.22 ms on an Apple M4 Pro and 1.7 ms as WebAssembly under Node, and 20,000 takes 0.9 ms and 3.7 ms, with no allocation. That meets the budget in `docs/effects.md`.

## Out of scope and unchecked

- Particles are squares. A textured or rotated particle is a later change, and `Canvas.Push` already makes a rotated one possible.
- No pixel check of a particle, a shake, or a flash ran on either host beyond Hero's existing smokes, which pass with the effects on.
- The benchmark does not include graphics submission, and the WebAssembly figures are from Node.
