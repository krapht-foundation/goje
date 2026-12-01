package arena

import "github.com/krapht-foundation/goje/engine/fixed"

// swingRange is how close, in tiles, an enemy must be for Autopilot to swing. The swing
// reaches one tile but starts slowly, so a longer range lets it land before the enemy arrives.
const swingRange = 1.5

// Autopilot returns the command of a simple player: walk toward the nearest enemy and
// swing when it is within reach. Smokes and tests use it to play a whole game without
// a person. It reads the rules only through the exported accessors and uses floating
// point, so it is not part of the simulation and its choices are not replayed.
func (a *Arena) Autopilot() Command {
	hero := center(a.hero.Body.Footprint)
	var best fixed.Vec2
	nearest := -1.0
	for i := range a.enemies {
		e := &a.enemies[i]
		if !e.Alive {
			continue
		}
		d := center(e.Body.Footprint).Sub(hero)
		x, y := d.X.Float64(), d.Y.Float64()
		if dist := x*x + y*y; nearest < 0 || dist < nearest {
			best, nearest = d, dist
		}
	}
	if nearest < 0 {
		return Command{}
	}
	// Once the hit window has passed, back away: the hero is faster than a grunt, so it
	// can strike again without being touched.
	if h := &a.hero; h.Swinging() && h.SwingElapsed() >= SwingTo {
		away := best.WithLength(fixed.One)
		return Command{Move: fixed.Vec2{X: away.X.Neg(), Y: away.Y.Neg()}}
	}
	return Command{Move: best.WithLength(fixed.One), Attack: nearest < swingRange*swingRange}
}
