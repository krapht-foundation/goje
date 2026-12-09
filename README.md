# goje

![Goje logo: a pixel tomato mascot looking toward the GOJE wordmark](docs/brand/goje.svg)

Goje is a Go game framework and toolchain for desktop and web. It supports 2D and aims to make 2.5D action and RTS-style games especially practical. Goje (/ɡoʊˈdʒe/, roughly “go-JEH”) means “tomato” in Persian (گوجه).

To make a game, install the tool and create one. You need Go 1.27.4 or newer:

```sh
go install github.com/krapht-foundation/goje/cmd/goje@v0.6.0
goje new my-game
```

With an older Go (1.21 or newer), `go install` downloads the Go 1.27.4 toolchain by itself. If that download fails, for example with a 404 for the newest toolchain, name the version that `go.mod` asks for: `GOTOOLCHAIN=go1.27.4 go install github.com/krapht-foundation/goje/cmd/goje@v0.6.0`. Installing Go 1.27.4 or newer from go.dev works as well. Set the same variable for the commands that build your game if they fail the same way.

[Start your first game](docs/first-game.md) explains what you get, and the [tutorial](docs/tutorial/README.md) builds a complete game in six lessons. `v0.6.0` is a preview, and the [stability guide](docs/stability.md) says what a version promises. For a game seen from above, read [Make a top-down game](docs/topdown.md), and for one seen from the side, [Make a side-on platformer](docs/sideon.md).

The reference [playground](docs/playground.md) runs an isometric courtyard on desktop and web. Build maps and [author sight](docs/levels.md#set-what-units-can-see) in the Level Builder. The other browser tools edit [tiles](docs/playground.md#draw-a-ground-tile-in-the-browser), [sprite art](docs/playground.md#draw-pixel-art-in-the-browser), [sprite clips](docs/playground.md#author-sprite-clips-in-the-browser), [sounds and music](docs/audio.md), and [bitmap fonts](docs/text-and-ui.md#make-your-own-font).

The [outpost](docs/playground.md#the-outpost) is a real-time battle with group orders, fog of war, positional sound, touch and gamepad input, and [saved games and replays](docs/replays.md). Play [co-op or versus](docs/playground.md#play-the-outpost-online) across desktop and web, [watch a live match](docs/playground.md#watch-live-or-rejoin), or replay the last online match offline. See [building and packaging](docs/building.md) to ship a game, [stability and versions](docs/stability.md) for what Goje promises, [update channels](docs/update-channel.md) for signed updates, the [asset guide](docs/assets.md) to declare, check, and hot-reload its files, and the [math guide](docs/math.md) for why the simulation uses its own fixed-point math.

The [Beacon challenge](specs/beacon-m18.md) is a small standalone game with keyboard and touch controls. Run it with `go run ./examples/beacon`, or [package it](docs/building.md#package) for native desktop and the web.

[Hero](docs/hero.md) is a second standalone game: a directly controlled isometric action game with keyboard, gamepad, and touch input, waves of chasing enemies, and replays. Run it with `go run ./examples/hero`.

The [gallery](docs/gallery.md) shows each game and browser tool in a screenshot, with how to run it and what it shows of Goje.

The [tutorial](docs/tutorial/README.md) builds a small game in six lessons, from a walking tomato to a packaged release for the desktop and the web.

- [Contributing](CONTRIBUTING.md)
- [Roadmap](ROADMAP.md)
- [Gaps and uncertainties](gaps.md)
- [Security policy](SECURITY.md)
- [Code of conduct](CODE_OF_CONDUCTS.md)
- [Agent instructions](AGENTS.md) and [workspace map](.ai/README.md)
