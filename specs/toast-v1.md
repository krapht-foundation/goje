# Goje toast queue, version 1

This document is the contract of the `ui/toast` package: a short queue of timed, fading messages. The [life-sim guide](../docs/lifesim.md) shows how to use it. The package is Preview in [the stability tiers](../docs/stability.md).

## Scope and ownership

Goje owns the timing: how long a message shows, how it fades, and what a repeat does. The game owns the words, where they are drawn, and in what color. A queue counts ticks, never reads a clock, and is presentation state: a game keeps it out of its hash and its saved state, because it does not change a rule.

## The queue

- `New(life)` makes a queue whose messages show for `life` ticks, with `life` limited to 1 through 2²⁰. The zero `Queue` has a life of 0 and drops every message at its first `Step`.
- `Add(text)` appends a message with `life` ticks left. When `text` equals the newest message's text, it sets that message's ticks left to `life` and adds nothing. When `Max`, which is 4, messages show, the oldest is dropped first. `Add` allocates nothing.
- `Step` takes one tick from every message and drops the ones with no tick left, so a message added by `Add` is gone after `life` calls of `Step`, and the others keep their order.
- `Len` is the number of messages, and `At(i)` returns the text and opacity of message `i`, with 0 the oldest. For `i` outside 0 to `Len()-1` it returns `""` and 0.
- A message with ticks left `left` and `fade = life / 4` has the opacity 255 when `left ≥ fade`, and `255 · left / fade` in integer arithmetic otherwise, so the opacity falls in steps to above 0 on the last tick. A life below 4 has no fade.
- `Clear` drops every message.
