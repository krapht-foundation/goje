# Screens, actions, and saved settings

A game is more than one scene: it opens on a title, pauses, and has an options screen where a player rebinds a button. Goje gives that flow three parts. [`flow`](../engine/flow/flow.go) is a stack of screens, [`action`](../engine/action/action.go) turns input into actions that a player can rebind, and [`platform.Store`](../platform/store.go) keeps the settings between runs. The behavior is in [the specification](../specs/game-flow-m43.md), and [Hero](hero.md) is the reference.

## A stack of screens

`flow.New(root)` takes the factory of the first screen and returns an `engine.SceneFactory`. The result is one scene, so `engine.Start`, `replay.Record`, and `replay.Play` take it as they take any scene.

```go
type pause struct{}

func (*pause) Enter() error             { return nil }
func (*pause) Exit()                    {}
func (*pause) Draw(c engine.Canvas)     { /* dim the screen, draw the menu */ }
func (*pause) Transparent() bool        { return true } // The game is drawn first.
func (*pause) Update(t engine.Tick) (flow.Result, error) {
    if t.Input.Pressed.Has(engine.KeyEscape) {
        return flow.Pop(), nil
    }
    return flow.Result{}, nil
}
```

`Update` returns what the stack does next: `flow.Push(factory)` enters a screen over this one, `flow.Pop()` leaves this one, `flow.Replace(factory)` swaps it, `flow.Engine(engine.Restart())` hands a runtime transition to the runtime, and the zero `flow.Result` does nothing. Only the top screen updates, so a game under a pause does not tick. A screen that implements `Transparent() bool` and returns true lets the one below be drawn first. In a test, build the stack with `flow.New(root)()`, call `Enter` and `Update` on it directly, and use `flow.Top(scene)` to see which screen is on top after an update; it returns nil for a scene that is not a flow stack.

The [Example of `flow`](../engine/flow/example_test.go) runs a title that replaces itself with a game, a pause pushed over it, and a picker that hands an answer back with `PopWith`, and checks the screen on top after each tick. It is a short test to copy.

`flow.Reset(factory)` exits every screen from the top down and leaves one new screen, so a "Save and quit" in a pause menu that sits over the game returns to the title in one step, whatever the depth. The new screen is entered first, so a failed `Enter` leaves the stack as it was, and it becomes the root, so the stack's snapshot is its snapshot. `flow.PopWith(value)` pops as `Pop` does and then calls `Returned(value any)` on the screen below, when it implements `flow.Receiver`, after the popped screen's `Exit`; that is how a confirmation, a picker, or an options screen hands its answer back. A plain `Pop` hands nothing, and a screen without `Returned` ignores the value. The stack neither hashes nor saves the value, so `Returned` must store what matters in state that the screen hashes, and it must depend on the value alone. The recorder sees every tick, so a replay reaches the same `Returned` calls, and a test can check it with `replay.Verify`.

```go
func (g *play) Returned(v any) { g.choice = v.(int) } // The picker pushed above returns flow.PopWith(1).
```

A stack holds at most 8 screens. A recording of a session that pauses replays, because the recorder sees every tick. The stack's hash is the depth and the hashes of the screens that have one, and its snapshot is the root's, so a saved game holds the game and none of the menus above it.

A screen that shows only in the first run, such as a title, should be pushed by the root from state that outlives a restart, because `flow.Engine(engine.Restart())` builds a new stack from the same root. Hero keeps that state in the closure that makes its stack.

## Port an engine scene to flow

A `flow.Scene` is an `engine.Scene` whose `Update` returns a `flow.Result` where the engine scene returns an `engine.Transition`. To port a scene, change that return type and its values: a scene that returns `engine.Transition{}` returns `flow.Result{}`, `engine.Replace(next)` becomes `flow.Replace(next)` with `next` a `flow.Factory`, and `engine.Restart()` becomes `flow.Engine(engine.Restart())`. `Enter`, `Draw`, `Exit`, `StateHash`, and `Snapshot` stay as they are. Then start the game with `flow.New(root)`, where `root` is a `flow.Factory`, in the place where it started with the engine factory.

To put a scene in a stack before porting it, `flow.Wrap(factory)` turns an `engine.SceneFactory` into a `flow.Factory`, so `flow.New(flow.Wrap(newGame))` runs the game as the bottom screen and a pause screen can be pushed over it. The wrapper forwards the scene's hash, snapshot, and `DevLines` for the [development overlay](runtime.md#development-overlay). It passes a returned transition to the runtime as `flow.Engine` does, so the wrapped scene's `engine.Restart()` and `engine.Replace` act on the whole game and not only on its screen. Port a scene when its transitions should change only its own screen.

## Actions and rebinding

A game defines its actions with their default bindings, and reads actions and not keys.

```go
m, err := action.New([]action.Def{
    {Name: "attack", Sources: []action.Source{
        action.Key(engine.KeySpace), action.PadButton(engine.GamepadSouth)}},
    {Name: "left", Sources: []action.Source{action.Key(engine.KeyA), action.PadButton(engine.GamepadLeft)}},
    // right, up, and down likewise.
    {Name: "move", Kind: action.Axis, Left: "left", Right: "right", Up: "up", Down: "down",
        Stick: action.UseLeftStick},
})
```

