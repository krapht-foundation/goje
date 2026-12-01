# RFC 0021: M20 — A directly controlled action game

**Status:** Closed for the pre-alpha, with the gaps listed under [Results](#results). Hero is in [`examples/hero`](../examples/hero), and its guide is [Hero](../docs/hero.md).

## Problem and goal

Goje's [project scope](../README.md) names 2.5D action and RTS-style games. The reference games so far cover the second half. The outpost and skirmish are command-driven, and Beacon is a 2D puzzle. Nothing yet shows a player steering one character in real time, fighting enemies with timing and positioning, in the isometric view, on desktop and in the browser. Without such a game, the engine's movement, collision, input, and camera features have not been tested against the demands of an action game: continuous analog input, short attacks, knockback, and a camera that follows.

M20 builds a small action game, **Hero**, and moves only the code it proves reusable into the engine. Its outcome is a playable arena with a win, a loss, and a restart, a replay of any run, and the list of engine gaps that building it exposed. The project is pre-alpha, so M20 adds no release or distribution work.

## Decisions for review

| Decision | Recommendation | Alternative and tradeoff |
| --- | --- | --- |
| Genre slice | A top-down action game in the existing isometric view. One hero fights waves of a few enemy kinds in one arena. | A side-view platformer. It needs gravity, jumping, and one-way platforms, which the 2.5D collision model from [M12](0013-m12-movement-and-collision.md) does not provide, and it is not what the project scope asks for. |
| Where the code lives | Write the game under `examples/hero` and extract an engine API only when a second use or an unavoidable platform detail justifies it. | Design an engine character controller first. It would commit to an API before any game has used it. |
| Determinism | Run the simulation in fixed-point at the fixed tick. Translate devices into per-tick commands at the input boundary, and record them with the existing [replay](../docs/replays.md) format. | Skip replays for this game. That would leave the first real-time game outside the guarantee that M14 and M16 gave the command-driven ones, and it would make bugs harder to reproduce. |
| Input | Keyboard, gamepad stick, and a touch stick with an attack button, all producing the same move vector and attack command. Apply a dead zone and clamp the vector length before the simulation sees it. | Support only keyboard and gamepad. The browser build would then be unplayable on a phone, which Beacon already supports. |
| Combat | A melee swing that tests a short-lived hitbox against enemy bodies once per swing, a dash with a cooldown and brief invulnerability, and knockback. Enemies chase with body-to-body blocking from [M13](0014-m13-crowds-authored-collision-and-combat.md). | Ranged combat first. The skirmish already has bolts, so melee tests the new timing problems: hit windows, cooldowns, and overlapping bodies. |
| Camera | Follow the hero with smoothing in the presentation layer only. The simulation never reads the camera. | Smooth the hero's position instead. That would make the simulation depend on frame timing and break replays. |
| Assets | Author the arena, tiles, sprite clips, and sounds with the existing browser editors, and fail the build if the editors cannot express something Hero needs. | Hand-write data files. That would hide gaps in the editors, which the project exists to provide. |

## Proposed design

### Simulation

The `arena` package owns the rules and has no dependency on a window, a clock, or a device. A tick takes the hero's command and returns nothing; the state is read through accessors, as the skirmish does. The state holds the hero and the enemies as `collide` bodies, and each has health, a facing, and a cooldown or invulnerability counter in ticks.

- **Move.** The hero moves by the clamped move vector times a fixed speed. Walls block it through the authored level's collision. Enemies block it, and it blocks them.
- **Attack.** An attack command starts a swing that lasts a fixed number of ticks. Only the ticks inside the hit window test the hitbox, which is a fixed arc in front of the facing, and an enemy takes damage at most once per swing.
- **Dash.** A dash command moves the hero a fixed distance over a few ticks along its facing, ignores damage for its duration, and then waits out a cooldown. A dash that would end inside a wall stops at the wall.
- **Enemies.** Each enemy kind has a speed, health, and contact damage. An enemy walks toward the hero by the shortest route through the level, and it takes knockback when hit. Routing reuses `grid.Router`, the engine's breadth-first search that the skirmish also uses, so Hero needs no new pathfinding. An enemy asks for a new route every 16 ticks, staggered by its ID, and when it reaches a waypoint.
- **Waves.** A wave starts when the previous one is cleared. The game is won when the last wave is cleared and lost when the hero's health reaches zero.

All tie-breaks, such as which enemy a swing hits first or which body moves first, use a stable order, so the same commands always give the same state hash.

### Presentation and input

The scene turns pointer, key, gamepad, and touch events into one move vector and the attack and dash commands for the next tick. A command that arrives between ticks applies once, not once for each catch-up tick. The camera follows the hero, and the sprite clip for a swing or a dash is chosen from the simulation state rather than the other way round. Sound cues come from simulation events. Pausing and focus loss stop the simulation and release held input.

### Replays

A run records its seed, level, and per-tick commands with the existing replay package. Playing the recording back must reach the same state hash on desktop and in the WebAssembly build.

## Delivery and acceptance

| Slice | Exit check |
| --- | --- |
| Simulation | Headless tests cover wall blocking and sliding, a swing that hits an enemy once, a swing that misses, knockback into a wall, a dash that stops at a wall, invulnerability during a dash, a crowd of enemies that never overlap or pass through walls, and a wave that completes and a hero that dies. |
| Determinism | A recorded run replays to the same state hash natively and as WebAssembly under Node, and a changed command changes the hash. |
| Input | A table test maps keyboard, stick, and touch input to the same commands, including dead zone, clamping, and one-shot commands across catch-up ticks. |
| Playable game | A native smoke and a Chromium smoke each win a round, lose a round, and restart. A touch smoke plays an attack and a dash. Both targets play audio cues and pass the focus-loss check. |
| Assets and build | The arena, tiles, sprite clips, and sounds come from the browser editors, and `goje build` packages Hero for desktop and web. |
| Regression | `make check`, the race tests, and the existing smokes still pass. |

## Results

Every slice has its check: the simulation, determinism, input, and scene tests run natively and as WebAssembly, `make smoke-hero` plays the native and Chromium builds and packages both, and `make check` passes. The checks differ from the table above in these ways:

- The Chromium smoke does not win a round, because the autopilot that wins runs only in the native smoke. A winning run is covered by the autopilot test and by the replay hashes under WebAssembly.
- The focus-loss check and real audio output are not smoked for Hero. The native smoke checks that every sound cue is requested, and the host's focus and audio behavior is covered by the Beacon smokes.
- The art, level, and sounds come from the editors' documents, driven by a test that fails when a file drifts, not from hand sessions in the browser. The editors expressed everything Hero needed except noise, so the swing and hit cues are short tone sweeps.
- No person has played Hero, so the difficulty was tuned with scripted players that stand in for one: 100 seeded runs each with an idle hero, a charger that never backs away, and three swinging players that back away after a swing and differ in swing range, retreat rate, and input lag. The first numbers let the best players win with 4.5 of 5 hearts left, so the last wave grew from eight to twelve enemies and spawns now come every 6 ticks. The charger and the idle hero always lose, the weakest swinging player wins 13 runs in 100, the middle one 48, and the two best 92 and 98 with about 2 and 3 hearts left. A first human playtest should check that curve.
- Hero uses only the existing engine, and it exposed three gaps. Beacon, the outpost, and Hero each pack their images into a launch image by hand, with the same drawing code and different gaps. `engine.Transition` hides its fields, so a test can see a restart only by counting factory calls. And the built-in font left thin marks after some strings in the browser. [RFC 0022](0022-m21-shared-game-plumbing.md) took the first and the last, and found the cause of the marks in WebGL multisampling.

## Out of scope

Platforming and gravity, multiplayer and online play, inventory, progression and saves, procedural levels, ranged and magic combat, a general character controller or entity framework, new editors, signing, staging, and release work. Anything Hero needs but cannot get from the engine goes into the list of gaps and is fixed only when it blocks the exit checks.

## Next milestone

M21 moves the plumbing that Hero and the games before it each wrote by hand into the engine, and fixes the font defect Hero found. See [RFC 0022](0022-m21-shared-game-plumbing.md).
