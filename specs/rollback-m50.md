# Rollback, M50

**Status:** Proposed for M50. See [RFC 0050](../rfcs/0050-m50-rollback.md).

`engine/rollback` runs one deterministic game on two to four peers without waiting for their inputs. It sits beside [lockstep](lockstep-m16.md): it reuses lockstep's `Link`, `MemoryNet`, `DesyncError`, and `ProtocolError`, and has its own session, messages, and rules. Hero's arena gets heroes, a snapshot, and a hash, as described below.

## Scope and ownership

Goje owns the session: the schedule of inputs, the prediction, the rollback, the confirmation of ticks, the messages, and the hash comparison. The package does no I/O, reads no clock, and knows no game rules. The game owns what an input means, the step, the state, its snapshot and hash, and what a tick shows and plays.

## The game

```go
type Game interface {
    // Step applies one tick. inputs[p] is player p's payload for it. resimulating is true when
    // the tick is being replayed after a rollback, so the game does not present it again.
    Step(inputs [][]byte, resimulating bool) error
    // Save appends the whole state to dst and returns it.
    Save(dst []byte) []byte
    // Load replaces the state with one that Save wrote, or fails and changes nothing.
    Load(src []byte) error
    // Hash returns the 64-bit digest of the state, a function of the state alone.
    Hash() uint64
}
```

The state a game saves is every value that a later `Step` or `Hash` reads. A game's `Step` must be deterministic in its state and its inputs, and must not read a clock or a random source that is not in the state. After `Load`, stepping with the same inputs gives the same state and hash as stepping on from the original. The payloads are borrowed for the call.

## Configuration

`Config` has the game name (1–32 bytes, as in a replay), a `Content` value that identifies the content, `Players` 2 to 4, the `Local` index, `Delay` 0 to 8 ticks, `Window` 1 to 12 ticks, `InputSize` 1 to 32 bytes, `Interval` (the hash interval, at least 1 tick), `StallLimit` (at least 1 call), and `Predict func(dst, last []byte) []byte`, which returns the prediction after a player's last known input `last`, appended to `dst`. A nil `Predict` repeats `last`. Every player must use the same values, and `New` rejects another configuration. `Window` and `Delay` must sum to at most 16.

## The schedule

- Ticks are numbered from 1. `T` is the number of ticks the game has stepped, and the state after tick `n` is `S[n]`, with `S[0]` the state that `New` was given.
- `Submit(payload)` records the local input for tick `k + Delay`, where `k` is the number of calls so far, and sends it. Ticks 1 to `Delay` have a payload of zero bytes for every player, which no one sends.
- `Known[p]` is the highest `n` for which player `p`'s inputs for ticks 1 to `n` are all known. The confirmed tick `C` is the smallest `Known[p]`. Every input for a tick at or below `C` is real.
- For a tick `n` above `Known[p]`, the input of player `p` is `Predict(last)`, where `last` is the last known payload of `p`, or zero bytes if none. The payloads a tick was stepped with are kept until the tick is confirmed.
- `Advance()` does the following in order:
  1. It reads every message that the link has and handles it. An input that arrives for a tick that was stepped with another payload marks that tick, and the earliest marked tick is `m`.
  2. If a tick `m ≤ T` is marked, it loads `S[m−1]` and steps ticks `m` to `T` again with the best known inputs, with `resimulating` true, saving each state. The depth is `T − m + 1`.
  3. If `T − C < Window` and the local input for tick `T + 1` is known, it steps tick `T + 1` with `resimulating` false and saves `S[T+1]`. Otherwise the session is stalled for this call.
  4. For each checkpoint tick `c`, a multiple of `Interval`, that is at or below `C` and whose hash has not been sent, it sends the hash of `S[c]` and compares it with the others. The hash of tick `c` is taken when the game steps tick `c` for the last time before it is confirmed, so it is the hash of the state that real inputs made.
- A game calls `Submit` and `Advance` once per update. At most one new tick runs in a call. A rollback can replay up to `Window` ticks in the same call.
- `S[n]` is kept for ticks `n` from `C` to `T`, in a ring of `Window + 2` buffers, so that a rollback can reach `m − 1 ≥ C`.
- `Advance` returns a `Result` with `Stepped`, `Stalled`, `Depth` (the ticks replayed), `Tick` (`T`), and `Confirmed` (`C`). `Session.Stalls()` counts the calls that stalled, `Rollbacks()` the calls that replayed, and `MaxDepth()` the deepest replay.
- Stall: when the session has stalled for `StallLimit` consecutive calls, it ends with `ErrStalled`. A call that steps resets the count.