`engine.Keys` has the arrows, WASD, a few letters, digits 1 to 9, and F1 to F6 only; every other letter, the punctuation keys, and Backspace are in `engine.MoreKeys`. Bind them with `action.CharKey('q')`, which needs no knowledge of the set, or read them with the rules in [Read more keys, repeats, the wheel, and a pinch](runtime.md#read-more-keys-repeats-the-wheel-and-a-pinch).

Call `m.Update(tick.Input)` once per update, and then read `m.Button("attack")`, which has `Held`, `Pressed`, and `Released`, and `m.Axis("move")`, a vector of two components from −1 to 1. A source is a key, a gamepad button, or a stick direction. The map finds edges against the previous tick, because the host samples a pad once per frame and an update that catches up sees the same pad state as the one before it.

An axis takes its value from the keys of its four buttons, then from the analog stick, then from the pad's buttons. Opposing keys cancel.

An options screen rebinds a button with `Map.Bind(name, slot, source)` and finds the source with `action.Capture`, which a screen updates each tick until it returns `Captured` or `Cancelled`. Capture waits until every key and button is up so that the press that opened the screen is not taken, takes the first key or pad button pressed, and is cancelled by Escape or the pad's East button. Escape and the pad's Start button can not be bound, so a player can always leave. `Map.Conflicts(source)` lists the actions that share a source, for a screen that wants to warn. `Source.Label()` names a source in English.

A binding table does not need to know whether a letter is in `engine.Keys` or in `engine.MoreKeys`: `action.CharKey('q')` is the source for the key that types Q on a US layout, and `action.AnyKey(engine.Key{...})` takes any key of either set. `Source.Key()` returns the `engine.Key` a source reads, and `Map.Keys(name)` returns all the keys an action's current bindings read, so a camera that scrolls with an action asks for the player's keys and follows a rebinding. A test sets the keys with `Input.PressKey(engine.KeyFor('q'))`.

An action with `Repeat: true` in its `Def` reports `State.Repeated` the way a held key repeats in a text field: on the tick it goes down, again after `RepeatDelay` ticks, then every `RepeatRate` ticks (zero selects `engine.RepeatDelay` and `engine.RepeatRate`). The ticks are counted from the action being held, so the keys the player bound for movement repeat and a command key without `Repeat` does not, however long it is held. `Repeated` is also true on the press, so an action that acts on its press and scrolls while held reads `Pressed` for the first and `Repeated && !Pressed` for the other. Without `Repeat`, `Repeated` equals `Pressed`. `RepeatsOnly: true` leaves the press tick out, so a scroll key that must not move on a tap reads `Repeated` for the repeats alone and `Pressed` for the tap; it is configuration and adds nothing to the saved state.

A map remembers the previous tick, so a scene that saves snapshots should keep `Map.AppendState`, and give every game its own map with `Map.Clone`.

The [Example of `action`](../engine/action/example_test.go) builds a map with a jump button and a move axis, rebinds the button, saves the bindings with `AppendBytes`, and loads them into a fresh map, and its second example reads a key with a `Capture`, as an options screen does.

## Saved settings

`Map.AppendBytes` writes the bindings, and `Map.Load` reads them back, refusing damaged data and leaving the map as it was. Wrap them with the rest of the settings in `save.Encode` and write them with `Store.Put`. Read them when the game starts and before it builds the stack, so that a missing, damaged, or foreign value means the defaults and a game that cannot open a store plays without saving. Hero's [`settings.go`](../examples/hero/settings.go) is a complete example.

On desktop the store is a file in the user's configuration directory, and in a browser it is local storage, so a rebind survives a restart of the process and a reload of the page.

## Recordings and rebinding

A recording holds the raw input of a session, so it replays only under the bindings it was made with. A game with rebindable controls puts `Map.AppendBytes` into the content of its `replay.Meta` when the bindings are not the defaults, and leaves it out when they are. Playing a recording back under other bindings fails with `replay.ErrContentMismatch`.

## Gamepads

Every screen in Hero is reachable with a gamepad: the D-pad or left stick and the south button move through a menu, the east button goes back, Start pauses, and the options screen rebinds a button to the next one pressed. [`ui.Menu`](text-and-ui.md) provides the menu navigation. These paths are tested with synthetic gamepad state. A session from a real gamepad is [M52's](../ROADMAP.md) to check.

## Restart from a pause screen

A pause screen is pushed over the game, and `flow.Replace` swaps only the top screen, which is the pause itself. A "Restart" that should replace the game under it therefore cannot be a `Replace`. The way that works is to restart the whole stack and let the root start the game when it was asked to, by the same state that the [title screen](#a-stack-of-screens) uses to survive a restart: a session that the root closes over.

```go
// session outlives a restart of the stack, because the root closes over it.
type session struct{ skipTitle bool }

func (s *session) root() flow.Scene {
	if s.skipTitle {
		s.skipTitle = false // Consumed in the update that asks for the restart.
		return newPlay(s)
	}
	return newTitle(s)
}

// newGame is called once per run, per recording, and per Verify.
func newGame() engine.SceneFactory {
	s := &session{}
	return func() engine.Scene { return flow.New(s.root)() }
}
```

The pause screen sets the flag and asks the runtime for a restart:

```go
case t.Input.Pressed.Has(engine.KeyR):
	p.s.skipTitle = true
	return flow.Engine(engine.Restart()), nil
```

The runtime builds the stack again from `s.root`, which returns a fresh game with no title and no pause. The flag is read in the same step that sets it, so a recording never ends with it set. Create the session inside the function that makes the scene factory, as `newGame` does, and not in a package variable, because a replay and `replay.Verify` each call it again and must start with the flag clear, as the [replay guide](replays.md#make-a-scene-replayable) explains for every factory. In a test, a recording of a session that started, paused, restarted from the pause, and paused again verified with `replay.Verify`, and the root returned the game and not the title after the restart. If the layout of a run comes from a [seed](replays.md#seed-a-run), keep the seed in the session too and let the pause set it, because the restart builds the root with nothing but the session.
