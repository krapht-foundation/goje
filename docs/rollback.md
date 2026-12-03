# Rollback

Rollback lets two to four machines play one action game without waiting for each other. Every machine steps its own copy of the simulation at once, and when it has not yet received another player's input for a tick, it assumes one. When the real input arrives and is not what was assumed, the machine restores the state from before that tick and steps forward again with the right inputs. Players feel a correction only when a guess was wrong, and never a pause while a packet is late. The [`engine/rollback`](../engine/rollback/rollback.go) package runs this schedule, and the [rollback specification](../specs/rollback-m50.md) defines the exact rules and messages.

Use rollback for a game in which a command takes effect within a few frames, such as [Hero](hero.md). A strategy game that can hide the network behind a delay of a tenth of a second is simpler with [lockstep](online.md), and a game picks one of the two. Rollback needs a link that is reliable and ordered, like the one lockstep uses, and it has no resend logic of its own.

## What your game provides

A game implements four methods:

```go
type Game interface {
	Step(inputs [][]byte, resimulating bool) error
	Save(dst []byte) []byte
	Load(src []byte) error
	Hash() uint64
}
```

`Step` applies one tick. `inputs[p]` is player `p`'s payload for it, and the session borrows the slices for the call, so a game that keeps a payload copies it. `Save` appends the whole state to `dst` and returns it, `Load` replaces the state with one that `Save` wrote or fails and changes nothing, and `Hash` returns a 64-bit digest of the state.

The state that `Save` writes is every value that a later `Step` or `Hash` reads. If a counter, a random generator, a cooldown, or an enemy's route lives outside the snapshot, the game will diverge from its own past after the first rollback, and from the other players at once. After `Load`, stepping with the same inputs must give the same state and the same hash as stepping on from the original. A snapshot is at most 64 KiB, and the session keeps `Window + 2` of them. Hero's arena is a few kilobytes with its own `Save`, `Load`, and `Hash`.

## Determinism

