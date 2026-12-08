# Goje flyers, version 1

This document is the contract of the `engine/flutter` package: a swarm of small flyers, such as butterflies and fireflies, that wander inside a rectangle, land on flowers, scatter from threats, and return. The [creatures guide](../docs/creatures.md) shows how to use it. The numbers it relies on are in [Fine mathematics, version 1](fine-math-v1.md). The package is Preview in [the stability tiers](../docs/stability.md).

## Scope and ownership

Goje owns the flight, the landing, the scatter, the wing phase, and the height. The game owns the drawing, the seed, the flowers, and the threats. **A swarm is cosmetic by design.** Nothing in the package reads or changes game state, and a game keeps a swarm out of its state hash, its snapshot, and its rules. The package makes no claim about the swarm after a load: a game starts it again from its seed.

## Determinism

All arithmetic is `fixed.Fine` and integer. The package uses no float and no clock. Every random number comes from one `engine/rng` stream that the swarm owns, which starts as `rng.New(seed)` and is the exported field `Rand`. One seed, one `Config`, and one history of threats give the same flyers on every desktop and browser target. A game that wants a reproducible picture keeps its swarm's seed fixed.

## Configuration

`New(seed, n, cfg)` returns `ErrConfig`, wrapped with the reason, and no swarm, for:

- `n` below 0 or above `MaxFliers` (4,096). A swarm of 0 is valid.
- A `Home` whose `Max` is below its `Min` on either axis. A rectangle of no width or height is valid, and the flyers then stay on a point or a line.
- More than `MaxFlowers` (1,024) flowers, or a flower outside `Home`, edges included.
- A `Speed` that is not above 0 or is above `MaxSpeed`, one tile a tick.
- A negative `Fear`. A fear of 0 means nothing scatters a flyer.
- A `Rest` that is not `0 <= Rest[0] <= Rest[1] <= MaxRest`, where `MaxRest` is 2²⁰.

`New` copies the flower list. It places each flyer at a random point of `Home` in `[Min, Max)`, gives it a random wing phase, and picks its first flower, or a random wander point when there are none, in that order for each flyer.

## One tick

`Step(threats)` advances the flyers in order and allocates nothing. For one flyer:

1. The wing phase advances by 2²⁹ when it is flying or scattering and by 2²⁶ when it rests, in a `uint32` that wraps.
2. When `Fear` is above 0 and the flyer is not scattering, the first threat in the list within `Fear` tiles, by the squared distance, scatters it: it draws a duration from 50 to 109 ticks and takes a velocity of twice `Speed` directly away from the threat, or along +x when it is exactly on the threat.
3. A resting flyer is still, its height shrinks by 7⁄8, and it flies again when its ticks end. A scattering flyer keeps its velocity until its ticks end, and then flies again.
4. A flying flyer lands when the squared distance to its flower is below the square of the larger of 1⁄10 tile and `Speed`, and draws its rest from `Rest[0]` through `Rest[1]`. Without flowers it picks a new wander point when it is within 1⁄4 tile of the current one. Otherwise it adds `Speed ÷ 12` toward its goal and a random jitter of up to the same size on each axis, damps the velocity by 15⁄16, and limits its length to `Speed`.
5. The flyer moves by its velocity. A flyer that would leave `Home` is put on the edge and has that velocity component reversed. The edge is inclusive, so a flyer is always inside `Home`.
6. The height is 3⁄8 tile, or 3⁄4 while scattering, plus a bob of up to 1⁄16 that follows the wing phase.

The order of the draws and the roundings is part of this version. `Tile` is the position rounded to a `fixed.Vec2`, `Height` is the height as a `fixed.Num`, and `WingsOpen` is the top bit of the phase being 0.

## Verification

The package's tests pin that flyers stay inside `Home` and land, that two swarms of one seed are equal bit for bit, that a threat on or beside a landed flyer scatters it from every direction and it calms down, that fireflies never land, that a flyer at the largest speed still lands, the refusal of every bad configuration, valid extremes such as a point, a line, and the whole `fixed.Num` range, the copy of the flowers, the absence of allocation, and a hash of eight seeded swarms. The hash is checked natively, on linux/amd64, and in WebAssembly.
