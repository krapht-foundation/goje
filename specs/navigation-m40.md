# M40 navigation

This is the behavior of the [M40 RFC](../rfcs/0040-m40-navigation.md). It adds weighted routes and flow fields to `engine/grid` and local steering to a new package, `engine/steer`. The existing `Router.AppendRoute` and `Router.CellAt` are unchanged.

## Scope and ownership

Goje owns the cost model, the route and field searches with their tie-breaks, and the steering rules. The game owns which cells cost what, when to rebuild a field, the agents and their order, the rank, and how a velocity moves a body. Navigation never reads or moves a body.

## Costs and steps

- A *cost function* is `func(x, y int) int`, called only for cells in bounds. A result of 0 or less means the cell is blocked. A result above 255 is treated as 255.
- A step to a neighbor cell costs the destination's cost times 70 for a cardinal step and times 99 for a diagonal step. The cost of the start cell is never paid. Distances are `int32`.
- The neighbor order is +X, +Y, −X, −Y, then +X+Y, −X+Y, −X−Y, +X−Y. Y grows downward, as in `grid.Cell`.
- A diagonal step from (x, y) by (dx, dy) is allowed only if (x+dx, y) and (x, y+dy) are both in bounds and walkable, as well as the destination.
- The board is at most 128 cells on a side, so a distance is at most 255 × 99 × 16,384, under 4.2 × 10⁸.

## Weighted routes

- `(*Router).AppendWeightedRoute(dst []Cell, start, goal Cell, cost func(x, y int) int) ([]Cell, bool)` appends a cheapest route from `start` to `goal` by A*. It excludes `start` and includes `goal`. It follows the rules of `AppendRoute` for a start equal to the goal, for endpoints that are outside the board or blocked, and for an unreachable goal: `dst` is returned unchanged with false, except that a walkable start equal to the goal succeeds and appends nothing.
- The heuristic is `70·(dx+dy) − 41·min(dx,dy)` for the offsets `dx` and `dy` from a cell to the goal. It is consistent when every cost is at least 1, which holds for every cell that is not blocked.
- Open nodes are kept in a binary heap ordered by estimated total cost, then by distance so far, then by cell index. A node's distance and parent change only for a strictly smaller distance. These rules make the route a function of the board.
- The search storage is allocated by the first weighted call, with the size of the board, and reused. A warm call with room in `dst` allocates nothing. A `Router` is not used concurrently, as before.

## Flow fields

- `NewField(width, height int) (*Field, error)` allocates a field for a board of 1 to 128 cells on each side, with the same error as `NewRouter` for another size.
- `(*Field).Build(goals []Cell, cost func(x, y int) int)` fills the field by a search from every goal that is in bounds and walkable, with all of them at distance 0. Relaxing from a cell `n` to a walkable neighbor `c` gives `c` the distance of `n` plus the step cost of entering `n`, which is the cost `AppendWeightedRoute` pays for the move from `c` to `n`, so a cell's distance equals the cost of the cheapest route from it to the nearest goal, with the goal's own cost included and the cell's own cost not. The corner rule is the same, and the heap and tie-breaks are those of the route search. It increases `Version` by 1. A call with no usable goal leaves every cell unreachable.
- `Distance(c Cell) (int32, bool)` returns the distance of a cell to its nearest goal and false for a cell that is blocked, outside the board, or unreachable.
- `Direction(c Cell) (Cell, bool)` returns the step `{dx, dy}` to the neighbor with the smallest distance, among those a diagonal rule allows, with ties broken in neighbor order. It returns false for a goal, for an unreachable cell, and for a cell outside the board. A goal needs no step.
- A walk from any reachable cell that takes `Direction` each time strictly lowers `Distance` and ends at a goal.
- `Version() uint64` is the number of builds so far. A game compares it to the version it last used to know that a field changed.
- A warm `Build` allocates nothing.

## Steering

