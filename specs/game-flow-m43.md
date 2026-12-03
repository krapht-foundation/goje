# M43 game flow and input

This is the behavior of the [M43 RFC](../rfcs/0043-m43-game-flow-and-input.md). It adds `engine/flow` and `engine/action`, and uses [`platform.Store`](../platform/store.go), [`save`](save-v1.md), and [`ui.Menu`](../ui/ui.go) as they are. `engine.Runtime`, the hosts, and the replay format do not change.

## Scope and ownership

Goje owns the order in which a stack calls its scenes, the sources and edges of an action map, the capture and encoding of bindings, and the checks on a settings value. The game owns its scenes, its actions and their defaults, its settings, its text, and when to save.

## The stack

- `flow.Scene` has `Enter() error`, `Update(engine.Tick) (flow.Result, error)`, `Draw(engine.Canvas)`, and `Exit()`, with the lifecycle rules of `engine.Scene`: `Exit` is called only after a successful `Enter`.
- `flow.Factory` is `func() flow.Scene`. `flow.New(root flow.Factory) engine.SceneFactory` returns the factory of one `engine.Scene`, the stack. The stack's `Enter` enters the root. A failed `Enter` of the root fails the stack's `Enter`.
- A `flow.Result` has one of: nothing, `flow.Push(factory)`, `flow.Pop()`, `flow.Replace(factory)`, or `flow.Engine(transition)`, which the stack returns from its own `Update` as the `engine.Transition` it gives the runtime. `Engine(engine.Restart())` makes a new stack from the same root.
- `Update` calls the top scene only, with the same `engine.Tick`. Then it applies the result before the next call:
  - *Push* creates the scene and calls its `Enter`. If `Enter` fails the stack is unchanged and `Update` returns the error. A stack has at most 8 scenes, and a ninth push is the error `flow.ErrDepth`.
  - *Pop* calls the top scene's `Exit` and removes it. Popping the only scene is `flow.ErrEmpty`.
  - *Replace* enters the new scene first, and only if that succeeds calls `Exit` on the old top and puts the new one in its place.
- `Exit` of the stack calls `Exit` on every scene from the top down.
- A scene may implement `Transparent() bool`. `Draw` finds the lowest scene such that every scene above it is transparent, and draws from it up to the top, each once, with the same canvas.
- `StateHash` is defined when the root implements `engine.Hasher`. It mixes the depth with the hash of each scene in the stack that implements `engine.Hasher`, from the bottom up. A stack whose root does not implement it has no `StateHash`.
- `Snapshot` and `Restore` are the root's, and are defined when the root implements `engine.Snapshotter`. `Restore` restores the root and then pops every scene above it, calling `Exit` on each. A failed `Restore` leaves the stack as it was.
- `Update` and the other calls are from the game loop only. A scene must not call the stack.

## The action map

- An *action* has a name, a kind of `action.Button` or `action.Axis`, and bindings. A name is 1–32 bytes of `[a-z][a-z0-9_]*`. A map has at most 64 actions.
- A *source* is one of: a key, which is one bit of `engine.Keys`; a pad button, which is one bit of `engine.GamepadButtons`; or a stick direction, which is a stick (left or right) and a direction (left, right, up, down).
- A button action has up to 8 sources. It is *held* when any source is down, *pressed* in a tick when it is down and was not at the previous tick, and *released* in the tick it stops being down.
  - A key source is down when the key is in `Input.Held`, and its press edge is also in `Input.Pressed`, so that a tap shorter than a tick is a press. Its release edge is a fall in `Held`.
  - A pad button source is down when the first connected pad has the button. A stick direction source is down when the axis passes 64 of 127 in that direction. Their edges come from the map's remembered state of the previous tick.
- An axis action has four direction slots, left, right, up, and down, each with the sources of a button action, and a stick of none, left, or right. Its value is a vector of two components in the range −1 to 1 as `fixed.Num`, with left and up negative, from the first of these that is not zero:
  1. The keys: opposing key sources cancel.
  2. The stick: the stick's axes scaled to −1 to 1 by dividing by 127.
  3. The pad buttons: opposing buttons cancel. A stick-direction source in a direction slot counts as a pad button here.