## Messages

All integers are little-endian. A message is one link frame.

| Type | Layout | Meaning |
| --- | --- | --- |
| 1 Hello | version `u8` (1), name length `u8`, name, content `u64`, players `u8`, slot `u8`, delay `u8`, window `u8`, input size `u8`, interval `u16` | Sent once by `New`. |
| 2 Input | slot `u8`, tick `u64`, payload of `InputSize` bytes | The sender's input for a tick. |
| 3 Hash | slot `u8`, tick `u64`, hash `u64` | The sender's hash of a confirmed checkpoint. |
| 4 Bye | slot `u8` | The sender left. |

- A peer's Hello must agree with the local configuration in every field but `slot`, and the slots must be distinct and in range. A disagreement is a `*lockstep.ProtocolError`.
- An Input from player `p` must be for exactly the tick after `p`'s last Input, and the first is for `Delay + 1`. An input more than `2 × (Window + Delay) + 2` ticks past the local `C` is a protocol error. A Hash must be for the sender's next checkpoint. Any other message, length, or slot is a protocol error. Messages from a player are accepted after its Hello even before the local session has every Hello.
- The session is running when every Hello has arrived. Before that, `Advance` steps nothing.
- A difference between the local and a remote hash for one checkpoint ends the session with a `*lockstep.DesyncError`. The first error ends the session and is returned by every later call. `Leave` sends Bye.

## Errors and limits

`ErrStalled`, `ErrPeerLeft` (wrapped with the index, as in lockstep), `*lockstep.DesyncError`, `*lockstep.ProtocolError`, and wrapped link and game errors. A game error from `Step` or `Load` ends the session. The state ring holds `Window + 2` saves of at most 64 KiB each, and a game whose snapshot is larger is rejected at `New` or on the first `Save`. A steady session allocates nothing in `Advance`: the ring, the payload buffers, and the message buffers are allocated in `New`.

## Hero's arena

- `arena.NewWithHeroes(board, swing, n)` builds an arena with `n` heroes, from 1 to 4. `New` and `NewWithSwing` are the one-hero case. Hero `i` starts on the hero placement, for `i = 0`, and otherwise on the nearest walkable cell, by distance and then in row order, that no hero starts on.
- `Arena.Heroes()` returns the heroes, and `Arena.Hero()` the first, as before. `Arena.StepAll(cmds []Command)` takes one command for each hero, and `Step(cmd)` is `StepAll` of one command.
- The rules of one hero are unchanged and apply to each. An enemy walks toward the nearest hero that is not down, by squared distance and then by index. An enemy hurts a hero that it touches, and a hero that is hurt is immune as before. A hero with no health is down: it ignores its command, is not hurt, and is not chased. The game is lost when every hero is down, and won as before.
- For one hero, every step, event, and `Trace` is what it was, and Hero's golden hash does not change.
- `Arena.Save(dst []byte) []byte` appends the whole state, `Arena.Load(src []byte) error` restores it, and `Arena.Hash()` is `Trace()`. `Load` rejects data that is not a state of this arena, in every length and range, without changing the arena. `Snapshot` and `Restore` wrap them to implement `engine.Snapshotter`.
- A command is encoded in 9 bytes: the move's X and Y as little-endian signed 32-bit values, then a flags byte with bit 0 the attack and bit 1 the dash. `arena.EncodeCommand` and `arena.DecodeCommand` convert, and `DecodeCommand` rejects a flag that is not defined. `arena.PredictCommand` keeps the move and clears the flags, and is Hero's `Predict`.

## Verification

- Arena: the golden hash and the existing tests; the two-hero rules; `Save`, `Load`, then stepping, against stepping on, over scripted games; each rejection of `Load`; the command encoding.
- Session: the cases listed in the RFC, with `MemoryNet`. The two-peer slow-link test runs 3,600 ticks of Hero's rules with seeded commands for latencies from 0 up to the window, for bursts, and for a link slower than the window, and compares with a run that has every input at its tick. It compares with lockstep on the same link and prints the stalls, rollbacks, and deepest replay.
- A fuzz test of the message reader, and an allocation test of `Advance`.
- All of it natively and as WebAssembly.

## References

[RFC 0050](../rfcs/0050-m50-rollback.md), [lockstep](lockstep-m16.md), [desync tools](desync-m49.md), [ADR 0005](../decisions/0005-keep-plain-structs-for-game-state.md), and the [arena](../examples/hero/arena/arena.go).
