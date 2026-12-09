# Goje bot and balance runner, version 1

This document is the contract of the `engine/botrun` package: a runner that plays a game many times with a scripted bot and reports how the runs went. The [testing guide](../docs/testing.md#balance-a-game-with-a-bot) shows how to use it. The package is Preview in [the stability tiers](../docs/stability.md).

## Scope and ownership

Goje owns the loop over seeds, the step limit, the outcome vocabulary, the aggregate arithmetic, the text of the table, and the hash of a set of runs. The game owns everything that makes a run mean something: the rules, the bot, the levels, what a step is, what the length and the score are, and every statistic that is specific to the game, such as a mix of towers, the cause of a death, or the turns spent on each floor. The package imports no game and no bot. It is not a test framework, and it does not compare a result with a bound: a game decides what a good win rate is.

The package is built from two games that already had a bot and a report: a tick-based tower defense, in which a bot acts every sixth tick, and a turn-based roguelike, in which each decision is one turn. Four choices rest on only those two games, and a third game may show that they are wrong: the seeds are consecutive, a run has one length and one score, the outcomes are won, lost, and timed out, and the table has a fixed set of columns. The package changes in a minor release while it is Preview.

## Runs

`Run(cfg, factory)` plays `cfg.Runs` runs and returns `Stats`, whose `Results` are in seed order.

- The seed of run `i` is `cfg.Base + i`, computed in `uint64` and wrapping at 2⁶⁴. The factory is called once for each seed, with the seed, and returns a `Game`. Consecutive seeds are as good as any other for `engine/rng`, because `rng.New` makes unrelated streams from seeds that differ by one. A game that wants another seed sequence derives its own seed from the one it is given.
- A `Game` has a `Step` function and optionally a `Length` and a `Score` function. `Step` lets the bot act and advances the game by one tick or one turn, and returns `Playing` while the run goes on, `Won`, or `Lost`. Where the bot acts less often than the game ticks, the step function decides, as the tower-defense bot does with `if tick%6 == 0`.
- A run calls `Step` until it returns something other than `Playing`, or until it has been called `cfg.Limit` times. A run that is still `Playing` after `cfg.Limit` steps ends as `TimedOut`. A run that returns `Won` or `Lost` on the call numbered `cfg.Limit` keeps that outcome. `Limit` counts steps and not game time, so a game whose turn does not equal a step sets a limit that is safe for both.
- After the run ended or timed out, `Length` and `Score` are called once each, in that order, if they are not nil. The length is `Length()` or else the number of `Step` calls, and the score is `Score()` or else 0. Both are `int64`, may be negative, and are not interpreted by the package.
- `Run` returns an error, and plays nothing, when the factory is nil, `cfg.Runs` is less than 1, or `cfg.Limit` is less than 1. It does not recover a panic.
- `cfg.Workers` of 0 or 1 plays the runs one after another on the caller's goroutine. A larger number plays that many runs at once on goroutines that take the next seed from a counter. Each result is written to its own index, so the order and the content of `Results` are the same for every number of workers, provided that the factory and the steps of different runs share no mutable state. The factory may be called from several goroutines and in any order when `Workers` is greater than 1, and in seed order otherwise.
- A game that records more than the length and the score for each run keeps its own slice, indexed by `seed - cfg.Base` inside the factory, and reads it after `Run` returns.

## Aggregates

All arithmetic is on integers.

- `Stats.Count(o)` counts the runs with the outcome `o`.
- `Stats.Length(only...)` and `Stats.Score(only...)` summarize the lengths and the scores of the runs with one of the outcomes given, or of all runs when none is given. `Summarize(values)` does the same for any list of `int64`, such as the means of a level generator over many seeds, and sorts the list in place.
- A `Summary` holds `N`, `Sum`, `Min`, `Max`, `P50`, `P90`, and `P99`, and is all zero for an empty list. A percentile `p` is the nearest-rank percentile: the value at the 1-based rank `ceil(p×N/100)` of the sorted values. It is always one of the values, with no interpolation, so the median of an even number of values is the lower middle value. `Sum` wraps in two's complement when the values do not fit.
- `Ratio(num, den, places)` formats `num/den` as a decimal with 0 to 9 places, rounded to the nearest with ties away from zero, exactly, with no floating point. A result that rounds to zero has no sign. It returns `-` when `den` is not positive. `Summary.Mean(places)` is `Ratio(Sum, N, places)`.

## Golden run

`Stats.Hash()` is a 64-bit FNV-1a hash (offset basis 14695981039346656037, prime 1099511628211) of these bytes, each integer as little-endian two's complement: the number of runs as 8 bytes, and then for each run in order its seed as 8 bytes, its outcome as 1 byte, its length as 8 bytes, and its score as 8 bytes. The outcome numbers are `Playing` 0, `Won` 1, `Lost` 2, and `TimedOut` 3, and are fixed for this version. A test that pins the hash fails when any outcome, length, or score of any run changes, or when the number of runs does. The hash says that something moved and not what, so a game also pins the text of `Table`, which shows which statistic moved. Both are the same on every target for a deterministic game, and the package tests pin them natively, under WebAssembly, and on linux/amd64.

A bot is a part of the game for this purpose. A change to a bot, to a rule, to a level, or to a seed moves the hash, and the person who moves it writes the reason beside the pinned value, as for a state hash.

## Table

`Table(w, rows)` writes a header line and one line for each `Row`, which has a name and a `Stats`. The columns, in order, are the name, `runs`, `won%`, `lost%`, `timeout%`, and the length as `len mean`, `len min`, `len p50`, `len p90`, `len max`. When any run of any row has a score other than 0, five more columns follow with the same statistics of the score and the prefix `score`. The three percentages are the share of all runs in percent, and every mean has one decimal, both through `Ratio`; the other cells are integers. Cells are separated by two spaces. Each column is as wide as its widest cell in runes. The name is left-aligned and the other cells are right-aligned, so no line ends in a space. Each line ends in `\n`. `Table` returns the first write error.

A change to the columns, their order, or the rounding is a change to this version, because games pin the text.

## Determinism and cost

The package reads no clock, no random generator, and no environment, and uses no floating point and no map. Its results are a function of the factory, the steps, and `cfg`. `Run` allocates one `Results` slice, and one `Game` and its closures for each run, whatever the number of steps. `Hash` and `Summarize` allocate nothing. `Stats.Length` and `Stats.Score` allocate one slice of the runs.

## Verification

The tests pin, on every target, the seed sequence and its wrap, the stop at the limit and the exact boundary of it, the equality of one worker and eight, the invalid configurations, the nearest-rank percentiles, the rounding of `Ratio` at its ties and carries, the hash of a known set of runs (also computed by an independent implementation in another language) and that each field of each run moves it, the absence of allocation in `Hash`, and the text of a table. The tower-defense `botreport` table was rebuilt on the package in a scratch copy of the game and printed the same win rates, mean lives, mean stars, and mean lost waves as the original tool for 12 and for 60 seeds of every level and bot.
