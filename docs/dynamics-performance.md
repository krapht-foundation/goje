# Dynamics performance

The `dynamicsbench` program steps a [`dynamics.Space`](../engine/dynamics/space.go) on a dense, repeatable scene and prints one JSON report. The board is 64 × 64 tiles with solid one-tile pillars on about one tile in six, the same layout style as the [collision benchmark](collision-performance.md). The scene places 2,048 bodies of 3/8 tile in free tiles. Each body moves at up to 24/256 tile per tick on each axis with a restitution of 1 and no gravity, so the bodies keep bouncing off the pillars and each other and never fall asleep. The program measures 600 ticks after 60 warm-up ticks. It then stops every body, lets all 2,048 fall asleep, and measures 600 ticks again.

```sh
make benchmark-dynamics
```

After those two phases the program runs a third, the terrain scene, with the same 2,048 bodies and the pillars, gravity, a step height of 8 pixels, eight ramps of 8 pixels' rise in all four directions, eight short stairs, and sixteen platforms of three tiles that each drive a square path of 40 ticks a side and carry the bodies that land on them. The ramps rise by no more than the step height, so no body is stopped by one, and the bodies stay awake.

The target prints the native report, the WebAssembly report from Node, and two Chromium reports. The three hashes of each phase must match.

| Target | Awake step, median | Per body | Asleep step, median | Terrain step, median | Per body |
| --- | --- | --- | --- | --- | --- |
| Native, darwin/arm64 | 552 µs | 0.27 µs | 6.5 µs | 904 µs | 0.44 µs |
| WebAssembly under Node | 1,690 µs | 0.83 µs | 12.8 µs | 3,041 µs | 1.5 µs |
| Chromium 159 | 1,500 µs | 0.73 µs | under the timer's 100 µs resolution | 2,700 µs | 1.3 µs |

The budget for 2,048 awake bodies in Chromium is a quarter of a frame, 4.2 ms. The awake median is about a third of it, and the terrain median is about two thirds. Node's WebAssembly is slower than Chromium's on the terrain scene, at 3.0 ms, and is also under the budget. The few allocations in the measured ticks belong to the benchmark's sample buffers, not to the step. A warm `Step`, `Hash`, and `AppendState` allocate nothing, with and without ground, which tests check.

The hashes are `14069352949612088427` for the awake phase, `14382624849514395709` for the asleep phase, and `14718610528814094478` for the terrain scene. Native, WebAssembly under Node, and linux/amd64 give the same three. The terrain hash that this page printed before, `3704881020376808089`, was stale: the commit of the release v0.2.0 gives `14718610528814094478` as well, so no change to the engine moved it.
