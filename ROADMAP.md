# Roadmap

This roadmap says where Goje is, what it still lacks, and the order in which the project proposes to build the rest. It is a plan, not a promise. A milestone becomes real when it has an [RFC](rfcs/) that the maintainers have reviewed, and the plan changes when a milestone teaches something. What the project knows it has not done, and what it believes without having checked, is tracked in the [gaps registry](gaps.md).

## How to read it

- A **phase** is a theme that takes several milestones. Phases 1 to 3 are done. Phases 4 onward are proposed.
- A **milestone** is a unit of work with one outcome that can be checked, in the style of the existing RFCs. Numbers from M24 on are provisional and may be reordered, split, or dropped.
- Each proposed milestone names what it adds, how the project will know it worked, and what it depends on. A milestone is not done until its checks run on both desktop and web, or the registry says which target is unchecked.
- Every milestone that needs a decision lists it under [Open decisions](#open-decisions) so that the decision is made once, in an RFC or an ADR, and not by accident in code.

## Principles that shape the order

- **Simulation is deterministic.** Anything that decides what happens runs in exact fixed-point arithmetic at a fixed tick, so a replay, a saved game, and an online match agree on every target. Presentation may use floating point, and it never feeds back into the simulation.
- **Desktop and web are equal targets.** Shared behavior is verified on both, and the shared engine has no desktop-only assumption.
- **Gamepads are first-class input.** The engine already reports gamepads on both hosts. Every system that takes player input from M39 on, and the action map of M43 in particular, must be playable with a gamepad as well as a keyboard, a pointer, or touch, and a menu must be reachable by one. A gamepad path is checked with synthetic state in tests and on real hardware in M52.
- **Games prove an API before the engine owns it.** M20 moved no code into the engine because no second game needed it. A system moves into the engine when a second game or an unavoidable platform detail justifies it.
- **Tools run in the browser and write plain files.** The editors export formats the runtime already reads, and a test or smoke keeps each pair in step.
- **Math comes before the systems that need it.** Physics, rotated drawing, steering, and animation all need vectors, angles, and transforms. Building them first avoids each system growing its own half.

## Where the project is

| System | State today | Gap to a general framework | Phase |
| --- | --- | --- | --- |
| Runtime and loop | Fixed tick, scenes, restart, headless stepping, desktop and web hosts, local diagnostics. | One active scene only; no scene stack or transitions. | 7 |
| Fixed-point math | `fixed.Num` with 8 fractional bits and the wider `Fine` for velocities, `Vec2`, `Vec3`, `Rect`, and the scalar and vector operations of [RFC 0025](rfcs/0025-m24-fixed-point-math.md), and `Angle` with deterministic trigonometry and rotation ([RFC 0026](rfcs/0026-m25-angles-and-trigonometry.md)), and a deterministic random number generator in `engine/rng` ([RFC 0027](rfcs/0027-m26-deterministic-random-numbers.md)). | No matrices. | 4 |
| Float math and coordinates | An isometric projection and a pan-and-zoom camera in `float64`. | No vector or matrix types, No transforms or layers in the canvas, and no render interpolation between ticks. | 4 |
| Rendering | Rectangles, lines, and nearest-neighbor image regions with a tint, depth-sorted by the game, one launch image. | No textured particles, no render targets, no shadows or lighting. | 5 |
| Animation | Sprite clips with frame durations and a player. | No events or hitboxes in clips, no state machines, no skeletal or blended animation. | 5 |
| Text and UI | A bitmap font, a font editor, menus, and HUD text. | No wrapping, alignment, or layout system; no non-bitmap fonts; no localization. | 5, 7 |
| Collision | Boxes, circles, and axis-aligned capsules with a vertical range, bodies with an overlap index, triggers, level-built worlds, collision layers and masks, and point, ray, sweep, and shape queries ([RFC 0034](rfcs/0034-m34-queries-and-shapes.md)). | No rotated shapes, no multi-hit casts, and no smooth sliding along a curve. | 6 |
| Physics | Kinematic movement and casts, plus the `dynamics` package: velocity, forces, impulses, mass, friction, bounce, gravity, stacks, sleep, and, with a `collide.Ground`, ramps, stairs, one-way ledges, and moving platforms. | No rotation, character controller, or continuous detection between moving bodies. | 6 |
| Navigation and AI | A breadth-first router on cardinal grids, weighted and diagonal routes, flow fields, and local steering for crowds, line of sight and fog, scripted enemies in each game. | No incremental field updates or reliable two-way doors, and no game besides the `crowd` fixture uses the new routes. | 7 |
| Entities and state | Each game holds its own structs. Replays, saves, and match logs have versioned formats. | No shared entity model, so snapshots are written by hand per game. | 7 |
| Input | Keyboard, pointer, touch, and gamepad state per tick. | No action map or rebinding; gamepads are checked only with synthetic state. | 7 |
| Audio | Overlapping cues, positional sound, looping music, a mixer, a sound maker, and a music score. | No buses or master volume, one ducking rule, and no noise in music scores. | 8 |
| Networking | Lockstep matches, a relay, live watching, rejoin, and match logs. | No rollback, no non-lockstep model, and desync reports only for the outpost. | 9 |
| Tools | Level Builder, Tile Maker, Pixel Art Maker, Sprite Clip Editor, Sound Maker, Font Editor. Video tools are not built. | Hot reload covers images, sprite clips, levels, and text, not sounds or code. | 8 |
| Build and release | `goje new`, `build`, `package`, signing, signed updates, installable web apps. | No Windows or Linux hardware checks, Safari or Firefox, notarization, installers, or a published release. | 10 |
| Mobile | Touch input works in the browser. | No native Android or iOS distribution. | 10 |

## Phase 1: Foundations (done, M1 to M11)

A runtime, a camera and picking, data-driven levels, and the first browser tools. The outcome was a courtyard that runs the same on desktop and web, built from files that the editors produce.

| Milestone | Outcome | RFC |
| --- | --- | --- |
| M1 | Runtime foundation for desktop and web, with headless stepping and diagnostics. | [0002](rfcs/0002-m1-runtime-foundation.md) |
| M2 | Camera, depth sorting, and picking in the isometric view. | [0003](rfcs/0003-m2-camera-depth-and-picking.md) |
| M3 | Data-driven levels and unit commands. | [0004](rfcs/0004-m3-levels-and-unit-commands.md) |
| M4 to M6 | Level Builder, custom tile art, and the Tile Maker. | [0005](rfcs/0005-m4-level-builder.md), [0006](rfcs/0006-m5-tile-art.md), [0007](rfcs/0007-m6-tile-maker.md) |
| M7 | Game projects and reusable playgrounds. | [0008](rfcs/0008-m7-game-projects.md) |
| M8 to M10 | Animated sprites, the Sprite Clip Editor, and the Pixel Art Maker. | [0009](rfcs/0009-m8-animated-sprites.md), [0010](rfcs/0010-m9-sprite-clip-editor.md), [0011](rfcs/0011-m10-pixel-art-maker.md) |
| M11 | Game audio and the Sound Maker. | [0012](rfcs/0012-m11-audio-and-sound-maker.md) |

## Phase 2: Simulation and play (done, M12 to M18)

Deterministic movement and collision, crowds and combat, an RTS command layer with replays, vision, and online lockstep play, then packaging and signed updates.

| Milestone | Outcome | RFC |
| --- | --- | --- |
| M12 | Movement and collision in fixed-point. | [0013](rfcs/0013-m12-movement-and-collision.md) |
| M13 | Crowds, authored collision, and combat. | [0014](rfcs/0014-m13-crowds-authored-collision-and-combat.md) |
| M14 | Text and HUD, RTS commands, and replays. | [0015](rfcs/0015-m14-text-rts-commands-and-replays.md) |
| M15 | Audio mixing, vision, and platform reach. | [0016](rfcs/0016-m15-audio-mixing-vision-and-platform-reach.md) |
| M16 | Online lockstep play. | [0017](rfcs/0017-m16-online-lockstep-play.md) |
| M17 | Versus play, music, authored vision, a font editor, and reach. | [0018](rfcs/0018-m17-versus-music-tools-and-reach.md) |
| M18 | Live matches and distribution. | [0019](rfcs/0019-m18-live-matches-and-distribution.md) |

## Phase 3: Proof and adoption (done, M19 to M23)

A rehearsal of the release path, the first directly controlled game, shared plumbing, a way to start a new game, and the browser checks for that game.

| Milestone | Outcome | RFC |
| --- | --- | --- |
| M19 | Release rehearsal, closed early for the pre-alpha. | [0020](rfcs/0020-m19-release-rehearsal.md) |
| M20 | Hero, a directly controlled isometric action game. | [0021](rfcs/0021-m20-action-hero.md) |
| M21 | `platform.Pack` and the browser text fix. | [0022](rfcs/0022-m21-shared-game-plumbing.md) |
| M22 | `goje new` and the first-game guide. | [0023](rfcs/0023-m22-start-your-own-game.md) |
| M23 | Hero's browser checks and CI for the new smokes. | [0024](rfcs/0024-m23-hero-browser-checks.md) |

## Phase 4: Math foundation (proposed)

Outcome: one reviewed vocabulary of numbers, vectors, angles, and transforms, in a deterministic fixed-point form for simulation and a floating-point form for presentation, so that later systems stop writing their own.

| Milestone | Adds | Evidence |
| --- | --- | --- |
| M24 Fixed-point scalar and vectors ([RFC 0025](rfcs/0025-m24-fixed-point-math.md)) | A decision on precision, since 8 fractional bits are coarse for velocities and angles. Then the scalar operations the games already hand-roll: square root, clamp, sign, minimum and maximum, modulo, linear interpolation, and multiply-then-divide without overflow. For `Vec2`: dot and cross product, length and squared length, normalize, perpendicular, lerp, and distance. A `Vec3` for ground position and elevation. `Rect` containment, union, intersection, and expansion. | Property tests against a high-precision reference, saturation and rounding tests, and a golden hash that is identical natively and as WebAssembly. Hero's and the skirmish's local helpers are replaced by the new API, and their golden hashes either hold or change on purpose. |
| M25 Angles and trigonometry ([RFC 0026](rfcs/0026-m25-angles-and-trigonometry.md)) | An angle type in binary units, deterministic sine, cosine, tangent, and arctangent (two-argument) from tables or integer iteration, rotation of vectors, and the direction of an angle. No call to the standard library's trigonometry in simulation code. | Error bounds measured against `math` over the full circle, identical results on every target, and a lint or test that keeps standard-library trigonometry out of simulation packages. |
| M26 Deterministic random numbers ([RFC 0027](rfcs/0027-m26-deterministic-random-numbers.md)) | A small seedable generator, with a documented state that goes into replays and saves, plus shuffle, range, and choice helpers. | A replay that spends random numbers replays exactly, and a changed seed changes the hash. |
| M27 Float vectors, matrices, and transforms ([RFC 0028](rfcs/0028-m27-presentation-math.md)) | Vector types and 2D affine transforms (the top rows of a 3 by 3 matrix) for presentation, with composition, inverse, and transform of a point and a direction. A 4 by 4 matrix waits for a 3D consumer. A transform with position, rotation, and scale. Named coordinate spaces, so that a world, ground, projected, logical, and screen position cannot be confused: typed conversions through the camera and the isometric projection, generalized beyond the 2:1 view. Interpolation, smoothstep, easing curves, Bezier curves, and spring smoothing. Color math: lerp, premultiplied alpha, and hue-saturation-value.  | A round-trip test for every conversion, picking checked through the new types, Hero's camera and slash drawing moved onto them, and a frame that is identical before and after, checked by a hash of every drawing call. |

Depends on: nothing outside the repository. M25 and M26 need the decisions in M24.

## Phase 5: Rendering and animation (proposed)

Outcome: drawing that a 2.5D action or strategy game needs without each game writing its own tricks.

| Milestone | Adds | Evidence |
| --- | --- | --- |
| M28 Drawing with transforms ([RFC 0029](rfcs/0029-m28-drawing-with-transforms.md)) | Rotated, flipped, and scaled images in the canvas, with a pivot, using M27's matrices on both hosts. A transform stack for groups. Layers with a stable order. Render interpolation between the last two ticks, which needs a way for a scene to learn how far the clock is between ticks, in both hosts. | Pixel checks on both hosts for each transform, smooth motion at a display rate above 60 Hz, and a benchmark that shows the cost of a batch of rotated sprites. |
| M29 Tilemaps, parallax, and culling ([RFC 0030](rfcs/0030-m29-tilemaps-parallax-culling.md)) | A tilemap renderer that draws only the visible chunks, parallax layers, and a culling helper for sprite lists. | A large map keeps its frame time within a budget recorded in the benchmark docs. |
| M30 Particles and effects ([RFC 0031](rfcs/0031-m30-particles-and-effects.md)) | A particle system for presentation, and a rule for effects that must not feed back into the simulation. Screen shake and flash through the camera. | A scene with thousands of particles stays within budget, and a drawn effect never changes a state hash. |
| M31 Animation systems ([RFC 0032](rfcs/0032-m31-animation-systems.md)) | Events and hitboxes in sprite clips, a clip state machine with transitions, and blended or layered playback. The Sprite Clip Editor edits the new data since M45. | Hero's swing hitbox comes from its clip, and the clip format version has a spec and a migration. |
| M32 Text and UI layout ([RFC 0033](rfcs/0033-m32-text-and-ui-layout.md)) | Wrapping, alignment, and a simple layout for panels and menus, a scalable text option beyond the bitmap font, and string tables for localization. | A menu in two languages with long strings, checked on both hosts. |
| M33 Lighting and shadows (optional) | Not built. No reference game asked for it: Beacon, the outpost, the skirmish, and Hero draw with flat colors, and Hero's only shadow is a translucent rectangle under each unit. | Recorded as not needed. A game that needs lighting opens a new milestone with its own RFC. |

Depends on: Phase 4, mainly M27.

## Phase 6: Physics (proposed)

Outcome: deterministic physics that grows from what the games already do, without taking an external engine whose floating-point results would differ by target.

| Milestone | Adds | Evidence |
| --- | --- | --- |
| M34 Queries and shapes ([RFC 0034](rfcs/0034-m34-queries-and-shapes.md)) | Ray casts, shape sweeps, and point queries against the existing world and bodies. Circles and capsules next to boxes. Collision layers and masks. | Hero's swing hitbox and the skirmish's bolts use the new queries, with replay hashes that hold or change on purpose. |
| M35 Dynamics ([RFC 0035](rfcs/0035-m35-dynamics.md)) | Velocity and acceleration with a fixed integrator, forces and impulses, mass, friction, restitution, and gravity along the vertical axis. A broadphase that scales to the crowds the benchmarks already measure, and sleeping for resting bodies. | Done: stacks of 12 stand, a bouncing ball matches a floating-point reference within 2%, and the 2,048-body benchmark has the same hash natively, in Node, and in Chromium at 1.5 ms awake ([measurements](docs/dynamics-performance.md)). |
| M36 Slopes, platforms, and moving ground ([RFC 0036](rfcs/0036-m36-slopes-platforms-and-moving-ground.md)) | Ramps and stairs through height data, one-way platforms, and moving platforms that carry bodies. | Done: the `terrace` fixture has a ramp, stairs, a one-way ledge, and a lift, and its headless tests and desktop and Chromium smokes pass. The terrain benchmark steps 2,048 bodies and 16 platforms in 2.7 ms in Chromium. |
| M37 Character controller (not built) | Not built. Only Hero has a character state machine: a dash with a cooldown, a swing that slows walking, a hurt window, and a knockback of enemies, all on `collide.World.MoveAmong`. The yard's scout only slides, and the terrace's scout only sets a velocity and jumps, so there is no second game with stepping, dashing, or coyote time to extract from. Stepping and sliding already live in M34 and M36 where any game can use them. | Recorded as not needed. A second game that needs a jump or a dash, with gravity or without, opens a new milestone with its own RFC, and the controller comes out of the two games' code. |
| M38 Joints and constraints (optional, not built) | Not built. No reference game has a tail, a rope, a tether, or a hanging object: Beacon, the courtyard, the skirmish, Hero, and the playground fixtures move bodies, carry riders, and push them apart, and none connects two bodies at a distance. A joint solver would also add iteration and ordering questions to the dynamics step with nothing to test it against. | Recorded as not needed. A game that needs a rope or a tether opens a new milestone with its own RFC, and the first joint is a distance joint built on M35's impulses. |

Depends on: M24 to M26 for vectors, angles, and random numbers. M34 needs M27 only for presentation of debug shapes. M35 depends on the precision decision in M24, because dynamics at 1/256 resolution may jitter.

## Phase 7: Gameplay systems (proposed)

Outcome: the structure that sits above movement and drawing, so that a game of a few thousand lines does not rebuild flow, input, AI, or state handling.

| Milestone | Adds | Evidence |
| --- | --- | --- |
| M39 Entity model ([ADR 0005](decisions/0005-keep-plain-structs-for-game-state.md)) | Decided: no entity and component store. The skirmish and Hero keep plain structs with stable IDs. The measured comparison is in the ADR: a snapshot is under 1% of a skirmish step, ID lookup is 2% of its profile, and separate arrays per field were slower than the array of units. | Done: the ADR records the decision and the numbers, and no game changes. |
| M40 Navigation ([RFC 0040](rfcs/0040-m40-navigation.md)) | Weighted and diagonal routes, flow fields for crowds, dynamic obstacles, and local steering and avoidance that stay deterministic. | Done: 128 agents cross a door of one tile and of two with a flow field and steering, and a field build on 128 × 128 and a 1,024-agent step are under the 4.2 ms budget in Chromium with hashes that match natively, in Node, and in Chromium ([measurements](docs/navigation-performance.md)). Two crowds in one door are not reliable ([G32](gaps.md)). |
| M41 AI structure (not built) | Not built. Two games have enemy AI, and they share almost nothing to extract. A skirmish guard has about a hundred lines of decisions: wake on sight or alarm, hunt the nearest scout, fall back or flank, return to its post, and obey an order. A Hero enemy walks toward the hero and is pushed for a few ticks when struck. Both already replay from their recorded inputs with pinned traces, so a decision can be replayed today, and the guards already take their perception from `engine/vision`. What remains in common is a repath timer offset by ID, which is a line of code. A state machine type would add bookkeeping to each game without removing any, and no game has behavior that wants a tree. | Recorded as not needed. A game with enemies of three or more behaviors that wants a shared debugging view, or a third game with AI, opens a new milestone with its own RFC, and the structure comes out of those games' code. |
| M42 Combat toolkit (not built) | Not built. The two games share health and a countdown, and little else. Both keep a health number and count a timer down to zero: a skirmish unit's weapon cooldown, and Hero's dash cooldown, swing, and hurt immunity. Everything else is in one game only. Projectiles are the skirmish's bolts, which `collide.World.Sweep` already moves and hits. Melee, the dash, the hurt window, the stun, and the knockback are Hero's, and use `collide.World.Query` and `MoveAmong`. Neither game has a status effect that lasts and stacks, or an ability that a player or an AI picks from a list. The damage rules differ in kind: a unit loses 10 health to every bolt, and Hero loses one health to the first enemy that touches it unless it is immune. A shared toolkit would hold a counter and a number. | Recorded as not needed. A game with status effects or abilities that a second game also wants, such as a poison, a slow, or a spell list, opens a new milestone with its own RFC, and the toolkit comes out of those games' code. |
| M43 Game flow and input ([RFC 0043](rfcs/0043-m43-game-flow-and-input.md)) | A scene stack and transitions, pause, an action map with rebinding that separates devices from intent, saved settings, and a title and options flow. Gamepads are bound, rebound, and used to move through menus and the options flow like any other device, and are checked against real hardware. | Done: Hero has a title, a pause menu on a scene stack, and an options screen that rebinds its actions from a keyboard or a gamepad, and the bindings and language survive a restart on desktop and a reload in Chromium. A gamepad-only session through the title, pause, and options replays in a test; the session is synthetic, and a real pad is M52's. See [RFC 0043](rfcs/0043-m43-game-flow-and-input.md). |

Depends on: Phases 4 and 6 for steering and the combat queries. M39 should come before M41 to M43 so they share one state model.

## Phase 8: Content tools and pipeline (proposed)

Outcome: authoring that matches what the runtime can now do, with fewer manual steps between an editor and a game.

| Milestone | Adds | Evidence |
| --- | --- | --- |
| M44 Pixel Art Maker and Tile Maker ([RFC 0044](rfcs/0044-m44-pixel-art-and-tile-makers.md)) | Layers, palettes, onion skinning, and an animation timeline; autotiling in the Tile Maker. | Done: the Pixel Art Maker has layers, a palette, onion skinning, and a timeline, saves a project file, and exports a sprite sheet and clips that play in the beacon and the courtyard with no hand edit, and the Tile Maker draws a set of 16 autotiling ground tiles that the playground draws from, each with a Chromium smoke and a round trip on desktop and web. See [RFC 0044](rfcs/0044-m44-pixel-art-and-tile-makers.md). |
| M45 Sprite Clip Editor and Level Builder ([RFC 0045](rfcs/0045-m45-clip-editor-and-level-builder.md)) | Hitbox and event editing for M31, elevation and height data for M36, layers, and reusable prefabs in levels. A new level format version with a spec and a migration. | A level and a clip authored only in the editors drive a game's collision and combat. Done: the Level Builder edits ground, layers, and prefabs, the Sprite Clip Editor edits events and hitboxes, and the terrace and Hero play what the editors wrote on desktop and web. See [RFC 0045](rfcs/0045-m45-clip-editor-and-level-builder.md). |
| M46 Sound and music tools ([RFC 0046](rfcs/0046-m46-sound-effects-and-ducking.md)) | A noise waveform and simple filters in the Sound Maker, closing the gap that Hero's cues exposed, and buses or ducking in the mixer. | The swing and hit cues of Hero are redone with noise, and the mixer smoke covers the new behavior. Done: noise and filters in the Sound Maker, a ducking rule in the mixer on both hosts, and Hero's swing and hit cues made from noise. See [RFC 0046](rfcs/0046-m46-sound-effects-and-ducking.md). |
| M47 Asset pipeline ([RFC 0047](rfcs/0047-m47-asset-pipeline.md)) | A versioned build step that packs images with `platform.Pack`, validates every file, and reloads a changed asset in a running game. | Editing a file in a running game shows the change without a restart, on both targets. Done: `assets.json`, `goje assets` and `goje dev`, a watcher, and `Tick.SetImage`, with Hero reloading its art in a running game on desktop and in Chromium. See [RFC 0047](rfcs/0047-m47-asset-pipeline.md). |
| M48 Video tools ([RFC 0048](rfcs/0048-m48-video-tools.md)) (not built) | Not built. No reference game, editor, or milestone asks for them. Bug reports are served by replays and, from M49, a diagnostic report, which are smaller and exact, and a trailer is served by the recorder of the operating system or the browser. A frame export from a replay would be the first step if a game needs a deterministic trailer. | Recorded as not needed. A game that needs a trailer at a fixed frame rate, or a bug that a replay and a report cannot reproduce, opens a new milestone with its own RFC. |

Depends on: the features each tool edits, so M44 and M45 follow Phases 5 and 6.

## Phase 9: Networking and multiplayer (proposed)

Outcome: online play that fits action games as well as strategy games.

| Milestone | Adds | Evidence |
| --- | --- | --- |
| M49 Desync tools ([RFC 0049](rfcs/0049-m49-desync-tools.md)) | Snapshot comparison that names the first differing field, replay bisecting, and a diagnostic report a player can send. | An injected divergence is located to a tick and a field, not only detected. Done: field walkers, a per-tick trace, a report that two players can compare, and `cmd/desync`, which located an injected divergence in the outpost to its tick and field on the native host and in Chromium. See [RFC 0049](rfcs/0049-m49-desync-tools.md). |
| M50 Rollback for action games ([RFC 0050](rfcs/0050-m50-rollback.md)) | Snapshot and restore of a whole game and input prediction, for games where lockstep delay feels slow. Needs M39's state model and deterministic physics. | Two peers on a simulated slow link play Hero's rules without visible stalls and end in identical hashes. Done: a rollback session, a two-hero arena with a snapshot, and a simulated slow link on which two peers play 3,600 ticks of Hero's rules with no stall within the window and end in the hash of a run that had every input. See [RFC 0050](rfcs/0050-m50-rollback.md). |
| M51 Hosting and matchmaking ([RFC 0051](rfcs/0051-m51-hosting-and-matchmaking.md)) | A relay that can be run by a studio, rooms, and a simple matchmaking option, with limits and abuse handling. | A load test and a security review of the relay. Done: per-address limits and blocking, quick match, TLS, an admin view, a container image and a hosting guide, a load tool, and a security review with its findings fixed. The load test carried 500 rooms at 60 messages per second with a 10 ms 99th percentile and no loss, but not the 1,000 rooms the evidence named. See [RFC 0051](rfcs/0051-m51-hosting-and-matchmaking.md). |

Depends on: Phases 4 to 7, and the lockstep work of M16 to M18.

## Phase 10: Platforms and first stable release (proposed)

Outcome: the checks that the pre-alpha deferred, and the work to hand the framework to people other than its authors.

| Milestone | Adds | Evidence |
| --- | --- | --- |
| M52 Verification on real systems ([RFC 0052](rfcs/0052-m52-verification-on-real-systems.md)) | The deferred checks of the registry: Windows and Linux on hardware with their first-run prompts, Safari and Firefox, a touch device, an installed web app window, a real gamepad, and a second maintainer following the release runbook. | Gaps G1 to G4 and uncertainties U4 to U6 are closed or accepted with reasons. Done in part: the browser smokes pass in Firefox and WebKit, there are system reports for the web and the desktop, the pinned hashes hold on linux/amd64, and a field runbook with a release gate lists what needs a person with a device. G3 and U6 are partly closed, and G1, G2, G4, U4, and U5 are accepted until a person runs the runbook. See [RFC 0052](rfcs/0052-m52-verification-on-real-systems.md). |
| M53 Native mobile ([RFC 0053](rfcs/0053-m53-native-mobile.md)) (not built) | Not built. The installable web app already reaches a phone, no game or player has shown that it falls short, and the touch layout is not yet measured on a real phone (U4). The first step, if it falls short, is a web view wrapper, measured against the web app on the same phone. | Recorded as decided. A phone run through the verification runbook that shows what the web app cannot do, a studio that needs a store listing, or a maintainer with a phone and its SDK opens a new milestone with its own RFC. |
| M54 Signing and installers ([RFC 0054](rfcs/0054-m54-signing-and-installers.md)) | Notarization on macOS, Authenticode on Windows, installers, and installation of a verified update. | A clean machine installs, updates, and removes a game with no warnings that the project cannot explain. Done in part: an installer for each desktop system (a `.dmg`, an Inno Setup installer, and a `.deb`), signing and notarization scripts that stay off without secrets, `goje package -after-build` so signed files go into the signed archives, and `goje update -install`, which replaces an installed game with a way back. The `.deb`, the disk image, ad hoc signing, and the update were run here. No signing identity or clean machine exists, so signing, notarization, the Windows installer, and the clean-machine evidence are the gate (G43). See [RFC 0054](rfcs/0054-m54-signing-and-installers.md). |
| M55 API stability and release ([RFC 0055](rfcs/0055-m55-api-stability-and-release.md)) | A stability policy for the public packages, a list of what is internal, a published release version, and a production update channel. `goje new` works without `-replace`. | Gaps G13 and uncertainties U8 and U9 are closed, and a release passes the go or no-go list. Done in part: a stability policy with three package tiers, a tier test, `make api-check`, `goje new` that writes Goje's own minimum Go version, a post-publish check rehearsed against a local mirror, and the go or no-go list, which says go for a `v0.1.0` preview once CI is green and the maintainer confirms no private security report, and no-go for `v1.0.0`. Nothing is tagged or published, so G13 and U9 are planned for the release and U8 is closed. The production channel is a guide for studios, and none is enabled (G44). See [RFC 0055](rfcs/0055-m55-api-stability-and-release.md). |
| M56 Docs and examples ([RFC 0056](rfcs/0056-m56-docs-and-examples.md)) | A tutorial series that builds a small game step by step, a gallery of the reference games, and API documentation checked for completeness. | A person who has not seen the code finishes the tutorial, and the time they took is recorded. Done in part: a six-lesson tutorial whose steps are programs that CI builds and whose snippets are checked, a gallery of twelve entries with images made by a script, and an API documentation check that fails for an undocumented Stable or Preview package. The trial was run by an assistant given only the documentation, and its ten findings are fixed. No person has finished the tutorial yet, so the evidence is met in part (G45). See [RFC 0056](rfcs/0056-m56-docs-and-examples.md). |

## Open decisions

| Decision | Needed by | Why it is open |
| --- | --- | --- |
| ~~How many fractional bits `fixed.Num` should have, or whether to add a second, wider type.~~ Decided in [RFC 0025](rfcs/0025-m24-fixed-point-math.md): `Num` stays, and `Fine` carries velocities. | M24 | At 1/256, a speed of one tile per second at 60 ticks is under 5 units a tick, and angles and slopes lose precision. A wider type costs range and breaks existing golden hashes, but it is cheaper to change now than after physics. |
| ~~Whether floating-point math lives in the engine package, in a new package, or per host.~~ Decided in [RFC 0028](rfcs/0028-m27-presentation-math.md): `engine/gmath`, with `float64`. | M27 | Presentation code uses `float64` in the camera and `float32` in the canvas. One choice would remove the conversions. |
| ~~Whether Goje needs an entity and component model.~~ Decided in [ADR 0005](decisions/0005-keep-plain-structs-for-game-state.md): no. | M39 | A shared model would move the per-field snapshot code, not remove it, and the benchmarks showed no storage cost to win back. |
| Whether to build physics in-house or port a deterministic design. | M34 | A floating-point engine cannot give identical results on every target. An in-house design in fixed-point can, and it is a large piece of work. |
| ~~Whether Android and iOS are in scope.~~ Decided in [RFC 0053](rfcs/0053-m53-native-mobile.md): not now. | M53 | Native distribution is out of scope until a real phone shows that the installed web app falls short. |
| ~~Whether video tools are needed.~~ Decided in [RFC 0048](rfcs/0048-m48-video-tools.md): not needed until a game asks. | M48 | They are optional. A reference game should ask for them before the project builds them. Lighting (M33), the character controller (M37), joints (M38), an AI structure (M41), and a combat toolkit (M42) were decided: not needed until a game asks. |

## Keeping this current

When a milestone starts, its RFC replaces its row's summary with a link, as the done phases show. When one finishes, move the unresolved parts of its results into the [registry](gaps.md) and update the system table above. When a decision in the last table is made, link the ADR or RFC that made it. Reordering is expected; record why in the RFC that moves a milestone.
