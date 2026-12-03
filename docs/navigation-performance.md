# Navigation performance

The `navbench` program measures the two costs of [navigation](navigation.md) that a game pays: building a [`grid.Field`](../engine/grid/weighted.go), and stepping a crowd of agents with a flow field, [steering](../engine/steer/steer.go), and kinematic movement. It prints one JSON report.

```sh
make benchmark-navigation
```

The field phase builds a field on a 128 × 128 board, the largest the grid package allows, in which one cell in ten is a wall and about one in four of the others costs from 2 to 8, with a goal in two opposite corners. The crowd phase steps 1,024 agents of half a tile on a 64 × 64 board with a wall across the middle and a door of four tiles: 512 agents walk east through it and 512 walk west, in the same doorway scene that the tests and the `crowd` playground scene use. Each tick reads the field for every agent, steers all of them, and moves them among each other with `collide.World.MoveAmong`. The crowd is dense for the whole measured run, which starts after 120 warm-up ticks.

The target prints the native report, the WebAssembly report from Node, and Chromium reports. The hashes of the field and of the crowd must match on every target.

| Target | Field build, median | Crowd step, median | Per agent |
| --- | --- | --- | --- |
| Native, darwin/arm64 | 1,460 µs | 2,270 µs | 2.2 µs |
| WebAssembly under Node | 3,330 µs | 3,930 µs | 3.8 µs |
| Chromium 159 | 3,270 µs | 3,830 µs | 3.7 µs |

The budget for each is a quarter of a frame at 60 Hz, 4.2 ms. A 128 × 128 field build and a step of 1,024 agents are both under it in Chromium, by about a fifth. A game rebuilds a field only when its costs change, and not every tick, and a board of 64 × 64 costs a quarter of a 128 × 128 one. Most of the crowd step is steering, which looks at the agents in the buckets around each agent, so a crowd that is more spread out costs less than this one.

The hash of the field is `958578176378595326` and the hash of the crowd after the measured ticks is `2586609356721912268`, on all three targets. The 59 allocations that the report counts over the 1,200 measured crowd steps and 600 builds do not come from a build or from a steering step: the tests check that a warm `Field.Build`, `Router.AppendWeightedRoute`, and `Crowd.Step` allocate nothing. They are most likely the growth of the body index's tile lists in a crowd denser than its reserve, which has not been traced.
