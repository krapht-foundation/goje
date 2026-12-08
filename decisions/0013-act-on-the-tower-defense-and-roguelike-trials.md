# ADR 0013: Act on the tower-defense and roguelike trials

**Status:** Accepted after the fifth and sixth outside games. See the [registry](../gaps.md) entries G55 and G56.

## Context

Two outside games were built on the published `v0.3.0`, with no `replace` line and no checkout: Bastion, a tower-defense game with four levels, five towers, a `ui/slots` palette, and a square 47-variant autotile sheet, and Depths, a roguelike with eight generated floors, sixteen monsters, and a drag-and-drop inventory. Every addition of `v0.3.0` that they used worked as documented, and both pinned the same state hashes natively, in WebAssembly, and on linux/amd64.

Their friction logs listed what each game wrote itself or worked around. The user asked for all of it to be fixed. Five workers each took the items of one area, with the rule that every fix is additive, that no pinned hash moves, that a format changes only with a version rule that older readers refuse, and that every new test is shown to fail when its behavior breaks.

## Decision

### Level and project formats

- **Level version 5** adds up to eight named tile layers, `tiles`, with one character per cell from `0-9a-zA-Z`, so a cell holds 0 to 61. It adds `anywhere`, up to 16 placement kinds that may stand on any cell, with the existing rule as the default. Readers are `Board.Tiles(name).At(x, y)` and `Board.TileLayers()`. A reader of version 4 or earlier refuses a version 5 file by its version number, and every existing file keeps its bytes.
- **Project manifest version 3** adds `levels`, one to sixteen distinct paths, and the declared `placementKinds` and `zoneKinds`. `project.Load` checks every level against the declared kinds. `level` keeps its meaning and its error text, and a manifest cannot carry both.
- **`levelcheck`, `projectcheck`, and `tilecheck`** check a game's own files: `levelcheck -project DIR`, `-placements`, and `-zones`, one `projectcheck` line per level, and `tilecheck -layout square47`.
- **The Level Builder preserves** `tiles` and `anywhere` that it does not edit, and exports a version 5 level byte for byte. It does not draw or edit tile layers.

### Input and rebinding

- **`engine.Key`** names a key of either set, and `engine.KeyFor(rune)` returns it. `Input.PressKey`, `HoldKey`, `KeyHeld`, and `KeyPressed` work with either set. `action.CharKey` and `action.AnyKey` build a source, `Source.Key` says which key it reads, and `Map.Keys(name)` returns the keys an action reads under its current bindings, so a camera can follow a rebind.
- **`action.Def.Repeat`** repeats an action from its held ticks, so a rebound movement key repeats and a command key does not. The repeat counters join `AppendState` as a trailer that exists only while a counter runs. An older reader refuses a state with the trailer, and a state without one keeps its bytes.
- **`engine.Typing`** turns keys into typed runes, Backspace, and Enter, with Backspace repeat. It is key-based, US-layout, and deterministic, and it adds nothing to `Input`, so the recording format does not change. `engine.WheelAccumulator` keeps the fractional remainder of a trackpad wheel. `Repeater.RepeatsOnly` leaves out the press tick.
- **`touchpad.Pad.Contains` honors `Active`,** which was a defect. **`ui.Menu.Keys`** takes bindings and repeat for Up and Down.

### State, testing, and numerics

- **`statefields.Bytes`, `Uint16s`, and `Int32s`** describe a slice in 8-byte words, so a floor of 2,016 cells costs 252 fields, and eight floors fit in the 8,192-field bound that guards a hostile dump. `desync.FieldDiff.Location` reports the run, the chunk, the byte offset, and the element. The path suffixes `.w1`, `.w2`, and `.w4` are reserved.
- **`Runtime.StateHash`** gives a golden test the hash of the running scene. **`enginetest.Raster`** draws a frame headlessly into an `image.NRGBA` and writes a PNG. It copies the pixel rules that `smoke-pixels` proves and does not promise GPU pixels.
- **`platform.NewMemoryStore`, `rng.Perm`, `Fine.Round`, `FineVec2.WithLength`, and `replay.Identity`** are small helpers that both games wrote. `Identity` folds a seed or a binding table into the content hash, so the recording format has no new field.

### Widgets and flow

- **`slots.Group`** drags between grids and reports a `Ref{Grid, Slot}` for each end, and `Grid.Rows` with `Offset` scrolls a list longer than the window. **`ui.Menu`** gained `RowHeight`, `Offset`, `Icon`, `DrawItem`, and a scrollbar. The zero values draw as before.
- **`flow.Reset`** replaces the whole stack, and **`flow.PopWith`** hands a value to the screen below through `Receiver.Returned`. The stack does not hash or snapshot the value, so a scene stores what matters in state that it hashes.

### Tools and docs

- **`goje assets`** works for a game that has only `goje.json`. The bundle gained a `ground` kind at the project's ground size and a `score` kind. A derived manifest names a level `level` when there is one and after the file stem when there are several.
- **`goje new`** accepts flags after the name, says what is wrong with its arguments, and takes `-empty` for a scene with no sample assets.
- **The release runbook** bumps the guides, the README, `SECURITY.md`, and the tutorial in the release commit before the tag, and `scripts/check-versions.py` fails when they disagree. The module's README at a tag therefore names its own version.
- **`vision.CastLit` and `vision.Explored`** give a light radius and a remembered-cell set with a binary form for saves.

## Not done

- **The Level Builder cannot draw or edit tile layers,** and a game that wants them authors the layers in its own tool.
- **`Typing` is not text input.** It follows the US layout and ignores caps lock, so a non-US keyboard reaches the keys by position. A real `Input.Text` would put typed text in the recording and remains a decision for a game that needs it.
- **`Raster` is not the GPU.** Pixels differ by about a channel step and on edges.
- **Single-game limits stay:** the 16-cue limit that Depths reached, and paging in `ui.Menu`, which the wheel and the selection scroll instead.

## Consequences

- `make api-check BASE=v0.3.0` lists only additions. No pinned hash, recording, or existing file changed.
- The next release notes must name level version 5, project manifest version 3, the action-state trailer, the two new asset kinds, the reserved `.w1`, `.w2`, and `.w4` suffixes, and that `ui.Menu`, `action.Def`, `action.State`, and `engine.Repeater` gained fields, which breaks an unkeyed struct literal.
- Both games can drop their own `rules.Level` packing, key tables, repeat filters, software canvas, and in-memory store when they move to the next release. That migration is the next trial of these fixes.
