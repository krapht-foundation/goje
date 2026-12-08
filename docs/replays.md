# Record, replay, save, and load

Goje can record a session as the input of every tick, play it back, check that playback ends in the same state, and save and load a game. Recording and playback wrap your scene factory, so the desktop and browser hosts need no change, and the same recording plays on every target. See the [replay format](../specs/replay-v1.md) and the [save format](../specs/save-v1.md) for the exact rules.

## Make a scene replayable

A replay stores input, not results, so playback reproduces a session only if the scene does the same thing with the same input every time. A replayable scene derives all of its state from `tick.Input` and its own history:

- Do not read `Tick.Number`. Count your own updates if you need time.
- Do not read a clock, such as `time.Now`, or measure frame time.
- Do not use randomness, unless the generator's seed and state are part of the scene's own state, so that they are recorded in its history and snapshot.
- Do not depend on map iteration order, goroutine scheduling, or anything the host reports outside `Input`.
- Do not let a factory carry history. Playback and `Verify` run the factory again, and a restart does too, so a value that the factory closes over keeps whatever the previous pass left in it. Build a session's state inside the factory, or load it from a store, so that every pass starts the same way.

Pointer coordinates are recorded exactly, so converting them to cells with floating-point arithmetic is fine.

The recording holds every field of `engine.Input` that a host fills: both key sets (`Held`, `Pressed`, `MoreHeld`, `MorePressed`), the pointer and buttons, touches, pads, and the mouse `Wheel`. It holds no operating-system key repeat and no typed text, because the host reports neither: take a repeat from `engine.Repeater`, which counts ticks from the recorded keys, and read text from the keys as [the text guide](text-and-ui.md#read-a-name-or-a-code-from-the-keys) shows. A recording whose input uses `MoreKeys` or the wheel cannot be read by a release from before they existed, which refuses it; one that uses neither has the same bytes as before.

Two optional interfaces let Goje check and save a scene:

```go
// StateHash digests every piece of state that later updates can read.
func (s *Scene) StateHash() uint64 { ... }

// Snapshot and Restore write and read the whole state.
func (s *Scene) Snapshot() ([]byte, error) { ... }
func (s *Scene) Restore(data []byte) error { ... }
```

A scene that implements `engine.Hasher` gets a checkpoint every 60 ticks and on the last tick, so playback detects where a session first went differently. A scene that implements `engine.Snapshotter` can be saved, and its replays can start from a loaded save. Without `StateHash`, a replay still plays, but nothing checks it.

### Forward the hash from an outer scene

The recorder and the player find `StateHash`, `Snapshot`, and `Restore` by interface on the scene that the factory returns. A scene that wraps a [flow stack](game-flow.md) or another scene, for example to draw a [frame rate overlay](runtime.md#show-a-frame-rate-while-developing) over every screen, hides the methods of what it wraps unless it forwards them:

```go
// A flow stack always has these methods, so the assertions hold for it.
func (s *shell) StateHash() uint64          { return s.inner.(engine.Hasher).StateHash() }
func (s *shell) Snapshot() ([]byte, error) { return s.inner.(engine.Snapshotter).Snapshot() }
func (s *shell) Restore(data []byte) error { return s.inner.(engine.Snapshotter).Restore(data) }
```

Forward `Snapshot` and `Restore` only if the game saves. Without `StateHash` on the outer scene, a recording has no checkpoints, and `replay.Verify` plays every tick and returns nil unless a scene returns an error, so it checks nothing about the state. In a test, a recording of 130 ticks made through a wrapper that forwarded nothing had no checkpoints, and `Verify` passed a scene whose rules had been changed. With `StateHash` forwarded it had three, and the changed scene failed at tick 60 with a `*replay.DivergenceError`. Check `len(rec.Checkpoints) > 0` in the test that records a session, so that the missing method shows up there.

`flow.Top(scene)` returns the screen on top of a stack only for the scene that `flow.New` made, and returns nil for a wrapper around it. A test that inspects the top screen builds the stack without the wrapper.

### What to put in a hash

[`engine/statefields`](state.md) writes the hash, the save, and the desync field list from one method, so they cannot disagree. Hash plain data only: numbers, booleans, fixed-point values, and IDs, fed to the hash in a fixed order. Never hash:

- a pointer, because its address differs between runs;
- a map in iteration order, because Go randomizes it; hash the keys in sorted order instead;
- a presentation object, such as a `sprite.Player`, which holds clip data that has no meaning for the rules and is not the same in every process;
- the text that `fmt.Appendf("%v")` makes of a struct that holds any of those, because it prints pointer addresses and internal fields and so differs between processes.

Keep animation and other presentation state out of the structs that you hash. A flow stack hashes only the screens that implement `StateHash`, as the [game flow guide](game-flow.md) says, so give the title and end screens one when a run depends on them, for example when the ticks that the title waited seed the run. Without it, two sessions that differ on those screens can end with the same final hash.

## Seed a run

A game that wants a different layout on every run, such as the pipes of a flapping game, needs a seed that differs between runs and still replays. Goje has no launch seed, and a factory receives no input and no tick, so take the seed from what the player did. Count the ticks that the title or game-over screen waited, and pass the count to the factory of the next scene:

```go
func (t *title) Update(tick engine.Tick) (engine.Transition, error) {
	t.waited++
	if tick.Input.Pressed.Has(engine.KeySpace) {
		return engine.Replace(newPlay(t.waited)), nil
	}
	return engine.Transition{}, nil
}

func newPlay(seed uint64) engine.SceneFactory {
	return func() engine.Scene { return &play{rand: rng.New(seed)} }
}
```

The number of ticks that a person waits differs from run to run, so the layout does. It is also recorded: the waiting ticks are input, so a recording of the whole game, title included, plays back with the same seed. Wrap the factory of the first screen with `replay.Record` and not the factory of the play screen, and keep the generator's state in the scene's `StateHash` and snapshot. `engine.Restart()` calls the same factory again and so gives the same layout. To get a new one, replace the scene with `newPlay` and a new count. Do not use the seed from `tick.Number`; the [rule above](#make-a-scene-replayable) explains why.

## Identify your content

A replay or save only makes sense for the content it was made with. Compute a check value once, from the bytes that define your game, and use it everywhere:

```go
content := replay.Meta{
	Game:    "outpost",
	Content: replay.ContentHash(levelJSON, atlasPNG, clipsJSON),
}
```

The game name is 1–32 bytes of lowercase ASCII letters, digits, and underscores, starting with a letter. Playing a replay or loading a save made for another name or content fails with an error wrapping `replay.ErrContentMismatch`, instead of diverging later.

### Add a seed or a binding table to the identity

`Meta` is a name and one number, and has no place for a seed or a table of key bindings. When a recording or a save is only valid for them, fold them into the number with `replay.Identity`:

```go
seedBytes := binary.LittleEndian.AppendUint64(nil, seed)
meta := replay.Meta{
	Game:    "bastion",
	Content: replay.Identity(replay.ContentHash(levelJSON, atlasPNG), seedBytes, bindingsBytes),
}
```

`Identity(content, parts...)` is `replay.ContentHash` of the 8 bytes of `content`, least significant first, followed by the parts, so each part is length-prefixed and a different seed or table gives a different number, on every target. Build the bytes of a part in a fixed order, for example the bindings sorted by action name. Store the seed and the table next to the recording, since the number cannot give them back, and rebuild the `Meta` from them when loading: a recording made with another seed then fails with `replay.ErrContentMismatch` instead of diverging later.

## Record a session

Wrap the factory you pass to the host. Restarts and scene replacements keep recording into the same recorder:

```go
recorder, err := replay.NewRecorder(content, nil, 36_000) // room for ten minutes at 60 Hz
if err != nil {
	return err
}
if err := platform.Run(ctx, config, replay.Record(newScene, recorder)); err != nil {
	return err
}
data, err := replay.Encode(recorder.Finish())
```

`Finish` takes the last state hash and returns the recording. A recording holds at most 2 MiB and 1,048,576 ticks, about 4.8 hours. When it reaches either limit, the recorder stops recording, `recorder.Full()` reports true, and the game keeps running; show it in your HUD if it matters. The size limit comes first when the pointer moves on every tick, after roughly 25 minutes of continuous movement. Recording allocates nothing per tick while the session stays within the capacity you pass, about 150 bytes per tick.

## Play a recording

```go
rec, err := replay.Decode(data)
if err != nil {
	return err
}
player, err := replay.Play(newScene, rec, content)
if err != nil {
	return err // including replay.ErrContentMismatch
}
return engine.Replace(player.Factory()), nil
```

Playback ignores live input. When it finishes, `player.Done()` reports true, and the scene stays on its final state. If a checkpoint does not match, the update returns a `*replay.DivergenceError` naming the tick, and the runtime stops. Pausing, seeking, and changing speed are not part of the package.

Because the playback scene never reads live input, it cannot leave on its own. To let the player stop watching, run playback in a runtime owned by a viewer scene, which reads the live input itself:

```go
func (v *viewer) Enter() (err error) {
	v.playback, err = engine.Start(v.player.Factory())
	return err
}

func (v *viewer) Update(tick engine.Tick) (engine.Transition, error) {
	if tick.Input.Pressed.Has(engine.KeyEscape) {
		return engine.Replace(newMenu), nil
	}
	if v.player.Done() {
		return engine.Transition{}, nil // Show "replay finished" in Draw.
	}
	v.playback.SetSoundOutput(tick.Sound()) // Hear the recording, as in play.
	return engine.Transition{}, v.playback.Step(engine.Input{})
}

func (v *viewer) Draw(canvas engine.Canvas) { _ = v.playback.Draw(canvas) }

func (v *viewer) Exit() { _ = v.playback.Stop() }
```

A playback error from `Step` then ends the viewer scene, and the outer runtime reports it. A player plays once, so create a new one with `replay.Play` for each viewing. Sound is output, so a replay does not record it; playback requests the same sounds as play because it runs the same scene. The inner runtime plays them only through the output that the viewer passes from `Tick.Sound`, and stopping it clears that shared output, as described in the [audio guide](audio.md#nested-runtimes-and-replays).

## Verify a recording in a test

`replay.Verify` plays a recording without a window, natively or under WebAssembly:

```go
err := replay.Verify(newScene, rec, content)
var divergence *replay.DivergenceError
if errors.As(err, &divergence) {
	t.Fatalf("the session diverged at tick %d", divergence.Tick)
}
```

Keep a recorded session as a test fixture and verify it on every target to catch changes in behavior and differences between targets.

To pin the hash that a run ends with, step the scene with `engine.Start` and `Runtime.Step`, and read `Runtime.StateHash()` after the last tick.

To test a single rule without a recording, call the scene's `Update` directly, as [Test your scene](runtime.md#test-your-scene) shows.

[Test a Goje game](testing.md) puts these together, with the golden pin, the fixture, and the commands for WebAssembly and linux/amd64. The [Example of `replay`](../engine/replay/example_test.go) records a session, encodes and decodes it, verifies it, and shows a changed rule failing at the first checkpoint that differs.

## Save and load

Wrap a snapshot in a save, which adds the game, the content check, and a checksum:

```go
snapshot, err := scene.Snapshot()
if err != nil {
	return err
}
data, err := save.Encode(content, snapshot)
if err != nil {
	return err
}
err = store.Put("save", data)
```

The [Example of `save`](../engine/save/example_test.go) encodes a save, decodes it, checks its content, and shows a flipped bit refused.

To load, decode it, check it, and restore it:

```go
data, err := store.Get("save")
if errors.Is(err, platform.ErrNotFound) {
	// No save yet.
}
meta, snapshot, err := save.Decode(data)
if err == nil {
	err = meta.Check(content)
}
if err == nil {
	err = scene.Restore(snapshot)
}
```

A damaged, truncated, or foreign save is refused. A save is limited to 1 MiB of snapshot.

A save of only the player's progress, such as a best score, a settings choice, or the levels unlocked, has no level or art to hash. Use `save.Progress(game)` for its identity, in place of `content` above. It is the game name with a content check value of 0, which `save.Encode` accepts and `Meta.Check` compares like any other:

```go
data, err := save.Encode(save.Progress("farm"), progress)
// On load:
meta, progress, err := save.Decode(data)
if err == nil {
	err = meta.Check(save.Progress("farm"))
}
```

If a later version of the game ties its progress to its content, so that a save made for other levels is refused, the saves already written still have a check value of 0 and fail `Meta.Check` against the new identity. Accept them first, then write the new identity when the game next saves:

```go
if meta == save.Progress("farm") {
	// An old save: its payload is valid for any content.
} else {
	err = meta.Check(content)
}
``` To write `Snapshot`, `Restore`, `StateHash`, and `StateFields` once from one description of your state, with a version number for old saves, see [Describe your state once](state.md).

To record a session that begins from a loaded save, pass the snapshot to the recorder and restore the same snapshot into the first recorded scene before its first update. Playback restores it into the first playback scene. The start state applies only to the first scene, so a restart within the recording starts from your factory's fresh state.

```go
recorder, err := replay.NewRecorder(content, snapshot, 36_000)
```

Loading a save in the middle of a recording changes the state without input, so the rest of that recording no longer replays. Start a new recording after a load.

## Keep saves and replays

`platform.NewStore(game)` opens a small key-value store for your game:

```go
store, err := platform.NewStore("outpost")
if err != nil {
	// No storage, for example because the browser blocks site data. Play without saving.
}
```

`platform.NewMemoryStore()` returns a store with the same rules that keeps its values in memory, for tests and headless tools, and it returns the `Store` interface, so no typed nil pointer can end up in one. Keys are 1–32 bytes of lowercase letters, digits, underscores, and hyphens, starting with a letter, and values are at most 4 MiB. A failed `Put` keeps the previous value. On desktop, values are files in a per-game directory under your user configuration directory, such as `~/Library/Application Support/goje/outpost` on macOS or `~/.config/goje/outpost` on Linux, written by replacing a temporary file. In the browser, values are base64 text in local storage under `goje/<game>/`. Browsers allow about 5 million characters per site, so a value near 4 MiB may not fit; `Put` then returns an error.

## Cost

Recording adds one comparison per tick and, at each checkpoint, one call to your scene's `StateHash`. `go test -bench OutpostReplayVerify ./cmd/playground` verifies a recording of the outpost's scripted fight, a busy battle of 603 ticks, in about 1.2 to 1.7 milliseconds natively and 3.8 milliseconds as WebAssembly under Node on an Apple M4 Pro. A five-minute recording of 18,000 ticks would take about 40 to 50 milliseconds natively, far below the one second per 600 ticks that RFC 0015 allowed. The first verification of a scene allocates about 170 KiB for the new match.
