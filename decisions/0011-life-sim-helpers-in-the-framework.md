# ADR 0011: Put the helpers of a top-down life sim in the framework

**Status:** Accepted after the farm game. See the [registry](../gaps.md) entry G53. [ADR 0012](0012-close-the-gaps-that-work-can-close.md) later added the slot widget, the second looping channel, the mouse wheel, and the manifest extension that the list of what was not added names.

## Context

An outside author built a Stardew Valley-like game with only the guides: a map with a lake, a house that the player can enter, a garden with butterflies, a cow, a day and night cycle, crops, fishing, saves, replays, generated sound, and touch controls. The game ran natively and in the browser, replayed to the same hash on both targets, and used Goje's sprites, collision, flow, replay, save, routes, and packaging well. Goje had nothing for a square-map autotile, a follow camera, an orthogonal draw order, a day clock, an inventory, a touch pad, or a single description of state, so the author wrote eleven small packages with no game imports. The camera was the third outside game's version of the same helper, after the slingshot game and the roller coaster, which is the condition that [ADR 0007](0007-top-down-support-by-recipe.md) set for adding one.

The user asked for all of them to be lifted into the framework, and for a font bug that the author found to be fixed.

## Decision

All of the following are new Preview packages. A maintainer review of each fixed defects in the author's version, which the reports list, and none adds an identifier to a Stable package.

- **`engine/autotile`:** neighbor masks for square grids, with corner reduction and 47 variants.
- **`engine/view`:** a fixed-point follow camera with smoothing, a dead zone, bounds, zoom, and conversion between screen and world; the range of visible cells; an orthogonal tilemap draw with layers; and a back-to-front order list. The camera returns an `engine.Camera`, so shake, parallax, culling, and effects keep working, and `engine.Camera` is untouched.
- **`sprite/anim`:** a clip animator by action and facing. It is a separate package, because `sprite` does not import the canvas.
- **`engine/daycycle`:** an integer clock and a color curve with exact interpolation.
- **`engine/inventory`:** a bag and a hotbar, with the stack limit passed by the game. The framework carries no item table.
- **`ui/toast` and `ui/touchpad`:** timed messages and a multi-touch pad drawn with a `ui.Style`.
- **`engine/gfx` and `engine/enginetest`:** a canvas wrapper that tints every image, and a test canvas that counts and hashes calls.
- **`engine/statefields`:** one `Fields` method that drives the hash, the description for desync tools, and the snapshot writer and reader, with versions for migration. It is a separate package and not part of `engine/save`, because the hash and the desync list have nothing to do with the save envelope.
- **`engine/critter` and `engine/flutter`:** a weighted state machine for animals, and a butterfly and firefly swarm. The swarm is cosmetic by design and must stay outside the hash.
- **The font bug is fixed in the quad geometry,** in `internal/platform/driver`. A textured quad samples a small inset inside its source region, because the rasterizer snaps the corners of a quad to a coarse grid and interpolates the texture coordinates from the exact corners, so a pixel at the edge read the neighboring texel. The blank glyph drew a thin line at 1× and at fractional scales, in the web host, and the desktop host builds the same quads. A new smoke fails without the fix and passes in Chromium, Firefox, and WebKit.
- **Four guides:** [tilemaps](../docs/tilemaps.md), [the clock, bag, and controls of a life sim](../docs/lifesim.md), [state](../docs/state.md), and [creatures](../docs/creatures.md).

## Not added

- **A slot widget in `ui`,** a second looping audio channel, a mouse wheel, level metadata, and a tile layer in the level format. Each needs its own design, and the last three change a format or a Stable type. The guide for the life sim lists what a slot widget would need.
- **A manifest extension for square autotile sets.** The manifest still rejects an `autotile` together with a custom `groundSize`. The tilemaps guide says how a square game authors and loads a 47-tile sheet as a plain image, and what an extension would need.
- **A virtual joystick,** because the farm uses a D-pad.
- **Strings, floats, maps, and field names in `statefields`.**

## Consequences

- The font fix changes which texels a textured quad samples at the edge, and no pixel changes at whole scales. Hero's pinned frame hash and golden hash are unchanged on all targets.
- The 47-variant numbering is the ascending order of the reduced masks, laid out in eight columns. It was written from the common blob sheet and was not checked against a published one, so a sheet drawn for another order needs a table.
- A farm made before this change needs edits for the new signatures, and the farm in `goje-games` was moved.
- Eleven Preview packages are a large surface. They move to Stable one at a time after a game that was not part of this trial uses each of them, and some may be removed, `critter` first, because nothing in the platformer or the skirmish shared its shape.
