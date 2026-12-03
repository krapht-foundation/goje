# Dynamics performance

The `dynamicsbench` program steps a [`dynamics.Space`](../engine/dynamics/space.go) on a dense, repeatable scene and prints one JSON report. The board is 64 × 64 tiles with solid one-tile pillars on about one tile in six, the same layout style as the [collision benchmark](collision-performance.md). The scene places 2,048 bodies of 3/8 tile in free tiles. Each body moves at up to 24/256 tile per tick on each axis with a restitution of 1 and no gravity, so the bodies keep bouncing off the pillars and each other and never fall asleep. The program measures 600 ticks after 60 warm-up ticks. It then stops every body, lets all 2,048 fall asleep, and measures 600 ticks again.

```sh
make benchmark-dynamics
```

The target prints the native report, the WebAssembly report from Node, and two Chromium reports. The three hashes must match.

| Target | Awake step, median | Per body | Asleep step, median | Allocations in the measured ticks |
| --- | --- | --- | --- | --- |
| Native, darwin/arm64 | 569 µs | 0.28 µs | 6.8 µs | 2 |
| WebAssembly under Node | 1,651 µs | 0.81 µs | 9.5 µs | 2 |
| Chromium 159 | 1,500 µs | 0.73 µs | under the timer's 100 µs resolution | 2 |

The budget for 2,048 awake bodies in Chromium is a quarter of a frame, 4.2 ms, and the measured median is about a third of it. The two allocations belong to the benchmark's sample buffers, not to the step. A warm `Step`, `Hash`, and `AppendState` allocate nothing, which a test checks.

The awake hash is `4817023322965084104` and the asleep hash is `17994222229255278210` on all three targets.
