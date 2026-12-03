# RFC 0040: M40 — Navigation

**Status:** Proposed. The behavior is in [the specification](../specs/navigation-m40.md).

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
| Steering rules | For each agent, in this order: separation from overlapping neighbors; avoidance of neighbors whose paths cross within a horizon, steered to the agent's right with a size that grows as the crossing nears; yielding to a neighbor of lower rank that is ahead and slower, by slowing the agent. Rank ties break on ID. The result is clamped to the maximum speed. | Handedness makes two agents that meet head on pass on each other's right sides, which are opposite sides of the lane. Rank, which the game sets to the field distance, makes the agent nearer its goal go first at a doorway, so waits form a line and never a cycle. |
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

## Risks and open questions

- **Steering may not be enough.** Handedness and rank are cheap, and a crowd that fills a corridor from both ends can still stall in them. The doorway and corridor tests are the check. If they fail, the RFC records the scene, and either a small per-agent state, such as a stall count that the crowd snapshots, or a different rule is chosen, and the spec is changed before the code.
- **Rank is the game's job.** A rank that is not the field distance can give a cycle of waits. The guide says to use the distance, and the tests use it.
- **Diagonals and body width.** A route that fits a cell center does not promise that a wide body fits a diagonal gap. The game inflates blocked cells for its widest body or steers with the body's radius.
- **A full rebuild per change.** On 128 × 128 it may be too slow to run every tick in a browser. The game then rebuilds on change only, which the version counter of a field supports, and the benchmark measures the worst case.
- **Floating-point reference in tests.** The octile distance reference for tests uses `float64` only to check, never in the code under test, as in M24's tests.
- **The skirmish does not use it.** The roadmap's principle says a system moves into the engine when a second game justifies it. The fixture is a consumer, not a game, so the case for the skirmish is recorded as a gap and not hidden.

## Out of scope

- Incremental replanning, hierarchical maps, and navigation meshes.
- Three-dimensional navigation, and routes across ramps and platforms. A game that wants them prices heights in its cost callback.
- Optimal reciprocal collision avoidance and any steering that keeps state between ticks.
- Moving the skirmish or Hero onto the new routes.
- Formation movement and group orders, which are for the games or for a later milestone.