- With no connected pad the pad state is zero.
- `Map.Update(in engine.Input)` reads one tick and then replaces the remembered pad state with that tick's. `Map.Button(name)` and `Map.Axis(name)` return the results of the last `Update`. An unknown name returns the zero result.
- `AppendState(dst []byte) []byte` and `LoadState(data []byte) error` write and read the remembered state, which is the bits of the pad buttons and stick directions that were down. `LoadState` refuses data of another length.

## Rebinding

- `Map.Bind(action string, slot int, source Source) error` sets the source in the slot of a button action, or of a direction slot of an axis, with the slot numbered from 0. A slot past the last adds the source if there is room. `Map.Unbind(action, slot)` removes one. `Map.Reset(action)` restores the default bindings of one action, and `Map.ResetAll()` of all.
- `action.ErrReserved` is returned for the key Escape and the pad's Start button. `action.ErrUnknown` is returned for an unknown action or slot. `action.ErrFull` is returned when an action has all its sources.
- `Map.Conflicts(source Source) []string` lists, in definition order, the actions that have the source.
- `Source.Label()` returns an English name such as `Key Space`, `Pad South`, or `Left Stick Up`. A game that localizes writes its own.
- `action.Capture` waits for one source. `Capture.Update(in engine.Input) (source Source, state CaptureState)` returns a state of `Waiting`, `Captured`, or `Cancelled`. It starts in a settling state in which it returns `Waiting` until a tick with no key held and no pad button down, so that the press that opened the screen is not taken. After that, the first key that is in `Input.Pressed`, or the first pad button that was not down at the previous tick, in the order of the bit sets, is captured. Escape and the pad's East button cancel. Stick directions are not captured. Start is reserved, and a press of it is ignored.

## Encoding and settings

- `Map.AppendBytes(dst []byte) []byte` writes the bindings in a canonical form: a version byte of 1, the number of actions as a `u16`, and for each action in definition order the name's length as a byte and the name, the number of slots as a byte, and for each source a kind byte (0 key, 1 pad button, 2 stick direction) and a `u32` value. A key's value is the bit index, a pad button's the bit index, and a stick direction's `stick·4 + direction`. An axis lists the sources of its four direction slots in order with their counts, and then its stick as a byte. Two maps with the same bindings give the same bytes.
- `Map.Load(data []byte) error` reads them. It refuses a version it does not know, a name that the map does not define, a source that is reserved, a kind or value out of range, and trailing bytes, and then leaves the map unchanged. An action the data does not name keeps its default.
- A game saves its settings as `save.Encode(meta, payload)`, where `meta.Game` is its name and `meta.Content` is `replay.ContentHash` of the names of its actions, and `payload` is its own settings followed by `Map.AppendBytes`. It writes the result with `Store.Put` under the key `settings`.
- A game loads them in its setup, before it builds the scene factory: `Store.Get`, `save.Decode`, `Meta.Check`, and its own parse. A missing value, a damaged value, and a value for other content all mean the defaults, and the game logs the second and third. A store that does not open means no saving.
- A recording is made with the bindings in effect. A game that records puts `Map.AppendBytes` of the map into the `replay.Meta` content hash, and keeps those bytes with the recording. It plays a recording back with a map loaded from them.

## Limits and errors

- A stack has at most 8 scenes. A map has at most 64 actions, and a button action at most 8 sources, and an axis at most 8 for each of its four directions.
- The settings value is at most `platform.MaxStoreValueSize`.
- `flow.ErrDepth`, `flow.ErrEmpty`, `action.ErrReserved`, `action.ErrUnknown`, and `action.ErrFull`. Test for them with `errors.Is`.

## Verification

- Stack tests for the order of calls, a failed `Enter` on push and replace, transparent drawing, a pass-through restart, depth and empty errors, and `Exit` order. A recorded run that pauses replays to the same hash through `replay.Record` and `replay.Play`.
- Map tests for the default map against Hero's rules on random inputs, edges over catch-up ticks, rebinding, conflicts, reserved sources, the capture states, and a round trip, a refusal, and a partial load of the encoding.
- Hero's pinned traces and recorded runs are unchanged.
- The desktop and Chromium smokes: the title screen, the pause overlay, the options screen, rebinding by keys and by pad, and a restart that keeps the binding and the language.
- A replay test of a pad session, which is synthetic until one is recorded on a real pad.

## References

- [M43 RFC](../rfcs/0043-m43-game-flow-and-input.md)
- [Replay format](replay-v1.md) and [save format](save-v1.md), which the settings value and the recording's content hash use.
