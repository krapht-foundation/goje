# Move crowds across your board

Navigation has three layers, and Goje gives you the first two. Planning finds a way across the board: a route for one unit, or a flow field that serves a whole crowd. Steering turns the way into a velocity that keeps agents apart. Movement is yours: you apply the velocity with `collide.World.MoveAmong`, with `dynamics.Space.SetVelocity`, or with your own rules. Navigation never moves a body, and it never allocates once it is warm.

Everything here uses exact integer and fixed-point arithmetic, so a replay, a save, and an online match agree on every target. The [specification](../specs/navigation-m40.md) has the rules in full.

## Plan a route

[`grid.Router.AppendRoute`](../engine/grid/grid.go) finds the first shortest cardinal route on a uniform board and stays the right tool for one unit on plain ground. For roads, swamps, and diagonal steps, use `AppendWeightedRoute`.

```go
cost := func(x, y int) int {
	switch tile(x, y) {
	case wall:
		return 0 // Blocked.
	case swamp:
		return 4
	}
	return 1
}
route, ok := router.AppendWeightedRoute(route[:0], start, goal, cost)
```

A cost of 1 to 255 is what a unit pays to enter the cell, and 0 or less blocks it. A diagonal step costs 99 and a straight step 70 for each unit of cost, which is the square root of 2 to within 0.01%. A diagonal step is allowed only when both cells it passes between are walkable, so a route never cuts the corner of a wall. A cheapest route is chosen, and equal routes are chosen by a fixed rule, so the result is the same on every target.

## Plan for a crowd

A `grid.Field` is one search that every agent shares. It holds, for each cell, the cost of the cheapest route to the nearest goal and the first step toward it.

```go
field, err := grid.NewField(width, height)
field.Build(goals, cost) // Goals may be several cells.
step, ok := field.Direction(cell) // {dx, dy}, or false at a goal.
distance, ok := field.Distance(cell)
```

Following `Direction` from any reachable cell lowers `Distance` each time and ends at a goal. When the board changes, because a door closes or a building goes up, call `Build` again. It is a full search of the board, with no incremental update, and `Version` tells you whether a field changed since you last used it. A cost function may price the cells a standing crowd holds, so that a field routes around them without blocking them. See the [measurements](navigation-performance.md) for what a build costs.

## Keep agents apart

`steer.Crowd.Step` takes the agents in ascending ID order, each with the velocity it prefers, and returns the velocity it should use instead.

```go
crowd, err := steer.New(len(agents))
err = crowd.Step(agents, out, steer.Config{})
```

The preferred velocity is yours to choose. A good one points at the center of the next cell of the field at the agent's top speed, and is zero when the agent has arrived. Set each agent's `Rank` to its distance from the field, so that the agent nearest the goal goes first: that is what lets a queue form at a door and never a cycle of waits.

Steering applies three rules, each within a look-ahead of 24 ticks. It pushes an agent out of a neighbor it overlaps. It steers an agent aside, away from where a neighbor ahead will be, to the right if that neighbor is dead ahead, so that two agents that meet head on pass on each other's right. And it slows an agent behind a neighbor that goes first, and backs it off when the two meet nearly head on. Steering keeps no state between ticks, so a replay and a save need nothing from it.

## Apply the velocities

Steering gives velocities, and you move the bodies. With kinematic movement, call `world.MoveAmong(bodies, body, v.X, v.Y)` for each agent in ID order and store the result. A body can never enter a wall or another body, so steering that falls short makes a crowd queue, and does not make agents overlap.

`internal/navbench` is a complete scene that does all of this: a wall across a board with a door, one crowd or two crowds that cross, and a door that you can close and open. The `crowd` scene of the [playground](playground.md) draws it.

## What to expect

- **One crowd through a door.** 128 agents cross a door one tile wide in about 1,100 ticks, and one two tiles wide in about 700, with no agent standing still for more than 800 ticks. They keep a queue and nobody goes around it.
- **Two crowds that meet in a door.** Steering lets 64 agents from each side cross a door of one or two tiles. Without steering, neither crowd gets through. This is the hardest case for local rules, and it is not guaranteed: in a test of 45 sizes over doors of one, two, and three tiles, 37 finished and 8 left agents stuck. The [gaps](../gaps.md) list it. If your game needs it every time, give the door a rule of your own, such as letting one crowd through at a time.
- **A width that fits the doorway.** A route that fits a cell center does not promise that a wide body fits a diagonal gap. Block the cells around a wall for your widest body, or price them high.
- **Cost.** See the [measurements](navigation-performance.md).
