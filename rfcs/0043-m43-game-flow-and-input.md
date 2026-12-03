# RFC 0043: M43 — Game flow and input

**Status:** Implemented in [`engine/flow`](../engine/flow/flow.go), [`engine/action`](../engine/action/action.go), and [Hero](../examples/hero/screens.go), to [the specification](../specs/game-flow-m43.md). See [Results](#results).

## Problem and goal

A Goje game is one scene that the runtime updates. [Hero](../examples/hero/game.go) and the [outpost](../cmd/playground/outpost.go) each build a pause menu, a language switch, and their own mapping from keys, pad buttons, and touches to what the player means, inside that one scene. Nothing lets a player rebind a button, nothing keeps a setting between runs, a title screen is a second program, and each game's gamepad code is its own ([gap G30](../gaps.md)). The ROADMAP's principle is that gamepads are first-class input, and this milestone is where that becomes something a player can use.

The goal is a scene stack with pause and options screens, an action map that separates devices from intent and can be rebound, settings that survive a restart, and a title and options flow, on desktop and web, with the gamepad reaching every one of them. The roadmap's evidence is a game with a pause menu, rebinding that survives a restart, and a recorded real-gamepad session replayed in a test. The last part needs hardware that this project's builds do not have, and the RFC says what it delivers instead.

## What the milestone adds

- **A stack of scenes that is itself one scene.** `engine/flow` gives a game a `Stack` that implements `engine.Scene`. Screens push, pop, and replace one another inside it. The runtime, the replay recorder, and the hosts see one scene, so none of them changes.
- **An action map.** `engine/action` turns `engine.Input` into named actions: buttons with held, pressed, and released, and axes with a vector. Each action has bindings from the keyboard and from a pad. A game reads actions and never a key.
- **Rebinding.** The map can replace, add, and remove a binding, a capture helper waits for the next press, and the bindings encode to bytes for the store.
- **Settings.** A game keeps its settings in the existing [`platform.Store`](../platform/store.go), which already has a desktop file store and a browser local-storage store, behind a checked envelope. No host changes.
- **A reference flow.** Hero gets a title screen, a pause overlay on the stack, and an options screen with the language and its bindings, all reachable with a keyboard, a pad, or a pointer.

## Decisions

| Decision | Direction | Consequence |
| --- | --- | --- |
| Where the stack lives | In a scene, not in `engine.Runtime`. `flow.New(root)` returns an `engine.SceneFactory` for a scene that holds a slice of `flow.Scene` values. | `replay.Record`, `replay.Play`, `Hasher`, and `Snapshotter` wrap one scene and keep working. A stack in the runtime would let a pushed scene step outside the recorder. |
| Stack scenes | `flow.Scene` is `engine.Scene` with `Update` returning a `flow.Result` instead of an `engine.Transition`. A result pushes a scene, pops the top, replaces the top, or passes an `engine.Transition` through to the runtime. | A pause menu is a scene that pops itself, and a title screen replaces itself with the game. A scene that needs `engine.Restart` returns it through the stack. |
| Update and draw | Only the top scene updates. Drawing starts at the lowest scene in the run of scenes that say they are transparent, so a pause menu is drawn over the frozen game. | Pausing needs no flag in the game. The game below does not tick, so a pause is free of timers and replays. |
| State and replays | The stack's hash combines the depth and the hash of each scene that has one. Its snapshot is the bottom scene's, and a restore pops back to it. | A game is saved and replayed from its root. Screens above it hold no game state. |
| The action map | `action.Map` is built from action definitions with default bindings and updated once per tick with the input. A button source is a key, a pad button, or a stick direction past a threshold. An axis has four directions that take sources and an analog stick. | A game says "attack" and not "space". The default map has to give Hero its present commands, tick for tick. |
| Edges | The map remembers which pad buttons were down at the previous tick and reports a press when one goes down, and takes keys' edges from `Input.Pressed`. A catch-up tick sees the same pad state as the first one, as Hero's own code already assumes. | `Map` has state: the previous pad state. It joins the owner's hash and snapshot through `AppendState` and `LoadState`. |
| Which pad | The first connected pad, as in Hero's code. | One player per map. A game with several players makes a map for each pad slot. |
| Devices that rebind | Keys and pad buttons and stick directions. The pointer and touch stay with the game, as touch buttons are layout, not bindings. | The reserved sources are Escape and the pad's Start button, so that a player cannot bind away the way out. |
| Capture | `action.Capture` is a state machine the options screen updates each tick. It returns the first key or pad button pressed, cancels on Escape or the pad's East button, and waits for every button to be released before it starts so that the press that opened the screen is not captured. | Rebinding works from a pad. |
| Conflicts | Binding one source to two actions is allowed. `Map.Conflicts` lists the actions that share a source, and the options screen shows them. | No surprise swapping. A player who wants a source to do two things can do it. |
| Encoding | `Map.AppendBytes` writes a versioned, canonical form, and `Map.Load` reads it back against the map's own definitions, rejecting names that are not defined and keeping the defaults of actions that are missing. | A settings file from an older build of a game loads, and a corrupt one is refused and the defaults are used. |
| Settings storage | `platform.Store` under a key `settings`, with the bytes inside `save.Encode`, so a damaged value is detected. A missing or damaged value means defaults. A store that cannot open means a game that plays without saving. | Rebinding survives a restart on both hosts with no new host code. |
| Replays and bindings | A recording is the raw input of the session. It plays back only under the bindings it was made with, so a game puts `Map.AppendBytes` into the `replay.Meta` content hash when the bindings are not the defaults, and keeps those bytes with the recording. A recording made under other bindings fails with `ErrContentMismatch`. | It is correct and a little rigid. A player who rebinds cannot replay old recordings unless the game keeps the bindings that go with each. Gap G34 records it. |
| Gamepad menus | `ui.Menu` already moves with the D-pad and stick, activates with the south button, and cancels with the east button. Options and title screens use it. | The menu path needs no new input code. |
| Hero | Hero's `control.Controls` reads keys and buttons through an `action.Map` with the default bindings, and keeps its touch layer. Its traces and recorded runs stay as they are. | Hero is the reference. The outpost keeps its own controls, and the gap list says so. |

## Plan

1. [`specs/game-flow-m43.md`](../specs/game-flow-m43.md): the stack's order of calls, the map's sources and edges, the capture state machine, the encoding, the settings envelope, the limits, and the errors.
2. `engine/flow`: `Stack`, `Scene`, `Result`, with tests for the order of `Enter`, `Update`, `Draw`, and `Exit`, for transparent drawing, and for an `Enter` that fails.
3. `engine/action`: `Map`, `Source`, `Capture`, and the encoding, with tests against Hero's present command rules, edges across catch-up ticks, rebinding, reserved sources, and damaged encodings.
4. Hero: a title scene, a pause overlay, an options scene with language and bindings, and saved settings, with its pinned traces, recorded runs, and smokes unchanged or changed on purpose.
5. Persistence checks: a test that writes the settings through the host's own file store and reads them with a new world, and a Chromium smoke that rebinds the attack key and reloads the page. The tests drive the options screen with a gamepad.
6. A replay test of a recorded pad session: `testdata` holds a session of `engine.Input` values with a pad, and a test plays it into Hero and compares the final trace. Until the session is recorded on a real pad, the file is built from the standard layout and the test says so.
7. The guide, `docs/game-flow.md`, with the stack, the map, rebinding, and settings.

## Evidence required

- **Stack.** Scenes enter, update, draw, and exit in the documented order for push, pop, replace, and a pass-through restart, and a failed `Enter` leaves the stack as it was. A recorded run of a game that pauses replays to the same hash, and a pause does not advance the game below.
- **Map.** The default map gives Hero the commands that `control.Controls` gives for 10,000 random inputs, with keys, one pad, and the d-pad and stick together, and Hero's pinned traces and recorded runs do not change.
- **Edges.** A pad press is reported once across several catch-up ticks that see the same state, and a release is reported once.
- **Rebinding.** Rebinding an action changes the sources that trigger it and no others. A reserved source is refused. Capture ignores the press that opened the screen, returns the first key or pad button, and is cancelled by Escape and the east button.
- **Persistence.** A rebound key and the language survive a new world reading the desktop file store and a reload of the page in Chromium. A damaged settings value gives the defaults and a note in the log.
- **Gamepad.** The title, pause, and options screens and a rebind can be completed with synthetic pad input alone, in a test.
- **Replays.** A session recorded under rebound keys replays under them, and fails with `ErrContentMismatch` under the defaults.
- **Real pad.** The synthetic session replays in a test. A session from a real pad is not in this milestone: no pad is available to the builds that verify it. [U5](../gaps.md) stays open and [M52](../ROADMAP.md) owns it.
- Every M1 to M42 test and pinned trace is unchanged.

## Results

Measured on the implementation, with the packages' tests, `make smoke-hero`, and the lint and vet checks.

- **Stack.** The tests cover the order of `Enter`, `Update`, `Draw`, and `Exit` for push, pop, and replace, drawing through a transparent screen and not through an opaque one, a failed `Enter` on push and on replace, the depth limit, popping the only scene, a restart through the stack, and the hash. A session that pauses records and replays through `replay.Record` and `replay.Verify`.
- **Map.** Hero's default map gives the same command and the same previous pad buttons as its old mapping for 10,000 random inputs with keys, two pads, and sticks. Hero's golden hash and recorded runs did not change. A pad press is reported once across repeated ticks of one state, and a second button pressed over a held one is a press.
- **Rebinding.** Binding changes only its action, refuses Escape, Start, and an empty source, and refuses a ninth source. Capture ignores the opening press, takes the first key or pad button, ignores Start, and is cancelled by Escape and the east button. The bindings round trip, every truncation and a wrong version are refused with the map unchanged, and an action the data does not name keeps its default.
- **Gamepad.** A test goes from the title through the pause menu and the options to a rebind of the swing button, and then backs out, with no device but a gamepad. The next game and the paused one both swing with the new button and not the old one. A gamepad-only session through the title and pause replays, and fails with `ErrContentMismatch` under other bindings. The session is built from the standard layout, not captured from a device.
- **Persistence.** Settings written through `platform.NewStore` on desktop are read by a new world. A flipped byte, a cut value, and a missing value give the defaults. The Chromium smoke rebinds the swing to F, checks that local storage has the settings, and reloads: F swings and Space does not.
- **Smokes.** `make smoke-hero` passes: the native smoke, which now starts from the defaults and no store so that it neither reads nor leaves settings, the web smoke, which opens on the title, the rebind smoke, the autopilot, and the release checks.

What the work changed in the design:

- **The settings need no new host code.** `platform.Store` already had a desktop file store and a browser local-storage store, so the RFC's storage row follows from it, and no `engine.Storage` interface was added.
- **Axes are made of buttons.** An axis of four directions with their own sources made rebinding two kinds of thing. An axis now names four button actions, so only buttons are rebound and the options screen lists one kind of item.
- **Pressed is per source.** The old mapping pressed attack when any one of its buttons went down, even over another that was held, and the map does the same, so the default map reproduces it.
- **Default bindings keep the old content.** A recording's content leaves the bindings out when they are the defaults, so every recording made before bindings could change still plays.
- **A rebind applies at once.** A game reads a copy of the bindings, so that its edges are its own, and the options screen loads the new bindings into the paused game's copy, which keeps what the copy remembers of held buttons.
- **A pointer that moved selects an item.** The smoke's last touch left the pointer where the larger pause menu opens, and the menu selected the item under it. The smoke parks the pointer first. A game with touch and a menu has the same effect for a player.
- **The title is state outside the stack.** A restart builds a new stack from the same root, so the title is shown once per `newFlow`, and a replay builds its own and shows it again.

## Risks and open questions

- **One pad per map, first pad wins.** A second player's pad is ignored by a map. A local multiplayer game needs one map per slot, and the guide says so, but nothing tests it.
- **Replays and bindings.** The recorded input depends on the bindings. The RFC's rule is safe and awkward. The alternative is to record intent, which means a new replay format, and that is out of this milestone.
- **Edges depend on a previous state.** A scene that has a map must snapshot the map's state, or a restore in the middle of a held button reports a spurious press.
- **A stack in a scene hides depth from the runtime.** A scene that wants a runtime transition has to return it through the stack, and the stack's tests cover that.
- **Real hardware.** The milestone cannot show that a particular pad's buttons arrive in the standard layout, which is the host's job and the subject of M52.
- **Touch is not rebindable.** Touch buttons are a layout. A game that wants configurable touch controls does that itself.

## Out of scope

- A new replay format that records intent, and playback under any bindings.
- Rebinding the pointer, touch, or analog sticks as axes of other actions.
- Several local players in one map, and per-pad bindings.
- Cloud settings, profiles, and anything beyond the existing local store.
- Moving the outpost onto the new map and stack.
