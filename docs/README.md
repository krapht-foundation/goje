# Goje documentation

Goje is a Go game framework and toolchain in development. The project is focused on 2.5D action and real-time strategy games distributed for desktop and web. Start with the [playground guide](playground.md) to run the first playable slice, or with [Start your first game](first-game.md) to make a game of your own.

The [cookbook](cookbook.md) starts from what you want to do and names the package, the page that explains it, and the import line, and it says what Goje leaves to your game, such as tweens and tooltips. [Test a Goje game](testing.md) shows how to test a scene without a window: a rule with a zero tick, a run with `engine.Runtime`, a frame with `enginetest.Counter` and `enginetest.Raster`, a pinned hash, a recorded session, a trace of a run that two versions compare tick by tick, `verify` for the native, WebAssembly, and linux/amd64 runs in one table, and `shot` for a picture without a window. The packages `flow`, `replay`, `action`, `view`, `statefields`, `save`, `desync`, `inventory`, `autotile`, and `daycycle` each have an Example test that the guides link to.

The [runtime guide](runtime.md) explains how to step a scene headlessly, launch it on desktop or web, and collect a local diagnostics report. It also shows how to [turn on the development overlay for the frame rate, timings, and state hash](runtime.md#show-a-frame-rate-while-developing), which function keys the browser host leaves alone, how a repeating backdrop tiles, and what an error from a scene's `Enter` does. The [M1 performance baseline](runtime-baseline.md) documents how to measure the cost of diagnostics on both hosts. [Text and UI](text-and-ui.md) now covers wrapping, layout, and string tables. [Animation data](animation.md) shows clip events, hitboxes, and the clip state machine. [Effects](effects.md) explains particles, camera shake, and screen flash, and the rule that keeps them out of the simulation. [Large-map drawing](tilemap-performance.md) explains how to draw only the cells and items the camera can show, with its budget and measurements.

The [top-down guide](topdown.md) shows how to make a square-cell game with a camera that scrolls over a large level, with the vertical ranges, ground tiles, picking, draw order, and facing it needs. The [pixel art guide](pixel-art.md) shows how to draw sprites, sheets, and the 47 tiles of an autotile in a generator program, so that the art is made by code. The [tile map guide](tilemaps.md) shows how to join terrains with an autotile, follow the hero with a camera, draw only the cells in view, sort upright things, and play clips by action and facing.

The [side-on guide](sideon.md) shows how to make a platformer on the same packages, with the lane convention, the units of speed, a level of ground, and the space it needs.

The [level authoring guide](levels.md) shows how to edit, export, and play a Goje level with collision zones and authored sight.

The [brand asset guide](brand/) covers the Goje logo and the Android, iOS, and web icon sets.

The [collision guide](collision.md) explains how to move bodies against walls, trigger zones, and each other with exact, repeatable arithmetic, and how to build a world from a level. The [playground guide](playground.md#the-skirmish) describes the skirmish, a reference game in which squads of units block each other and fight.

The [dynamics guide](dynamics.md) explains how to give bodies velocity, mass, gravity, friction, bounce, and sleep, with a [performance report](dynamics-performance.md). The [rigid body guide](rigid.md) explains how to simulate boxes and circles that rotate, collide, stack, and sleep, for tumbling stacks, projectiles, and physics puzzles. The [navigation guide](navigation.md) explains weighted routes, flow fields for crowds, and steering, with a [performance report](navigation-performance.md). The [text and HUD guide](text-and-ui.md) covers fonts, menus, and the Font Editor. The [game flow guide](game-flow.md) covers a stack of screens, rebindable actions with gamepad support, and saved settings. The [replay guide](replays.md) covers local recordings and saved games. The [life-sim guide](lifesim.md) explains how to build the clock, light, item bag, messages, and touch controls of a farm or village game from `engine/daycycle`, `engine/gfx`, `engine/inventory`, `ui/toast`, and `ui/touchpad`, and how to test a frame with `engine/enginetest`.

The [audio guide](audio.md) covers overlapping sounds, positional cues, and music. The [vision guide](vision.md) explains line of sight and fog. The [building guide](building.md) covers desktop packages, installers, installable web bundles, and signed updates, and the [signing guide](signing.md) is for maintainers who configure platform signing for a release. The [asset guide](assets.md) covers declaring assets in a manifest, checking them in a build, and reloading them in a running game.

The [simulation guide](simulation.md) shows how to build a mechanical system such as a pendulum, with radian trigonometry in `Fine`, a Runge-Kutta integrator, and a linear solver, and how to choose its step, check it against `float64`, and hash it. The [paths guide](paths.md) shows how an object follows a curve by distance, for a patrol, a rail, a moving platform, or a roller coaster, with the heading, the curvature, and the nearest point to a position, in `Fine`. The [math guide](math.md) explains why the simulation uses its own fixed-point numbers, vectors, and trigonometry in place of `float64` and the `math` package, and when you can use the standard library instead.

The [state guide](state.md) shows how to describe your state once and get the hash, the desync field list, and a versioned save from one method. The [creatures guide](creatures.md) shows how to add animals as a table of states and ambient butterflies and fireflies that stay outside the state.

The [verification runbook](../runbook/verification.md) is for a person with a Windows PC, a Linux desktop, Safari, Firefox, a phone, or a gamepad who wants to check Goje there, and lists the release gate. The [release runbook](../runbook/release.md) stages a preview release and lists what must be true before a framework release. [Stability and versions](stability.md) says what Goje promises to game authors, and [Run an update channel](update-channel.md) is for a studio that ships signed updates for its own game.

The [Hero guide](hero.md) covers the directly controlled action game in `examples/hero` and how it is built, tested, and packaged.

The [gallery](gallery.md) shows each game and browser tool in a screenshot, with what it shows of Goje, how to run it on desktop and in the browser, and where its guide is.

The [tutorial](tutorial/README.md) builds a small game in six lessons, from a walking tomato to a packaged release for the desktop and the web.

The [online play guide](online.md) explains lockstep, match logs, and the relay. The [relay hosting guide](relay-hosting.md) is for a studio that runs its own relay: the container image, the service and proxy examples, the flags, the limits, and what to watch. The [rollback guide](rollback.md) explains how an action game can play on without waiting for the other players' inputs, by predicting them and replaying when a prediction is wrong. The [desync guide](desync.md) explains how to name your state, trace a run, and compare the reports of two players to find the tick and field on which they parted. The [playground guide](playground.md#play-the-outpost-online) shows how to host, join, or watch an outpost match.

## Import paths

The guides name packages by their last element. These are the full import paths of the ones a game most often uses, all under `github.com/krapht-foundation/goje`:

| Name in the guides | Import path suffix |
| --- | --- |
| `engine`, `platform`, `project`, `level`, `font`, `ui`, `sprite`, `audio`, `tile`, `update`, `assets`, `art`, `locale`, `netlink`, `diagnostics` | The same name: `/engine`, `/platform`, and so on. |
| `fixed`, `rng`, `collide`, `dynamics`, `steer`, `grid`, `vision`, `flow`, `replay`, `save`, `statefields`, `critter`, `flutter`, `action`, `effects`, `lockstep`, `matchlog`, `rollback`, `desync`, `autotile`, `view` | `/engine/` followed by the name, for example `/engine/fixed` and `/engine/flow`. |
| `gmath` | `/engine/gmath`. It holds `Affine`, which `engine.Canvas.Push` takes, so a game that draws a transformed sprite imports it. |
| `anim` | `/sprite/anim`. |

`go doc` takes the same paths, for example `go doc github.com/krapht-foundation/goje/engine/collide`.

## What Goje aims to provide

- A game framework and reusable tools for building a playground inside your own game. The first [playground prototype](playground.md#use-the-playground-in-your-game) supports replaying a configured encounter.
- A [Level Builder](levels.md) for maps with collision zones and a [Tile Maker](playground.md#draw-a-ground-tile-in-the-browser) for ground art.
- A browser [Sprite Clip Editor](playground.md#author-sprite-clips-in-the-browser) for authoring and previewing clips from existing PNG sprite sheets, a [Pixel Art Maker](playground.md#draw-pixel-art-in-the-browser) for sprite sheets, and a [Sound Maker](playground.md#make-a-sound-effect-in-the-browser) for short WAV effects. Video tools are planned.

The full framework and remaining editors are still in development. See [Contributing to Goje](../CONTRIBUTING.md) to discuss the design or submit a change.
