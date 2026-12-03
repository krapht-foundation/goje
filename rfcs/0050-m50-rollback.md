# RFC 0050: M50 — Rollback for action games

**Status:** Implemented. See [Results](#results). The protocol, the rules, and the arena changes are in [the rollback specification](../specs/rollback-m50.md).

## Problem and goal

[Lockstep](../specs/lockstep-m16.md) holds a tick until every player's input for it has arrived, and hides the wait behind a fixed input delay. On a link with 80 ms of latency and 60 ticks a second, a delay of five ticks is enough for a strategy game, where a command takes effect a tenth of a second after it is given. In an action game, where a swing or a dash is a decision of a few frames, five ticks of delay is felt, and a delay that is too short stalls the match whenever a packet is late.

Rollback removes the wait. Each peer steps its own simulation at once, with a prediction in place of an input that has not arrived. When the real input arrives and is not what was predicted, the peer restores the state from before that tick and steps forward again with the right inputs. Players feel only the correction, and only when a prediction was wrong.

The goal is a rollback session in the engine that two peers can run with Hero's rules over a link with latency, with no stall, and that ends with identical hashes.

## What the milestone adds

- **A rollback session.** `engine/rollback` takes a game that can save and load its whole state, one input payload per player per tick, and a link, and runs the prediction, the rollback, and the confirmation of ticks. It sends each input once, compares state hashes at checkpoints of confirmed ticks, and reports a divergence with the `*lockstep.DesyncError` that the [desync tools](0049-m49-desync-tools.md) already read.
- **A game contract.** A game implements `Step(inputs, resimulating)`, `Save`, `Load`, and `Hash`, and says how to predict an input. The step has a flag that says whether a tick is being replayed, so the game does not play a sound or spawn a spark again for a tick that it already showed.
- **Hero's rules for two heroes.** The arena can have one to four heroes. A game with one hero is bit for bit what it was, and the golden hash does not change. With more, enemies chase the nearest hero, and the game is lost when every hero is down. The arena gets `Save`, `Load`, and `Hash`, which Hero did not have.
- **A simulated slow link.** A test harness runs two peers on `lockstep.MemoryNet` with latency, bursts, and a long delay, and compares rollback with lockstep on the same link.

## Decisions

| Decision | Direction | Consequence |
| --- | --- | --- |
| A new package, not a mode of lockstep | `engine/rollback` has its own session, messages, and tests. It reuses lockstep's `Link`, `MemoryNet`, `DesyncError`, and `ProtocolError`. | Lockstep's contract and the outpost's matches are untouched. A game picks one model. |
| Predict by repeating, and let the game decide | The prediction of a missing input is a function from the player's last known input, which a game provides. The default repeats it. Hero's clears the attack and dash buttons and keeps the movement. | Movement is steady, so repeating it is usually right. A button is an event, so a predicted press would swing for a player who did not. |
| A small input delay, and a window | A local input is applied `Delay` ticks after it is made, and the session simulates at most `Window` ticks past the last tick whose inputs are all known. | The delay hides part of the latency for free, and the window bounds the cost of a rollback and the memory of the state ring. |
| Whole-state snapshots | A game saves its whole state each tick into a ring of `Window + 2` buffers, and restores one to roll back. | It needs no inverse of a step, and it is what [ADR 0005](../decisions/0005-keep-plain-structs-for-game-state.md) leaves to each game. Hero's state is about two kilobytes. |
| One input per message, over a reliable link | The session sends each input once, in order, on the link that lockstep uses. | Relays and sockets are ordered and reliable, so there is no resend logic. A lossy link is out of scope. |
| Hashes of confirmed ticks only | At a checkpoint tick, a peer sends the hash of its state after that tick once every player's input for it is known, and compares it with the others'. | A hash of a predicted state would differ for a good reason. |
| Replay is told to presentation | The step flag `resimulating` is true for each replayed tick. | Sound and effects are made when a tick first runs. A correction that removes an event that was already shown does not remove the sound. That is the cost of the model, and the guide says so. |
| Hero gets a second hero | Rollback needs two players, and the arena has one hero. The arena changes to have one to four, with the one-hero path unchanged. | It is the smallest change that gives Hero's rules two players. The scene, the screen, and the controls are not changed in this milestone. |
| The proof is a simulated link | The evidence is a headless test on `MemoryNet`, natively and as WebAssembly. A live match over a relay on real networks is not part of this milestone. | The result is exact and repeatable. What a real network does is [M52](../ROADMAP.md)'s check. |

## Plan

1. [`specs/rollback-m50.md`](../specs/rollback-m50.md): the session rules, the messages, the arena's changes, and the limits.
2. `examples/hero/arena`: heroes, `Save`, `Load`, `Hash`, and command encoding, with the golden hash unchanged.
3. `engine/rollback`: the session, its messages, and its tests, including a fuzz test of the message reader.
4. The two-peer simulation on a slow link, with the lockstep baseline.
5. `docs/rollback.md`, the ROADMAP, and the registry.

## Evidence required

- **Arena.** One hero gives the golden hash and every existing Hero test unchanged. Two heroes: enemies chase the nearer one, a down hero does nothing, the game is lost when both are down, and a swing hits for each hero. `Save` then `Load` then stepping equals stepping on, for a hundred ticks in several scripted games. Each rejection of `Load` is tested.
- **Session.** Tests cover a correct prediction with no rollback; a wrong one that rolls back by the right number of ticks and reaches the state of a run that had every input; two, three, and four players; the stall at the window and the recovery from it; the order and range checks of messages; a divergence reported as a `*lockstep.DesyncError`; and the replay flag being true exactly for replayed ticks. A fuzz test feeds arbitrary messages without a panic. A steady session allocates nothing in `Advance`.
- **The slow link.** Two peers play 3,600 ticks of Hero's rules with scripted commands over a link with latency up to the window and bursty delivery. Both end with the same hash, and it equals the hash of a single run that had every input at its tick. Neither peer stalls when the latency fits the window. The same link under lockstep with the same input delay stalls, and the test records by how much. The number of rollbacks and the deepest one are recorded.
- **Beyond the window.** A link slower than the window stalls, recovers when it speeds up, and still ends with equal hashes.
- The tests pass natively and as WebAssembly. Every M1 to M49 test and pinned hash is unchanged.

## Results

- The arena has one to four heroes, and one hero gives the golden hash and every existing test unchanged. `Save`, `Load`, and `Hash` pass the round-trip tests over seeded games, and `Load` rejects 55 malformed snapshots without changing the arena.
- The session passes the cases above, natively and as WebAssembly, and a 15-second fuzz run of the message handler found nothing. A steady `Advance`, with rollbacks, allocates nothing.
- On the simulated link, two peers play 3,602 ticks, five games of Hero's rules, with a window of 8 ticks and a delay of 2. With latency from 0 to 8 update rounds, and with bursts, neither peer stalls and both end in the hash of a reference run that had every input. The deepest replay is 7 ticks. Lockstep with the same delay stalls on every link of two rounds or more, about 900 stalls at two rounds and about 11,700 at eight. A link of 20 rounds stalls about 3,430 times, recovers, and still ends in the same hash.
- During fights an arena step took about 1 µs and a save about 100 ns.

## Deviations from the specification

- `Submit` returns `ErrAhead` and records nothing when the local inputs are more than `Window + Delay + 1` ticks past the confirmed tick, which keeps a stalled game from sending more than the receiver accepts.
- `ErrStalled` and `ErrPeerLeft` belong to `engine/rollback` and are not lockstep's.
- A Hash for a tick beyond the receiver's own inputs, or from a peer whose hashes lag by more than the hash ring holds, is a protocol error.
- The latency of the test link is counted in update rounds, because `MemoryNet` counts receiver polls.

## Not checked

- A live match over a relay or a real network, and the picture of a correction, which no screen shows yet.
- The step cost of a game heavier than the arena.

## Risks and open questions

- **Corrections are visible.** A wrong prediction moves a body when the real input arrives. The window bounds the size, and a game can smooth the picture over a few frames. This milestone does not do that.
- **Presentation after a rollback.** A sound or a spark that came from a tick that is then changed is not taken back.
- **Cost.** A rollback replays up to `Window` ticks in one frame. Hero's step is cheap, and a game with a heavy step needs a smaller window. The test measures the arena's step and snapshot and records them.
- **Peers run at different speeds.** A peer that runs ahead stalls at the window, so frame pacing between peers is by stalling, and there is no clock synchronization.
- **Determinism.** Rollback rests on a deterministic step. The arena is, and the physics of [M35](0035-m35-dynamics.md) is, for the same reasons as lockstep.
- **A real network is not tested.** Packet timing, reordering by a relay, and a peer that disappears are for [M52](../ROADMAP.md).

## Out of scope

- Hero's screen, controls, or menu for two players, and rollback over the relay.
- Spectators, late joining, and rejoining a rollback match.
- Lossy transports, input resend, and input compression.
- Smoothing of corrections and rollback of presentation state.
- Rollback for the skirmish or the outpost, which stay lockstep.
- Clock synchronization between peers.
