# Goje runtime and graphical hosts

Goje's M1 runtime can step a scene headlessly or present it with a Goje-owned desktop or browser host. The [reference playground](playground.md) uses the same scene on both hosts. See the [M1 specification](../specs/runtime-m1.md) for the engine contracts.

## Run a scene without a window

Import `github.com/krapht-foundation/goje/engine`. Implement `engine.Scene` and pass a factory to `engine.Start`. The factory makes a new scene each time the runtime enters it. Give each `Runtime.Step` an `engine.Input` snapshot; the runtime supplies a tick number and does not read a clock. An empty `Input` means no keys are held or newly pressed.

Return `engine.Restart()` from an update to reload the current encounter or `engine.Replace(factory)` to load another scene. Return the zero `Transition` to keep the current scene. The current scene exits before the new factory runs, but the replacement does not update until the next step. Scene `Enter` must clean up any partial setup if it returns an error. Call `Runtime.Stop` before releasing resources the scenes share; it is safe to call again after a failed step or a normal stop.

An error from a scene's `Enter` ends the game. When it fails on a replacement, `Runtime.Step` returns the error, the runtime is left with no scene, and the next step returns `engine.ErrRuntimeStopped`; when it fails on the first scene, `engine.Start` returns it. Both hosts return a step's error from `platform.Run` and stop the loop, so the player sees the window close or the page stop updating. A scene in a [`flow`](game-flow.md) stack that fails in `Enter` ends the game the same way. A factory cannot return an error, so load, decode, and check anything that can fail before the transition, and hand the result to the factory, instead of doing it in `Enter` or in the factory.

See the [lifecycle tests](../engine/runtime_test.go) for a runnable example of restart and replacement without clocks or graphics.

## Test your scene

Call a scene's `Update` directly to test one rule. A zero `engine.Tick` with an `Input` is enough, and its sound and image methods do nothing on it, so a scene that asks for a sound does not panic:

```go
s := &play{}
_, err := s.Update(engine.Tick{Input: engine.Input{Pressed: engine.KeySpace}})
```