Rollback rests on the same rules as lockstep and a [replayable scene](replays.md#make-a-scene-replayable), and it tests them harder, because a tick can be stepped several times:

- `Step` depends only on the state and the inputs. It reads no clock and no random source that is outside the state.
- Everything that affects the state uses exact arithmetic, such as [`engine/fixed`](../engine/fixed), so every machine and target agrees.
- A payload comes from another machine. `Step` validates it, and treats an input of zero bytes as no input, because a payload is empty for the ticks of the delay and may be empty in a prediction.
- Presentation, such as the camera, a selection, and a menu, stays out of the state and the hash.

## Create a session

Every player creates a session with the same configuration, apart from `Local`, and a link that reaches the others:

```go
s, err := rollback.New(rollback.Config{
	Game:       "mygame",
	Content:    contentHash, // identifies the level and rules, such as replay.ContentHash
	Players:    2,
	Local:      myIndex,
	Delay:      2,  // ticks between submitting an input and applying it
	Window:     8,  // ticks the game may run ahead of the last confirmed one
	InputSize:  9,  // every payload has this many bytes
	Interval:   30, // compare state hashes every 30 confirmed ticks
	StallLimit: 600, // end the match after ten seconds without progress
	Predict:    predict,
}, game, link)
```

`New` rejects an invalid configuration, rejects a game whose first snapshot is larger than 64 KiB, and sends this player's Hello. The other players' Hellos must agree with it in every field but the slot, or the session ends with a `*lockstep.ProtocolError`. The same `MemoryNet` that tests lockstep also runs rollback sessions in one process.

Drive the session once per update. Submit the local input, and then advance:

```go
func (g *Game) update(cmd []byte) error {
	if err := g.session.Submit(cmd); err != nil && !errors.Is(err, rollback.ErrAhead) {
		return err
	}
	res, err := g.session.Advance()
	if err != nil {
		return err // see "When a match ends"
	}
	g.waiting = res.Stalled
	return nil
}
```

`Submit` records the input for the next tick that has none, which is `Delay` ticks past the tick the game is on, and sends it. The first `Delay` ticks have no payload for any player. When the local inputs are already as far ahead of the confirmed tick as the protocol allows, `Submit` records nothing and returns `ErrAhead`; the game drops that input or submits it again on a later update. This only happens while the session is stalled.

`Advance` reads every message that has arrived, replays the ticks that were stepped with a wrong input, steps one new tick when it may, and sends the hashes of the ticks that are now confirmed. It steps at most one new tick per call, so a game that calls it once per update runs at its own rate. Before every player's Hello has arrived it steps nothing.

## Prediction

Every tick has an input for every player. The inputs that are known are real. For a player whose input for a tick has not arrived, the session uses `Predict(dst, last)`, which appends the input to assume after `last`, the last real input of that player, to `dst`. `last` is empty when the player has no real input yet. When `Predict` is nil, the session repeats `last`.

Movement is steady, so repeating it is usually right. A button is an event, so a predicted press would swing or dash for a player who did not. Hero's `arena.PredictCommand` keeps the move and clears the attack and dash flags. A prediction that is right costs nothing: the tick was already stepped, and no rollback happens. A prediction that is wrong costs a replay, and the better the prediction, the fewer replays.

The prediction is always made from the last real input, not from an earlier prediction, so it is a function of what is known and every call gives the same result for the same input history.

## Replay and presentation

When a real input differs from the one a tick was stepped with, the session loads the state from before the earliest such tick and steps forward again to the present, with the best inputs it has, in the same `Advance`. During those steps `Step` receives `resimulating` as true.

A tick shows and plays when it first runs. A game plays a sound, spawns a spark, and shakes the camera when `resimulating` is false, and does not do so again for a tick that it already presented. The state changes in a replay, and the game may update whatever it draws from the state, but it must not repeat an effect.

The cost of this model is that a correction can remove an event that was already shown. A swing that was predicted and then did not happen plays its sound once, and the sound is not taken back. A game can smooth the picture over a few frames to hide a correction. Neither this package nor Hero does that yet.

## Choose the window and the delay

`Delay` hides part of the latency for free: an input applied a few ticks after the player made it has that long to reach the other players before it is needed, and the game feels it as a small constant lag. `Window` bounds how far the game may run past the last tick whose inputs are all known. A larger window rides out a slower or more uneven link, and costs more: a rollback replays up to `Window` ticks in one update, and the session keeps `Window + 2` snapshots. `Window` and `Delay` together are at most 16.

Choose the delay for the lag you accept and the window for the link and the step you can afford. Measure the step and the snapshot of your game and multiply the step by the deepest replay you expect, since a frame that has to replay eight ticks does nine steps. At 60 ticks a second, a delay of two ticks is 33 ms, and a window of eight ticks covers a one-way latency of about 130 ms after the delay. A link slower than the window stalls instead of replaying more.

Two peers that run at different speeds pace each other by stalling: a peer that runs ahead reaches the window and waits. There is no clock synchronization.

## Read the result and the counters

`Advance` returns a `Result`:

- `Stepped` is true when a new tick ran, and `Stalled` when the session was running and could not step, because the window was full or the local input for the next tick was missing.
- `Depth` is the number of ticks that this call replayed.
- `Tick` is the number of ticks the game has stepped, and `Confirmed` is the tick up to which every player's input is known, so every tick at or below it was stepped with real inputs.

The session also counts for its whole life. `Stalls` is the number of calls that stalled, `Rollbacks` the number of calls that replayed, and `MaxDepth` the deepest replay. A match that stalls a lot has a link that is slower than its window, and one that rolls back a lot has predictions that are often wrong or a link slower than its delay. The [slow-link test](../examples/hero/arena/rollback_test.go) prints all of them for Hero on links from no latency to latency beyond the window, next to lockstep's stalls on the same link.

## Desync

At each checkpoint, a multiple of `Interval`, a player sends the hash of its state after that tick once every player's input for it is known. It hashes the state that real inputs made, and never a predicted one, which would differ for a good reason. A difference between the local hash and another player's ends the session with a `*lockstep.DesyncError` that names the tick and the player, and every other player finds the same difference. The [desync guide](desync.md) shows how to name your state and find the field on which two players parted.

## When a match ends

The first error ends the session, and every later call returns it:

- `ErrStalled` when `Advance` could not step for `StallLimit` consecutive calls. A call that steps resets the count.
- `ErrPeerLeft`, wrapped with the player's index, when another player sent Bye. `Leave` sends Bye.
- `*lockstep.DesyncError` for a state that differs, and `*lockstep.ProtocolError` for a message that breaks the protocol: a message of the wrong length or type, from a slot without a Hello, out of order, or too far ahead, or a Hello that disagrees.
- The wrapped errors of the link and of the game. An error from `Step` or `Load` ends the session.

## Limits

- The link must be reliable and ordered. The session sends each input once and does not resend. A lossy transport is out of scope.
- Each input is one message. There is no input compression.
- There are no spectators, late joining, or rejoining.
- Corrections are visible, and presentation is not rolled back.
- Steady `Advance` calls allocate nothing, because the session allocates its snapshots and buffers in `New`. A game that allocates in `Step`, `Save`, or `Load` keeps that cost.
- A match over a real network is not yet tested. The [slow-link test](../examples/hero/arena/rollback_test.go) runs two peers over an in-memory link with latency, bursts, and a link slower than the window, and compares the final state with a run that had every input at its tick.
