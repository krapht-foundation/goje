# Measure collision

The `collidebench` program runs the [collision package](../engine/collide/collide.go) on a dense, repeatable scene and prints one JSON report. The board is 64 × 64 tiles with 680 one-tile solid pillars (about one tile in six) and 64 two-tile trigger zones. The scene places 2,048 bodies of 3/8 tile in free tiles. Each tick moves every body by its own fixed velocity of up to 24/256 tile per axis, reverses an axis when a body is stopped, and then asks the trigger tracker for enter and exit events. A body never overlaps a pillar: `Move` would report an error if it did, and the run would fail.

The same program runs natively and as WebAssembly in Chromium, so the reports are comparable. It does not draw anything, read input, or use the browser's rendering loop; it measures the collision rules alone. The cost in a real scene also includes drawing and game rules.

```sh
make setup-web
make benchmark-collide
```

Each run warms up for 60 ticks and measures 600. The report gives median, 95th, and 99th percentile microseconds for the movement phase, the trigger phase, and their sum, and the number of Go heap allocations during the measured ticks. `BENCHMARK_REPEATS` sets the number of runs per target (default 3). The hash covers every body position and every trigger event, so equal hashes mean the targets simulated the same history.

## Results

Measured on an Apple M4 Pro with macOS 15.5, Go 1.27.4, and headless Chromium 159.0.8154.6, with five runs per target. The table shows the median of each run's percentile.

| Target | Move median / p95 / p99 (µs) | Triggers median / p95 / p99 (µs) | Tick median / p95 / p99 (µs) | Allocations |
| --- | ---: | ---: | ---: | ---: |
| Native arm64 | 74.8 / 82.9 / 89.5 | 26.5 / 30.1 / 34.2 | 101.8 / 111.1 / 120.5 | 0 |
| Chromium WebAssembly | 299.8 / 300.3 / 400.1 | 99.8 / 199.9 / 200.2 | 300.0 / 400.1 / 500.0 | 0 |

All ten runs reported zero allocations and the same hash, `2488111921216595907`, so native and Chromium produced identical positions and events for the 660 simulated ticks. Chromium's clock advances in steps of about 100 µs, so its values are rounded and its percentiles move in steps. A direct run of the same program under Node's WebAssembly runner, which has a finer clock, measured a 368 µs median tick and produced the same hash. That suggests the true Chromium cost is somewhat above the rounded 300 µs, about 3.6 times the native median.

At 60 ticks per second the fixed step is 16.7 ms. The measured scene uses well under 3% of that on either target. This is a single dense scene on one machine; it does not predict other layouts, such as a few very large solids, and it measures neither Linux nor other browsers.

The unit tests also confirm the index against a scan of every shape, and `Move` against a unit-step reference, on randomized small worlds. A warm tick allocated nothing under `testing.AllocsPerRun`.

## Casts and round shapes

[M34](../rfcs/0034-m34-queries-and-shapes.md) added round shapes, layers, and queries. The same scene also runs a cast phase after each tick. For each of the 2,048 bodies it casts one ray from the body's center and sweeps one circle of the body's size, each along the body's velocity for 16 ticks, against the 680 pillars. The phase reads the bodies and does not change the hash above. It has its own hash, `CastHash`, which folds in the ID and fraction of every hit.

Measured on the same machine, with three runs per target:

| Target | Cast phase median / p95 / p99 (µs), 4,096 casts | Per cast, median (ns) | Allocations |
| --- | ---: | ---: | ---: |
| Native arm64 | 167.8 / 179.2 / 189.2 | about 41 | 0 |
| Chromium WebAssembly | 500.2 / 600.3 / 699.9 | about 122 | 0 |

All six runs gave the cast hash `7257618160111814955`, so native and Chromium found the same hits at the same fractions, and the movement hash stayed `2488111921216595907`. The boxes-only movement did not change in behavior, and it costs a little more: measured side by side on the same machine on the same day, the median of the movement phase was about 82 µs before M34 and about 90 µs after, because a shape is larger and each candidate asks for its kind and layers. Chromium's median movement phase was 300 µs as before. The cast phase of that scene has boxes as obstacles, so it measures the ray and the sweep arithmetic and not the 128-bit square root of a disc entry. The next section prices that.

### Round pillars and capsule bodies

The same program then runs a second scene, from `collidebench.NewRound`, with the layout of pillars of the first and 2,048 bodies of its own. A pillar is a disc as wide as its tile, a capsule three quarters of a tile wide and a tile long, or a box, by tile number, and a body is a disc or a capsule of the same width and a third longer, by number. Each tick moves every body with `World.Move` and reports trigger events, and then casts a ray from each body's center and sweeps the body itself, with its own outline, 16 ticks ahead, as the first scene does with a circle. A third scene is the twin of the second: the same layout, bodies, and velocities with every shape replaced by the box with the same footprint. The difference between the two is what the outlines cost.

Measured on the same machine, native and in Node's WebAssembly, with the median of 600 ticks, each tick being the movement, the events, and the 4,096 casts:

| Target | Round scene, tick (µs) | Box twin, tick (µs) | Round scene, casts only (µs) | Box twin, casts only (µs) | Allocations |
| --- | ---: | ---: | ---: | ---: | ---: |
| Native arm64 | 395 | 245 | 255 | 130 | 0 |
| Node WebAssembly | 1,437 | 1,042 | 879 | 569 | 0 |

A disc or a capsule entry therefore costs about twice a box entry in a cast natively, 1.5 times in WebAssembly, and a whole tick of this mix, in which two thirds of the pillars and all the bodies are round, costs about 1.6 times natively and 1.4 times in WebAssembly. That is the price of the square root and of four corner discs for each rounded obstacle in reach: about 62 ns a cast against 32 ns for boxes natively, 215 ns against 139 ns in WebAssembly. At 60 ticks per second the round scene uses under 3% of a frame natively. The hashes are `17071860782117902507` for the round scene and `9051548660274581617` for its twin, and the cast hashes are `17453168819988659911` and `5375476499109130201`, the same natively, under Node, and on linux/amd64, and the hashes of the first scene are unchanged. A test pins the state of both scenes after 100 ticks.

## Measure a crowd and a fight

The `skirmishbench` program runs the [skirmish simulation](../specs/skirmish-m13.md) on a 64 × 64 board with 128 scouts against 128 guards. The board has one wall tile in about twelve, an alarm line across its height, and open bands at the edges and in the middle. Each army starts on a lattice with every other row and column free, so that no unit is walled in by idle neighbors, which is how the router treats units that have no order. Every scout is ordered toward the middle of the board across the alarm line. That wakes every guard, so the run covers a crowd walking, the alarm, jams and repaths, bolts, and deaths. It draws nothing and reads no input.

```sh
make setup-web
make benchmark-skirmish
```

The program steps 300 ticks to let the crowd spread and the alarm ring, then measures 600 more and reports the same fields as above for the whole `Step`, plus the units left alive, the allocations, and the trace hash. The target runs natively, as WebAssembly under Node, and in Chromium. `BENCHMARK_REPEATS` sets the number of native and Chromium runs (default 3).

### Results

Measured on the same machine as above, with five runs on native and Chromium and one run under Node. The table shows the median of each run's percentile, and the worst tick is the largest of any run.

| Target | Tick median / p95 / p99 (µs) | Worst tick (µs) | Allocations |
| --- | ---: | ---: | ---: |
| Native arm64 | 1,188 / 1,306 / 1,368 | 1,673 | 0 |
| Node WebAssembly | 3,448 / 3,705 / 3,792 | 3,924 | 0 |
| Chromium WebAssembly | 3,600 / 3,900 / 4,000 | 4,400 | 0 |

Every run, on every target, ended with 112 scouts and 83 guards alive and the trace `17126491644117990975`, so the three targets simulated the same 900 ticks. M34 changed this trace on purpose, since bolts now fly a straight line, and the battle's medians stayed near 1.2 ms natively and 3.6 ms in Chromium. At 60 ticks per second the fixed step is 16.7 ms. The 256-unit battle spends about 7% of that natively and about 22% in Chromium, and the worst tick in any run is about a quarter of a frame, under the half-frame line the RFC set for revisiting the repath spacing. Chromium's clock advances in steps of about 100 µs, so its values are rounded.

This is one scenario on one machine. The battle's units jam and repath, but the board is open enough that few orders give up, and it does not measure a worst-case board, such as a long maze in which many units ask for routes at once. It does not measure Linux or other browsers, and it does not include drawing 256 units. The first ticks, before every tile a unit visits has been used, can allocate while collision buckets and the trigger tracker grow to fit; the measurement starts after 300 ticks, and `Step` allocates nothing once they have.

### Group orders

`make benchmark-skirmish` also prints a second report for the same battle in which no scout has a standing order. The scouts form six squads, and every 120 ticks each squad receives a group order: an attack-move to a cell that sweeps across the board, a move, or an attack on the guard nearest to it. This measures what a player's commands add to the crowd, including the route searches that `Sim.OrderGroup` starts for every ordered unit at once. The three targets again produced the same trace, `1177176457535499000`, and ended with 96 scouts and 56 guards alive.

| Target | Tick median / p95 / p99 (µs) | Worst tick (µs) | Allocations |
| --- | ---: | ---: | ---: |
| Native arm64 | 948 / 1,412 / 1,565 | 3,006 | 48 |
| Node WebAssembly | 2,888 / 4,190 / 5,301 | 8,279 | 48 |
| Chromium WebAssembly | 2,800 / 4,200 / 4,800 | 8,600 | 48 |

Issuing a round of orders allocates nothing, as a test checks; the 48 allocations come from collision buckets growing as the units reach tiles they had not visited by the end of the 300-tick warm-up. The median tick is lower than in the battle without orders because the scouts spread out and fight fewer guards at once. The worst tick is the one that issues the orders, when about 128 units search for routes together. Natively it takes about 18% of a 60 Hz frame, within the half-frame line that RFC 0015 set. In Chromium it takes 8.1 to 8.6 milliseconds, about 49% to 52% of a frame, so it touches that line in this stress case, in which six squads of about 21 units each are re-ordered in one tick. A game that orders fewer units at once, or that spreads route searches over several ticks, is well inside it. This is one run set of three Chromium and three native runs on one machine.