A test outside the `engine` package cannot set `Tick.Number` or read the sounds that a scene asked for, because those fields are not exported. To step a scene with real tick numbers, use `engine.Start` and `Runtime.Step`, and capture sounds with `Runtime.SetSoundOutput`. To check a whole session, record it with [`replay.Record`](replays.md#record-a-session), keep the recording as a fixture, and check it with [`replay.Verify`](replays.md#verify-a-recording-in-a-test) on every target. A scene that implements `StateHash` also lets a test compare two runs with the same input by hash.

`Runtime.StateHash()` returns the hash of the active scene when it is an `engine.Hasher`, and `0, false` when it is not or the runtime has stopped, so a golden test of a run reads the hash of the scene that the factory built without a back-reference: step a recorded script and compare `rt.StateHash()` with the pinned number.

### Look at a frame

`enginetest.NewRaster(atlas, width, height, scale)` is an `engine.Canvas` that draws into an `*image.NRGBA` in software, so a test or a tool can look at a scene without a window, a GPU, or a browser. Pack the game's images and font with `platform.Pack` as the game does, draw the scene, and write the picture:

```go
sheet, offsets := platform.Pack(face.Image(), icons)
face = face.InAtlas(offsets[0])
r := enginetest.NewRaster(sheet, 384, 216, 2) // 768 by 432 pixels.
rt, _ := engine.Start(newPlay)
rt.Draw(r)
r.SavePNG("play.png") // Or r.Picture() for the image, and r.Reset() before the next frame.
```

It draws `Rect`, `Line`, `Image`, and `ImageTinted` with `Push` transforms (a negative scale mirrors), nearest-neighbor sampling, tints, and layers in the order the hosts paint them, and text through the font face, which draws glyph images. The fill rule, the sampling, and the blend are those of the reference renderer that `make smoke-pixels` compares the GPU hosts against, so a picture is what a host should draw, within a channel step and a few edge pixels, and it is not the same pixels as a GPU: do not compare a Raster picture with a GPU screenshot byte for byte. The smoke does not compare lines or layers, so those follow the `engine.Canvas` contract without a GPU check. For an exact "same picture" test use `enginetest.Counter`.

## Launch a graphical scene

Call `platform.Run(ctx, config, factory)` from `main`, importing `github.com/krapht-foundation/goje/platform`. Set `Config.Width` and `Config.Height` in logical pixels. The scene's `Draw(engine.Canvas)` callback records rectangles, line strokes, and regions of the optional `Config.Image`. Call `canvas.Image(source, x, y, width, height)` with a source rectangle in image-local pixels and a destination in logical pixels. The source origin is the upper-left texel and the maximum edges are exclusive. Empty or out-of-bounds source rectangles draw nothing. Goje samples with nearest-neighbor filtering, uploads the image before scene entry, and reuses it across restarts. Close the desktop window or cancel the context to exit the scene and release the host.

- **Desktop:** Build and run the game with CGO on macOS or Linux. macOS requires the Xcode Command Line Tools. Linux requires X11 and OpenGL build headers and runtime libraries. See the [feasibility report](../rfcs/0002-graphics-feasibility.md#build-and-distribution-notes) for the tested package list. Call `Run` in the main goroutine because GLFW requires the startup thread.
- **Browser:** Build the same Go command with `GOOS=js GOARCH=wasm`. Serve it over HTTP as `application/wasm` with the matching `wasm_exec.js` and Go bootstrap. Include `<canvas id="goje" tabindex="0"></canvas>` in the page and give it the intended CSS display size. Focus the canvas to use the arrow keys or WASD and R. The host scales the drawing buffer for the device pixel ratio and stops with an error if WebGL 2 is unavailable or the context is lost.

## Debug hook in the browser

When the page address has `?debug=1`, the web host defines `window.gojeDebug`, a frozen object with five read-only properties: `tick` (the updates run), `hash` (`Runtime.StateHash` as 16 hexadecimal digits, or `""` for a scene that is not an `engine.Hasher`), `width` and `height` (the logical size), and `values` (the text values that the game returns from `platform.Config.Debug`, or an empty object). A test in a browser can read it, and [`cmd/smoke`](testing.md#play-the-web-build-in-a-browser) does. Without `debug=1` nothing is defined, `Config.Debug` is never called, and the host does what it always did.

## Development overlay

Set `Config.DevOverlay` to a `*platform.DevOverlay` and the host draws a development panel over the game while you press F3 or touch the screen with four fingers at once. The panel starts hidden, so a game that turns it on looks the same until someone asks. It shows:

- the frames per second of the last second, and the number of updates the host has run;
- the mean and the largest update time and draw time of that second, in microseconds. The draw time is the scene's `Draw`, without the panel;
- the scene's state hash as `Runtime.StateHash` reports it, or `HASH -` when the scene is not an `engine.Hasher`. A `flow` stack is always a hasher and hashes its depth and the screens that have a hash, so a stack of screens without `StateHash` shows one value on every screen: give each screen a `StateHash` to see its own;
- the logical size of the view and its pixel scale, the number of framebuffer pixels that one logical pixel covers;
- the lines that `DevOverlay.Lines` returns, and then the lines of the active scene's `DevLines() []string` method, for numbers only the game knows.

```go
var enemies []enemy // Owned by the scene.

config := platform.Config{
	Title: "My game", Width: 640, Height: 360,
	DevOverlay: &platform.DevOverlay{
		Lines: func() []string { return []string{fmt.Sprintf("ENEMIES %d", len(enemies))} },
	},
}
```

`Lines` is a closure, so a game that builds its scene in a factory has to capture it. A scene that has the numbers itself implements `DevLines() []string` instead. The host finds it by interface on the active scene, as it finds `StateHash`, and `flow` forwards it from the top screen of a stack and from a scene wrapped with `flow.Wrap`, so each screen can show its own lines. A scene that wraps another scene forwards the method like it forwards `StateHash`.

```go
func (s *playScene) DevLines() []string {
	return []string{fmt.Sprintf("ENEMIES %d", len(s.enemies))}
}
```

The panel is at the upper left by default, which is where many games draw a score. Set `Corner` to `platform.OverlayTopRight`, `OverlayBottomLeft`, or `OverlayBottomRight` to put it where the game's heads-up display is not. A panel is about 140 by 60 logical pixels, which is more than a third of the width of a 384 by 216 view, so choose the corner that the game leaves free. Set `ToggleKey` to another key, such as `engine.KeyFor('`')`, when the game needs F3; four fingers toggle the panel whatever the key is. The key still reaches the scene, so name one that the game does not read.

The overlay is a host feature and not a scene. It reads the wall clock only to print a number, draws through the same canvas with the built-in font on the top layer, and never hands a value to the scene, so it cannot change a state hash, a recording, or the game's rules. The toggle key and the touches still reach the scene like any other input, so a game that uses F3 itself names another key in `ToggleKey`. A game that had a hand-written F3 handler deletes it when it adopts the overlay. `Lines` runs while the panel is shown, in the draw phase of a frame, and must not change the game.

With `DevOverlay` nil the host does nothing for it, appends nothing to the launch image, and draws exactly what it drew before the field existed. With it set, the host appends the 96 by 72 pixel font sheet below the launch image, so no source rectangle of the game moves, and it leaves the panel out when a later `SetImage` would make the texture taller than the graphics limit. While the panel is hidden, the host checks the input for F3 and four fingers and counts ticks, and it reads no clock, allocates nothing, and draws nothing. The figures read 0 until the first second has passed. `goje new` turns the overlay on in its game; delete the field to leave it out, for example in a release.

## Play an animated sprite

A sprite asset is one PNG sheet and one JSON document that names clips as lists of rectangles on the sheet. This is the smallest document, with one clip of two frames:

```json
{
  "version": 1,
  "clips": [
    {
      "name": "idle",
      "frames": [
        {"x": 0, "y": 0, "width": 16, "height": 16, "pivotX": 8, "pivotY": 16, "ticks": 30},
        {"x": 16, "y": 0, "width": 16, "height": 16, "pivotX": 8, "pivotY": 16, "ticks": 30}
      ]
    }
  ]
}
```

- Every key is lowercase camel case and is required. A missing, unknown, or duplicate key is an error, so a generator written with Go's default capitalized field names is rejected; add `json` tags.
- `name` starts with a lowercase letter and uses lowercase letters, digits, and underscores, up to 32 bytes. A document holds 1 to 32 clips.
- `x`, `y`, `width`, and `height` are a rectangle in sheet pixels, and it must lie inside the PNG. `pivotX` and `pivotY` are offsets from the rectangle's upper-left corner, so a bottom-edge pivot lets a sprite stand on its anchor.
- `ticks` is how many simulation ticks to show the frame, from 1 to 3,600. A tick is 1/60 second.

[Version 2](../specs/sprite-sheet-v2.md) adds frame events and hitboxes. [Sprite sheet v1](../specs/sprite-sheet-v1.md) gives the exact rules and limits, and `cmd/goje/template/assets/tomato.json` in a checkout is a complete example. Check a pair with `go run github.com/krapht-foundation/goje/cmd/spritecheck SHEET.png CLIPS.json`. `projectcheck` checks the level and the ground tile of a game, not its sprites, as [the level guide](levels.md#validate-a-project-from-the-command-line) explains.

Load the PNG and clip JSON with [`sprite.Decode`](../specs/sprite-sheet-v1.md) before launching the host. Copy the sheet into the game's launch image. Resolve each clip name once, check that it exists, then call `clip.InAtlas(offset)` with the sheet's upper-left position in that image. Share the returned clips across actors.

Give each actor a `sprite.Player`. Select the initial clip with `player.Step(idle)` in `Enter`. In each `Update`, call `player.Step` once with the clip the game chose for that tick. Changing clips starts at the first frame; passing the same clip advances it. Restart creates a fresh player, not a new sheet or launch image.

In `Draw`, read `player.Frame()` and skip the sprite if no frame is selected. Align the frame with the actor's logical anchor and pass the resulting rectangle to the existing canvas:

```go
if frame, ok := player.Frame(); ok {
    x, y, width, height := frame.Destination(anchorX, anchorY, scale)
    canvas.Image(frame.Source, x, y, width, height)
}
```

Use `scale = 1` for unscaled sprites or the camera zoom for a projected anchor. Keep the actor's ground sort key and hit rectangle independent of the frame's bounds and pivot.

## Inspect a local run

Give `platform.Config.Logger` your own `*slog.Logger` to receive host startup, shutdown, suspension and resumption, and scene transition events. Goje does not replace the process logger or log every tick. Fatal errors still return to the caller.

Pass a `*platform.Diagnostics` as `Config.Diagnostics` to collect completed ticks, presented frames, and whole ticks dropped by the catch-up limit. Leave it nil to disable diagnostics, or set `TraceCapacity` to zero for counters without phase timing. With a positive capacity, the report holds the first records that fit and counts those omitted afterward. The `diagnostics` package defines the `diagnostics.Report`, `diagnostics.Record`, and `diagnostics.Phase` types that the host fills and that the JSON report is made of. Records identify their frame and, for updates, their tick. Start offsets and durations are CPU-side elapsed times in nanoseconds in JSON. They can include time blocked in a graphics call, but do not measure GPU execution or native swap wait.

```go
capture := &platform.Diagnostics{TraceCapacity: 4096}
config.Logger = slog.New(slog.NewTextHandler(os.Stderr, nil))
config.Diagnostics = capture
err := platform.Run(ctx, config, newScene)
// After Run returns, capture.Result is available even when a run fails.
```

Read the result only after `Run` returns. The host does not execute game exporters, record raw input or game data, or transmit a report. The caller owns the finished trace and decides whether to inspect or serialize it. The [reference playground](playground.md#capture-a-local-run) shows how to view a capture on desktop and web.

## Show a frame rate while developing

Set `Config.DevOverlay` and press F3: the [development overlay](#development-overlay) shows the frame rate, the update and draw time, the tick, and the state hash, and it needs no code in the scene. Do not write a counter of your own. No clock is available to `Update`, and `platform.Diagnostics.Result` is filled only after `Run` returns, so a scene cannot make a live number without breaking the rule that nothing read by the rules may come from a clock. The host reads the clock only to print it, which is why the overlay can.

The overlay is off until someone asks, so it may stay in the code of the game. Leave `DevOverlay` out of the `Config` of a release build, or build it only into a development binary, so that players cannot open it. A scene that wraps another scene, for example to draw something over every screen, hides `StateHash` and `DevLines` of what it wraps unless it forwards them.

A game that binds its own function key has to know what the hosts do with them. `engine.Keys` has `KeyF1` to `KeyF6`, and the browser host treats them like this while the canvas has focus:

- **F1, F2, F3, F4, and F6** have their default action cancelled, so that F1 does not open help, F3 does not find text, and F6 does not move the focus off the canvas. The game still reads them, and the cancel covers both the press and the release.
- **F5** is left alone: the browser still reloads the page, so a developer can reload while the game runs. The game also reads the press.
- **With Shift, Control, Alt, or Meta held**, a function key does not reach the game and its default action is not cancelled, so a browser shortcut such as Ctrl+F5 runs as usual.
- **F7 to F10** are `engine.MoreKeys`, and the browser cancels their default action the same way unless Shift, Control, Alt, or Meta is held. **F11 and F12** are not engine keys and the host ignores them, which leaves them to the browser.

## Draw a repeating backdrop

`engine.RepeatImage(c, view, source, originX, originY, width, height)` draws copies of a region of the launch image, each `width` by `height` logical pixels, until the camera's viewport is covered. It repeats in both axes. The first copy that it draws is the one at or before the top-left corner of the view, and it continues right and down from there, so a copy at an origin below the top of the view brings another copy above it. A backdrop that must not repeat vertically, such as a row of hills behind a side-on game, needs a tile at least as tall as the view, and an origin with `originY <= 0` and `originY + height >= view.Height`, so that one row of copies covers the view. A tile 240 pixels tall in a view 360 pixels tall is drawn twice from top to bottom, so its top, which holds the sky, shows again under the hills. `Camera.Parallax(factor)` returns the camera of a layer that follows the world by that factor, and the layer's anchor in logical pixels is the origin.

## Choose a view for the game

The scene runtime and canvas do not require a projection. A 2D game can draw and pick directly in logical pixels. A 2.5D game can keep gameplay on a flat ground plane, project it for presentation, and draw elevated or depth-sorted visuals. The same game can use different views for different scenes.

`engine.Camera` works on any pixel space, flat or isometric: at `Zoom: 1`, `canvas.Push(cam.Affine())` scrolls a flat world. The [top-down guide](topdown.md#scroll-with-a-camera) shows a camera, the visible-cell loop, and picking for a square-cell game.

Goje aims to support games that mix 2D and 2.5D presentation, including the kind of variety seen in *Cult of the Lamb*. The current canvas can draw flat and isometric scenes with sprites. It does not yet provide a general mesh renderer or a ready-made pipeline for 2D characters in 3D environments.

## Build an isometric world view

`engine.Isometric.Project` maps tile coordinates and elevation to unzoomed projected pixels. Use `engine.Camera.ToLogical` to apply pan and zoom before drawing. For a logical point, `Camera.ToProjected` removes that transform. To find the underlying tile, pass the result to `Isometric.Unproject` with elevation zero.

Keep a reusable slice of `engine.WorldItem` separate from simulation storage. Call `engine.SortWorldItems` after changing ground anchors or adding or removing items. In `Draw`, traverse that slice from back to front and transform each item's `ProjectedAnchor` through the camera. To resolve a logical press, transform it back to projected pixels and call `engine.PickWorld` on the same slice. Hit rectangles are relative to each projected anchor; `HitBlock` stops selection without returning an object. Pan and zoom alone do not require sorting again.

In `Scene.Update`, check `tick.Input.PrimaryPress.Valid` and `tick.Input.SecondaryPress.Valid` before reading their logical coordinates. The desktop and browser hosts buffer the first press for each mouse button independently and ignore presses in letterbox bars. Resolve picking and ground commands against the tick-start camera before applying movement or camera controls. The [M3 command specification](../specs/unit-commands-m3.md) defines how the reference playground uses both edges.

A game with on-screen buttons reads the fingers of `Input.Touches` as well, up to five at once. The Preview package `ui/touchpad` turns them into held, pressed, and released buttons, including a tap that is over before the tick samples the fingers, and the [life-sim guide](lifesim.md#control-by-touch) shows it with synthetic input.

### Read more keys, repeats, the wheel, and a pinch

`engine.Keys` has no free bit, so the other keys are in `engine.MoreKeys`, which `Input.MoreHeld` and `Input.MorePressed` carry with the rules of `Held` and `Pressed`: the letters that `Keys` lacks (B, C, E, G, I, J, K, L, M, N, O, P, Q, T, U, V, X, Y, Z), 0, minus, equals (the plus key, with Shift), comma, period, slash, backslash, the brackets, semicolon, quote, backquote, Backspace, Delete, Insert, Home, End, Page Up, Page Down, F7 to F10, and the numeric keypad's plus and minus. A key is in exactly one of the two sets, so a game that reads A and E reads `Held.Has(engine.KeyA)` and `MoreHeld.Has(engine.KeyE)`. Keys are positions as on a US keyboard, so show the player the key's name from the layout, not from the constant. `action.MoreKey` binds them and `action.Capture` takes them when a player rebinds.

A game need not know which set holds a letter. `engine.KeyFor('q')` returns an `engine.Key`, a value that names a key of either set, for the letters, the digits, Space, and the punctuation keys; `action.CharKey('q')` and `action.AnyKey(key)` make the binding source for it, so a table of letter commands is one line per command. A test or a bot sets a key in an `Input` with `in.PressKey(key)` (down and pressed) or `in.HoldKey(key)` (down only), and reads it with `in.KeyHeld(key)` and `in.KeyPressed(key)`. A `Key` may also hold several keys as a set, `in.KeyPressedAny(set)` asks whether any of them went down, `Key.Intersects` compares two sets, and `Key.Valid` says that it is exactly one key.

The host never reports the operating system's key repeat, which differs per system and cannot be replayed. `engine.Repeater` makes the repeat from `Held` and `Pressed`, counted in ticks: a key acts on its press, again after 30 ticks, then every 4 ticks, unless the game sets `Delay` and `Rate`. Keep one in the scene, and call `Step` once per update. A game that repeats something that is not a key of `Input`, such as a pad button, keeps an `engine.RepeatCounter` and calls its `Step` with whether the button is held and whether it went down. The press tick is one of the edges, so a key that acts on its press and also repeats while held acts on the press tick through both; set `RepeatsOnly` on the `Repeater` to get only the repeats after the delay, and read the press from `Input.Pressed`. A game whose keys are rebindable should not repeat raw keys: give the action `Repeat: true` in its `action.Def`, and read `Button(name).Repeated`, which counts ticks from the action being held, so that the keys the player bound repeat and a command key does not ([game flow](game-flow.md#actions-and-rebinding)). `Source.Key()` and `Map.Keys(name)` say which keys an action reads, for a camera that scrolls with them.

`Input.Wheel` is the scrolling since the last tick in units of 1/120 of a notch (`engine.WheelNotch`), positive `Y` away from the user and positive `X` to the right. A game that zooms in on scrolling up adds `Wheel.Y`. A game that scrolls a list by whole rows keeps an `engine.WheelAccumulator` and calls `Notches(in.Wheel)` once per update: dividing `Wheel.Y` by `engine.WheelNotch` drops every delta smaller than a notch, so a trackpad, which reports fractions, would never scroll, while the accumulator keeps the remainder and the notches of a gesture add up to its total. The browser leaves a wheel event with Control held, which is how it reports a pinch on a trackpad, to its own zoom, and a canvas that does not have the focus leaves the wheel to the page. A touch screen has no wheel; `engine.Pinch` turns two fingers into a scale and a pan:

```go
type view struct {
	repeat  engine.Repeater
	wheel   engine.WheelAccumulator
	top     int // The first visible row of a list.
	touches [engine.MaxTouches]engine.Touch // The fingers of the previous tick.
	zoom    float64
	name    []byte
}

func (v *view) Update(tick engine.Tick) (engine.Transition, error) {
	in := &tick.Input
	_, more := v.repeat.Step(in)
	if more.Has(engine.KeyBackspace) && len(v.name) > 0 {
		v.name = v.name[:len(v.name)-1]
	}
	v.zoom += float64(in.Wheel.Y) / engine.WheelNotch
	_, rows := v.wheel.Notches(in.Wheel)
	v.top -= rows // Scrolling up shows earlier rows.
	if scale, _, _, ok := engine.Pinch(&v.touches, &in.Touches); ok {
		v.zoom *= scale
	}
	v.touches = in.Touches
	return engine.Transition{}, nil
}
```

`Pinch` uses floating point, computed without fused operations so that every target gives the same value; use it for the view, and round or quantize before it enters state that a hash covers. A replay records `MoreHeld`, `MorePressed`, and `Wheel` ([the format](../specs/replay-v1.md#extension-block)); a game that reads them replays as it does with any other input. Typed text is not input: [the text guide](text-and-ui.md#read-a-name-or-a-code-from-the-keys) shows how to read a name or a code from the keys.

## How a host drives the runtime

The shared [host loop](../internal/platform/loop/loop.go) takes a timestamp relative to a fixed origin, buffers input events, and returns a budget of fixed steps before each presentation. The host takes one snapshot per step, not once per frame: that preserves quick presses when no update ran yet and prevents them from firing again during catch-up. The host combines its focus and visibility state before suspending or resuming the loop. Suspension clears pending input and accumulated time, so neither stale presses nor inactive time affect the resumed scene.

The [desktop host](../internal/platform/desktop/desktop.go) and [browser host](../internal/platform/browser/browser_js.go) own window and canvas events, presentation, and GPU cleanup. Both call the [shared driver](../internal/platform/driver/driver.go), which steps the scene, then records one painter-ordered batch in reusable storage. The host clears the letterbox and submits that batch. Scene state stays independent of both the display refresh rate and GPU resource lifetime.

## Check the pixels a host draws

`make smoke-pixels` draws fixed pictures of a rotated, scaled, and mirrored image, scrolling `Camera.Parallax` and `engine.RepeatImage` backdrops, particles, a shake and a flash from `engine/effects`, and a `sprite.Machine` blend and overlay, and compares the frame the host presents with a software reference in `internal/platform/pixelsmoke`. The browser runs in Chromium at 1 and 2 canvas pixels per logical pixel, and `BROWSER=firefox` or `webkit` (or `make smoke-browsers`) runs it in the others; the desktop host reads its framebuffer natively. A pixel may differ by 1 per channel, and a pixel on an edge of the picture may differ in a small fraction of the edges, because a GPU and the reference may decide a pixel on a tie differently. The scenes keep clear of such ties where they are not the point. The check reports the draw calls and the CPU time of the frame callback of a 10,000-image board and a full pool of 8,192 particles in Chromium. It cannot measure GPU time and does not run on a display faster than 60 Hz.

## Verify the contract

```sh
CGO_ENABLED=0 go test ./engine ./internal/platform/loop ./internal/platform/driver
GOOS=js GOARCH=wasm go test -exec="$(go env GOROOT)/lib/wasm/go_js_wasm_exec" \
  ./engine ./internal/platform/loop ./internal/platform/driver
```

The Wasm check uses Node through the Go toolchain's test runner. It verifies shared runtime behavior, not browser input, rendering, or focus events.

See the [M1 performance baseline](runtime-baseline.md) for the measured cost of enabling local capture and the commands to reproduce it.

See the [M2 world-view measurements](world-view-performance.md) for ordering and hit-query costs, the courtyard density comparison, and the pickup rerun against M1.

See the [M5 ground-art measurements](ground-art-performance.md) for PNG startup cost, warmed allocations, and submission costs on a courtyard and a dense board.

See the [M8 sprite measurements](sprite-performance.md) for sprite import, atlas packing, and the fixed-frame versus animated comparison.

See the [M12 collision measurements](collision-performance.md) for 2,048 moving bodies with solids and triggers on desktop and in Chromium.
