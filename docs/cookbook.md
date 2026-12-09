# Goje cookbook: find the package for the job

This page starts from what you want to do. Each row names the package that does it, the page that explains it, and the import line. All import paths begin with `github.com/krapht-foundation/goje`, which the tables write out in full so that you can copy a row. A package marked Preview in the [stability guide](stability.md#packages) may change in a minor release. Every other package is Stable.

If you are starting, read [Start your first game](first-game.md) and the [tutorial](tutorial/README.md) first. If the job is not here, the [last section](#what-goje-leaves-to-your-game) says what to use instead for the few that Goje deliberately does not provide.

## Run a scene and start a project

| I want to | Package | Read | Import |
| --- | --- | --- | --- |
| Make a new game from a template | the `goje` command | [Start your first game](first-game.md) | `go install github.com/krapht-foundation/goje/cmd/goje@v0.5.0` |
| Start a top-down game with a title, a pause menu, save slots, a settings screen that rebinds keys, a scene test with a pinned hash, and a `Makefile` | the `goje new -template topdown` command | [Start from a template for a genre](first-game.md#start-from-a-template-for-a-genre) | `goje new -template topdown my-game` |
| Write a scene: `Enter`, `Update`, `Draw`, `Exit` | `engine` | [Runtime guide](runtime.md#run-a-scene-without-a-window) | `github.com/krapht-foundation/goje/engine` |
| Open a window on desktop and in the browser | `platform` | [Launch a graphical scene](runtime.md#launch-a-graphical-scene) | `github.com/krapht-foundation/goje/platform` |
| Show frames per second and update time while I develop, in a corner of my choice, with my own lines | `platform` (`DevOverlay`, `Corner`, `ToggleKey`; `DevLines` on a scene) | [Development overlay](runtime.md#development-overlay) | `github.com/krapht-foundation/goje/platform` |
| Run the game with its assets read from a directory while I edit them (code changes need a rebuild: run the command again) | the `goje dev` command | [Run while you develop](building.md#run-while-you-develop) | `go run github.com/krapht-foundation/goje/cmd/goje dev ./cmd/mygame` |
| Collect a local diagnostics report | `diagnostics` | [Inspect a local run](runtime.md#inspect-a-local-run) | `github.com/krapht-foundation/goje/diagnostics` |
| Know what a version promises | all packages | [Stability and versions](stability.md) | |

## Move and collide

| I want to | Package | Read | Import |
| --- | --- | --- | --- |
| Do exact arithmetic that gives the same answer on every machine | `engine/fixed` | [Why Goje has its own math](math.md) | `github.com/krapht-foundation/goje/engine/fixed` |
| Use vectors, angles, and trigonometry in presentation code | `engine/gmath` | [Why Goje has its own math](math.md#what-goje-provides) | `github.com/krapht-foundation/goje/engine/gmath` |
| Draw random numbers that a replay reproduces | `engine/rng` | [Why Goje has its own math](math.md#what-goje-provides) | `github.com/krapht-foundation/goje/engine/rng` |
| Move a box through walls, trigger zones, and other boxes | `engine/collide` | [Move and collide](collision.md) | `github.com/krapht-foundation/goje/engine/collide` |
| Build the collision world from a level | `engine/collide`, `level` | [Build a world from a level](collision.md#build-a-world-from-a-level) | `github.com/krapht-foundation/goje/engine/collide` |
| Ask what lies in a region, or cast a ray | `engine/collide` | [Round shapes, layers, and queries](collision.md#round-shapes-layers-and-queries) | `github.com/krapht-foundation/goje/engine/collide` |
| Give bodies velocity, gravity, friction, bounce, and sleep | `engine/dynamics` | [Add motion and physics](dynamics.md) | `github.com/krapht-foundation/goje/engine/dynamics` |
| Make a platformer | `engine/dynamics`, `engine/collide` | [Make a side-on platformer](sideon.md) | `github.com/krapht-foundation/goje/engine/dynamics` |
| Tumble, stack, and roll rotating boxes and circles | `engine/rigid` | [Simulate tumbling bodies](rigid.md) | `github.com/krapht-foundation/goje/engine/rigid` |
| Follow a curve by distance: a patrol, a rail, a moving platform, a coaster | `engine/curve` | [Move along a path](paths.md) | `github.com/krapht-foundation/goje/engine/curve` |
| Simulate a pendulum, a spring, or a vehicle with an integrator | `engine/ode` | [Simulate a mechanical system](simulation.md) | `github.com/krapht-foundation/goje/engine/ode` |
| Keep a trail or the last N values of something | `engine/ring` | [Keep a trail or a history](simulation.md#keep-a-trail-or-a-history) | `github.com/krapht-foundation/goje/engine/ring` |
| Keep a crowd of units apart | `engine/steer` | [Keep agents apart](navigation.md#keep-agents-apart) | `github.com/krapht-foundation/goje/engine/steer` |
| Find line of sight, and fog of war | `engine/vision` | [See and hide in your game](vision.md) | `github.com/krapht-foundation/goje/engine/vision` |

## Find a route

| I want to | Package | Read | Import |
| --- | --- | --- | --- |
| Find a weighted shortest route on a board | `engine/grid` | [Plan a route](navigation.md#plan-a-route) | `github.com/krapht-foundation/goje/engine/grid` |
| Send a crowd to one place with a flow field | `engine/grid` | [Plan for a crowd](navigation.md#plan-for-a-crowd) | `github.com/krapht-foundation/goje/engine/grid` |
| Route a unit on the ground grid of a level | `level`, `engine/grid` | [Route a unit on the ground grid](levels.md#route-a-unit-on-the-ground-grid) | `github.com/krapht-foundation/goje/engine/grid` |
| Apply the velocities that the steering chose | `engine/collide`, `engine/steer` | [Apply the velocities](navigation.md#apply-the-velocities) | `github.com/krapht-foundation/goje/engine/steer` |

## Camera, tile maps, and levels

| I want to | Package | Read | Import |
| --- | --- | --- | --- |
| Follow the hero with a smooth camera, a dead zone, and a clamp | `engine/view` | [Follow the hero with a camera](tilemaps.md#follow-the-hero-with-a-camera) | `github.com/krapht-foundation/goje/engine/view` |
| Turn a click or tap into a map cell | `engine/view` | [Turn a click or tap into a cell](topdown.md#turn-a-click-or-tap-into-a-cell) | `github.com/krapht-foundation/goje/engine/view` |
| Draw only the cells that are in view | `engine/view` | [Draw only the cells in view](tilemaps.md#draw-only-the-cells-in-view) | `github.com/krapht-foundation/goje/engine/view` |
| Draw trees and actors in front of and behind each other | `engine/view` | [Draw things that stand up in order](tilemaps.md#draw-things-that-stand-up-in-order) | `github.com/krapht-foundation/goje/engine/view` |
| Make a top-down game | `engine/view`, `engine/collide`, `engine/grid` | [Make a top-down game](topdown.md) | `github.com/krapht-foundation/goje/engine/view` |
| Join terrains with edges and inner corners | `engine/autotile` | [Join terrains with an autotile](tilemaps.md#join-terrains-with-an-autotile) | `github.com/krapht-foundation/goje/engine/autotile` |
| Draw an isometric world | `engine` | [Build an isometric world view](runtime.md#build-an-isometric-world-view) | `github.com/krapht-foundation/goje/engine` |
| Draw a repeating or scrolling backdrop | `engine` | [Draw a repeating backdrop](runtime.md#draw-a-repeating-backdrop) | `github.com/krapht-foundation/goje/engine` |
| Read a level document, with zones, placements, and tile layers | `level` | [Author a Goje level](levels.md) | `github.com/krapht-foundation/goje/level` |
| Give a placement a material, a health, or a flag | `level` | [Give a placement properties](levels.md#give-a-placement-properties) | `github.com/krapht-foundation/goje/level` |
| Store a generated map in the state that is hashed and saved | `engine/statefields` | [Generate a floor at run time](levels.md#generate-a-floor-at-run-time) | `github.com/krapht-foundation/goje/engine/statefields` |
| Pair a level with ground art as a project | `project` | [Validate a project from the command line](levels.md#validate-a-project-from-the-command-line) | `github.com/krapht-foundation/goje/project` |
| Draw ground tiles | `tile` | [Draw a ground tile in the browser](playground.md#draw-a-ground-tile-in-the-browser) | `github.com/krapht-foundation/goje/tile` |
| Light a frame by the time of day | `engine/daycycle`, `engine/gfx` | [Light the day](lifesim.md#light-the-day) | `github.com/krapht-foundation/goje/engine/gfx` |
| Run a day clock of game minutes | `engine/daycycle` | [Run a day](lifesim.md#run-a-day) | `github.com/krapht-foundation/goje/engine/daycycle` |

## Sprites and animation

| I want to | Package | Read | Import |
| --- | --- | --- | --- |
| Play an animated sprite on fixed ticks | `sprite` | [Play an animated sprite](runtime.md#play-an-animated-sprite) | `github.com/krapht-foundation/goje/sprite` |
| React to a frame of a clip, or read its hitboxes | `sprite` | [Drive animation from clip data](animation.md) | `github.com/krapht-foundation/goje/sprite` |
| Choose a clip by action and facing for a character | `sprite/anim` | [Play clips by action and facing](tilemaps.md#play-clips-by-action-and-facing) | `github.com/krapht-foundation/goje/sprite/anim` |
| Add animals as a table of states | `engine/critter` | [Add animals and ambient creatures](creatures.md) | `github.com/krapht-foundation/goje/engine/critter` |
| Add butterflies and fireflies that stay out of the state | `engine/flutter` | [Butterflies and fireflies](creatures.md#butterflies-and-fireflies) | `github.com/krapht-foundation/goje/engine/flutter` |
| Draw pixel art, pack sprite sheets and their clips, and generate the 47 tiles of an autotile in code | `art` | [Draw pixel art in code](pixel-art.md) | `github.com/krapht-foundation/goje/art` |
| Draw pixel art, sprite sheets, and clips in the browser | the browser tools | [Draw pixel art in the browser](playground.md#draw-pixel-art-in-the-browser) | |

## Particles and effects

| I want to | Package | Read | Import |
| --- | --- | --- | --- |
| Emit particles, shake the camera, or flash the screen | `engine/effects` | [Add particles, shake, and flash](effects.md) | `github.com/krapht-foundation/goje/engine/effects` |
| Ease a value, or smooth it toward a target, in presentation code | `engine/gmath` | [Tweens](#what-goje-leaves-to-your-game) | `github.com/krapht-foundation/goje/engine/gmath` |

## Text, menus, and the screen

| I want to | Package | Read | Import |
| --- | --- | --- | --- |
| Draw text, wrap it, and align it | `font` | [Draw text](text-and-ui.md#draw-text) | `github.com/krapht-foundation/goje/font` |
| Make a bitmap font | `font` | [Make your own font](text-and-ui.md#make-your-own-font) | `github.com/krapht-foundation/goje/font` |
| Draw a panel, a label, a meter, or a button | `ui` | [Build a HUD and menus](text-and-ui.md#build-a-hud-and-menus) | `github.com/krapht-foundation/goje/ui` |
| Make a menu that the keyboard, the pointer, a touch, and a gamepad drive, and that scrolls | `ui` | [Build a HUD and menus](text-and-ui.md#build-a-hud-and-menus) | `github.com/krapht-foundation/goje/ui` |
| Lay out rows and columns of a screen | `ui` | [Build a HUD and menus](text-and-ui.md#build-a-hud-and-menus) | `github.com/krapht-foundation/goje/ui` |
| Show a grid of item slots with drag and drop | `ui/slots` | [Show the bag](lifesim.md#show-the-bag) | `github.com/krapht-foundation/goje/ui/slots` |
| Hold items in a bag with a hotbar | `engine/inventory` | [Carry things](lifesim.md#carry-things) | `github.com/krapht-foundation/goje/engine/inventory` |
| Show a message that fades, such as "Picked up a turnip" | `ui/toast` | [Tell the player](lifesim.md#tell-the-player) | `github.com/krapht-foundation/goje/ui/toast` |
| Put buttons on the screen for several fingers | `ui/touchpad` | [Control by touch](lifesim.md#control-by-touch) | `github.com/krapht-foundation/goje/ui/touchpad` |
| Translate the game's text | `locale` | [Translate your game](text-and-ui.md#translate-your-game) | `github.com/krapht-foundation/goje/locale` |

## Input

| I want to | Package | Read | Import |
| --- | --- | --- | --- |
| Read keys, pointer, touches, and pads | `engine` (`Input`) | [Read more keys, repeats, the wheel, and a pinch](runtime.md#read-more-keys-repeats-the-wheel-and-a-pinch) | `github.com/krapht-foundation/goje/engine` |
| Name actions and let the player rebind them | `engine/action` | [Actions and rebinding](game-flow.md#actions-and-rebinding) | `github.com/krapht-foundation/goje/engine/action` |
| Ask the player for a key in an options screen | `engine/action` (`Capture`) | [Actions and rebinding](game-flow.md#actions-and-rebinding) | `github.com/krapht-foundation/goje/engine/action` |
| Support a gamepad | `engine/action` | [Gamepads](game-flow.md#gamepads) | `github.com/krapht-foundation/goje/engine/action` |
| Let the player type a name or a room code | `engine` (`Typing`) | [Read a name or a code from the keys](text-and-ui.md#read-a-name-or-a-code-from-the-keys) | `github.com/krapht-foundation/goje/engine` |
| Repeat a held key, or scroll with the wheel and pinch | `engine` (`Repeater`, `WheelAccumulator`, `Pinch`) | [Read more keys, repeats, the wheel, and a pinch](runtime.md#read-more-keys-repeats-the-wheel-and-a-pinch) | `github.com/krapht-foundation/goje/engine` |

## Sound and music

| I want to | Package | Read | Import |
| --- | --- | --- | --- |
| Play overlapping and positional sounds | `audio` | [Play overlapping and positional sounds](audio.md#play-overlapping-and-positional-sounds) | `github.com/krapht-foundation/goje/audio` |
| Play music, and crossfade an ambience loop | `audio` | [Play music](audio.md#play-music), [Crossfade an ambience loop](audio.md#crossfade-an-ambience-loop) | `github.com/krapht-foundation/goje/audio` |
| Generate sounds and music in code | `audio` | [Generate sounds and music in code](audio.md#generate-sounds-and-music-in-code) | `github.com/krapht-foundation/goje/audio` |
| Build tones, noise, sweeps, and melodies in code, and turn them into clips | `audio/synth` | [Build cues with the synth package](audio.md#build-cues-with-the-synth-package) | `github.com/krapht-foundation/goje/audio/synth` |
| Quiet the music under a cue | `audio` | [Duck the music under a cue](audio.md#duck-the-music-under-a-cue) | `github.com/krapht-foundation/goje/audio` |
| Make a sound effect in the browser | the Sound Maker | [Make a sound effect in the browser](playground.md#make-a-sound-effect-in-the-browser) | |

## Screens, saves, and recordings

| I want to | Package | Read | Import |
| --- | --- | --- | --- |
| Keep a stack of screens: title, game, pause, options | `engine/flow` | [A stack of screens](game-flow.md#a-stack-of-screens) | `github.com/krapht-foundation/goje/engine/flow` |
| Return to the title from a deep pause menu | `engine/flow` (`Reset`) | [A stack of screens](game-flow.md#a-stack-of-screens) | `github.com/krapht-foundation/goje/engine/flow` |
| Restart the game from a pause screen | `engine/flow` | [Restart from a pause screen](game-flow.md#restart-from-a-pause-screen) | `github.com/krapht-foundation/goje/engine/flow` |
| Keep settings and bindings between runs | `platform` (`Store`) | [Saved settings](game-flow.md#saved-settings) | `github.com/krapht-foundation/goje/platform` |
| Describe state once for the hash, the save, and the desync list | `engine/statefields` | [Describe your state once](state.md) | `github.com/krapht-foundation/goje/engine/statefields` |
| Save and load a game | `engine/save` | [Save and load](replays.md#save-and-load) | `github.com/krapht-foundation/goje/engine/save` |
| Save only a best score or the levels unlocked | `engine/save` (`Progress`) | [Save and load](replays.md#save-and-load) | `github.com/krapht-foundation/goje/engine/save` |
| Record a session and play it back | `engine/replay` | [Record a session](replays.md#record-a-session) | `github.com/krapht-foundation/goje/engine/replay` |
| Tie a recording or a save to the content it was made with | `engine/replay` | [Identify your content](replays.md#identify-your-content) | `github.com/krapht-foundation/goje/engine/replay` |

## Determinism, tests, and desync

| I want to | Package | Read | Import |
| --- | --- | --- | --- |
| Make a scene that a replay reproduces | `engine`, `engine/fixed`, `engine/rng` | [Make a scene replayable](replays.md#make-a-scene-replayable) | |
| Know what to put in a state hash | `engine/statefields` | [What to put in a hash](replays.md#what-to-put-in-a-hash) | `github.com/krapht-foundation/goje/engine/statefields` |
| Test a scene, a run, a frame, and a recording | `engine/enginetest`, `engine/replay` | [Test a Goje game](testing.md) | `github.com/krapht-foundation/goje/engine/enginetest` |
| Pin a hash and run it under WebAssembly and on linux/amd64 | | [Test a Goje game](testing.md#run-the-tests-on-every-target) | |
| Run the tests on native, WebAssembly, and linux/amd64 and get one table | `cmd/verify` | [Run the tests on every target](testing.md#run-the-tests-on-every-target) | `go install github.com/krapht-foundation/goje/cmd/verify@v0.5.0` |
| Find the tick and the field where two runs part | `engine/desync` | [Find a desync](desync.md) | `github.com/krapht-foundation/goje/engine/desync` |
| Record a run tick by tick and find the first tick and field where two runs differ, in a test of a few lines | `engine/enginetest`, `cmd/desync` | [Compare two versions tick by tick](testing.md#compare-two-versions-tick-by-tick) | `github.com/krapht-foundation/goje/engine/enginetest` |
| Write a PNG of a game after scripted keys, without a window | `cmd/shot`, `engine/enginetest` | [Take a screenshot without a window](testing.md#take-a-screenshot-without-a-window) | `go install github.com/krapht-foundation/goje/cmd/shot@v0.5.0` |
| Play the web build in a browser with keys, clicks, drags, the wheel, and touch, check that the state changed and the page logged no error, and take screenshots | `cmd/smoke` | [Play the web build in a browser](testing.md#play-the-web-build-in-a-browser) | `go install github.com/krapht-foundation/goje/cmd/smoke@v0.5.0` |
| Publish named values of a game (a score, a position) to the browser smoke, so a step can tell that a key or tap did something even when a timer moves the hash; reload the page, seed local storage, pinch, and start in a role with `-query` | `platform.Config.Debug`, `cmd/smoke` | [Play the web build in a browser](testing.md#play-the-web-build-in-a-browser) | `github.com/krapht-foundation/goje/platform` |
| Play a game many times with a scripted bot, to measure win rate and run length, and pin the result so that a balance change shows | `engine/botrun` | [Balance a game with a bot](testing.md#balance-a-game-with-a-bot) | `github.com/krapht-foundation/goje/engine/botrun` |
| Check that a walker agrees with the hash | `engine/desync` | [Check the walker against the hash](desync.md#check-the-walker-against-the-hash) | `github.com/krapht-foundation/goje/engine/desync` |

## Online play

| I want to | Package | Read | Import |
| --- | --- | --- | --- |
| Run one match on several machines in lockstep | `engine/lockstep` | [Put a scene on lockstep](online.md#put-a-scene-on-lockstep) | `github.com/krapht-foundation/goje/engine/lockstep` |
| Connect through a relay by room code | `netlink` | [Connect through a relay](online.md#connect-through-a-relay) | `github.com/krapht-foundation/goje/netlink` |
| Take a room code from the page address or the environment | `netlink` | [Get a room code into a game](online.md#get-a-room-code-into-a-game) | |
| Say why a join failed | `netlink` | [Show why a join failed](online.md#show-why-a-join-failed) | `github.com/krapht-foundation/goje/netlink` |
| Test two peers without a network | `engine/lockstep` | [Test without a network](online.md#test-without-a-network) | `github.com/krapht-foundation/goje/engine/lockstep` |
| Know what happens when a player's window is hidden | `engine/lockstep` | [Windows that are not in front](online.md#windows-that-are-not-in-front) | |
| Record a match and watch it later | `engine/matchlog` | [Record a match](online.md#record-a-match) | `github.com/krapht-foundation/goje/engine/matchlog` |
| Play on without waiting for the other players' inputs | `engine/rollback` | [Rollback](rollback.md) | `github.com/krapht-foundation/goje/engine/rollback` |
| Run my own relay | `cmd/relay` | [Host a relay](relay-hosting.md) | `go run github.com/krapht-foundation/goje/cmd/relay` |

## Assets, checks, building, and shipping

| I want to | Package | Read | Import |
| --- | --- | --- | --- |
| Declare assets in a manifest and load them | `assets` | [Declare and reload assets](assets.md) | `github.com/krapht-foundation/goje/assets` |
| Check and lock the assets of a game | the `goje assets` command | [Check and lock the assets](assets.md#check-and-lock-the-assets) | `go run github.com/krapht-foundation/goje/cmd/goje assets ./assets` |
| Check a level, a project, or a ground tile from the command line | `cmd/levelcheck`, `cmd/projectcheck`, `cmd/tilecheck` | [Validate the courtyard level](levels.md#validate-the-courtyard-level-from-the-command-line), [Validate a project](levels.md#validate-a-project-from-the-command-line) | `go run github.com/krapht-foundation/goje/cmd/projectcheck DIR` |
| Give a level a title, give a placement a material, and catch a mistyped prop key before the game runs | `level` (`Props`, `Board.CheckPlacementProps`), `project` | [Give a placement properties](levels.md#give-a-placement-properties), [Declare the prop keys](levels.md#declare-the-prop-keys) | `github.com/krapht-foundation/goje/level` |
| Check a sprite sheet and its clips, or a bitmap font | `cmd/spritecheck`, `cmd/fontcheck` | [Drive animation from clip data](animation.md#hitboxes) for `spritecheck`; `fontcheck` takes `SHEET.png FONT.json` | `go run github.com/krapht-foundation/goje/cmd/spritecheck SHEET.png CLIPS.json` |
| Pack images and a font into one launch image | `platform` (`Pack`) | [Pack a face into your atlas](text-and-ui.md#pack-a-face-into-your-atlas) | `github.com/krapht-foundation/goje/platform` |
| Build for desktop and the web | the `goje build` command | [Build and package a game](building.md) | `go run github.com/krapht-foundation/goje/cmd/goje build` |
| Package installers and an installable web bundle | the `goje package` command | [Package](building.md#package) | `go run github.com/krapht-foundation/goje/cmd/goje package` |
| Sign a release | the `goje package -sign` command | [Sign a release](building.md#sign-a-release), [Sign a release for a platform](signing.md) | |
| Check for updates and install them | `update` | [Check for updates](building.md#check-for-updates) | `github.com/krapht-foundation/goje/update` |
| Publish signed updates from my own server | `update` | [Run an update channel](update-channel.md) | `github.com/krapht-foundation/goje/update` |
| Measure what something costs | | [Collision](collision-performance.md), [dynamics](dynamics-performance.md), [navigation](navigation-performance.md), [sprites](sprite-performance.md), [tile maps](tilemap-performance.md) | |

## What Goje leaves to your game

Goje has no package for these, on purpose. Twelve games made outside Goje needed them rarely or in a game-specific form, so the framework leaves them to the game. Each line says what to use instead.

- **Tweens.** Keep a tick counter in your scene and call `gmath.Lerp`, `gmath.Smoothstep`, or `gmath.Smootherstep` with it, or `gmath.SmoothDamp` to chase a target. They use `float64`, so use them for what the player sees and never for a rule. For a rule, use `fixed` arithmetic and a counter in the state.
- **Tooltips.** Test the pointer against the rectangle of the thing and draw a `ui.Panel` with a `ui.Label` near the pointer while it is there. Nothing about a tooltip belongs in the state hash.
- **A minimap.** Draw one `Rect` for each cell or each unit into a corner of the screen with a smaller scale, from the same tables that the main view reads.
- **Floating text**, such as damage numbers. Keep a short list of text, position, and ticks left in presentation state, update it in `Update`, and draw it with `font`. For a message in a corner use [`ui/toast`](lifesim.md#tell-the-player). Keep the list out of the hash.
- **A turn scheduler.** Whose turn it is, and how much energy each actor has, is a game rule: keep it as integers in your state, and describe it with [`statefields`](state.md) so that it is hashed and saved.
- **Settings, rebinding, and save-slot screens.** The [`topdown` template](first-game.md#start-from-a-template-for-a-genre) has them as source to copy. They are a menu over [`engine/action`](game-flow.md#actions-and-rebinding) and [`platform.Store`](game-flow.md#saved-settings), so build them from `ui.Menu`, as the [Hero](hero.md) game does for its pause menu and options screen.
- **Genre rules, bots, and level generators.** They stay in your game, on top of `rng`, `grid`, and `level`.
- **Text fields with a cursor, selection, or a clipboard.** `engine.Typing` types letters and digits by the US layout and has no clipboard. For a pasted room code on the web, read it from [the page address](online.md#get-a-room-code-into-a-game).
