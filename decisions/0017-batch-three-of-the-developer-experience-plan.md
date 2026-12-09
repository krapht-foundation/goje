# ADR 0017: Do batch three of the developer-experience plan

**Status:** Accepted after batch two (see [ADR 0016](0016-batch-two-of-the-developer-experience-plan.md)). See the [registry](../gaps.md) entry G57.

## Context

The review of the twelve games in `goje-games` put four items in a third batch with the condition that each waits until another game demands it: a browser smoke tool with a state hook, a bot and balance runner, free-form placement properties in the level format, and settings, rebind, and save-slot screens as template source. The maintainer asked for the whole batch before another game exists. The decisions below therefore rest on the evidence of one or two games, and each says so.

## Decision

- **`engine/botrun` is a Preview package** that runs a bot over consecutive seeds and returns, for each run, its outcome (won, lost, or timed out), its length, and its score, with a step limit per run. It aggregates with integer arithmetic only (nearest-rank percentiles, exactly rounded ratios), prints a fixed-width table, and hashes all results so that a balance change shows as a test diff. A copy of the tower-defense `botreport` built on it printed the same table as the original at 12 and at 60 seeds. Bots and rules stay in the games. The seeds, the three outcomes, the single length and score per run, and the table columns rest on two games, so a third may need a spec change; the table text and the hash input are pinned by games, so changing them takes a new spec version.
- **A web build can expose its state on request.** When the page address has `debug=1`, `window.gojeDebug` holds a frozen object with the tick, the state hash, and the logical size. Without the parameter nothing is added and no work is done beyond one integer increment per tick. The parameter and the object are part of the web contract of `platform`.
- **`cmd/smoke` is a Preview command** that serves a game's `dist/web`, drives an installed Chrome, Chromium, or Edge over the DevTools protocol, plays a step file (keys, clicks, drags, wheel, touch, waits, hash expectations, a check for console errors, and screenshots), and exits non-zero with the failing step. It needs no Node and no Playwright. It has its own small WebSocket client, because `netlink/ws` rejects text frames, fragmentation, and large messages on purpose. Only Chrome on macOS has been tried. A hash expectation proves little for a change that the scene's hash does not cover, and the default scaffold has no hash. The step vocabulary and the timings come from tower-defense and the roguelike.
- **Placement properties are level format version 6.** A placement may carry `props`: one to eight entries whose keys have the form of a kind and whose values are a 32-bit integer, a boolean, or a printable ASCII string of at most 64 bytes. There are no floats. A level with no properties keeps its exact bytes and its old version number, and a reader of version 5 or earlier refuses a version 6 level by its number. `levelcheck`, `projectcheck`, and `project.Load` report a bad property with the placement ID. The Level Builder preserves properties byte for byte but does not edit them. Prefabs do not carry them. Zones have none, because no report asks for them. The format rests on one request, the slingshot game's, and the limits rest on its needs. The manifest does not declare keys.
- **The top-down template has three save slots** on the title and the pause screens, with a summary or "empty" for each, a confirm step for delete, and loading that checks the whole restored game before it replaces the running one. The slots store a hand-written snapshot in a `save` envelope, because `statefields` is Preview and the template uses Stable packages only. A recording that loads a slot cannot be replayed. Persisting the settings was already done by the earlier template; a test now covers it. The pause-menu save and the title load rest on two games, and the settings on three. Three slots, per-slot summaries, and confirm-before-delete rest on no outside game.
- **Generated floors need no format.** `docs/levels.md` now says to store a generated map with `statefields.Uint16s` or a saved seed.

## Not done

- **Tile layers for generated floors and a per-cue pitch control** stay open, as before.
- **A manifest declaration of property keys, properties on zones and prefabs, and editing properties in the Level Builder** wait for a second request.
- **A pinch, a local-storage setup, Firefox, and WebKit in `cmd/smoke`.** The browser engine is whichever Chrome-family browser is installed.
- **More genre templates**, as in ADR 0016.

## Consequences

- `make api-check BASE=v0.4.0` lists only additions. No pinned hash, recording, or existing level changed.
- The next release notes must say that the level format has version 6 and that an older reader refuses such a level, name `window.gojeDebug`, and name the two Preview additions `engine/botrun` and `cmd/smoke`. The new commands install with `@main` until then.
- The workflow now runs `make smoke-tool` and `make smoke-level-props`. Whether the scoping in `scripts/changed.py` selects them for a change that touches only `cmd/smoke` or only `level` was not checked.
