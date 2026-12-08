# Run the Goje Playground

This repository includes a reference playground built on Goje's public scene runtime and graphical hosts. It is both a runnable example and a smoke fixture for desktop and web. You do not need to ship this command with your game.

The playground opens the authored isometric courtyard. **Left-click** the tomato scout to select it, then **right-click** a ground tile on the other side of the wall. The yellow bar shows selection; a green marker shows the accepted destination. The scout blinks while idle and hops along the shortest walkable route. The marker disappears on arrival. Walls and the cyan lookout block movement. An invalid command leaves the current route intact.

Use the arrow keys to pan and **W/S** to zoom around the view center. **R** restores the authored spawns, camera, and empty selection. In the browser, click the canvas to focus it. See the [level authoring guide](levels.md) to edit the courtyard and play the result.

## Prerequisites

- Go at the version in [`go.mod`](../go.mod) or newer, and GNU Make.
- CGO and a graphical desktop for native runs. On macOS, install the Xcode Command Line Tools. On Linux, install the X11 and OpenGL development libraries and use X11 or XWayland. See the [tested prerequisites](../rfcs/0002-graphics-feasibility.md#build-and-distribution-notes). An Xvfb session with Mesa can run the Linux desktop smoke check.
- Node.js 24.2 or newer and npm for serving and testing the browser build. Python 3 is used for the native smoke timeout and Markdown link check.

## Run

```sh
make run-desktop
```

For the browser, start `make serve-web` and open `http://127.0.0.1:8080/`. Set `PORT` to use a different port. `make build-web` alone generates a static site in `.build/web/`; serve `playground.wasm` as `application/wasm` and keep its generated `wasm_exec.js` alongside it.

The original pickup encounter remains available through `GOJE_PLAYGROUND=pickup make run-desktop` or `http://127.0.0.1:8080/?fixture=pickup`. Move with the arrow keys or **WASD** to collect the cyan token, then press **R** to reset.

The M2 patrol remains available through `GOJE_PLAYGROUND=courtyard make run-desktop` or `http://127.0.0.1:8080/?fixture=courtyard`. Click either visible unit to select it, **Space** to start or pause patrol, and **R** to restore the original overlap. Click the exposed wall to see it block selection of the unit behind it.

The M12 yard is available through `GOJE_PLAYGROUND=yard make run-desktop` or `http://127.0.0.1:8080/?fixture=yard`. Walk the scout with the arrow keys or **WASD**, and press **R** to restart. The scout stops against walls and slides along them, lights a lamp in the north doorway, and walks beneath the raised deck in the south. See [Move and collide in your game](collision.md) to use the same packages. The yard's deck and doorway are zones in a [version 2 level](levels.md#draw-zones).

The M36 terrace is available through `GOJE_PLAYGROUND=terrace make run-desktop` or `http://127.0.0.1:8080/?fixture=terrace`. Walk the scout with the arrow keys or **WASD**, jump with **Space**, drop through the ledge with **Down** and **Space**, and press **R** to restart. The terrace's ground comes from `cmd/playground/levels/terrace.json`, a version 4 [level](levels.md) whose surfaces are grouped into the layers `ramp`, `landing`, `stair`, and `ledge`, and the playground colors each surface by its layer. The lift and the scout are code. The scout is a [dynamics](dynamics.md) body whose velocity the keys set every tick. It walks up the green ramp, which pulls it back down when you let go, and up the purple stair, whose steps are each as tall as the step height. It jumps up through the yellow one-way ledge and stands on it, and it jumps onto the blue lift and is carried up with it. The scout's shadow stays on the floor, so the gap between them is its height.

The M40 crowd is available through `GOJE_PLAYGROUND=crowd make run-desktop` or `http://127.0.0.1:8080/?fixture=crowd`. Two crowds of 48 agents, blue and orange, cross a wall through a two-tile door in opposite directions, following a flow field and steering around each other, and each agent turns a lighter color once it is six tiles past the wall. Press **Space** to toggle the door, which waits to close while an agent stands in it, **S** to turn steering off and on, and **R** to restart. The native and Chromium checks watch the crowd held by a closed door (Chromium) and crossing through the open one, with every agent drawn in its crossed color, then close the door and reset. They fail if the crowd does not finish crossing.

## The skirmish

The M13 skirmish is available through `GOJE_PLAYGROUND=skirmish make run-desktop` or `http://127.0.0.1:8080/?fixture=skirmish`. Two blue scouts face two red guards on a small board with a wall, a raised deck, and a line of purple cells that is an alarm. It keeps the courtyard's controls: **left-click** a scout to select it, **right-click** a cell to order it there, the arrow keys pan, **W/S** zoom, and **R** restarts. Scouts fire automatically at the nearest guard within four tiles, and guards wake when a scout comes within six tiles or crosses the alarm line. Bolts are the small pale squares, health bars show green for health and dark red for what is gone, and a defeated unit disappears. Bolts hurt friends too, pass under the deck, and stop at the wall.

Try it: select the upper-left scout and order it one cell toward the other scout, then select the other scout and order it to the cell the first one left. The first scout stops in the second scout's way, so the second scout waits behind it, touching, and after about a second asks for a new route and walks around through the next column over. Nobody is hurt. Units cannot share ground, so when they meet they stop, wait, and then look for a way around; a unit that finds none gives up and stays. Then press **R**, select the upper-left scout, and order it to the cell just past the alarm line, in the same row. The scout crosses the line, both guards wake, and the fight plays out. In the recorded history the ordered scout and both guards fall and the second scout survives with 20 health. The level, including the deck and the alarm, is [`levels/skirmish.json`](../cmd/playground/levels/skirmish.json), a version 2 level whose zones the Level Builder can edit. The rules live in [`examples/skirmish`](../examples/skirmish/sim.go) and are specified in the [skirmish specification](../specs/skirmish-m13.md).

## The outpost

The outpost is available through `GOJE_PLAYGROUND=outpost make run-desktop` or `http://127.0.0.1:8080/?fixture=outpost`. It is a small real-time battle that shows text, a HUD, commands for groups of units, recordings, and saved games, and since milestone 15 fog of war, positional sound, and touch and gamepad control. Six blue scouts stand at the left of an 11 × 9 board and six red guards at the right. The guards are hidden until a scout sees them, and the cells that no scout has seen are dark. Two pairs of pillars stand in the way, a purple line of cells in the middle is an alarm, and a raised deck sits beyond it. A title menu starts a match, loads a saved game, or watches the last recording; **Escape** pauses a match and opens a menu to resume, save, load, watch the replay of the match so far, restart, or quit to the title. Watching a replay ends the match. A gamepad's left stick moves a cursor and its south button clicks, and on a touch screen the buttons that appear at the bottom give the orders that the right mouse button and the keys give. The pause menu's Sound entry sets the volume.

In a match, drag with the left button to select the scouts inside a box, click one scout to select it, and hold **Shift** to add to the selection or to remove a scout from it. **Ctrl+1** to **Ctrl+9** store the selection in a group, and **1** to **9** bring it back. **Right-click** the ground to send the selection there, spread over nearby cells, and right-click a guard to attack it. Press **A** and then left-click to attack-move, so the group fights what it meets on the way and then goes on. **H** makes the group hold fire, **F** focuses it on the guard under the pointer or the one nearest to it, and **R** restarts. The top bar counts the units and lights an alarm label, the bottom bar shows the selection and its health, and a red clock shows that the match is being recorded.

Try it: drag a box over the whole board to select every scout, right-click the gap between the two pairs of pillars, which is the fourth column and fifth row, to gather them there, wait a moment for the guards to notice, and then press **F** about once a second. The scouts focus one guard at a time, and in the recorded history they win with two scouts left. Press **Escape**, choose **Save**, play on, and choose **Load** to return to the saved moment. Choose **Quit to title** and then **Watch last replay** to see the match you just played run by itself; the label turns to REPLAY ENDED at its last tick. A save or a recording made with a different level file or different rules is refused with a notice instead of being played.

The browser keeps the save and the last recording in `localStorage`, and the desktop build keeps them as files in the `goje/outpost` folder of your user configuration directory. See [Put text and a HUD in your game](text-and-ui.md) and [Record, replay, save, and load](replays.md) to use the same packages, and the [outpost specification](../specs/outpost-m14.md) for the exact controls and formats. The outpost's placements and zones come from a [version 2 level](levels.md#add-and-remove-placements) that you can rebuild in the Level Builder with `make smoke-outpost-roundtrip`.

For a different solo match, switch **Guards: Classic** to **Guards: Tactical** at the title. Tactical guards focus weakened scouts, alert nearby allies when hurt, retreat when near defeat, and flank in groups. This does not change older recordings or saves.

## Play the outpost online

Start a relay with `go run ./cmd/relay -addr 127.0.0.1:8089`. Start the host with `GOJE_RELAY=ws://127.0.0.1:8089 GOJE_PLAYGROUND=outpost make run-desktop`, choose **Host co-op** or **Host versus**, and share the six-character room code. For a browser guest, run `make serve-web` and open `http://127.0.0.1:8080/?fixture=outpost&relay=ws://127.0.0.1:8089&room=CODE`. A desktop guest instead sets `GOJE_ROOM=CODE` in addition to the host's launch variables. Choose **Join room CODE**. These variables and the query parameters belong to the Outpost; the [online play guide](online.md#get-a-room-code-into-a-game) shows how a game of your own reads a room code from the page's address or the environment.

- In co-op, each player commands three scouts. The partner's scouts are teal. The host can switch the guards to **Tactical** before opening the room.
- In versus, the host commands the scouts and the guest commands the guards. The board has mirrored spawns and hedges that block sight but not movement. Each side sees its own fog and wins by eliminating the other team.

Orders take effect a tenth of a second after you give them. **Escape** opens a local menu to change the sound or leave, but does not pause the remote player. After the match, choose **Watch last online match** from the title menu on either machine. Use the camera controls freely; **Tab** or **Fog** switches the viewing team. Watching does not need a relay.

### Watch live or rejoin

The host sees a separate **Watch code** in the lobby and during play. A browser spectator opens the same Outpost URL with `watch=CODE` in place of `room=CODE`. A desktop spectator sets `GOJE_WATCH=CODE` instead of `GOJE_ROOM`. Choose **Watch room CODE** to occupy the one spectator seat. The view catches up to the last checkpoint both players verified, and can show either team's fog. It cannot give orders. **Tab** or **Fog** switches teams; **Escape** leaves without stopping the match.

If a player briefly loses the connection, play freezes while the game automatically tries to rejoin. Keep the window or tab open. When both players are back, they resume at the last checkpoint both verified and discard later orders. Reloading loses the in-memory credential, so that player cannot rejoin before the reservation expires. A deliberate leave ends play immediately. The [live play specification](../specs/outpost-m18.md) describes the time limits and what is saved.

## Use the playground in your game

The [Beacon example](../specs/beacon-m18.md) is a small top-down game built with Goje's public packages. It owns its level, rendering, and input rules; it does not import the courtyard. Run `go run ./examples/beacon` and light all three beacons in ten seconds. The clock starts on your first action.

To start your own game instead of reading Beacon, run `goje new` and follow [Start your first game](first-game.md).

From the Goje checkout, `make setup-web` and `make smoke-beacon` automate the author-to-play workflow using exact editor downloads. The smoke builds Beacon from a separate Go module and checks rendered pixels for the edited board, blink, hop, toggle, and reset. On headless Linux with the native graphics dependencies, use `xvfb-run -a make smoke-beacon`.

Both examples embed the same [tomato sheet and clips](../specs/sprite-sheet-v1.md#loading-and-ownership). To use different art, run `go run ./cmd/spritecheck SHEET.png CLIPS.json`, then replace `tomato.png` and `tomato.json` under `cmd/playground/art/` or Beacon's `assets/` directory. The games expect `idle` and `move` clips. No `goje.json` change is needed.

### Play a sound in Beacon

Click the beacon or press **Space** to play its short, synthesized [`toggle.wav`](../examples/beacon/assets/toggle.wav). Reset does not play the cue. Beacon decodes the file at startup with [`audio.DecodeWAV`](../audio/wav.go), passes the clip in `platform.Config.Sounds`, and requests playback from the scene with `Tick.PlaySound`; the [audio guide](audio.md) shows how to play overlapping and positional sounds. Use mono, 48 kHz, signed 16-bit PCM WAV of at most three seconds for your own cues. Leaving `Sounds` empty disables audio.

On desktop, Goje uses the available native audio device. In the browser, a trusted click, tap, or key press unlocks Web Audio; input that arrives before unlock is not queued for later. Sound is optional: Beacon still works when audio is unavailable. Run `make setup-web` once, then `make smoke-beacon-audio` to verify the desktop callback and Chromium output. The desktop smoke uses a silent device by default; set `GOJE_AUDIO_DEVICE=default` to exercise the system device. Run `make benchmark-beacon-audio` to compare audio disabled, idle, and burst frame pacing.

## Make a sound effect in the browser

Run `make serve-sound-maker` with Go and Node installed, then open `http://127.0.0.1:8085/`. Set `SOUND_MAKER_PORT` to use a different port. The editor runs on loopback and never uploads your files.

1. Choose a waveform (sine, triangle, square, sawtooth, or noise), a start and end pitch from 20 to 10,000 Hz, a duration from 10 to 3,000 ms, and an attack and release in milliseconds. The pitch glides in a straight line from start to end, and the attack and release must fit within the duration. Noise is the same sequence of random samples every time and ignores the pitch, so the page disables the pitch fields and keeps their values. A channel of a score in the Music panel may also use noise, which ignores the note pitch, or sawtooth; see [the audio guide](audio.md#generate-sounds-and-music-in-code).
   Optionally choose a filter: low-pass, high-pass, or band-pass. The cutoff, from 20 to 12,000 Hz, glides in a straight line from its start to its end, like the pitch. The resonance, from 5 to 100, is the filter's Q in tenths, so 7 is about the flat response and 100 is a Q of 10. The status warns when a resonance above 30 may clip; clipped samples stay at full scale and never wrap. With no filter the cutoff and resonance fields are disabled, and the sound is exactly what the editor made before filters existed. A band-pass sweep over noise makes a swish, and a falling low-pass sweep over noise makes a thud; see Hero's swing and hit cues.
2. Press **Apply** or **Enter**. The controls are a draft until you apply them. If a value is out of range, the status explains why, your draft stays in the fields so you can correct it, and the current sound is not changed.
3. Choose **Play** to preview the sound. The preview plays the same samples that the download contains. If the browser has no Web Audio, the preview reports that it is unavailable and everything else still works.
4. Choose **Download WAV**. The file is mono, 48 kHz, signed 16-bit PCM, so Beacon and your own games can load it with [`audio.DecodeWAV`](../audio/wav.go). The same settings always produce the same bytes. The editor cannot reopen a WAV to recover its settings, so note the settings you want to keep.

The **Music** panel edits a JSON score instead of a one-off cue. Apply a score to validate it, choose **Play loop** to hear the rendered music, and download the JSON to embed in your game. See [Play music](audio.md#play-music).

Run `make setup-web` once, then `make smoke-sound-maker` to exercise the keyboard controls, preview, and downloads in Chromium. The smoke decodes the WAV and compares it with the preview samples, and checks that rejected settings leave the sound unchanged. It also makes noise and band-pass effects, and checks that the disabled fields follow the waveform and filter and that the filter removes the energy outside its band.

### Play a Sound Maker download in Beacon

Download a WAV from the Sound Maker, then replace Beacon's `assets/toggle.wav` with it in your own module and rebuild. The file must stay mono, 48 kHz, signed 16-bit PCM and at most three seconds, and Beacon reports a clear startup error for any other file. Nothing else needs to change: the toggle plays whatever clip is in `platform.Config.Sounds`.

From the Goje checkout, `make smoke-sound-roundtrip` automates this on scratch copies. It makes a short square-wave effect in the Sound Maker, checks that the download differs from the shipped cue, embeds it unchanged in a separate Beacon build, and plays it with real input on both targets. On desktop, the device callback must receive exactly the downloaded samples once, then silence, and reset must not play it. In Chromium, the samples that Web Audio renders must equal the download bit for bit when the context runs at 48 kHz. The browser smoke also forces a 44.1 kHz context, where the browser resamples, and requires the rendered cue to stay within 10% RMS of an interpolated copy of the download after aligning for filter delay. The checked-in assets are never modified. On headless Linux, use `xvfb-run -a make smoke-sound-roundtrip`.

## Draw pixel art in the browser

Run `make serve-pixel-art` with Go and Node installed, then open `http://127.0.0.1:8084/`. Set `PIXEL_ART_PORT` to use a different port. The editor runs on loopback and never uploads your files. The formats and limits are in the [pixel art project specification](../specs/pixel-art-project-v1.md).

1. Enter a width and height and choose **New project**, or choose **Open PNG or project**. A `.png` opens as a project with one layer and one frame, and a `.json` opens as a project file. Each axis can be 1–512 pixels, and a PNG can be at most 1 MiB. If you have unsaved changes, the editor asks before it replaces them. A file that is refused never asks and never replaces your work. The editor never overwrites a file you opened.
2. Choose a color or a palette swatch. Click or drag on the grid with the **Pencil**, or clear pixels with the **Eraser**. To work by keyboard, focus the grid and use the arrow keys and **Enter** or **Space**. **Escape** cancels a drag. **Undo** and **Redo** operate on any editing step, including layer, frame, clip, and palette changes, and the zoom, the active layer, the active frame, and the onion skin setting are not part of the history.
3. **Layers** are listed top first and are shared by every frame. Select a layer to paint on it, then add, rename, move up or down, or remove it, and use its checkbox to show or hide it. A hidden layer is left out of the grid, the 1× preview, and every download. A project has 1–16 layers.
4. The **Timeline** lists the clips and the frames of the active clip. Select a clip or a frame to paint on it, add, rename, move, or remove a clip, add, copy, move, or remove a frame, and set a frame's duration in ticks (60 a second). The **Pivot X** and **Pivot Y** fields set one pivot, measured from the upper left of the canvas, for every frame. A frame that is identical to an earlier one is exported once and shares its rectangle.
5. Set **Onion skin frames** from 0 to 3 to draw that many previous frames in red and next frames in green, faintly, behind the active frame in the grid. They are part of the view only: the 1× preview and every download never show them.
6. Choose **Play** to loop the active clip from the active frame in the 1× preview, at its durations. Playing pauses editing until you choose **Stop**, and it changes nothing in the project.
7. The **Palette** keeps up to 256 swatches that are saved with the project. Select a swatch to use its color. **Add swatch** adds the current color. **Replace swatch color** changes the selected swatch to the current color and recolors every pixel that had the old color, on every frame. **Remove swatch** keeps the pixels. **Fill from artwork** lists the opaque colors of the visible layers, and **Fill from PNG** lists the colors of a PNG you choose. **Download palette PNG** writes one pixel for each swatch.
8. Use the **Name** field to name the downloads. **Download project** writes `NAME.goje-art.json`, which keeps the layers, frames, clips, and palette, and marks the project saved. **Download sheet and clips** writes `NAME.png`, a sprite sheet of the flattened frames, and `NAME.json`, its [version 1 clips](../specs/sprite-sheet-v1.md). A game loads the pair with `sprite.Decode`, with no step in the Sprite Clip Editor, and `go run ./cmd/spritecheck NAME.png NAME.json` validates it. The sheet must fit 512 pixels on each axis and 1 MiB, or the download is refused with a message. Downloading the sheet does not mark the project saved, so the editor still asks before it discards your changes.

Run `make setup-web` once, then `make smoke-pixel-art` to exercise the editor in Chromium: keyboard and pointer painting, two layers with one hidden and a reorder, frames, clips, and durations, playback on a controlled clock, onion skin, every palette action, saving and reopening a project, and the downloaded sheet and clips, which `spritecheck` validates. The smoke reports edit-to-preview and download-handoff timings for a small canvas and a 512 × 512 canvas; these are observations, not CI limits.

## Author sprite clips in the browser

Run `make serve-sprite-editor` with Go and Node installed, then open `http://127.0.0.1:8083/`. Set `SPRITE_EDITOR_PORT` to use a different port. The editor runs on loopback and does not upload your files.

1. Choose a sprite sheet PNG and optionally its clip sidecar, version 1 or 2, then press **Open**. Try the [tomato PNG](../sprite/testdata/tomato.png) and [its sidecar](../sprite/testdata/tomato.json). A PNG without a sidecar starts with no clips.
2. Select a clip and frame, or name a new clip. Drag a rectangle on the sheet or type exact coordinates. Set a frame-relative pivot, such as the bottom center, and a duration in simulation ticks (60 per second). Press **Apply frame** to commit, or **Add frame** or **Add clip** to create a new entry. The frame list supports duplicate, delete, and move actions. Use **Undo** and **Redo** to recover committed edits.
3. Add events and hitboxes to the selected frame, as in [editing events and hitboxes](../specs/clip-editing-m45.md). A frame has up to 8 of each, and their lists show them as text. An event is a name, such as `step`, added, renamed, removed, and moved earlier or later in the list; a name is a lowercase letter and then lowercase letters, digits, and underscores, up to 32, and may repeat. **Add hitbox** adds a hitbox with the frame's own rectangle, which you change by typing its name and its x, y, width, and height and pressing **Apply hitbox**. A hitbox is in sheet pixels relative to the frame's pivot, with x to the right and y down. The sheet draws the selected frame's hitboxes with their names, and the selected one with a handle at each corner. Set the pointer to hitboxes to draw a new hitbox by dragging on the frame, to move the selected one by dragging inside it, or to resize it by dragging a corner. With the sheet focused, the arrow keys move the selected hitbox by one pixel and Shift with an arrow resizes it by one pixel. Each drag and each key press is one edit, **Escape** cancels a drag, and an error is shown as text.
4. Select **Play** to loop the clip, or **Step one tick** while paused. The preview places every frame's pivot on the same anchor so you can spot unwanted movement between poses. The preview and its zoom never change the exported metadata.
5. Choose **Download JSON** and keep the source PNG. Reopen the download with that PNG to keep editing, or run `go run ./cmd/spritecheck SHEET.png CLIPS.json` before embedding the pair. The download is version 1 unless a frame has an event or a hitbox, so a version 1 file that you open and save keeps its bytes. The editor never overwrites either input file.

Run `make setup-web` once, then `make smoke-sprite-editor` to exercise keyboard and pointer editing, preview timing and alignment, and download and reopen in Chromium. Run `make smoke-sprite-clip-events` to add, edit, and remove events and hitboxes by keyboard and pointer, step through undo and redo, and validate the download with `spritecheck`.

## Paint, animate, and play a sprite

There are two ways to get a sprite into a game. In both, the downloads are not changed on the way.

**Directly from the Pixel Art Maker.** Author the layers, frames, and clips in the **Pixel Art Maker**, choose **Download sheet and clips**, and validate `NAME.png` and `NAME.json` together with `go run ./cmd/spritecheck NAME.png NAME.json`.

**With the Sprite Clip Editor.** In the Pixel Art Maker, open the [tomato PNG](../sprite/testdata/tomato.png), repaint part of the sheet, and choose **Download sheet and clips**. In the **Sprite Clip Editor**, open the downloaded PNG with the [original sidecar](../sprite/testdata/tomato.json), edit the clip frames or their timing, and choose **Download JSON**. Validate the PNG and the new JSON with `spritecheck`. Use this path for frames of different sizes, a pivot that changes by frame, and events.

To see either result in a game, copy the files as `tomato.png` and `tomato.json` into a scratch copy of the courtyard's `cmd/playground/art/` or Beacon's `examples/beacon/assets/` and rebuild. The game needs `idle` and `move` clips.

Run `make smoke-sprite-roundtrip` to exercise both paths in Chromium and play the exact downloads in scratch builds of Beacon and the authored courtyard on desktop OpenGL and Chromium WebGL. On headless Linux, use `xvfb-run -a make smoke-sprite-roundtrip`. The first path paints a cyan stripe on the tomato's hop, moves the hop to the first slot of `move`, and extends it from 8 to 16 ticks. The second path opens the tomato's frames as a project in the Pixel Art Maker, paints the same stripe, and sets the same durations and order with the timeline alone. Both games show the stripe and the clear space below the actor at motion ticks 13 and 16, land on tick 17, and return to the standing pose on reset. The checked-in assets are not overwritten. Run `make smoke-sprite-roundtrip-clips` or `make smoke-pixel-art-roundtrip` for one path.

## Draw a ground tile in the browser

Run `make serve-tile-maker` with Go and Node installed, then open `http://127.0.0.1:8082/`. Set `TILE_MAKER_PORT` to use a different port. The app runs on loopback and does not upload your files.

1. Start with the blank tile or choose **Open PNG** to edit a 32 × 16 PNG up to 64 KiB.
2. Choose a color and use **Pencil** to paint opaque pixels or **Eraser** to clear them. Click or drag on the grid, or focus it and use the arrow keys and **Enter** or **Space**. **Undo** and **Redo** operate on whole strokes or individual keyboard edits.
3. Use the native-size tile and the isometric repeat to check the result. The optional diamond guide helps place transparent corners without limiting where you can draw.
4. Choose **Export PNG** to download a copy. The editor never overwrites the original and preserves intermediate alpha on untouched pixels. Reopen the download or validate it for the playground using the instructions below.

Run `make setup-web` once, then `make smoke-tile-maker` to exercise the controls and check the downloaded PNG in Chromium. The smoke reports stroke time (including browser input and two animation frames) and export time (from initiating the click to the download event), not Go CPU time.

### Draw a set of ground tiles that join

A level shows the same tile in every cell, so the ground has no edge where it ends. A tile set fixes that: it holds 16 tiles, one for each combination of the four neighbors of a cell that are ground, and a game draws each cell with the tile for its neighbors. See the [tile set specification](../specs/tile-set-v1.md) for the layout.

1. Choose **Tile set**. The editor shows 16 variant buttons, each named by the neighbors it stands for. Variant 15 is the tile in the middle of ground, and variant 0 is a cell with no ground beside it.
2. Paint variant 15 as an ordinary tile, or open a 32 × 16 PNG, which fills all 16 variants with it. Choose an edge color and **Generate edges** to draw a line along each side of the diamond that has no neighbor. This replaces variants 0 to 14, one undo step for each, and leaves variant 15 as it was.
3. Select any variant and repaint it with the pencil and the eraser, as for a single tile.
4. The 8 × 8 preview map draws the set the way a game would. Click a cell, or move to it with the arrow keys and press **Enter**, to turn it into ground or back, and check the edges and corners.
5. Choose **Download set** for a 128 × 64 PNG, at most 64 KiB. Open the PNG again with **Open set PNG**.

To use a set, add its path as `autotile` to a version 2 `goje.json` next to `ground`, which stays a plain tile. Run `go run ./cmd/projectcheck PROJECT_DIR` to check it. In a game, `project.Load` returns the set as `Project.Autotile`, and `tile.Mask` gives the tile number for a cell. The authored courtyard draws its ground from the set when the project has one. `make smoke-tileset-roundtrip` downloads a set from the Tile Maker in Chromium, builds the playground with it, and checks the rendered ground on desktop and in the browser.

## Validate custom ground art

Export a 32 × 16 PNG, at most 64 KiB, with transparent corners around the isometric diamond. From the repository root, run `go run ./cmd/tilecheck /path/to/tile.png`. This reads the file without rewriting it. To see the result, point the `ground` field of `goje.json` at the PNG in a scratch copy of the reference command and rebuild as shown in [Play a level edit](levels.md#play-a-level-edit). The authored courtyard validates the tile at startup and draws it beneath the grid on walkable cells only. Pickup and patrol do not use the tile.

The [reference ground tile](../cmd/playground/art/ground.png) is original Goje artwork generated for this project. Its muted diamond, transparent corners, and offset highlight distinguish orientation without external art or dependencies. See the [M5 RFC](../rfcs/0006-m5-tile-art.md) for the milestone plan.

## Capture a local run

Run `GOJE_DIAGNOSTICS=1 make run-desktop` on desktop, or start `make serve-web` and open `http://127.0.0.1:8080/?diagnostics=1`. Move around and press **R** to see a scene transition in the lifecycle log. After ten seconds (or earlier if you close the native window), the run stops and prints the JSON report to the terminal or the browser developer console. The demo retains up to 512 phase records; the report still counts ticks and frames after the trace fills.

## Verify

```sh
make setup-tools
make check
make test-race
make vuln
make smoke-desktop
make check-example
make setup-web
make smoke-web
```

`make check` does not rewrite source. Use `make fmt` to apply formatting. The native smoke check scripts input snapshots and reads the OpenGL back buffer. The Chromium check uses real keyboard and mouse input and canvas screenshots. Both check the authored scout's blink, hop, ground pivot under zoom, wall occlusion, selection, detour, arrival, and reset alongside the earlier patrol and pickup fixtures, the yard, the terrace's ramp, stair, one-way ledge, drop, and lift, and the crowd's crossing, door, and reset, and the skirmish's scout held up by another scout and going around it, selection, order, alarm line, bolts, health bars, defeat, and reset, and the outpost's drag selection, control groups, orders, pause, save, load, and replay, which the Chromium check plays through a real `localStorage`. `make test-wasm` runs the simulation tests as WebAssembly, and `make benchmark-skirmish` measures a 128 against 128 battle, with and without group orders. `make check-example` builds the command from an independent module for the host and for WebAssembly.

The native smoke fixture is intended for macOS and Linux with X11, including Xvfb; the browser fixture uses Chromium with WebGL 2. Neither smoke check certifies GPU performance or every platform or browser. `make setup-web` installs its Chromium headless shell into `.build/playwright/`, separate from any user-wide cache. See the [playground specification](../specs/playground.md) for acceptance criteria.
