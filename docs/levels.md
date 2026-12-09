# Author a Goje level

## Edit a level in the browser

Run `make serve-level-editor` with Go and Node installed, then open `http://127.0.0.1:8081/`. Use `EDITOR_PORT` to change the port. The server serves the application on loopback; the selected level stays in the browser.

1. Choose **Open level** and select the [authored courtyard](../cmd/playground/levels/courtyard.json).
2. Select **Floor** and paint cell `(4, 2)` to cut a hole in the wall. Click or drag to paint. To edit with the keyboard, focus the grid, move with the arrow keys, and press **Enter** or **Space**.
3. To move the lookout, select **Move placement**, then activate `(7, 4)` and a free floor such as `(7, 5)`. Use **Undo** or **Redo** to step through completed edits. Press **Escape** to cancel a stroke or placement selection in progress.
4. Choose **Export** to download a validated copy. The editor does not overwrite the open file. You can reopen the download or pass it to `go run ./cmd/levelcheck` before playing it.

Run `make setup-web` once to install the test browser, then `make smoke-level-editor` to exercise local file selection, editing, and export in Chromium.

The smoke test reports edit and export timings separately for a 128 × 128 level with 1,024 placements. One run on an Apple M4 Pro with Go 1.27.4 and Chromium 159 measured 59 ms for a 41-cell stroke and 33 ms from clicking **Export** to the download event. The stroke timing includes Playwright input and two animation frames. These are browser workflow measurements, not Go CPU timings or performance thresholds.

## Draw zones

A zone is a tile-aligned rectangle with a game-defined kind, a role, and a vertical extent. A **solid** zone blocks bodies whose height overlaps its own, such as a raised deck that characters walk beneath. A **trigger** zone blocks nothing and reports when a body enters or leaves, such as a doorway or an alarm line. A level that has zones is a [version 2 level](../specs/level-v2.md). The Level Builder reads versions 1 to 5, keeps zones you do not touch, and writes the lowest version that holds what the level has, so a level you only paint on keeps its version and its bytes.

1. Open a level, such as the [courtyard](../cmd/playground/levels/courtyard.json) or the [yard](../cmd/playground/levels/yard.json).
2. In the **Zones** panel, set the kind, the role, and the **Bottom** and **Top** heights in projected pixels. A deck that characters walk under might be `deck`, solid, 24 to 32. A doorway is `door`, trigger, 0 to 32.
3. Select **Draw zone**. Drag a rectangle on the grid, or click one corner and then the opposite corner. With the keyboard, press **Enter** or **Space** on one corner and again on the other. **Escape** cancels a pending corner. You can also type the column, row, width, and height and choose **Add zone**.
4. Choose a zone in the list to see its outline and values. Change the fields and choose **Apply to selected zone** to replace it, or **Delete selected zone** to remove it. Every add, apply, and delete is one action that **Undo** and **Redo** step through. A zone that leaves the board, has no cells, or has an empty height range is rejected with a message, and nothing changes.
5. Solids appear hatched with an `S` and the zone's ID, and triggers appear with a dotted border and a `T`, so the role does not depend on color.

