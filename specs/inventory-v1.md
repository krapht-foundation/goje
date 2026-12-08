# Goje item bag, version 1

This document is the contract of the `engine/inventory` package: a row of item slots with a hotbar. The [life-sim guide](../docs/lifesim.md) shows how to use it. The package is Preview in [the stability tiers](../docs/stability.md).

## Scope and ownership

Goje owns the slot arithmetic: stacking, overflow, taking, the selection, and the byte encoding. The game owns everything else about an item: its number, its name, its icon, its stack limit, and what using it does. The framework carries no item table, because every game's items differ, and an item is a bare `Item`, a `uint16`. `None`, which is 0, is the empty slot, and a game numbers its items from 1. The game passes an item's stack limit to `Add`.

## The bag

- A `Slot` is an `Item` and a `Count` of type `uint16`. An empty slot is the zero `Slot`. Every other slot has a count of at least 1, and `Add` and `Take` keep that true.
- A `Bag` has `Slots`, `Hotbar`, and `Selected`. The first `Hotbar` slots are the hotbar, and `Selected` is a hotbar index. `New(slots, hotbar)` returns `ErrBag` unless `0 ≤ slots ≤ 1024` and `0 ≤ hotbar ≤ slots`, and selects slot 0.
- `Add(item, n, stack, from)` limits `stack` to 1 through 65535, fills the slots from `from` on that hold `item` and have a count below `stack` in slot order, and then puts what is left on the empty slots from `from` on in slot order, `stack` at most on each. It returns what did not fit. It touches no slot before `from`, a `from` below 0 is 0, and a `from` at or beyond the end adds nothing. It adds nothing and returns `max(n, 0)` for the item `None` and for `n ≤ 0`.
- `Count(item)` is the sum of the counts of the slots that hold `item`, and 0 for `None`.
- `Take(item, n)` removes `n` items from the last slots first, so that the hotbar empties last, and sets an emptied slot to the zero `Slot`. It changes nothing and returns false when `n` is negative or the bag holds fewer than `n`. A `Take` of 0 returns true.
- `Cycle(d)` moves `Selected` by `d` around the hotbar for any `d`, and does nothing when `Hotbar` is below 1. `Select(i)` ignores an `i` outside the hotbar. `Current` returns the selected slot, and the zero `Slot` when there is no hotbar.

## The encoding

`AppendBinary` appends the slot count, `Hotbar`, and `Selected` as little-endian `uint16`, and then each slot's item and count as little-endian `uint16`: 6 + 4 · slots bytes. The encoding is stable for this version. `UnmarshalBinary` accepts exactly that length for at most 1024 slots, a hotbar not larger than the bag, a selection below `max(Hotbar, 1)`, and slots that are either both zero or both nonzero, and otherwise returns `ErrBag` and changes nothing. It reuses the slot storage when it is large enough. `Hash` is the 64-bit FNV-1a digest of the encoding, with the offset basis 14695981039346656037 and the prime 1099511628211.

## Not in this version

Items that differ within a kind, such as a tool with wear, a stack that remembers who dropped it, dragging a stack between slots, and a bag that grows. A game keeps per-item state in its own tables, keyed by the slot or the item.
