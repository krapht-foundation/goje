# What Goje promises: stability and versions

This guide is for people who build a game on Goje. It says what a version number means, which packages you can rely on, and what a release note will tell you. The contract behind it is the [stability specification](../specs/stability-m55.md).

The first release is `v0.1.0`, a preview, published as the tag `v0.1.0`. This guide describes the policy that applies to it and to every later release.

## Version numbers

Goje versions follow [Semantic Versioning 2.0.0](https://semver.org/spec/v2.0.0.html), written with a leading `v` in tags and in Go's tools, for example `v0.1.0`.

- A **patch** release (`v0.1.1`) fixes defects. It changes no covered API, no file or wire format, and no result of a deterministic package.
- A **minor** release (`v0.2.0`) may add to any API and may break a Preview package. It may break a Stable package only in the way described under [deprecation](#deprecation).
- A tag is never moved or deleted. A bad release is answered with a newer patch release and a `retract` line in `go.mod`.

### Why v0.1.0 and not v1

The first release is a preview release. Goje has not yet been checked on every system it targets, and no game outside this repository has used each Stable package. While the major number is 0, the rules in this guide are the project's own and are stricter than Go's tools require. A `v1.0.0` is cut only when a second, stricter list of conditions in the [release runbook](../runbook/release.md#release-the-framework) is met.

## The three tiers

Every package of the module that is not under `internal/` belongs to exactly one tier.

| Tier | Promise |
| --- | --- |
| Stable | An incompatible change needs a deprecation in an earlier release and lands in a minor release, with a note. |
| Preview | May change in any minor release, with a note. |
| Not covered | No promise. |

A package may move from Preview to Stable in a minor release, and never the other way. A Stable package is not removed without a deprecation. The command line of `goje`, meaning its subcommands and flags, is Stable. The other commands under `cmd/` are Preview.

## Packages

The table lists every package. A row with `/...` stands for every package below that path.

| Package | Tier | Note |
| --- | --- | --- |
| `art` | Preview | Pixel pictures, sprite sheet packing, and the 47-variant autotile sheet, for art that a generator draws in code. |
| `assets` | Stable | Asset manifest, checks, and reloading. |
| `audio` | Stable | Mixer, cues, and music. |
| `audio/synth` | Preview | Tones, noise, envelopes, mixing, pitch variants, and melodies for cues and music built in code. |
| `diagnostics` | Stable | Local diagnostics reports. |
| `engine` | Stable | The simulation loop and scene host. |
| `engine/action` | Stable | Rebindable actions. |
| `engine/autotile` | Preview | Neighbor-mask tile variants for square grids: the 47-variant blob set. |
| `engine/botrun` | Preview | A bot and balance runner: many seeds, a step limit, win rates, percentiles, a table, and a golden-run hash. |
| `engine/collide` | Stable | Bodies, walls, and triggers. |
| `engine/critter` | Preview | A state machine for animals: random durations and weighted transitions. |
| `engine/curve` | Preview | Paths that an object follows by distance: curves, headings, and nearest points. |
| `engine/daycycle` | Preview | A deterministic clock and light curve for a day and night. |
| `engine/desync` | Preview | State naming, traces, and report comparison. |
| `engine/dynamics` | Preview | Velocity, mass, friction, and sleep. |
| `engine/effects` | Stable | Particles, shake, and flash. |
| `engine/enginetest` | Preview | Test support: a canvas that counts and hashes draw calls, a software canvas that draws a frame into an image, a per-tick trace of a run, and a key script. |
| `engine/fixed` | Stable | Fixed-point numbers. |
| `engine/flow` | Stable | Screen stack and settings. |
| `engine/flutter` | Preview | Cosmetic swarms of butterflies and fireflies. |
| `engine/gfx` | Preview | A canvas wrapper that lights every image with a tint. |
| `engine/gmath` | Stable | Vectors and trigonometry. |
| `engine/grid` | Stable | Grids and routes. |
| `engine/inventory` | Preview | A bag of item slots with a hotbar. |
| `engine/lockstep` | Stable | The lockstep protocol. |
| `engine/matchlog` | Preview | Match logs. |
| `engine/ode` | Preview | Fixed-point integration and linear solves for mechanical simulations. |
| `engine/replay` | Stable | Recordings and checkpoints. |
| `engine/rigid` | Preview | Rotating boxes and circles: contacts, friction, stacking, and sleep. |
| `engine/ring` | Preview | A fixed-capacity ring buffer for trails and histories. |
| `engine/rng` | Stable | The deterministic random generator. |
| `engine/rollback` | Preview | Prediction and replay for action games. |
| `engine/save` | Stable | Saved games. |
| `engine/statefields` | Preview | One description of state for the hash, desync fields, and saves. |
| `engine/steer` | Preview | Steering behaviors. |
| `engine/vision` | Preview | Line of sight and fog. |
| `engine/view` | Preview | A follow camera, visible cells, tile grid drawing, and draw order for flat worlds. |
| `font` | Stable | Bitmap fonts. |
| `level` | Stable | Level data. |
| `locale` | Stable | String tables. |
| `netlink` | Stable | Online play transport. |
| `netlink/ws` | Preview | The WebSocket subset. |
| `platform` | Stable | Desktop and web hosts. |
| `project` | Stable | Project files. |
| `sprite` | Stable | Sprite sheets and clips. |
| `sprite/anim` | Preview | Clips by action and facing for a character: a set and an animator. |
| `tile` | Stable | Tile sets. |
| `ui` | Stable | Text and HUD. |
| `ui/slots` | Preview | A grid of item slots for a hotbar and a backpack. |
| `ui/toast` | Preview | Timed, fading messages. |
| `ui/touchpad` | Preview | An on-screen pad that several fingers can press. |
| `update` | Stable | Signed update checks and installs. |
| `cmd/goje` | Stable | The `goje` command, its subcommands and flags. |
| `cmd/collidebench` | Preview | Benchmark command. |
| `cmd/desync` | Preview | Desync report and trace comparison command. |
| `cmd/dynamicsbench` | Preview | Benchmark command. |
| `cmd/fontcheck` | Preview | Font check command. |
| `cmd/fonteditor` | Preview | Browser Font Editor. |
| `cmd/levelcheck` | Preview | Level check command. |
| `cmd/leveleditor` | Preview | Browser Level Builder. |
| `cmd/mixerref` | Preview | Mixer reference command. |
| `cmd/navbench` | Preview | Benchmark command. |
| `cmd/pixelart` | Preview | Browser Pixel Art Maker. |
| `cmd/playground` | Preview | The playground. |
| `cmd/projectcheck` | Preview | Project check command. |
| `cmd/relay` | Preview | The relay server. |
| `cmd/relayload` | Preview | Relay load command. |
| `cmd/shot` | Preview | Headless screenshot command. |
| `cmd/skirmishbench` | Preview | Benchmark command. |
| `cmd/smoke` | Preview | Browser smoke command: plays a web build in a headless Chromium-based browser from a step file. |
| `cmd/soundmaker` | Preview | Browser Sound Maker. |
| `cmd/spritecheck` | Preview | Sprite check command. |
| `cmd/spriteeditor` | Preview | Browser Sprite Clip Editor. |
| `cmd/syscheck` | Preview | System check command. |
| `cmd/tilecheck` | Preview | Tile check command. |
| `cmd/tilemaker` | Preview | Browser Tile Maker. |
| `cmd/verify` | Preview | Cross-target test command. |
| `cmd/relay/relay` | Not covered | The relay's library code. |
| `internal/...` | Not covered | Private to Goje. |
| `examples/...` | Not covered | Reference games such as Beacon and Hero. Read them, and copy from them, but do not import them. |

The source that `goje new -template topdown` writes is covered by no promise: it is yours once it is written, and a release may write a different game. The `-template` flag and its value `topdown` are part of the Stable `goje` command, and a later release may add values.

A command that builds only for the browser, such as the editors, appears in `go list` only for `GOOS=js GOARCH=wasm`. A test keeps this table and `go list ./...` in agreement, so a new package cannot be added without a tier.

## What counts as an incompatible change

For the exported API of a Stable package, an incompatible change is one that [`apidiff`](https://pkg.go.dev/golang.org/x/exp/cmd/apidiff) reports as incompatible: removing or renaming an exported identifier, or changing a type, a signature, a method set, the exported fields of a struct in a way that breaks a composite literal or an assignment, a constant's value, or an interface in a way that breaks an implementation. Three more kinds count:

- **A format.** A change to a file or wire format that an earlier reader cannot read. The format gets a new version in its own specification, and the new reader keeps reading the old version for the rest of that major version.
- **A deterministic result.** A change that makes `fixed`, `grid`, `collide`, `rng`, `replay`, or `lockstep` return another result for the same inputs. The pinned hashes in the test suite find it, and the notes list the hashes that moved. The hashes of your own game are yours to pin.
- **A command line.** Removing or renaming a subcommand or flag of `goje`, changing the meaning of an exit status, or changing the files that `build` and `package` write for the same inputs.

Adding an identifier, a method to a type that nobody else can implement, an optional field, a flag, or a new format version is compatible.

## Deprecation

A deprecation is a doc comment paragraph that begins `Deprecated:` and names the replacement. It appears in a release before the one that breaks the API, and the release notes of both releases list it. A deprecated identifier keeps working and keeps its tests. Tools such as `staticcheck` and `gopls` flag its use.

## Go version

The minimum Go version is the `go` line of Goje's `go.mod`. A release may raise it in a minor release when a feature needs it, and the notes say so. `goje new` writes that same line into the `go.mod` of your new game, and not the version of the toolchain that ran the command.

## Formats

Each file or wire format has its own versioned specification. A reader of a newer Goje keeps reading the older versions of a format.

| Format | Specification |
| --- | --- |
| Replay | [replay-v1](../specs/replay-v1.md) |
| Match log | [match-log-v1](../specs/match-log-v1.md) |
| Saved game | [save-v1](../specs/save-v1.md) |
| Project | [project-v1](../specs/project-v1.md) |
| Level | [level-v6](../specs/level-v6.md) |
| Sprite sheet | [sprite-sheet-v2](../specs/sprite-sheet-v2.md) |
| Font | [font-v1](../specs/font-v1.md) |
| Strings | [strings-v1](../specs/strings-v1.md) |
| Tile set | [tile-set-v1](../specs/tile-set-v1.md) |
| Pixel art project | [pixel-art-project-v1](../specs/pixel-art-project-v1.md) |
| Prefab library | [prefab-library-v1](../specs/prefab-library-v1.md) |
| Signed update manifest | [update-m17](../specs/update-m17.md) |
| Lockstep protocol | [lockstep-m16](../specs/lockstep-m16.md) |
| Relay protocol | [relay-m16](../specs/relay-m16.md), [relay-m18](../specs/relay-m18.md), [relay-m51](../specs/relay-m51.md) |
| Rollback | [rollback-m50](../specs/rollback-m50.md) |

## Pin a version and read the notes

Require an exact version in your game's `go.mod`, and move it on purpose:

```sh
go get github.com/krapht-foundation/goje@v0.4.0
```

Before you move to a newer release, read its notes. They list the changes, every incompatible change, every moved hash, a raised Go version, and what is signed. Run your own tests, including any hashes you pin, after the move. `goje new -replace DIR` points a new game at a checkout instead of a release, which is for work on Goje itself, as [Start your first game](first-game.md) shows.
