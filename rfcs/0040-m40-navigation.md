# RFC 0040: M40 — Navigation

**Status:** Implemented in [`engine/grid`](../engine/grid/weighted.go), [`engine/steer`](../engine/steer/steer.go), and [`internal/navbench`](../internal/navbench/doorway.go), to [the specification](../specs/navigation-m40.md). See [Results](#results).

## Problem and goal

[`engine/grid`](../engine/grid/grid.go) finds one kind of route: the first shortest cardinal route on a uniform board, by breadth-first search. That is the right tool for the skirmish's single-unit orders, and it is why the skirmish's crowds need repath timers and blocked-tick counters to get out of each other's way. A game with a crowd, a road that is faster than a swamp, a door that closes, or an enemy that walks around a standing group has nothing in the engine to build on.

The goal is deterministic navigation for crowds on desktop and web, with exact integer and fixed-point arithmetic: weighted routes with diagonal steps, flow fields that one search serves to many agents, a way to react to obstacles that change, and local steering that keeps agents apart and lets a crowd through a doorway. The roadmap's evidence is a crowd crossing a doorway without deadlock, with an identical replay natively and as WebAssembly, and this RFC keeps that bar.

## What navigation means here

- **Three layers.** Global planning finds a way across the board: a route for one agent, or a flow field for many. Local steering turns the way into a velocity that avoids the agents nearby. Movement is the game's: it applies the velocity with `collide.World.MoveAmong`, with `dynamics.Space.SetVelocity`, or with its own rules. Navigation never moves a body.
- **The board is the grid.** Planning stays on the cells of [`engine/grid`](../engine/grid/grid.go), at most 128 on a side. A cell is walkable at a cost or blocked. Heights, bodies, and everything else that decides a cost belong to the game's callback, as they do for the breadth-first router.
- **No hidden state in steering.** Steering is a pure function of the agents it is given, so a replay, a save, and an online match need nothing from it: no snapshot, no state hash, and no ordering questions beyond the order of the agents.
- **Nothing existing changes.** `Router.AppendRoute`, the skirmish, Hero, and every pinned hash are untouched. The new code is added beside the old.

## Decisions

| Decision | Direction | Consequence |
| --- | --- | --- |
| Where it lives | Weighted routes and flow fields in `engine/grid`. Steering in a new `engine/steer`. | Planning shares the board and the cell type. Steering takes positions and does not depend on `grid` or `collide`, so it works for a game with another kind of board. |
| Costs | A cell's cost is an integer from 1 to 255, and 0 or less means blocked. A step costs the destination cell's cost times 70 for a cardinal step and times 99 for a diagonal step. | 99/70 is within 0.01% of the square root of 2, and every sum stays inside `int32`: 255 × 99 × 16,384 cells is under 4.2 × 10⁸. No floating point, so every target agrees. |
| Diagonals | A diagonal step is allowed only when both cells it passes between are walkable. | A route never cuts a wall's corner, so a body that fits a cell center fits the route. |
| Route search | `Router.AppendWeightedRoute` runs A* with the octile heuristic `70·(dx+dy) − 41·min(dx,dy)`, which never overestimates when the least cost is 1. A binary heap orders nodes by distance and then by cell index. A node's parent changes only for a strictly smaller distance. Neighbors are visited +X, +Y, −X, −Y, then +X+Y, −X+Y, −X−Y, +X−Y. | The route is the same on every target, and it is a cheapest route. The tie-breaks are fixed, so equal-cost routes cannot differ between a replay and the run. |
| Flow fields | `Field` runs the same search backward from one or more goal cells until every reachable cell has a distance, and keeps for each cell the neighbor with the smallest distance, with ties broken in the same neighbor order. `Field.Direction(cell)` returns that step. | One search of at most 16,384 cells serves a crowd of any size. Following the field from any reachable cell strictly lowers the distance, so it reaches a goal and never loops. |
| Dynamic obstacles | The game rebuilds a field when its costs change: a door closes, a building goes up, a crowd stands in a lane. A cost callback may price cells a crowd holds, so a field routes around a standing group without blocking it. Rebuilding is a full search; there is no incremental update. | The cost is predictable, and the benchmark prices it on a 128 × 128 board. D* Lite and its kin are a possible later step, and they are not needed to meet the roadmap's bar. |
| Steering input | The game gives `steer.Step` a slice of `Agent` values in ascending ID order: ID, position, radius, preferred velocity from a route or a field, maximum speed, and a rank. | A game that sorts its agents already has the order. The rank is how the game says who goes first. |
| Steering rules | For each agent: separation from overlapping neighbors, by the overlap and weighted by rank; avoidance of a neighbor ahead whose path crosses within a horizon, if it comes the other way or ranks first, steered aside from where that neighbor will be, to the right when it is dead ahead; yielding to a neighbor that ranks first, by slowing the agent, and by backing it off when the two meet nearly head on. Rank ties break on ID. The result is clamped to the maximum speed. | Steering aside from the meeting point, with the right hand as the tie-break, makes two agents that meet head on pass on each other's right sides. Rank, which the game sets to the field distance, makes the agent nearer its goal go first at a doorway, so waits form a line and never a cycle. Backing off is what two crowds in one doorway need. |
| No ORCA | Optimal reciprocal collision avoidance is not used. | It needs linear programming with fixed-point division and many cases, for a quality this milestone does not need to meet its bar. If the doorway and corridor tests cannot be met by the rules above, this decision is the first one to revisit, with the evidence of which scene failed. |
| Neighbor search | `steer` buckets agents in a uniform grid of cells as wide as the horizon and looks at the nine nearest buckets, in bucket order, with storage that a `Crowd` reuses. | A warm step allocates nothing, and the cost grows with the agents near each other, not with the crowd. |
| Skirmish | The skirmish keeps its router and its repath rules. | Its replays and traces are unchanged. A later RFC may move it onto flow fields. That is a decision about a game's replay format, not about the engine. |

## Plan

1. [`specs/navigation-m40.md`](../specs/navigation-m40.md): costs, the route and field algorithms with their tie-breaks, the steering rules and their units, the limits, and the errors.
2. `engine/grid`: `AppendWeightedRoute`, `Field`, and their tests against a reference search and a floating-point octile distance on random boards.
3. `engine/steer`: `Crowd` and `Step`, with tests for separation, head-on and crossing pairs, a doorway, and order independence of the output.
4. A benchmark, `internal/navbench` and `cmd/navbench` with `make benchmark-navigation`, for a field build and a steering step natively, as WebAssembly under Node, and in Chromium, with hashes that must agree.
5. A playground fixture, `crowd`, with a wall, a doorway that the viewer can open and close, and two crowds that cross, moved with `collide.World.MoveAmong`, with the desktop and web smokes. The guide in `docs/navigation.md` explains the three layers and the steps to use them.

## Evidence required

- **Routes.** A weighted route's cost equals the cost that a plain Dijkstra over the same board finds, on 2,000 random boards with random costs and walls, for every start and goal tried. No diagonal step in any route cuts a corner. Routes on a uniform board have the length of the octile distance. The same query gives the same route twice, and `AppendRoute` returns what it returned before.
- **Fields.** Following `Direction` from every reachable cell on random boards ends at a goal in exactly the number of steps that lower the distance each time. A field with several goals gives each cell the distance to its nearest goal. Rebuilding after a cost change gives the same field as building on the changed board from nothing.
- **Steering.** Two agents on a collision course in a corridor pass each other, and so do two groups of sixteen. Four crossing groups of eight leave the crossing without any pair of bodies overlapping at any tick. The output does not depend on how the caller grouped or split its agents, only on the agents and their order. A warm step allocates nothing.
- **Doorway.** 128 agents cross a wall through a doorway one cell wide, and then through one two cells wide. All of them arrive within a stated number of ticks, no body overlaps another at any tick, and no agent goes more than a stated number of ticks without moving closer. The scene's hash is the same natively, as WebAssembly under Node, and in Chromium.
- **Cost.** The benchmark reports a field build on a 128 × 128 board and a steering step of 1,024 agents natively and in Chromium, and the budget for each is one quarter of a frame at 60 Hz, 4.2 ms.
- **Smokes.** The desktop and web smokes watch the crowds cross the doorway, close it, and see the field route the crowd around it, by reading the game's state and sampling pixels. The checks fail on a build with steering turned off.
- Every M1 to M36 test and every pinned hash is unchanged.

## Results

Measured on the implementation, with the packages' tests and `make benchmark-navigation`.

- **Routes.** The cost of every weighted route equals a plain Dijkstra's on 2,000 random boards with random costs, walls, and costs above 255, for 8,000 queries, with no step across a corner and no route where the reference finds none. A route on an open board has the octile length. A cheap road beats a shorter walk. The same query gives the same route twice, and a failed query leaves the buffer as it was. `AppendRoute` and the skirmish's traces are unchanged.
- **Fields.** On 500 random boards with one to three goals, every distance equals the reference, and a walk by `Direction` from every reachable cell lowers the distance each step and ends at a goal. A rebuild after a change equals a build from scratch.
- **Steering.** With bodies that collision keeps apart, a head-on pair passes, two head-on groups of sixteen pass, and four crossing groups of eight leave the crossing. Each test fails with steering turned off, and the output does not depend on the `Crowd` that computed it.
- **Doorway, one way.** 128 agents cross a door of one tile in 1,097 ticks and of two tiles in 674, with no overlap at any tick, and the longest wait of an agent before it crossed is 724 and 293 ticks. A matrix of 15 sizes, from 32 to 160 agents and doors of one, two, and three tiles, all finish.
- **Doorway, two ways.** Two crowds of 64 that meet in the door cross it in 1,422 ticks through a door of one tile and 964 through one of two, and with steering off, neither crowd gets through. This is not reliable: in a matrix of 45 sizes, 37 finish and 8 leave agents stuck, and the result depends on the look-ahead, which the next section records.
- **Closing the door.** Closing refuses while an agent overlaps the door's cells. A field built on the closed board reaches nothing on the far side, the crowd stops, and opening the door lets all of it cross.
- **Determinism.** The scene's hash is the same twice, and the field and crowd hashes of the benchmark agree natively, as WebAssembly under Node, and in Chromium.
- **Allocation.** A warm `Field.Build`, `AppendWeightedRoute`, and `Crowd.Step` allocate nothing.
- **Smokes.** The `crowd` fixture has two crowds that meet in a door, a key to close it, a key to turn steering off, and a key to restart. Its headless tests and desktop and Chromium smokes watch the 96 agents cross, the door hold the crowd while it is closed before they arrive, and reopening let them through. Each smoke fails on a build that does not step the scene and on a build with steering turned off.
- **Cost.** A field build on a 128 × 128 board takes 1.46 ms natively, 3.3 ms as WebAssembly under Node and 3.3 ms in Chromium. A step of 1,024 agents takes 2.27 ms natively, 3.9 ms under Node and 3.8 ms in Chromium. Both are under the 4.2 ms budget. See [the measurements](../docs/navigation-performance.md).

What the work changed in the design:

- **Handedness alone made agents collide.** Steering every agent to its own right pushed two agents that were already offset toward each other. The rule is to steer away from where the neighbor will be and to use the right hand only when it is dead ahead.
- **Avoidance must not push a leader.** At a door of one tile, a leader that was steered sideways by the agents beside it could no longer line up with the door, and the crowd jammed behind it. Avoidance is now for a neighbor that ranks first or comes the other way, and a neighbor that goes the same way and ranks second only yields. The yield scales the preferred velocity and not the avoidance, because a leader scaled to a stop also lost its sidestep.
- **Steering needed to back agents off.** Two crowds in one doorway deadlock, with and without sidestepping, until an agent that gives way to a neighbor nearly head on is allowed to move backward. This is the third rule's negative scale. It made the difference between 18 and 37 of 45 sizes finishing, and the scale of 3 per tick, and the look-ahead of 24 ticks, were chosen by running the matrix. Under an earlier version of the rules, back-off scales of 4 and 6 per tick and looks-ahead of 8, 12, and 16 each left one of the pinned scenes stuck. This is why the result is fragile, and the risk list says so.
- **The scene needed somewhere to go.** A crowd that stops where it crosses blocks the door behind it, so each agent walks to a slot on the far side that mirrors its start, nearest-first to the farthest slots.
- **Soft overlap.** With no bodies, steering alone keeps agents from overlapping by under half a radius in the crowded scenes. The bar of no overlap is met by the movement, which cannot enter a body, and the steering tests use it.
- **The field has its own heap.** Distances do not depend on the order cells are settled, so `Field.Build` keys a heap of integers by distance and cell, which cut the build by a quarter.
- **A cost for cells beside walls.** The scene's cost callback prices a cell beside a wall at 6 and others at 1. It did not change the result of the one scene that was measured with and without it, and it is kept because it is the kind of cost the weighted routes are for.

## Risks and open questions

- **Steering is not enough for two crowds in one door.** One crowd through a door is reliable. Two crowds that meet in it finish in the pinned scenes and in 37 of 45 sizes, and the result changes with the look-ahead and the back-off scale. A game that needs it every time needs a rule of its own, such as letting one crowd through at a time, or a per-agent state that it keeps and passes in as the rank, which was tried once, as the time an agent has waited, and did not help. Recorded as gap G32.
- **Rank is the game's job.** A rank that is not the field distance can give a cycle of waits. The guide says to use the distance, and the tests use it.
- **Diagonals and body width.** A route that fits a cell center does not promise that a wide body fits a diagonal gap. The game inflates blocked cells for its widest body or steers with the body's radius.
- **A full rebuild per change.** On 128 × 128 it may be too slow to run every tick in a browser. The game then rebuilds on change only, which the version counter of a field supports, and the benchmark measures the worst case.
- **The skirmish does not use it.** The roadmap's principle says a system moves into the engine when a second game justifies it. The fixture is a consumer, not a game, so the case for the skirmish is recorded as a gap and not hidden.

## Out of scope

- Incremental replanning, hierarchical maps, and navigation meshes.
- Three-dimensional navigation, and routes across ramps and platforms. A game that wants them prices heights in its cost callback.
- Optimal reciprocal collision avoidance and any steering that keeps state between ticks.
- Moving the skirmish or Hero onto the new routes.
- Formation movement and group orders, which are for the games or for a later milestone.
