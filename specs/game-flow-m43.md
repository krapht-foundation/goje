# M43 game flow and input

This is the behavior of the [M43 RFC](../rfcs/0043-m43-game-flow-and-input.md). It adds `engine/flow` and `engine/action`, and uses [`platform.Store`](../platform/store.go), [`save`](save-v1.md), and [`ui.Menu`](../ui/ui.go) as they are. `engine.Runtime`, the hosts, and the replay format do not change.

## Scope and ownership

Goje owns the order in which a stack calls its scenes, the sources and edges of an action map, the capture and encoding of bindings, and the checks on a settings value. The game owns its scenes, its actions and their defaults, its settings, its text, and when to save.

## The stack

- `flow.Scene` has `Enter() error`, `Update(engine.Tick) (flow.Result, error)`, `Draw(engine.Canvas)`, and `Exit()`, with the lifecycle rules of `engine.Scene`: `Exit` is called only after a successful `Enter`.
- `flow.Factory` is `func() flow.Scene`. `flow.New(root flow.Factory) engine.SceneFactory` returns the factory of one `engine.Scene`, the stack. The stack's `Enter` enters the root. A failed `Enter` of the root fails the stack's `Enter`.
- A `flow.Result` has one of: nothing, `flow.Push(factory)`, `flow.Pop()`, `flow.PopWith(value)`, `flow.Reset(factory)`, `flow.Replace(factory)`, or `flow.Engine(transition)`, which the stack returns from its own `Update` as the `engine.Transition` it gives the runtime. `Engine(engine.Restart())` makes a new stack from the same root. `flow.Top(scene)` returns the screen on top of a stack made by `New`, and nil for any other scene, so that a test can tell which screen a game is on.
- `Update` calls the top scene only, with the same `engine.Tick`. Then it applies the result before the next call:
  - *Push* creates the scene and calls its `Enter`. If `Enter` fails the stack is unchanged and `Update` returns the error. A stack has at most 8 scenes, and a ninth push is the error `flow.ErrDepth`.
  - *Pop* calls the top scene's `Exit` and removes it. Popping the only scene is `flow.ErrEmpty`.
  - *PopWith(value)* is *Pop*, and then calls `Returned(value)` on the scene that is now on top, after the popped scene's `Exit`, when that scene implements `flow.Receiver`, an interface with `Returned(value any)`. A scene without it ignores the value, a plain *Pop* calls nothing, and `PopWith` on the only scene is `flow.ErrEmpty`. The stack keeps neither the value nor its type, does not hash it, and does not snapshot it; the receiving scene keeps what it needs in state it hashes. `Restore` pops scenes without calling `Returned`.
  - *Reset(factory)* enters the new scene first, and only if that succeeds calls `Exit` on every scene from the top down and leaves the new scene as the only one, so a failed `Enter` leaves the stack as it was. The new scene is the root afterwards: the depth is 1, the hash is that of a stack of it alone, and `Snapshot` and `Restore` are its own. `Engine(engine.Restart())` still builds a stack from the factory that `New` was given.
  - *Replace* enters the new scene first, and only if that succeeds calls `Exit` on the old top and puts the new one in its place.
- `Exit` of the stack calls `Exit` on every scene from the top down.
- A scene may implement `Transparent() bool`. `Draw` finds the lowest scene such that every scene above it is transparent, and draws from it up to the top, each once, with the same canvas.
- `StateHash` mixes the depth with the hash of each scene in the stack that implements `engine.Hasher`, from the bottom up. A stack of scenes with none hashes only its depth.
- `Snapshot` and `Restore` are the root's. They return an error when the root does not implement `engine.Snapshotter`. `Restore` restores the root and then pops every scene above it, calling `Exit` on each. A failed `Restore` leaves the stack as it was.
- `Update` and the other calls are from the game loop only. A scene must not call the stack.

## The action map

- `action.New(defs []action.Def)` builds an `action.Map`. A `Def` is a button or an axis. A name is 1–32 bytes of `[a-z][a-z0-9_]*`, a map has at most 64 actions, and `New` refuses a malformed or repeated name, an invalid or reserved default source, and an axis that names an action that is not a button.
- A *source* is a key (one bit of `engine.Keys`), a pad button (one bit of `engine.GamepadButtons`), or a stick direction (a stick and left, right, up, or down). `action.Key`, `action.PadButton`, and `action.StickDir` make one, and the zero `Source` reads nothing.
- A *button* action has up to 8 sources. In a tick it is:
  - *held* when any source is down;
  - *pressed* when any source went down in this tick, so a second source pressed while the first is held is a press;
  - *released* when it was held at the previous tick and is not now.
  A key is down when it is in `Input.Held`, and went down when it is in `Input.Pressed`, so a tap shorter than a tick is a press. A pad button is down when the first connected pad has it, and a stick direction is down when the stick passes 64 of 127 that way. Their edges are against the map's remembered state of the previous tick.
- An *axis* action names four button actions, for left, right, up, and down, and a stick: none, left, or right. Rebinding the four buttons moves the axis. Its value is a `fixed.Vec2` with each component in the range −1 to 1, left and up negative, from the first of these that is not zero:
  1. the key sources of the four buttons, where opposing keys cancel;
  2. the stick, each axis scaled by dividing by 127;
  3. the pad-button and stick-direction sources of the four buttons, where opposing ones cancel.
