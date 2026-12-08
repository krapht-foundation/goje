# ADR 0014: Fix the findings of the ports to v0.4.0

**Status:** Accepted after the ports of Bastion and Depths. See the [registry](../gaps.md) entries G55 and G56.

## Context

Bastion and Depths were ported from `v0.3.0` to `v0.4.0`, and each port listed what the fixes of [ADR 0013](0013-act-on-the-tower-defense-and-roguelike-trials.md) did not settle, with a reproduction. The user asked for all of those findings to be fixed. Four workers each took one area, under the same rules as before: every change is additive, no pinned hash moves, a format changes only with a version rule that older readers refuse, and every new test is shown to fail when its behavior breaks.

## Decision

- **`ui.Menu` repeat defect.** The repeat counter moved from `MenuKeys` into the `Menu`, so a game that assigns a whole `MenuKeys` value on every tick no longer resets it. `MenuKeys` is pure configuration.
- **`ui.Menu` on touch.** `Menu.ActivateOnRelease` selects a row on press and activates it only when the release is over the same row, and `Menu.DragScroll` scrolls the rows with a drag of at least `ui.DragScrollDistance` pixels, so a drag never activates a row. Both are off at zero. **`ui/slots`** draws a scrollbar, in the column right of `Grid.Bounds()`, when a grid scrolls.
- **`action.Def.RepeatsOnly`** leaves the press tick out of `State.Repeated`, as `Repeater.RepeatsOnly` does. It is configuration, so the state bytes are unchanged.
- **`Fine.Floor` and `Fine.Ceil`** sit beside `Round`. The documentation of **`FineVec2.WithLength`** now says how it differs from `Normalize().Scale`, which still gives the old values for a game that pins a per-tick hash.
- **`engine.Typing.Only`** is a mask of `Letters`, `Digits`, `Spaces`, and `Symbols`, with the zero value permissive. A mask replaces a function field, which would make `Typing` non-comparable.
- **`goje assets`** with only `goje.json` now says which files it did not cover and that an `assets.json` covers them. It does not derive more kinds from names, because a naming convention would turn every stray file into an asset and move the lock of every existing project. A new asset kind, **`autotile`**, validates a 47-variant square sheet at the project's ground size and locks its hash.
- **`tilecheck -layout square47`** reads the tile size from the PNG, as the width divided by 8 and the height divided by 6, when `-size` is absent. **`levelcheck -project DIR FILE`** reads a relative `FILE` from `DIR` first.
- **Tile-layer ranges.** A version 3 manifest may declare `tileLayers`, one to eight layer names with a maximum of 0 to 61 each. `project.Load` checks every level against it, `levelcheck -project` therefore does too, and `levelcheck -tiles NAME=MAX,...` checks a level outside a project. A reader of `v0.4.0` refuses the field as unknown.
- **`vision.ExploredHeader` and `Explored.CellsAt`** map a byte offset that `desync.FieldDiff.Location` reports in the binary form of an explored set to the cells that byte holds.
- **The sound bank holds 64 cues,** up from 16. The limit was one constant in the sound queue, and nothing in a recording, a file, or a host's output depends on it. The music bank stays at 16, because the specification fixes it and the ambience voice is one of its tracks.

## Not done

- **Deriving a bundle from names.** See above.
- **Tile layers for generated floors, and a pitch control on a cue.** Both need a design that a second game would confirm.
- **A pointer scroll on `ui/slots`.** The wheel and the bar scroll a grid. Dragging the bar is not implemented.

## Consequences

- `make api-check BASE=v0.4.0` lists only additions, and no pinned hash, recording, or existing file changed.
- A scrolling `ui/slots` grid draws two more pixels per row of its bar than before. A game leaves the column right of `Bounds()` free.
- The next release notes must name the `tileLayers` field that `v0.4.0` refuses, the `autotile` asset kind, and the 64-cue sound bank.