To use zones in a game, call `collide.FromLevel` or `collide.LevelShapes`, then read `board.Zones()` to give each zone ID a meaning. See [Move and collide in your game](collision.md#build-a-world-from-a-level).

Run `make smoke-zone-roundtrip` to author the yard's deck and doorway in Chromium, export them, reopen the download, check it with `levelcheck`, and play it in scratch builds on desktop and web. It needs a working native graphics session; on headless Linux, use `xvfb-run -a make smoke-zone-roundtrip`.

Run `make smoke-placement-editor` to exercise adding, rejecting, changing, deleting, undoing, and exporting placements in Chromium. Run `make smoke-outpost-roundtrip` to strip the outpost level down to its terrain, add its twelve placements and two zones through the Level Builder's forms, export the result, and play it on desktop and web. It needs the same graphics session as the zone round trip.

## Set what units can see

A level can set how far units see and which cells block their sight. A level with a sight radius is a [version 3 level](../specs/level-v3.md); with a radius of 0 the Level Builder writes the lowest version that holds the rest of the level.

1. Open a level, such as the [versus level](../cmd/playground/levels/versus.json).
2. In the **Vision** panel, type the **Sight radius** in cells, from 1 to 181, and choose **Set sight radius**. Type 0 to remove it. Each change is one action that **Undo** and **Redo** step through, and the field follows them.
3. To add a hedge, choose **Sight block preset** in the **Zones** panel. It sets the kind to `sight_block`, the role to trigger, and the heights to 0 to 32, and keeps the column, row, width, and height. Then draw the zone with **Draw zone** or type its cells and choose **Add zone**. A sight block hides what is behind it but does not stop movement, so units can walk through a hedge.
4. Export the level. A `sight_block` zone whose role you changed to solid is reported and not written, because a solid already blocks movement.

A game reads the radius from `board.Sight()` and builds its blocked mask once from `board.SightBlocked(x, y)`, then adds its walls to that mask.

After `make setup-web` and `make build-level-editor`, run `PLAYWRIGHT_BROWSERS_PATH=.build/playwright node scripts/smoke-versus-editor.mjs /tmp/versus.json`. It strips the shipped versus level to its terrain, sets the radius, undoes and redoes it, adds the twelve units and both hedges through the forms, and checks that the export equals the shipped file byte for byte.

## Draw ground

Ground gives the level height. A surface is a tile-aligned rectangle with a kind, a low and a high height in projected pixels, and a one-way flag. A `flat` surface has one height. A ramp rises from `low` to `high` toward `+X`, `-X`, `+Y`, or `-Y`, as [the terrain specification](../specs/terrain-m36.md#surfaces-and-ground) defines. A one-way surface is jumped up through and stood on. A level with ground, layers, or a layer on any object is a [version 4 level](../specs/level-v4.md). The surface is data only: a game decides what it means, and `collide.LevelGround` turns a level's surfaces into a `collide.Ground`.

1. Open a level, such as the [skirmish](../cmd/playground/levels/skirmish.json).
2. In the **Ground** panel, choose the kind and the heights. A flat surface takes one height, **Low**, and a ramp takes **Low** and **High** with **High** above **Low**. Check **One-way** for a surface that is jumped up through. Choose a **Layer** or leave it as **No layer**.
3. Select **Draw surface**. Drag a rectangle on the grid, or click one corner and then the opposite corner. With the keyboard, press **Enter** or **Space** on one corner and again on the other. **Escape** cancels a pending corner. You can also type the column, row, width, and height and choose **Add surface**.
4. Choose a surface in the list to see its outline and values. Change the fields and choose **Apply to selected surface**, or choose **Delete selected surface**. Every add, apply, and delete is one action that **Undo** and **Redo** step through. A surface that leaves the board, has no cells, a flat surface with two heights, or a ramp whose high height is not above its low height is rejected with a message, and nothing changes.
5. Surfaces are tinted on the grid with text that does not depend on color: `F 8` is a flat surface at 8, and `R+X 0→24` is a ramp rising toward `+X` from 0 to 24. A ramp also shows an arrow toward its high edge, and a one-way surface has a dashed top edge and a `↥` after its kind.

A level holds at most 1,024 surfaces, and surfaces may overlap each other, zones, walls, and placements. Export writes the level as version 4, and undoing every ground edit writes back the version and bytes the level had before. Run `make smoke-level-ground` to draw, reject, edit, delete, undo, redo, and export surfaces in Chromium and compare the export byte for byte. Run `make smoke-terrace-roundtrip` to author the shipped terrace from a bare floor with the Ground and Layers panels, check that the export matches the shipped level byte for byte, and play that export on desktop and web.

## Use layers

Layers are names that group placements, zones, and surfaces, so that a game can load or draw one group at a time. A layer name has the shape of a kind and a level holds at most 16. A layer changes nothing about how the level is read or how anything moves.

1. Type a name in the **Layers** panel and choose **Add layer**. The new layer becomes the **chosen layer**: new placements, zones, and surfaces join it. Choose **No layer** to stop that. The Zones and Ground panels have their own **Layer** field, which follows the chosen layer and shows the layer of the zone or surface you select.
2. To move a placement, select it and choose **Put selected placement on chosen layer**. Edit the layer of a zone or surface in its panel and apply it.
3. Choose a layer and type a new name, then choose **Rename chosen layer** to rename the layer and the layer of every object that names it. **Remove chosen layer** is refused while any object names the layer, and the message names one of them.
4. Clear **Show layer** for a layer to hide it. Hidden objects are not drawn and cannot be selected on the grid. Showing and hiding is a view: it is never exported and is not an action in the history.

Every add, rename, remove, and layer change is one action that **Undo** and **Redo** step through. Run `make smoke-level-layers` to add, hide, rename, and remove layers in Chromium and compare the export byte for byte.

## Reuse prefabs

A prefab is a named group of placements, zones, and surfaces with positions relative to a corner, so that a guard post or a bridge can be built once and stamped many times. A set of prefabs is a [prefab library](../specs/prefab-library-v1.md), a separate authoring file that no level or game reads.

1. Choose **Capture prefab**, then drag a rectangle on the grid or click its two corners, after typing the prefab's name in the **Prefabs** panel. You can also type **X**, **Y**, the capture width and height and choose **Capture at X, Y with this size**. The prefab takes every placement whose cell is inside the rectangle and every zone and surface that lies wholly inside it, with their layers. An object that is only partly inside is left out. The rectangle is at most 64 cells on each side and must hold an object, and the name must be new in the library.
2. Choose **Download library** to save `prefabs.json`. The same content always gives the same bytes. **Open prefab library** replaces the library in the editor, and asks first when it has unsaved changes. **Remove selected prefab** takes a prefab out of the library and does not touch the level.
3. In any level, choose a prefab in the list. Select **Stamp prefab** and click the cell for the prefab's upper-left corner, or type **X** and **Y** and choose **Stamp selected prefab at X, Y**.

A stamp adds every object or none. New objects take IDs above the largest of their kind in the level, a layer the level lacks is added after the existing ones, and a stamp that would leave the board, put a placement on a wall or an occupied cell, or pass a limit is refused with the first rule it breaks. A capture and a stamp are each one action that **Undo** and **Redo** step through, and undoing a capture removes the prefab again. Run `make smoke-level-prefabs` to capture in one level, download the library, stamp it in another, and compare the export byte for byte.

## Add and remove placements

A placement is a game-defined object, such as a unit, on one floor cell. Each has an ID that is unique in the level and a kind, such as `scout` or `guard`. A kind starts with a lowercase letter, continues with lowercase letters, digits, or underscores, and has at most 32 characters. The decoder checks only that a kind is well formed, so a game must reject the kinds it does not support.

1. Open a level, then set the kind in the **Placements** panel. Leave **ID** blank to use one more than the largest ID in the level, or type an unused ID from 1 to 4,294,967,295.
2. Select **Add placement** and click a free floor cell. With the keyboard, move the cursor and press **Enter** or **Space**. You can also type the column and row in **X** and **Y** and choose **Add at X, Y**. A typed ID applies to one addition only.
3. Choose a placement in the list to select it. Type a new kind and choose **Change kind of selected placement** to change it; its ID and cell stay the same. Choose **Delete selected placement**, or press **Delete** in the list or on the grid, to remove it.

Every addition, change of kind, and deletion is one action that **Undo** and **Redo** step through. A level holds at most 1,024 placements and one placement per cell. A wall cell, an occupied cell, a cell outside the board, a duplicate ID, or a malformed kind is rejected with a message, and nothing changes.

The courtyard still needs exactly one `scout` and one `lookout`, and `levelcheck` still checks that rule, so it rejects a courtyard with added units. Other games, such as the [skirmish](../cmd/playground/levels/skirmish.json), list as many scouts and guards as they need.

After `make setup-web`, run `make build-level-editor` and then `PLAYWRIGHT_BROWSERS_PATH=.build/playwright node scripts/smoke-placement-editor.mjs` to add scouts and guards with the pointer, the keyboard, and typed cells in Chromium, change a kind, delete a placement, undo and redo, and export and reopen the level.

## Use tile layers

A tile layer is a named grid of small integers, one per ground cell, that a game reads as the terrain of a map: water, trees, rocks, traps, or a floor type. The level stores the numbers and the game decides what each means, as it does for a placement kind. A level with a tile layer is a [version 5 level](../specs/level-v5.md). The Level Builder opens such a level and writes its tile layers back unchanged, but it does not draw them yet, so author a tile layer from code or by hand.

```go
terrain := make([]string, height)
for y := range terrain {
	values := make([]uint8, width)
	for x := range values {
		values[x] = cellKind(x, y) // 0 to level.MaxTile, which is 61
	}
	terrain[y] = level.TileRow(values)
}
data, err := level.EncodeDocument(level.Document{
	Rows:  rows, // a generated map can be all '.', and a game can still keep its walls in the tile layer
	Tiles: []level.TileLayer{{Name: "terrain", Rows: terrain}},
})
```

A row is as wide as the board and a character holds one value: `0` to `9` are 0 to 9, `a` to `z` are 10 to 35, and `A` to `Z` are 36 to 61, so the file stays readable in a diff. A level holds at most 8 tile layers, each as large as the board. `board.Tiles("terrain")` returns the layer, `board.TileLayers()` lists the names, and `Tiles.At(x, y)` returns a cell's value, with `false` outside the board. A layer that the board does not match, with a missing row, a short row, or a byte that is not a tile value, is rejected with the layer's name and the cell.

The decoder does not know what a value means, so a terrain `9` passes where your game has five terrains. Declare the range in the version 3 `goje.json`, as `"tileLayers": {"terrain": 4, "traps": 1}`: each name is a layer and each number is the largest value a cell of that layer may hold. `project.Load`, `projectcheck`, and `levelcheck -project DIR` then reject a level that has another layer or a larger value, naming the layer and the cell, such as `tile layer "terrain": cell (2, 0) is 9, above the declared maximum 4`. A level outside a project is checked with `levelcheck -tiles terrain=4,traps=1 LEVEL.json`. A layer that you declare and a level lacks is fine. The field needs project version 3, which older tools refuse by its version number, as the [project specification](../specs/project-v1.md#version-3) says.

A level that has `rows` of walls and a placement that must stand on one, such as stairs set into a wall, lists the kind in `anywhere`: `level.Document{Anywhere: []string{"stairs"}}`. A placement of a listed kind may stand on any cell, and every other kind still needs a floor cell. `board.Anywhere()` returns the list.

## Give a placement properties

A placement has a kind, a cell, and an ID, and a game often needs a little more per object: a material, a health, a facing, a flag. A game that has nowhere to put it ends up encoding it in the kind (`wood_4x1`, `glass_1x3`) or in a table beside the level, as a game of this repository did. Props are that data, stored on the placement. A level with props is a [version 6 level](../specs/level-v6.md); a level without them is still written as the lowest version that holds it, with the bytes that earlier releases wrote, and a reader of version 5 or earlier refuses a version 6 file by its version number.

```go
props, err := level.NewProps(map[string]any{"material": "wood", "hp": 4, "heavy": true})
if err != nil {
	return err
}
data, err := level.EncodeDocument(level.Document{
	Rows:       rows,
	Placements: []level.Placement{{ID: 1, Kind: "block", X: 3, Y: 2, Props: props}},
})
```

In the file, props are an object on the placement, written with its keys in byte order, such as `{"id": 1, "kind": "block", "x": 3, "y": 2, "props": {"heavy": true, "hp": 4, "material": "wood"}}`. A game reads them with `p.Props.Int("hp")`, `p.Props.Text("material")`, and `p.Props.Bool("heavy")`, each of which also reports whether the key holds a value of that type, or walks them with `p.Props.All()`.

A value is an integer, a string, or a boolean, and nothing else, so a level hashes the same on every target:

- An integer is from -2,147,483,648 to 2,147,483,647. A float is refused, because a decimal fraction is not exact on every target. Store tenths or hundredths as an integer and let the game scale them, or use [`fixed`](math.md).
- A string is at most 64 bytes of printable ASCII, without `"` and `\`. A name or title that needs other characters belongs in the game's own text table, with a key in the props.
- A key has the shape of a kind: lowercase letters, digits, and underscores, starting with a letter, at most 32 bytes. A placement has at most 8 props, and the 256 KiB limit of a level still applies.

The decoder and `level.NewProps` check these rules, and `levelcheck`, `projectcheck`, and `project.Load` report a broken one with the placement's ID, such as `placement ID 7: props: prop "hp": a number is a 32-bit integer`. The decoder does not know which keys a game uses, as it does not know which kinds it uses. A game that wants a mistyped key such as `ww` to be an error before the game runs [declares the keys](#declare-the-prop-keys) in `goje.json`; otherwise the game checks the keys it needs when it loads the level.

The Level Builder opens a version 6 level and writes every placement's props back unchanged through each edit, undo, and export, but it does not show or edit them. Edit them in the JSON file or write them from code. Run `make smoke-level-props` to open a version 6 level in Chromium, add a placement, undo, and compare every export byte for byte. A [prefab](#reuse-prefabs) does not carry props, so a prefab captured from a level leaves them out. A zone has no props: a zone's kind and rectangle have been enough for the games that gave evidence, and a game that needs more per zone can place a placement inside it.

A version 6 file must have a `zones` array even when it has no zones, as every file of version 2 or later must: `"zones": []`. Without it `level.Decode` reports `level: missing field "zones"`. `level.EncodeDocument` always writes it.

### Give the level its own props

Some data belongs to the level and not to an object, such as a title or a par score. Putting it on a placement, say the one placement of a kind that a level has exactly one of, ties the data to an object that a level may have twice or not at all. A [version 7 level](../specs/level-v7.md) has a `props` object at the root, with the same keys, values, and limits as a placement's, and `level.Document.Props` writes it:

```go
title, err := level.NewProps(map[string]any{"title": "Warm up", "par": 3})
if err != nil {
	return err
}
data, err := level.EncodeDocument(level.Document{Rows: rows, Placements: placements, Props: title})
// In the file: "props": {"par": 3, "title": "Warm up"}, after the other root fields.
```

A game reads them with `board.Props().Text("title")`, and the same `Int`, `Bool`, and `All` as a placement's. A level without root props keeps the version and the bytes that it had, and a reader of version 6 or earlier refuses a version 7 file by its version number. The Level Builder keeps the props through every edit, undo, and export without showing them.

### Declare the prop keys

A version 3 `goje.json` can declare which keys each placement kind may carry and their types, `"int"`, `"string"`, or `"bool"`, and the keys of the level's own props:

```json
{
  "version": 3,
  "levels": ["levels/one.json"],
  "ground": "art/ground.png",
  "placementKinds": ["box", "pig"],
  "placementProps": {"box": {"w": "int", "h": "int", "material": "string"}},
  "levelProps": {"title": "string"}
}
```

`project.Load`, `projectcheck`, and `levelcheck -project DIR` then refuse a level whose box has a key that is not listed or a value of another type, naming the placement, such as `placement ID 4: kind "box": prop "ww" is not one of the declared props`. A key that a placement leaves out is fine, a kind that `placementProps` does not name is not checked, and a manifest without the fields checks nothing. `board.CheckPlacementProps` and `board.CheckLevelProps` do the same check for a game that decodes levels itself. Older tools refuse a manifest that has the fields as an unknown field.

## Generate a floor at run time

A game that generates its map, such as a dungeon floor from a seed, does not need the level file for it. A level is an authoring file: it holds what a person drew and a game reads at start. A generated floor is game state, so it belongs in the state that the game already hashes, saves, and compares in a replay. Keep the cells in a slice of the game's state and describe it with [`statefields`](state.md), which visits a whole slice as one entry in the field list:

```go
type Floor struct {
	W, H  int
	Cells []uint16 // Terrain, trap, and explored bits packed by the game, one per cell.
}

func (f *Floor) Fields(v *statefields.Visitor) {
	statefields.Int(v, "w", &f.W)
	statefields.Int(v, "h", &f.H)
	statefields.Uint16s(v, "cells", &f.Cells, 128*128)
}
```

The hash, the save, and the desync field list then agree by construction, and a saved game restores the floor without running the generator again. A generator that is a pure function of a seed from [`rng`](math.md) can instead save only the seed and regenerate, which gives a smaller save and costs the generator's time on load; keep the cells when a floor changes as the game is played, as explored and trap-known bits do. Either way the floor needs no [tile layer](#use-tile-layers), which only matters for a map that a person authors or that a tool reads. Use a level file for the parts that are authored, such as a boss arena, and a `Floor` for the parts that are generated.

## Cell rules and what a level cannot say

A level cell is `.`, a walkable floor cell, or `#`, a wall. Nothing else is a cell, so rows carry no tile art and no terrain type. A game that needs a lake, a path, or a hedge keeps that in a [tile layer](#use-tile-layers), a version 5 addition that holds one small integer for each cell, or in [zones](#draw-zones) and [ground surfaces](#draw-ground), and computes its tiles from it, as [the tile map guide](tilemaps.md#join-terrains-with-an-autotile) does for edges and corners. Versions 1 to 4 have no tile layer.

Rows and a tile layer do not constrain each other, so a cell can be a wall and hold a terrain value, and a game can keep what a cell is made of in the tile layer and what blocks in the rows. A lake in a game with a `terrain` layer is a wall cell, `#`, whose terrain is the value for water; a hedge is a wall cell whose terrain is a value of its own, and not `0`, which is also the value of every floor cell that was never painted. Give each wall material its own value, such as `0` grass, `1` water, `2` hedge, so that the loader needs no rule like "grass on a wall is forest", and `board.Walkable(x, y)` and `terrain.At(x, y)` answer two separate questions. A rule that spans cells, such as "every water cell is a lake", belongs in a [zone](#draw-zones) or a placement kind on top of the layer, for example a solid zone of the kind `lake` over the rectangle, which the game's collision reads and the terrain layer does not repeat.

The decoder, `level.Encode`, `level.EncodeDocument`, and `Prefab.Check` apply the same rules, and each message names the rule and the cell:

- **A row holds only `.` and `#`.** Any other byte is rejected as `cell (x, y): byte 0x78 is not a cell; a row holds '.' for a walkable cell and '#' for a wall`. The byte is in hexadecimal because the format is ASCII and an accented letter is two bytes.
- **A placement stands on a walkable cell.** A placement on a wall is rejected as `placement ID 7: cell (1, 0) is blocked: it is a wall ('#') and a placement needs a walkable cell ('.')`. Open the cell or move the placement, or, in a version 5 level, list the placement's kind in [`anywhere`](#use-tile-layers). A zone and a surface may cover wall cells; only a placement may not.
- **A cell holds at most one placement.** A second placement in a cell is rejected as `placement ID 9: cell (1, 0) is occupied by placement ID 3 and a cell holds at most one placement`. Two things that share a cell, such as a unit and the item it stands on, are two kinds of data in a game: make one a placement and the other a zone, or a placement of a kind that the game reads as both.
- **A placement is inside the board**, and its ID is unique in the level. A prefab follows the same rules with the one-based position of an object standing in for the ID.

## Write a level from code

A game or an asset generator can write a level without the Level Builder. `level.EncodeDocument` takes a `level.Document`, which holds the rows, placements, zones, sight radius, surfaces, and layers, applies every rule that a reader applies, and returns the bytes of the lowest version that holds the document. It writes no file; save the bytes where the project's manifest points. This document is a small room with a ramp, a goal zone, and a player, with two layers:

```go
data, err := level.EncodeDocument(level.Document{
	Rows: []string{"########", "#......#", "#......#", "########"},
	Ground: []level.Surface{
		{ID: 1, Kind: level.SurfaceRampPosX, X: 1, Y: 1, W: 4, H: 2, Low: 0, High: 24, Layer: "terrain"},
	},
	Zones: []level.Zone{
		{ID: 1, Kind: "goal", Role: level.RoleTrigger, X: 6, Y: 1, W: 1, H: 2, Bottom: 0, Top: 32, Layer: "terrain"},
	},
	Placements: []level.Placement{{ID: 1, Kind: "player", X: 1, Y: 1, Layer: "actors"}},
	Layers:     []string{"terrain", "actors"},
})
```

It writes this version 4 level, which `level.Decode` reads back and which you can also write by hand:

```json
{
  "version": 4,
  "rows": [
    "########",
    "#......#",
    "#......#",
    "########"
  ],
  "placements": [
    {"id": 1, "kind": "player", "x": 1, "y": 1, "layer": "actors"}
  ],
  "zones": [
    {"id": 1, "kind": "goal", "role": "trigger", "x": 6, "y": 1, "w": 1, "h": 2, "bottom": 0, "top": 32, "layer": "terrain"}
  ],
  "ground": [
    {"id": 1, "kind": "ramp_pos_x", "x": 1, "y": 1, "w": 4, "h": 2, "low": 0, "high": 24, "one_way": false, "layer": "terrain"}
  ],
  "layers": ["terrain", "actors"]
}
```

With a `goje.json` that names this file and a 32 by 16 ground PNG, `projectcheck` printed `valid project (level version 4, 8 × 4 cells, 1 surfaces, 2 layers, ground 32 × 16 pixels, no autotile set)`. The `layers` array must name every layer that an object uses, and the [version 4 specification](../specs/level-v4.md) lists the other rules.

Heights live in two places only. A surface and a zone each state their own, in whole projected pixels: `low` and `high` for a surface, and `bottom` and `top` for a zone. A placement has a cell and no height, so the game stands it on the ground at its cell, for example with `Ground.Support` as the [side-on guide](sideon.md#build-the-space) does. A game seen from the side writes a level of a single row, which that guide explains.

## Validate the courtyard level from the command line

A Goje level is a JSON document with walkable cells, walls, named placements, from version 2, collision zones, from version 3, a sight radius, and, from version 4, ground surfaces and layers. Edit the [authored courtyard](../cmd/playground/levels/courtyard.json) in a text editor, then validate it from the repository root:

```sh
go run ./cmd/levelcheck -courtyard cmd/playground/levels/courtyard.json
```

`levelcheck -courtyard` is the courtyard's checker and not a general one. Besides the level format, it enforces the courtyard's placements: exactly one `scout` and one `lookout`, and nothing else. It rejects any other level that decodes, including the skirmish level, which lists several scouts and guards, and a level for a new game, with an error such as `kind "player" is not one the reference courtyard uses (scout or lookout)`. Without a flag, `levelcheck FILE...` checks the level format only and knows no kinds, so it works for any game; before v0.6.0 the same command applied the courtyard's rules and labelled every error "courtyard". `levelcheck` is a Preview command, so v0.6.0 changed that default with a note.

To check levels of your own game, give the command several files, and your kinds when you want them checked. Every file is checked and each failure is named, and the exit status is 1 when any fails. `levelcheck -placements spawn,tower -zones water,tree LEVEL.json...` checks the level format and that every placement and zone has one of those kinds, and a list that you leave out is not checked. `levelcheck -project PROJECT_DIR` checks every level that the project's `goje.json` lists against the kinds that it [declares](../specs/project-v1.md#version-3), and `levelcheck -project PROJECT_DIR LEVEL.json...` checks those levels, such as a fresh Level Builder export that the manifest does not list yet, against the same kinds. A relative `LEVEL.json` is read from `PROJECT_DIR` first, so `levelcheck -project assets levels/keep.json` works, and from the working directory when `PROJECT_DIR` has no such file. [`projectcheck`](#validate-a-project-from-the-command-line) checks the whole project.

Replace a `#` with `.` in one of the courtyard rows to open that ground cell. `levelcheck` reports the version, the board size, the placement count, and the zone, surface, layer, and tile layer counts, or points to a malformed field or invalid cell. It never rewrites the file.

Other games can use `level.Decode` with a reader they supply. The decoder validates geometry and identifier syntax; the game must decide which placement kinds it can instantiate, or declare them in its manifest with `placementKinds` and `zoneKinds` and let `project.Load` check them. The manifest can also declare the [prop keys](#declare-the-prop-keys) of a placement kind. A game that decodes levels itself calls `board.CheckKinds(placementKinds, zoneKinds)` for the same check. See the [v1](../specs/level-v1.md), [v2](../specs/level-v2.md), [v3](../specs/level-v3.md), [v4](../specs/level-v4.md), and [v5](../specs/level-v5.md) format specifications for coordinates, bounds, and compatibility.

A game with several levels lists them in a version 3 manifest, `"levels": ["levels/meadow.json", "levels/river.json"]`, and `project.Load` decodes every one and returns them as `Project.Levels` in that order, each with its path. `Project.Level` is the first. A game that keeps a version 1 or 2 manifest, or whose levels are not known when it is built, embeds them beside the project and decodes them by name:

```go
//go:embed assets
var files embed.FS

func loadLevel(name string) (level.Board, error) {
	f, err := files.Open("assets/levels/" + name + ".json")
	if err != nil {
		return level.Board{}, err
	}
	defer f.Close()
	return level.Decode(f)
}
```

Nothing checks a level that is outside the manifest before the game runs, so decode each in a test.

Tools that already hold terrain rows, placements, and zones can call `level.Encode`. It validates the same constraints as `Decode`, preserves row, placement, and zone order, writes version 1 when there are no zones and version 2 otherwise, and returns deterministic JSON bytes. `level.EncodeSight` takes a sight radius as well and writes version 3 when it is not 0. `level.EncodeDocument` takes a `level.Document` that also holds surfaces, layers, tile layers, and `anywhere` kinds, and writes the lowest version that holds it, which is version 4 when it has any surface, layer, or layer on an object, version 5 when it has a tile layer or an `anywhere` kind, version 6 when a placement has props, and version 7 when the level has props of its own. None of them opens or overwrites a file. The [Level Builder RFC](../rfcs/0005-m4-level-builder.md) describes the browser editor workflow.

## Validate a project from the command line

Put a Level Builder export and a Tile Maker PNG in the same project directory. Name them in a [`goje.json` manifest](../specs/project-v1.md); the ground is 32 × 16 pixels unless the manifest declares a [`groundSize`](../specs/project-v1.md#ground-size). Then run:

```sh
go run ./cmd/projectcheck path/to/project
```

`projectcheck` validates the paths and both assets without rewriting them, and reports the level's version, its size, its surface and layer counts, and the ground tile's size, and says when a `groundSize` declares it. Unlike `levelcheck`, it does not enforce the courtyard's placement rules, so use it for the level and ground tile of a new game. For example, from the game that `goje new` creates, after `go mod tidy`, run `go run github.com/krapht-foundation/goje/cmd/projectcheck assets`, which prints `assets: valid project (level version 1, 10 × 7 cells, 0 surfaces, 0 layers, ground 32 × 16 pixels, no autotile set)`. It does not read sprite or sound files: check a sprite with `go run github.com/krapht-foundation/goje/cmd/spritecheck SHEET.png CLIPS.json`, and a sound by decoding it with `audio.DecodeWAV` in a test. A Go game can call `project.Load` with a filesystem rooted at its `goje.json` and then validate the placement kinds it supports.

A version 3 manifest may list several levels and the placement and zone kinds that the game uses, and `projectcheck` then validates every level and reports each on its own line after the first, such as `  levels/river.json: level version 5, 40 × 30 cells, 0 surfaces, 0 layers, 2 tile layers`. A level that breaks a declared kind is reported with its position in the list and its path, as `levels[1]: "levels/river.json": placement ID 3: kind "twoer" is not one of the declared placement kinds`. Check a square 47-variant sheet with `go run ./cmd/tilecheck -size 16x16 -layout square47 art/road.png`, where the size is that of one tile.

## Route a unit on the ground grid

Create an `engine/grid.Router` with the board dimensions and keep it for the life of the scene. Pass the ground coordinates from your inverse projection to `router.CellAt`; it rejects points outside the board but does not test for walls.

Call `router.AppendRoute` when a command arrives, not on every tick. Pass `board.Walkable` for terrain alone, or a predicate that also checks game-owned blockers such as a stationary unit. Routes exclude the start and include the destination. If no route exists, the call leaves the supplied slice unchanged. Keep a reusable route buffer with room for `width*height-1` cells to avoid allocations during commands. Your game still decides whether to replace an order and how to move the unit along the route.

### Measure routing cost

The headless benchmark searches a 128 × 128 board from the top-left cell to the opposite corner. In the reachable case the board is open and the route has 254 steps. In the unreachable case two walls isolate the destination, forcing the search to exhaust the connected area. Both cases reuse a router and a route buffer; timings exclude setup, projection, movement, and rendering.

```sh
GOMAXPROCS=1 go test ./engine/grid -run '^$' -bench '^BenchmarkRoute$' \
  -benchmem -benchtime=100ms -count=10
GOMAXPROCS=1 GOOS=js GOARCH=wasm go test \
  -exec="$(go env GOROOT)/lib/wasm/go_js_wasm_exec" ./engine/grid \
  -run '^$' -bench '^BenchmarkRoute$' -benchmem -benchtime=100ms -count=10
```

Median of ten runs per case, using Go 1.27.4 on an Apple M4 Pro with macOS 15.5 (Node 24.20.0 for Wasm):

| Target | Reachable | Unreachable |
| --- | ---: | ---: |
| Native arm64 | 80 µs | 82 µs |
| Wasm under Node | 302 µs | 321 µs |

Every run measured 0 B/op and 0 allocations per query after setup. These are CPU-side search timings, not browser input or frame latency.

### Measure moving frames

The authored courtyard's moving-frame benchmark alternates commands between the scout's spawn and the far side of the wall. It measures one fixed tick and the recording of one draw batch, including the occasional search on a new order. It does not submit work to a GPU. On the same machine, the median of ten runs was 0.53 µs native and 2.35 µs under Node Wasm, with zero allocations per frame after warmup.

```sh
GOMAXPROCS=1 go test -tags goje_bench ./cmd/playground -run '^$' \
  -bench '^BenchmarkAuthoredAdvance$' -benchmem -benchtime=100ms -count=10
GOMAXPROCS=1 GOOS=js GOARCH=wasm go test -tags goje_bench \
  -exec="$(go env GOROOT)/lib/wasm/go_js_wasm_exec" ./cmd/playground \
  -run '^$' -bench '^BenchmarkAuthoredAdvance$' -benchmem -benchtime=100ms -count=10
```

## Play a level edit

Export the edited courtyard from the Level Builder. The reference command embeds its project at build time, so use a scratch copy rather than replacing the repository fixture. From the repository root, set `download` to the actual path:

```sh
download="$HOME/Downloads/courtyard-edited.json"
go run ./cmd/levelcheck "$download"

mkdir -p .build
work=$(mktemp -d "$PWD/.build/play-edited.XXXXXX")
mkdir -p "$work/playground" "$work/web"
cp cmd/playground/*.go cmd/playground/goje.json "$work/playground/"
cp -R cmd/playground/levels cmd/playground/art "$work/playground/"
cp "$download" "$work/playground/levels/edited.json"
```

In the scratch copy of `goje.json`, set `level` to `levels/edited.json`. Keep `ground` as `art/ground.png` to use the original art, or [draw and export a tile in the Tile Maker](playground.md#draw-a-ground-tile-in-the-browser). Leave the corners transparent so the tiles fit the isometric grid. Set `tile` to the actual download path:

```sh
tile="$HOME/Downloads/tile.png"
go run ./cmd/tilecheck "$tile"
cp "$tile" "$work/playground/art/edited.png"
```

If you copied a custom tile, set `ground` to `art/edited.png` in the scratch manifest. The PNG changes how walkable cells look, not which cells are walkable. Validate the assembled project before launching either target:

```sh
go run ./cmd/projectcheck "$work/playground"
```

- **Desktop:** Run `go run "$work/playground"`.
- **Browser:** Build the Wasm bundle and serve it on loopback:

  ```sh
  GOOS=js GOARCH=wasm go build -o "$work/web/playground.wasm" "$work/playground"
  cp web/playground/index.html "$(go env GOROOT)/lib/wasm/wasm_exec.js" "$work/web/"
  node scripts/playground-server.mjs 8080 "$work/web"
  ```

  Open `http://127.0.0.1:8080/`. The browser build embeds the same project as the desktop build.

Select the scout and right-click the center of ground cell `(6, 2)`, two columns beyond the opening. The scout crosses the opening without going around the wall. Press **R** to restore the scout's spawn and the lookout's edited position. Stop the app before removing the scratch directory.

To automate the workflow, run `make setup-web` once and then `make smoke-level-roundtrip`. The smoke test authors and reopens both files in the editors, validates the exact downloads with `tilecheck` and `levelcheck`, and points the scratch manifest at their new paths while leaving the original fixtures in place. `projectcheck` validates the assembled project before both builds check the rendered accent, transparent corners, moved lookout, shortcut crossing, arrival, and reset. It requires a working native graphics session; on headless Linux with the native smoke dependencies installed, use `xvfb-run -a make smoke-level-roundtrip`.
