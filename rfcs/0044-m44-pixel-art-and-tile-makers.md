# RFC 0044: M44 — Pixel Art Maker and Tile Maker

**Status:** Proposed. The formats and behavior are in [the pixel art project specification](../specs/pixel-art-project-v1.md) and [the tile set specification](../specs/tile-set-v1.md).

## Problem and goal

The [Pixel Art Maker](0011-m10-pixel-art-maker.md) paints one flat transparent sheet with a pencil and an eraser. A sprite with a body, a shadow, and a held item has to be painted on one layer, so a change to one part redraws the others. It has no frames, so a walk cycle is drawn by hand in one wide image, its rectangles are measured in the [Sprite Clip Editor](0010-m9-sprite-clip-editor.md), and a change to the art means doing both again. Its colors are a fixed preset and a custom color, so a palette cannot be kept or shared. The [Tile Maker](0007-m6-tile-maker.md) draws one 32 × 16 ground tile, so a level shows the same tile in every cell, with no edge where the ground ends.

The goal is that a developer can draw a layered, animated sprite in the Pixel Art Maker and download a sheet and its clips that a game loads without any edit, and can draw a set of ground tiles in the Tile Maker whose edges the game picks by what lies next to each cell. The roadmap's evidence is that each feature has a browser smoke and that an authored sheet loads in a game with no hand edits.

## What the milestone adds

- **Layers.** A document has 1 to 16 layers, drawn bottom to top. A layer can be added, renamed, moved, hidden, and removed, and the pencil paints on the active layer. Export flattens the visible layers.
- **Frames and clips.** A document has clips, and a clip has frames in playback order, each with a duration in ticks and one cel for each layer. A timeline adds, copies, moves, and removes frames and clips, and plays a clip in the editor at 60 ticks a second.
- **Onion skinning.** The view can show up to three frames before the active frame and three after, tinted and faint. It never reaches an export.
- **Palettes.** A document keeps up to 256 swatches. A swatch is added from the current color, changed, removed, filled from the artwork's colors, and filled from a palette PNG, and the palette can be downloaded as a PNG. Changing a swatch recolors every pixel that had its old color.
- **A project file.** A layered document is saved and opened as one JSON file, so layers, frames, and the palette survive. A plain PNG still opens as a one-frame document.
- **A direct handoff to games.** Export writes the sheet PNG and a [version 1 sprite sheet](../specs/sprite-sheet-v1.md) JSON from the timeline, so a game loads them with `sprite.Decode` and no step in the Sprite Clip Editor.
- **Autotiling.** The Tile Maker edits a set of 16 ground tiles, one for each combination of the four neighbors that are ground. It can generate the edges from the plain tile, previews the set on a map the user paints, and downloads one PNG. A project names the set, and `tile.Set` and `project.Load` give a game the tile for each cell.

## Decisions

| Decision | Direction | Consequence |
| --- | --- | --- |
| Where the editing code lives | Go keeps the document, its history, and every file codec in `internal/pixelart` and `internal/tilemaker`. The browser keeps pointer and keyboard events, drawing the view, and file handoff, as in M10. | The rules are tested headlessly on native and WebAssembly, and a browser smoke checks that the page shows and downloads what Go holds. |
| Layers are shared by every frame | A cel is the pixels of one layer in one frame. A layer's name, visibility, and place are the same in every frame. | A hidden shadow layer is hidden in the whole sprite. A frame costs one cel for each layer. |
| Clips own their frames | A clip is a name and a list of frames, and a frame belongs to one clip. | There is no range arithmetic when a frame is inserted or removed, and a sheet clip has the frames it lists. A frame used by two clips is copied. |
| One pivot for the document | The pivot is a point of the canvas, and every exported frame has it. | The common case, a sprite that stands on one point, is one field. A pivot that moves between frames is for the Sprite Clip Editor in M45. |
| The project file | One JSON object of at most 8 MiB, with each cel as a base64 PNG or an empty string for a transparent cel. | One file to download and open, with no archive reader. Opening bounds the decoded pixels at 64 MiB before any cel is decoded. |
| The export | Frames are laid out left to right and top to bottom in a grid of as many columns as fit in 512 pixels. A frame identical to an earlier one shares its rectangle. The JSON is version 1. | The result passes `spritecheck` and `sprite.Decode`. A document that does not fit 512 pixels or 1 MiB is refused with the limit named. Events and hitboxes are not exported: they are M45's. |
| Opacity and blend modes | Not added. A layer is normal and opaque where it has pixels, and the pencil paints opaque colors. | Flattening is the "over" operator on straight-alpha pixels with no rounding choices that matter to an author. |
| Palette as the way to share colors | A palette is part of the project, is read from and written to a PNG, and recolors on edit. | No new palette format. A PNG palette from other tools opens, and one made here opens in them. |
| History | One undo and redo history for the whole document. A stroke, a layer or frame or clip operation, a duration or name change, and a palette change are each one transaction, within the 64 transactions and 8 MiB of M10, and a removed layer or frame keeps its cels in the transaction. | Undo reverses any editing step. Removing a frame cannot grow the history without limit. |
| Autotile mask | Four neighbors, north 1, east 2, south 4, west 8, so a set has 16 tiles, in a 4 × 4 grid of 128 × 64 pixels. A cell outside the level is not ground. | A set is one small PNG with no sidecar. Diagonal neighbors, which a set of 47 tiles uses, are left out. |
| Where the set is named | The [project manifest](../specs/project-v1.md) gains version 2 with an optional `autotile` path. `ground` stays required and is the tile a tool that does not read sets shows. | A version 1 manifest loads unchanged, a writer writes the lowest version that holds the data, and a game that wants plain ground changes nothing. |
| Generating edges | The Tile Maker draws an edge line of one color along each diamond side that has no neighbor, over the plain tile, and only on pixels where the plain tile is not transparent. | A usable set takes one tile and a color, and every tile can still be repainted by hand. |
| Evidence game | The playground's authored level draws its ground from the set when its project has one, and the round trip uses the sheet in the same scratch builds that M10's did. | The new formats are used by running code on desktop and web. Hero's art and its smokes do not change. |

