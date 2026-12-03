# Hero

Hero is a reference action game in `examples/hero`. You steer one tomato through an isometric arena, swing at enemies that chase you, and dash to get away. Three waves of grunts and runners arrive in turn, and the game ends when you clear the last wave or lose all five hearts. It is the project's second standalone game after [Beacon](../README.md), and it shows how to build a directly controlled 2.5D game from Goje's collision, routing, input, sprite, and sound pieces. Its design is in [RFC 0021](../rfcs/0021-m20-action-hero.md).

## Play

Run the game on desktop with `go run ./examples/hero`. To play it in a browser, build the web output and serve the `web` directory:

```sh
go run ./cmd/goje build -target web -name hero -version 0.0.0 -o dist ./examples/hero
```

| Action | Keyboard | Gamepad | Touch |
| --- | --- | --- | --- |
| Move | Arrow keys or WASD | Left stick or directional buttons | Drag a finger on the left half of the screen |
| Swing | Space | South or west button | Tap the large button at the bottom right |
| Dash | Shift | East button or right shoulder | Tap the smaller button beside it |
| Pause | Escape | Start button | None |
| Restart | R at any time | The swing or dash button after the ending | The swing or dash button after the ending |

The game opens on a title screen. The pause menu resumes, switches the language, opens the options, and restarts, and the options screen rebinds the swing, the dash, and the four moves to the next key or gamepad button you press. Only Escape and Start cannot be bound. The language and the bindings are saved, so they are there at the next start. A menu is reached with the arrow keys, the D-pad or left stick, or a pointer, and chosen with Enter, the south button, or a click. See the [game flow guide](game-flow.md).

Movement follows the screen, so up moves the tomato up the isometric view. A swing commits you for 18 ticks and slows you to half speed, and only the middle of it hurts enemies. A dash makes you immune for 8 ticks and then needs a second to recharge, which the bar under the hearts shows. After a hit you are immune for 45 ticks and blink. An ending ignores the restart buttons for half a second so a swing in progress does not restart the game by accident.

## How it is built

Three packages keep the rules apart from the platform:

- `examples/hero/arena` is the rules. It reads no clock and draws nothing, and it uses exact fixed-point arithmetic, so one level and one command history give the same result on every target. Enemies route with `grid.Router`, which the [skirmish](playground.md#the-skirmish) also uses. `Arena.Autopilot` plays a whole game without a person, for tests and smokes.
- `examples/hero/control` turns keyboard, gamepad, and touch input into one `arena.Command` per tick, reading keys and buttons through an [action map](game-flow.md) that the player can rebind. It uses integer arithmetic only, because floating point may round differently on desktop and web.
- `examples/hero` is the scene. It draws the arena, follows the hero with the camera, plays a sound for each event the rules report, and never feeds anything back into the rules.

The scene implements `StateHash`, so a run can be recorded and replayed with [`replay.Verify`](replays.md). The golden hashes in `arena_test.go` and `game_test.go` change only when a rule, the input mapping, or the arithmetic changes. They are checked natively and as WebAssembly.

## Assets

Hero's art and sounds are generated from definitions in `examples/hero/art_test.go` through the same documents the browser editors use: the Pixel Art Maker's pencil, the Sprite Clip Editor's clip edits, and the Sound Maker's synthesis. The test fails when a checked-in file differs from its definition. After changing a definition, regenerate the files:

```sh
go test ./examples/hero -run TestArtMatchesItsSource -update-art
```

The hero is the Goje tomato, and `hero.json` adds the swing and dash clips to it. `arena.json` is a level in the [Level Builder](levels.md) format with the hero, four spawn points, and four pillars. Edit it in the Level Builder and the game plays the new arena, as long as it keeps exactly one hero and at least one spawn.

## Check it

`make test` and `make test-wasm` run the rules, input, scene, and replay tests natively and as WebAssembly. `make smoke-hero` builds and packages Hero with `cmd/goje`, then plays it:

- In a native window, an autopilot wins a game, an idle hero loses one, each ending restarts, and touches swing and dash. The smoke also checks that every sound cue was requested.
- In Chromium, real key presses and touches swing and dash, an idle hero loses, and Enter and a touch each restart.
- Packaging twice gives identical, signed files whose checksums verify.

The smokes do not cover winning in the browser, losing focus, or real audio output. The difficulty was tuned with scripted players, not people, so the numbers in `arena.go` are the first thing to adjust after a real playtest; [RFC 0021](../rfcs/0021-m20-action-hero.md#results) records the curve they produce.
