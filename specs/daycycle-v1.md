# Goje day clock and light curve, version 1

This document is the contract of the `engine/daycycle` package: a deterministic game clock that counts simulation ticks into minutes, and a curve of keyed colors over the day. The [life-sim guide](../docs/lifesim.md) shows how to use it. The package is Preview in [the stability tiers](../docs/stability.md).

## Scope and ownership

Goje owns the arithmetic: how ticks become minutes, when a day ends, what a label says, how a color is mixed, and the byte encoding of a clock. The game owns how long a minute is, when its day starts and ends, what happens at the end of a day, which colors it keys, and what it does with the result. The package imports only a few standard packages, reads no clock, draws no random number, and uses no float. A test enforces it.

## The clock

- A `Clock` has six `int32` fields: `Day`, counted from 1; `Minute`, the minutes since the midnight that opens the day; `Tick`, the ticks into the current minute; `PerMinute`, the ticks in a minute; and `Start` and `End`, the first and last minute of a playable day.
- `NewClock(perMinute, start, end)` returns `ErrClock` unless `1 ≤ perMinute ≤ 2³¹−1`, `0 ≤ start < end`, and `end ≤ 2880`. An end after 1440 is after midnight: 1560 is two o'clock in the morning of the next calendar day. It returns day 1 at `start`, tick 0.
- `Advance(n)` moves the clock by `n` ticks and reports whether `Minute` has reached `End`. At `End` the tick is 0 and the clock stays until `NewDay`; ticks that would pass `End` are dropped. An `n` of 0 or less moves nothing. The arithmetic is in 64 bits and does not overflow for any `n`. A clock whose `PerMinute` is below 1 reports the end and moves nothing.
- `NewDay` adds 1 to `Day`, which stops at 2³¹−1, and sets `Minute` to `Start` and `Tick` to 0.
- `Hour` is `Minute / 60 % 24`, and `OfDay` is `Minute % 1440`. `Label` is `h:mm AM` or `h:mm PM` with `h` from 1 to 12 and the minute in two digits: minute 0 is `12:00 AM` and minute 720 is `12:00 PM`. `AppendLabel` appends the same text without allocating.

## The encoding

`AppendBinary` appends 24 bytes: `Day`, `Minute`, `Tick`, `PerMinute`, `Start`, `End`, each as a little-endian `int32`, in that order. The encoding is stable for this version. `UnmarshalBinary` accepts exactly 24 bytes that encode a state that `NewClock`, `Advance`, and `NewDay` can reach, and otherwise returns `ErrClock` and changes nothing: `Day ≥ 1`, `PerMinute ≥ 1`, the range as for `NewClock`, `Start ≤ Minute ≤ End`, `0 ≤ Tick < PerMinute`, and `Tick = 0` when `Minute = End`. `Hash` is the 64-bit FNV-1a digest of those 24 bytes, with the offset basis 14695981039346656037 and the prime 1099511628211.

## The curve

- A `Key` is a minute from 0 to 1439 and a `color.NRGBA`. `NewCurve` returns `ErrCurve` for no keys, a minute outside the day, or minutes that are not strictly ascending, and copies the keys. One key is a constant color.
- `At(minute)` takes the minute modulo 1440, with a negative minute counted back from midnight. Let `a` be the latest key at or before the minute and `b` the next key, wrapping from the last key to the first through midnight, let `span` be the minutes from `a` to `b` (1440 for a single key), and `at` the minutes from `a`. Each of R, G, B, and A is `(x·(span−at) + y·at + ⌊span/2⌋) / span` with integer division, where `x` and `y` are the channel of `a` and of `b`.
- So a key's own minute returns its color exactly, a channel never leaves the range of its two keys, a channel changes in one direction between keys, and the result is the true weighted mean rounded to the nearest integer, a half rounded up. The numerator is below 255 · 1440, so nothing overflows. The channels are not premultiplied by alpha.
- A `Curve` made without `NewCurve` has no keys and returns the zero color.

## Not in this version

A curve of more than one dimension, easing, a calendar of months or seasons, weather, and the position of the sun. A game derives them from `Day` and `OfDay`.
