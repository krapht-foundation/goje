# ADR 0007: Support top-down games with recipes, and add one test helper

**Status:** Accepted after the top-down trial of `main` after `v0.1.2`. See the [registry](../gaps.md) entry G47.

## Context

An outside author built a top-down dungeon game with only the guides. The game worked, and the trial found four places where the engine seems to lack something that a top-down game wants:

1. A camera and a visible-cell range for square cells. `engine.Camera` was documented as an isometric view, and `Isometric.VisibleCells` is the only culling helper.
2. A draw order by row. `engine.SortWorldItems` and `PickWorld` take an isometric projection.
3. A frame rate that a development overlay can show. The simulation has no clock, and `platform.Diagnostics.Result` is filled only after `Run` returns.
4. A way for a test to see which screen of a `flow` stack is on top. `flow.Result` holds a function and cannot be compared, and a stack exposes nothing.

The Flappy trial of `v0.1.0` had already hit the third and the fourth.

## Decision

- **Camera and culling: no new API.** `Camera` works on any pixel space, and its doc comment now says so. At Zoom 1, `Affine` scrolls a flat world. The visible range of square cells is four lines of integer arithmetic, and the [top-down guide](../docs/topdown.md) shows them with the integer camera that picking needs.
- **Draw order: no new API.** A game sorts its own slice of actors by row with `slices.SortFunc`, or gives each actor a `canvas.Layer`. The guide says so, and says that the engine's sort and pick helpers are for isometric worlds.
- **Frame rate: no new API.** The [runtime guide](../docs/runtime.md) describes a development overlay that keeps its state outside the scene's `StateHash` and reads the wall clock only in `Draw`, or counts frames drawn per 60 ticks. A frame counter on `Canvas` or a diagnostics snapshot that `Update` can read would need both hosts to expose a value that changes with the machine, and the simulation must never see such a value.
- **Testing flow: add `flow.Top(scene)`.** It returns the screen on top of a stack made by `flow.New`, and nil for any other scene. It is a pure addition to a Stable package, eight lines, and both trials needed it.

## Why

- Each helper that was not added is a few lines in the game that needs it, and none of them has more than one correct form. A helper in a Stable package is a promise for good, and the [release runbook](../runbook/release.md) asks for the tier table to be reviewed against games that people built before a `v1`. One outside trial game is too little evidence to freeze a shape.
- The frame counter is the only case where an API would change what a game can observe, and the answer to it is the opposite of what a Stable engine should offer: a number that depends on the machine, readable where the rules run.
- `flow.Top` costs a type assertion and cannot make a replay differ, because a test is the only caller that has a scene it made itself.

## Consequences

- The guides carry the recipes, and the registry keeps what the trial found.
- The decision is revisited if two games outside this repository write the same helper. The expected form then is `Camera.VisibleRect(width, height int) image.Rectangle` in `engine`, whose result is a pure function of the camera, and a `SortByY` that takes a key function.
- `engine.Keys` still has no function keys, so the overlay in the guides uses `KeyF`. That is registered and not decided here.
