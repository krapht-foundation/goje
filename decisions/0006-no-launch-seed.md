# ADR 0006: Give a game no launch seed

**Status:** Accepted after the Flappy trial of `v0.1.0`. See the [registry](../gaps.md) entry G46.

## Context

An outside author built a Flappy-style game on `v0.1.0`. It needed a different pipe layout on every run, drawn from `engine/rng`. [The replay rules](../docs/replays.md#make-a-scene-replayable) forbid reading `Tick.Number`, and a scene factory, `Enter`, and `flow.Factory` receive no input and no tick, so the guides gave no place to take a seed from. The author seeded each run from the number of ticks that the title or game-over screen had waited, which is input and therefore recorded.

The options were:

1. **Document that pattern and add nothing.**
2. **Give the runtime a launch seed**, stored in the recording and handed to the first factory, for example through a new argument of `engine.SceneFactory` or a field of `Runtime`.
3. **Give `Tick` a seed field** that the host fills from a clock or the operating system and the recorder stores.

## Decision

Option 1. The guides now describe the pattern in [Seed a run](../docs/replays.md#seed-a-run), and the engine does not change.

## Why

- The [replay format](../specs/replay-v1.md) is a Stable contract. A seed in the recording changes the format, and with it every recording and every save that carries one. One game's need does not justify a format version.
- Option 2 changes the type of `engine.SceneFactory`, which every game and every example implements. That is an incompatible change to a Stable package for a problem that has a working answer.
- Option 3 puts a value from outside the input into the simulation, which is the thing that the replay rules exist to prevent. The recorder would have to store it, which is option 2 again.
- The tick count that a person waits is real input. It differs between runs, replays exactly, and needs no change to the host, the recorder, or the formats.
- The cost of the pattern is that a game must put a screen before the first play screen, and wrap the factory of the whole game with `replay.Record`. Games that go straight into play have no such screen, and a game with only one fixed layout does not need a seed.

## Consequences

- No API changes, and the format and the tier table stay as they are.
- A game that wants a different layout on its very first frame, with no screen before it, has no sanctioned seed. This is the case to watch.
- The decision is revisited if two or more games outside this repository ask for a seed that the pattern cannot give them. The expected form then is a field of the recording header with a new replay format version, not a change to `SceneFactory`.