- `steer.Crowd` holds the reusable storage for `Step`. `steer.New(maxAgents int) *Crowd` sizes it, and `Step` returns an error for more agents.
- `Agent` has `ID uint64`, `Pos fixed.Vec2` in tiles, `Radius fixed.Num` in tiles, `Preferred fixed.Vec2` in tiles per tick, `MaxSpeed fixed.Num` in tiles per tick, and `Rank int32`. A lower rank goes first.
- `(*Crowd).Step(agents []Agent, out []fixed.Vec2, cfg Config) error` writes into `out[i]` the velocity for `agents[i]`. `out` must have the length of `agents`. The agents must have strictly ascending IDs, or `Step` returns `ErrOrder` and writes nothing. The output depends on the agents, their order, and the config, and on no state.
- `Config` has `Horizon`, the look-ahead in ticks, with a default of 24, a `Margin` in tiles added to the sum of two radii for separation, with a default of 1/16 tile, and a `Strength` of avoidance, with a default of 1. Values of 0 select the defaults, and a negative value is an error.
- For agent A, with the neighbors B within the interaction distance `MaxSpeed · Horizon` plus both radii, in ascending ID order:
  1. *Separation.* If the distance between centers is less than `A.Radius + B.Radius + Margin`, add a push away from B with the length of the overlap, divided by 2 if B has the same rank and a lower ID, so that a pair share the correction, and with an arbitrary but fixed direction, the right-hand perpendicular of A's preferred direction, if the centers coincide.
  2. *Avoidance.* Take the relative position and the relative preferred velocity. If the agents close within the horizon to less than the sum of the radii and the margin, add a velocity to the right of A's preferred direction, with length `Strength · MaxSpeed · (Horizon − t) / Horizon`, where `t` is the tick of closest approach, rounded down. The right of a direction `(x, y)` is `(−y, x)` with Y downward, which is `Perp`.
  3. *Yielding.* If B has a lower rank, or the same rank and a lower ID, is within the interaction distance, lies in front of A, which means the dot product of A's preferred direction and the offset to B is positive, and the agents' paths cross as in step 2, scale A's speed by `t / Horizon`, so that A slows as it nears B.
- The sum of the preferred velocity, the separations, and the avoidances, scaled by the yielding factors, is clamped to `MaxSpeed` by `WithLength`.
- All arithmetic is `fixed.Num` and `fixed.Vec2`, with no floating point. Neighbors come from buckets as wide as the interaction distance, visited in bucket order, and within a bucket in index order, and a neighbor is used once.
- A warm `Step` allocates nothing.

## Limits and errors

- Boards are at most 128 cells on a side. A `Crowd` holds at most the agents it was sized for, which has no other limit than memory, and 65,535 agents at most.
- `ErrOrder` is returned for agents that are not in strictly ascending ID order. `ErrConfig` is returned for a negative config value. A `Router` or a `Field` with no board returns the error of its constructor.

## Verification

- A random board test compares the cost of every weighted route with a plain Dijkstra reference over the same costs, on 2,000 boards, and checks that no route steps across a corner.
- A uniform board gives the octile length, and a board with a cheap road prefers the road over a shorter walk.
- Field distances equal a reference Dijkstra, a walk by `Direction` ends at a goal, a field with two goals uses the nearest, and a rebuild after a change equals a build from scratch.
- `AppendRoute`, `CellAt`, and the skirmish's traces are unchanged.
- Steering tests: a head-on pair and two head-on groups of sixteen pass, four groups cross without any overlap, the doorway scenes finish within their tick bounds without overlap or a stall of more than the stated ticks, and output is independent of the caller's batching.
- A benchmark reports a field build and a steering step, with hashes that agree natively, as WebAssembly under Node, and in Chromium. A warm build and step allocate nothing.
- The desktop and web smokes of the `crowd` fixture.

## References

- [M40 RFC](../rfcs/0040-m40-navigation.md)
- [M34 queries and shapes](queries-m34.md) and [M35 dynamics](dynamics-m35.md), for the ways a game moves a body.
