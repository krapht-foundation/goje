# Add animals and ambient creatures

A farm game has a cow that stands, grazes, wanders off, and lies down, and a flower bed with butterflies that become fireflies at night. They look alike and are different kinds of thing. The cow is part of the game: where it is changes the milk the player gets, so it is simulation state, and it must be exactly repeatable. The butterflies are decoration that must not touch a rule. Goje has one package for each. [`engine/critter`](../specs/critter-v1.md) is a small state machine for the cow, and [`engine/flutter`](../specs/flutter-v1.md) is a swarm for the butterflies. Both are Preview in [the stability tiers](stability.md), and both use `fixed` numbers and `engine/rng` so that they are repeatable on every target.

`critter` is a pattern with a tested implementation, not a framework. It came from one game, a farm, and neither the platformer's walkers nor the skirmish's units fit it: their behavior is set by orders and routes, not by dice. Use it when a character's behavior is "stay in a state for a random time, then pick the next state by weight". Write your own when it is not.

## A cow in a table

A table has one rule for each state. A rule says how many ticks the state lasts, from `Min` to `Max`, and which states can follow, with weights:

```go
const (
	Idle uint8 = iota
	Graze
	Wander
	Rest
)

var cowTable = critter.Table{
	Idle:   {Min: 60, Max: 180, Next: []critter.Choice{{To: Graze, Weight: 40}, {To: Wander, Weight: 40}, {To: Rest, Weight: 10}}},
	Graze:  {Min: 180, Max: 360, Next: []critter.Choice{{To: Idle, Weight: 50}, {To: Wander, Weight: 40}, {To: Rest, Weight: 10}}},
	Wander: {Min: 300, Max: 900, Next: []critter.Choice{{To: Idle, Weight: 60}, {To: Graze, Weight: 40}}},
	Rest:   {Min: 240, Max: 480, Next: []critter.Choice{{To: Idle, Weight: 100}}},
}
```

Call `cowTable.Validate()` once at start, or in a test. It refuses a table with no states or more than 256, a duration below one tick, a `Max` below its `Min`, and a successor that is not a state. `Step` and `Enter` panic on a table that is not valid, because a bad table is a bug of the game and not input.

The machine is two numbers, so it goes in the state as they are:

```go
type Cow struct {
	M   critter.Machine // State and Left.
	Pos fixed.Vec2
	Dir int8
}

func (s *Sim) Step() {
	c := &s.Cow
	if c.M.Step(cowTable, &s.Rand) && c.M.State == Wander {
		c.Dir = int8(s.Rand.Range(0, 2)*2 - 1) // Pick a direction on entering.
	}
	if c.M.State == Wander {
		c.Pos.X = c.Pos.X.Add(fixed.Num(c.Dir) * (fixed.One >> 5))
	}
}
```

`Step` spends one tick and reports whether the state changed. When the ticks run out it draws the next state by weight and then how long that one lasts, both from the generator you pass, so the cow's life is a function of the generator's state. In a test, 20,000 ticks from seed 1 entered the four states 23, 17, 17, and 4 times. The machine never moves the animal: you read `M.State` and do what the state means, as above.

## Override the table when the game knows better

A rule of the game, such as a cow that stops for hay, calls `Enter`:

```go
func (s *Sim) Hay() { s.Cow.M.Enter(cowTable, Graze, &s.Rand) }
```

`Enter` switches to the state and draws how long it lasts. A `Machine` in its zero value has no ticks left, so start it with `Enter` and not `Step`.

## Save the machine and refuse a damaged one

Put `State` and `Left` in `Fields` of [the state guide](state.md), then check the machine after a restore:

```go
if err := next.Cow.M.Check(cowTable); err != nil { // critter.ErrState
	return err
}
```

`Check` refuses a state outside the table and a `Left` below 1 or above the state's `Max`, which no play can produce. `Step` on such a machine would index outside the table, so the check belongs in `Restore`. In a test, a snapshot of a machine in state 9 of a four-state table was refused with `critter: invalid machine state: state 9 with 5 ticks left`.

## Butterflies and fireflies

A swarm is flyers that walk randomly, drift toward flowers, land on them, scatter from a threat, and return. It draws from one `rng` stream of its own, so the same seed gives the same flight on every target:

```go
swarm, err := flutter.New(seed, 6, flutter.Config{
	Home:    fixed.Rect{Min: vec(10, 10), Max: vec(16, 14)}, // Flyers stay inside.
	Flowers: flowers,                                         // Each inside Home. None: they wander.
	Speed:   fixed.FineFromRatio(1, 40),                      // Tiles a tick.
	Fear:    fixed.FromInt(2),                                // A threat nearer than this scatters a flyer.
	Rest:    [2]int{60, 120},                                 // Ticks a landed flyer stays.
})
```

Each tick, `swarm.Step(threats)` moves every flyer, where `threats` are positions in tiles, such as the player's, and it allocates nothing. To draw, read from `swarm.Flyers`: `Tile()` is the ground position, `Height()` is the height above it for a shadow and a bob, `WingsOpen()` chooses one of two frames, and `State` is `Fly`, `Rest`, or `Scatter`. A flyer's position is a `fixed.FineVec2`, because a slow flutter step is smaller than the 1/256 tile of a `fixed.Vec2`; the package steers with its `Normalize`, `Length`, and `Scale`. `New` returns `ErrConfig` for a count above 4,096 or below 0, an inverted home, a flower outside it, a speed that is not above 0 and at most one tile a tick, a negative fear, or a rest that is reversed or longer than 2²⁰ ticks. A home of one point or a line is allowed, and a swarm of 0 is valid and does nothing. A flyer lands when it is within a tenth of a tile of its flower, or within its speed when that is larger, so a fast flyer cannot circle a flower it never touches.

## Keep decoration out of the state

The swarm is cosmetic by design, and the rule is one line: **never put it in the hash, the snapshot, or a rule**. A butterfly that changed a rule would make every wing flap a possible desync, and a replay would be no shorter if the flight were exact. The price is that the swarm starts again after a load, which a player does not notice. The farm that this package came from keeps its swarm in a `Visuals` struct beside the simulation and proves the rule with a test: a simulation whose visuals were stepped 600 times has the same hash as one whose visuals were never touched, and two visuals with the same seeds draw identical frames. The same check for your game:

```go
v, _ := newVisuals(flowers)
before := statefields.Hash(sim)
for range 600 {
	v.Butterflies.Step([]fixed.Vec2{sim.Cow.Pos})
}
if statefields.Hash(sim) != before {
	t.Fatal("the butterflies changed the simulation")
}
```

Read simulation state into the swarm as threats if you like, because reading is safe. Never write back. Fireflies are the same swarm with `Flowers` left empty, drawn as lights after dark.

## Cost

Measured on an Apple M-series laptop and under WebAssembly in Node:

| Call | Native | WebAssembly |
| --- | --- | --- |
| `Machine.Step` | 1.9 ns | 9.8 ns |
| `Swarm.Step`, 64 flyers and one threat | 2.7 µs | 9.5 µs |

Both allocate nothing. A swarm's cost is linear in the flyers times the threats, so a few dozen flyers are free and thousands are bounded by the limit of 4,096.

## What they do not do

`critter` has no pathfinding, no senses, and no hierarchy of states. Pair it with [navigation](navigation.md) for the route of a wandering animal and with [steering](navigation.md#keep-agents-apart) for a herd. `flutter` has no collision with the world, no depth sorting, and no drawing: the game draws shadows, wings, and light.