## Plan

1. [`specs/pixel-art-project-v1.md`](../specs/pixel-art-project-v1.md) and [`specs/tile-set-v1.md`](../specs/tile-set-v1.md): the files, the limits, the export, the mask, the manifest, and the errors.
2. `internal/pixelart`: layers, frames, clips, palette, onion skin frames, the history, the project codec, and the export, with tests on native and WebAssembly. A plain PNG opens as before, and the M10 tests pass unchanged.
3. The browser Pixel Art Maker: a layer panel, a palette panel, a timeline with a play button and onion skin controls, and project and export downloads, all with labeled keyboard controls. Each feature has a step in its Chromium smoke.
4. `tile` and `project`: `tile.Set`, `tile.Mask`, `DecodeSet`, `EncodeSet`, and manifest version 2, with tests, and `projectcheck` reporting the set.
5. The Tile Maker's set mode: variant selection, edge generation, the preview map, and the download, with a Chromium smoke.
6. The round trip: author a two-clip, two-layer sprite and a tile set in Chromium, download the files, check them with `spritecheck` and `projectcheck`, and play them in scratch builds of the playground and the beacon and the courtyard on native OpenGL and Chromium WebGL, as `make smoke-sprite-roundtrip` does for M10.
7. The guide updates in `docs/playground.md` and the ROADMAP.

## Evidence required

- **Layers.** The flattened export of a document with three layers, one hidden, equals the pixels computed by hand. Reordering changes which pixels show, hiding a layer removes it from the export and the view, and removing a layer and undoing it restores every frame's cel.
- **Frames and clips.** An export of two clips with different durations decodes with `sprite.Decode` to the clips, frame order, ticks, and pivots that were authored, and identical frames share one rectangle. A document too large for 512 pixels or 1 MiB is refused with an error and keeps its state.
- **Onion skin.** The view shows the neighbors in the tint and does not show them in the export, and the first and last frames of a clip have no neighbor on one side.
- **Palette.** Changing a swatch recolors exactly the pixels of the old color in every cel, and undo restores them. A palette PNG fills the swatches with its unique colors in order, up to 256, and the downloaded palette PNG reads back as the same swatches.
- **Files.** The project file round trips to the same document and the same export bytes. Every truncation and mutation class is refused without changing the open document: a wrong version, an unknown or duplicate field, a layer or cel count that disagrees, a cel of the wrong size, a decoded total over 64 MiB, and bytes after the object. A plain PNG still opens as one layer and one frame.
- **Autotiling.** `tile.Mask` gives every one of the 16 masks on a board with an edge, a corner, a pillar, and an island, and treats the outside of the level as not ground. A set decodes only at 128 × 64 pixels. Edge generation is deterministic, draws nothing outside the plain tile's pixels, and leaves the interior tile as it was. The manifest loads in version 1 and 2 and refuses `autotile` in version 1.
- **Browser smokes.** The Pixel Art Maker's smoke draws on two layers, hides one, reorders, adds a frame and a clip, sets a duration, plays a clip, shows onion skin, edits and imports a palette, saves and reopens the project, and compares the downloaded sheet and JSON with the intended pixels and clips. The Tile Maker's smoke generates a set, paints one variant, toggles cells in the preview, and compares the preview and the downloaded PNG with the expected pixels.
- **A game.** The sheet and JSON downloaded from Chromium, with no edit, play in scratch builds of the beacon and the courtyard, and the set and manifest drive the playground's ground, with rendered pixels checked on native OpenGL and Chromium WebGL. The reference assets do not change.
- Every M1 to M43 test and pinned hash is unchanged.

## Risks and open questions

- **The size of the work.** Five features and two formats are in one milestone. The slices in the plan are independently shippable, and the headless document comes first so that the browser work is only a view.
- **A project file with embedded PNGs is large and slow to diff.** It is the smallest format that needs no archive reader. A tool that needs a diffable form is for a later format version.
- **History growth.** A transaction that removes a layer or a frame holds its cels. The 8 MiB budget evicts the oldest transactions first, so a long session cannot undo to its start.
- **Hostile project files.** A small file can name a large canvas with many cels. The decoded total is checked from the headers before any pixel is allocated, and the tests include that case.
- **The 512 pixel sheet limit is the sprite format's.** A 64 × 64 sprite fits 8 columns and 8 rows, 64 frames. A larger animation has to be split into clips on separate sheets, which this milestone does not automate.
- **Autotile without diagonals shows an unpolished inner corner.** Four neighbors cannot tell a corner that is open from one that is closed. It is the price of 16 tiles, and a 47 tile set can be a second version of the format.
- **Browser behavior.** Download of several files, pointer capture, and file input behave differently across browsers. Smokes are Chromium only, as for every editor so far.

## Out of scope

- Opacity, blend modes, fill, selection, move, and shape tools, and resizing a canvas.
- Linked cels, a pivot that changes by frame, and events and hitboxes: M45.
- Tile sets of 47 tiles or with diagonal neighbors, animated tiles, wall tiles, and tiles of any size but 32 × 16.
- Showing a set in the Level Builder, and reloading assets in a running game: M47.
- Native editor packaging, import of other tools' project files, and indexed-color PNG output.
