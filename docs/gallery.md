# Gallery

This page shows the games and tools that this repository ships, one screenshot each, with what each one shows of Goje and how to run it. Every game runs on desktop and in the browser. The editors run in the browser only. The games are reference code, so their tier of [stability](stability.md#packages) is Not covered. The browser tools are Preview. To make a game of your own, start with the [tutorial](tutorial/README.md) or with [Start your first game](first-game.md). The [documentation index](README.md) and the [project README](../README.md) link back here.

The images come from `scripts/gallery.mjs`, which `make gallery` runs after `make setup-web`. The script builds each target the way its Make target or smoke does, opens it in headless Chromium at a fixed viewport with page time paused, and drives it with the same keys and clicks that the smokes use until a recognizable frame appears. Running it twice writes the same bytes on the same machine and browser. These images were made with Chromium 159.0.8154.6, the headless shell that Playwright installs. Another browser version may draw a few pixels differently.

The commands below assume the repository root. To play a game in the browser, build it with `go run ./cmd/goje build -target web -name NAME -o dist DIRECTORY` and serve the `dist/web` directory as static files, as the [building guide](building.md#package) describes. The playground modes are served by `make serve-web`.

## Beacon

![Beacon: a grid of cells with beacons above a timer bar, and the tomato below](images/beacon.png)

Beacon is a small standalone game in which a tomato lights the beacons of a grid before a timer bar runs out.
It shows a game that is not the playground: a level and a sprite from authored files, a sound and music, and keyboard and touch input.
It uses `engine`, `platform`, `level`, `sprite`, `audio`, and `font` most.
Run it on desktop with `go run ./examples/beacon`, and in the browser by building it as above with `-name beacon ./examples/beacon`.
See the [Beacon specification](../specs/beacon-m18.md). Tier: Not covered.

## The courtyard

![The courtyard: an isometric board of ground tiles with a tomato scout, pillars, and a cyan lookout](images/courtyard.png)

The courtyard is the playground's first scene: an isometric board where a click selects the tomato scout and a right click sends it around the walls.
It shows a level authored in the Level Builder, ground art from the Tile Maker, exact collision, and a route found on the ground grid, in a scene that also pans and zooms.
It uses `engine`, `level`, `engine/collide`, `engine/fixed`, `engine/grid`, and `sprite` most.
Run it on desktop with `make run-desktop`, and in the browser with `make serve-web` and `http://127.0.0.1:8080/`.
See the [playground guide](playground.md) and the [level guide](levels.md). Tier: Not covered.

## The outpost

![The outpost: six blue scouts selected on an isometric board, with bolts flying between them and six red guards](images/outpost.png)

The outpost is a real-time battle in which a player selects groups of scouts with a dragged box and orders them to attack the guards.
It shows a menu and a HUD built with `ui` and `font`, orders for groups, fog of war, recordings and saved games, and online play.
It uses `engine/collide`, `engine/replay`, `engine/save`, `engine/lockstep`, `engine/matchlog`, `ui`, and `font` most.
Run it on desktop with `GOJE_PLAYGROUND=outpost make run-desktop`, and in the browser with `make serve-web` and `http://127.0.0.1:8080/?fixture=outpost`.
See the [outpost section of the playground guide](playground.md#the-outpost) and the [outpost specification](../specs/outpost-m14.md). Tier: Not covered.

## The skirmish

![The skirmish: blue scouts and red guards fighting on a small isometric board, with pink alarm cells, bolts, and a raised deck](images/skirmish.png)

The skirmish is a small fight in which squads of units block each other, wake when a scout crosses the alarm line, and fire bolts.
It shows moving bodies that stop each other by exact collision, and a simulation package that does not draw, which the playground view only reads.
It uses `engine/collide`, `engine/fixed`, `engine/grid`, `engine/vision`, and `level` most.
Run it on desktop with `GOJE_PLAYGROUND=skirmish make run-desktop`, and in the browser with `make serve-web` and `http://127.0.0.1:8080/?fixture=skirmish`.
See the [skirmish section of the playground guide](playground.md#the-skirmish) and the [skirmish specification](../specs/skirmish-m13.md). Tier: Not covered.

## Hero

![Hero: a tomato swinging at the right of an isometric room with grey blocks, hearts and a dash bar above, and touch buttons below](images/hero.png)

Hero is a directly controlled isometric action game in which the tomato swings and dashes against waves of chasing enemies.
It shows a game with a title screen, a pause menu, rebindable keys, saved settings, two languages, replays, and keyboard, gamepad, and touch input.
It uses `engine`, `engine/flow`, `engine/action`, `engine/collide`, `engine/effects`, `engine/replay`, `engine/save`, `audio`, `sprite`, `ui`, and `font` most.
Run it on desktop with `go run ./examples/hero`, and in the browser by building it as above with `-name hero ./examples/hero`.
See the [Hero guide](hero.md). Tier: Not covered.

## The tutorial game

![The tutorial game: a tomato in a walled room of tiles, a score of 1 at the top, and a magenta chaser](images/tutorial.png)

The tutorial game is the game that the tutorial builds in six steps, and this is its last step: a tomato that collects tokens in a walled room, a chaser, a score, a title screen, and a best score that is saved.
It shows the smallest game that uses a level, collision, text, sound, a sprite, a screen stack, and a save, written with Stable packages only.
It uses `engine`, `engine/flow`, `engine/collide`, `engine/fixed`, `engine/save`, `level`, `sprite`, `ui`, and `font` most.
Run it on desktop with `go run ./examples/tutorial/step6`, and in the browser by building it as above with `-name tutorial ./examples/tutorial/step6`.
See the [tutorial](tutorial/README.md), whose [last lesson](tutorial/06-ship.md) covers this step. Tier: Not covered.

## The Level Builder

![The Level Builder with the Beacon arena open: a board of three cells by two, with beacon markers and the tool buttons above](images/level-builder.png)

The Level Builder is a browser editor for levels: floor and wall cells, placements, zones, ground surfaces, layers, and prefabs.
It shows a document tool that never uploads a file, and a level format that the games and the checks read.
It uses `level` most, and the editor's own code is in the private `internal/leveleditor`.
Run it in the browser with `make serve-level-editor` and `http://127.0.0.1:8081/`. It has no desktop build.
See the [level authoring guide](levels.md) and the [level specification, version 4](../specs/level-v4.md). Tier: Preview.

## The Tile Maker

![The Tile Maker with three painted strokes of a ground tile on its grid, and the diamond guide over them](images/tile-maker.png)

The Tile Maker is a browser editor for the 32 by 16 isometric ground tile and for a set of tiles that join.
It shows ground art that the playground and the games draw, painted by pointer or keyboard, with a guide for the diamond.
It uses `tile` most, and the editor's own code is in the private `internal/tilemaker`.
Run it in the browser with `make serve-tile-maker` and `http://127.0.0.1:8082/`. It has no desktop build.
See [Draw a ground tile in the browser](playground.md#draw-a-ground-tile-in-the-browser). Tier: Preview.

## The Pixel Art Maker

![The Pixel Art Maker with the tomato sheet open on its grid, under the layer and timeline panels](images/pixel-art-maker.png)

The Pixel Art Maker is a browser editor for layered, animated sprites that downloads a sprite sheet and its clips.
It shows layers, frames, clips, a palette, onion skin, and playback in one project file, and a sheet that the `sprite` package reads.
It uses `sprite` most for the files it writes, and its own code is in the private `internal/pixelproject` and `internal/spriteformat`.
Run it in the browser with `make serve-pixel-art` and `http://127.0.0.1:8084/`. It has no desktop build.
See [Draw pixel art in the browser](playground.md#draw-pixel-art-in-the-browser) and the [pixel art project specification](../specs/pixel-art-project-v1.md). Tier: Preview.

## The Sprite Clip Editor

![The Sprite Clip Editor with the tomato sheet and its clip frames outlined, and the fields of the selected frame](images/sprite-clip-editor.png)

The Sprite Clip Editor is a browser editor for the clips, pivots, events, and hitboxes of an existing sprite sheet.
It shows animation data kept in a JSON file beside the PNG, with a preview that holds every pivot in one place.
It uses `sprite` most, and its own code is in the private `internal/spriteeditor`.
Run it in the browser with `make serve-sprite-editor` and `http://127.0.0.1:8083/`. It has no desktop build.
See [Author sprite clips in the browser](playground.md#author-sprite-clips-in-the-browser) and the [sprite sheet specification, version 2](../specs/sprite-sheet-v2.md). Tier: Preview.

## The Sound Maker

![The Sound Maker with a sine effect gliding from 880 to 440 Hz and its waveform](images/sound-maker.png)

The Sound Maker is a browser editor for short sound effects, which it downloads as WAV files, and for looping music scores, which it downloads as JSON.
It shows sound made from numbers, so that the same settings always give the same bytes, and a preview that plays the samples of the download.
It uses `audio` most to play what it writes, and its own code is in the private `internal/soundmaker`.
Run it in the browser with `make serve-sound-maker` and `http://127.0.0.1:8085/`. It has no desktop build.
See [Make a sound effect in the browser](playground.md#make-a-sound-effect-in-the-browser) and the [sound effects specification](../specs/sound-effects-m46.md). Tier: Preview.

## The Font Editor

![The Font Editor with the built-in font open and the glyph G on its grid](images/font-editor.png)

The Font Editor is a browser editor for a monospaced bitmap font, which it downloads as a PNG sheet and a JSON description.
It shows the font that the games draw their text with, one glyph at a time, from the built-in face or from a new sheet.
It uses `font` most, and its own code is in the private `internal/fonteditor`.
Run it in the browser with `make serve-font-editor` and `http://127.0.0.1:8086/`. It has no desktop build.
See [Edit a font in the browser](text-and-ui.md#edit-a-font-in-the-browser) and the [Font Editor specification](../specs/font-editor-m17.md). Tier: Preview.

This sentence exists only to run the Markdown-only path of the checks on a pull request.
