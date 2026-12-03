package arena

import "github.com/krapht-foundation/goje/engine/fixed"

// swingRange is how close, in tiles, an enemy must be for Autopilot to swing. The swing
// reaches one tile but starts slowly, so a longer range lets it land before the enemy arrives.
const swingRange fixed.Num = 384 // 1.5 tiles.

// Autopilot is AutopilotFor the first hero.
func (a *Arena) Autopilot() Command { return a.AutopilotFor(0) }

// AutopilotFor returns the command of a simple player for hero i: walk toward the nearest enemy
// and swing when it is within reach. A hero that is down gets the zero command. Smokes and tests
// use it to play a whole game without a person. It reads the rules only through the exported
// accessors, so it is not part of the simulation and its choices are not replayed.
func (a *Arena) AutopilotFor(i int) Command {
	h := &a.heroes[i]
	if h.down() {
		return Command{}
	}
	hero := center(h.Body.Footprint)
	var best fixed.Vec2
	nearest := fixed.Num(-1)
	for i := range a.enemies {
		e := &a.enemies[i]
		if !e.Alive {
			continue
		}
		d := center(e.Body.Footprint).Sub(hero)
		if dist := d.LengthSq(); nearest < 0 || dist < nearest {
			best, nearest = d, dist
		}
	}
	if nearest < 0 {
		return Command{}
	}
	// Once the hit window has passed, back away: the hero is faster than a grunt, so it
	// can strike again without being touched.
	if h.Swinging() && h.SwingElapsed() >= a.swing.To {
		away := best.WithLength(fixed.One)
		return Command{Move: fixed.Vec2{X: away.X.Neg(), Y: away.Y.Neg()}}
	}
	return Command{Move: best.WithLength(fixed.One), Attack: nearest < swingRange.Mul(swingRange)}
}