- With no connected pad the pad state is zero.
- `Map.Update(in engine.Input)` reads one tick and then remembers that tick's keys, pad buttons, and stick directions. `Map.Button(name)` and `Map.Axis(name)` return the results of the last `Update`, and the zero result for an unknown name. `Map.Pad()` returns the gamepad that was read.
- `AppendState(dst)` and `LoadState(data)` write and read the remembered state: 7 bytes, then 8 bytes for the `MoreKeys` that are down while one is, then, only while the repeat counter of an action with `Def.Repeat` is running, the marker byte 1 and a 16-bit little-endian counter for each such action in definition order. `Def.RepeatsOnly` is configuration that changes which tick reports `Repeated` and not these bytes. A state without repeating actions has the bytes it had before they existed. `LoadState` refuses data of another length, a state of empty counters, and counters for a Map that has no repeating action. A scene that has a map and takes snapshots includes this state.
- `Map.Clone()` returns a map with the same definitions and bindings and no remembered state.

## Rebinding

- `Map.Buttons()` lists the button actions in definition order and `Map.Sources(name)` returns a button's current sources. Only buttons are rebound. An axis follows its four buttons.
- `Map.Bind(name, index, source)` replaces the source in slot `index` of a button, or adds it when `index` is one past the last slot. `Unbind(name, index)` removes one. `Reset(name)` and `ResetAll()` restore the defaults, and `IsDefault()` reports whether all are.
- `action.ErrReserved` is returned for the key Escape, the pad's Start button, and a source that reads nothing. `action.ErrUnknown` is returned for an unknown action or slot, and for an axis. `action.ErrFull` is returned when a button has 8 sources.
- `Map.Conflicts(source)` lists, in definition order, the buttons that have the source. Binding one source to two actions is allowed.
- `Source.Label()` returns an English name such as `Key Space`, `Pad South`, or `Left Stick Up`. A game that is translated writes its own.
- `action.Capture` waits for one source. `Capture.Update(in)` returns the source and a state of `Waiting`, `Captured`, or `Cancelled`. It stays `Waiting` until a tick in which no key is held and no pad button is down, so that the press that opened the screen is not taken. After that, the lowest key in `Input.Pressed`, or else the lowest pad button that was not down at the previous tick, is captured. Escape and the pad's East button cancel. Start is ignored. Stick directions are not captured. After it returns `Captured` or `Cancelled` it returns `Cancelled`.

## Encoding and settings

- `Map.AppendBytes(dst)` writes the bindings of the button actions in a canonical form: the version byte 1, the number of buttons as a `u16`, and for each in definition order its name's length as a byte, the name, its number of sources as a byte, and for each source a kind byte (1 key, 2 pad button, 3 stick direction) and a `u32` value, which is the bit index of a key or a pad button and `stick·4 + direction` for a stick direction. All integers are little endian. Two maps with the same bindings give the same bytes.
- `Map.Load(data)` reads them. It refuses an unknown version, a name that the map does not define or that the data names twice, a source that is invalid or reserved, more than 8 sources, truncated data, and trailing bytes, and then leaves the map unchanged. A button the data does not name keeps its default.
- A game saves its settings as `save.Encode(meta, payload)`, where `meta.Game` is its name and `meta.Content` is `replay.ContentHash` of its button names, and `payload` is its own settings followed by `Map.AppendBytes`. It writes the result with `Store.Put` under the key `settings`.
- A game loads them in its setup, before it builds its scene factory: `Store.Get`, `save.Decode`, `Meta.Check`, and its own parse. A missing value, a damaged value, and a value for other content all mean the defaults, and the game logs the last two. A store that does not open means no saving.
- A recording is the raw input of a session, so it replays only under the bindings it was made with. A game whose bindings are not the defaults puts `Map.AppendBytes` into the content hash of its `replay.Meta`, and a game with the defaults leaves it out, so that recordings made before bindings could change stay valid. Playing a recording back under other bindings fails with `replay.ErrContentMismatch`.

## Limits and errors

- A stack has at most 8 scenes. A map has at most 64 actions, and a button at most 8 sources.
- The settings value is at most `platform.MaxStoreValueSize`.
- `flow.ErrDepth`, `flow.ErrEmpty`, `action.ErrReserved`, `action.ErrUnknown`, and `action.ErrFull`. Test for them with `errors.Is`.

## Verification

- Stack tests for the order of calls, a failed `Enter` on push and replace, transparent drawing, a pass-through restart, depth and empty errors, and `Exit` order. A recorded run that pauses replays to the same hash through `replay.Record` and `replay.Play`.
- Map tests for edges over catch-up ticks, the order of an axis's sources, rebinding, conflicts, reserved sources, the capture states, a round trip of the state, and a round trip, refusals, and a partial load of the encoding. Hero's tests compare its default map with its old mapping on 10,000 random inputs.
- Hero's pinned traces and recorded runs are unchanged.
- Hero's tests drive the title, the pause menu, and the options with a gamepad alone and rebind a button, and keep settings across a restart through the host's own store. The Chromium smoke rebinds the attack key and keeps it across a page reload.
- A replay test of a pad session, which is synthetic until one is recorded on a real pad.

## References

- [M43 RFC](../rfcs/0043-m43-game-flow-and-input.md)
- [Replay format](replay-v1.md) and [save format](save-v1.md), which the settings value and the recording's content hash use.
