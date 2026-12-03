package arena

import (
	"fmt"
	"image"
	"os"
	"strings"
	"testing"

	"github.com/krapht-foundation/goje/engine/collide"
	"github.com/krapht-foundation/goje/engine/fixed"
	"github.com/krapht-foundation/goje/level"
)

const (
	room = "#########"
	one  = fixed.One
)

// build decodes a level of terrain rows with one hero at (hx, hy) and spawns at the given cells.
func build(tb testing.TB, rows []string, hx, hy int, spawns ...[2]int) *Arena {
	tb.Helper()
	var b strings.Builder
	b.WriteString(`{"version": 1, "rows": [`)
	for i, row := range rows {
		if i > 0 {
			b.WriteString(", ")
		}
		fmt.Fprintf(&b, "%q", row)
	}
	fmt.Fprintf(&b, `], "placements": [{"id": 1, "kind": "hero", "x": %d, "y": %d}`, hx, hy)
	for i, s := range spawns {
		fmt.Fprintf(&b, `, {"id": %d, "kind": "spawn", "x": %d, "y": %d}`, 10+i, s[0], s[1])
	}
	b.WriteString("]}")
	board, err := level.Decode(strings.NewReader(b.String()))
	if err != nil {
		tb.Fatal(err)
	}
	a, err := New(board)
	if err != nil {
		tb.Fatal(err)
	}
	a.waveWait = 1 << 30 // Tests place their own enemies unless they run the waves.
	return a
}

func num(f float64) fixed.Num {
	n, ok := fixed.FromFloat(f)
	if !ok {
		panic("out of range")
	}
	return n
}

func at(x, y float64) fixed.Vec2 { return fixed.Vec2{X: num(x), Y: num(y)} }

// setHero puts the hero's center at (x, y) tiles.
func setHero(tb testing.TB, a *Arena, x, y float64, facing fixed.Vec2) {
	tb.Helper()
	a.hero.Body.Footprint = bodyAt(at(x, y))
	a.hero.Facing = facing
	if err := a.bodies.Set(a.hero.Body); err != nil {
		tb.Fatal(err)
	}
}

// plant adds an enemy with the given health centered at (x, y) tiles.
func plant(tb testing.TB, a *Arena, kind Kind, hp int, x, y float64) *Enemy {
	tb.Helper()
	e := Enemy{ID: enemyBase + uint64(len(a.enemies)), Kind: kind, HP: hp, Alive: true}
	e.Body = collide.Shape{
		ID:        e.ID,
		Footprint: bodyAt(at(x, y)),
		Vertical:  collide.Interval{Bottom: 0, Top: BodyTop},
		Layer:     enemyLayer,
	}
	if err := a.bodies.Set(e.Body); err != nil {
		tb.Fatal(err)
	}
	a.enemies = append(a.enemies, e)
	return &a.enemies[len(a.enemies)-1]
}

func step(tb testing.TB, a *Arena, cmd Command, n int) {
	tb.Helper()
	for range n {
		if err := a.Step(cmd); err != nil {
			tb.Fatal(err)
		}
	}
}

func count(a *Arena, kind EventKind) (n int) {
	for _, e := range a.Events() {
		if e.Kind == kind {
			n++
		}
	}
	return n
}

var (
	corridor = []string{"#####", "#...#", "#####"}
	open     = []string{room, "#.......#", "#.......#", "#.......#", room}
)

func TestHeroStopsFlushAtWallsAndSlides(t *testing.T) {
	a := build(t, open, 3, 2, [2]int{7, 2})
	step(t, a, Command{Move: fixed.Vec2{X: -one, Y: -one}}, 120)
	if got := a.Hero().Body.Footprint.Min; got != (fixed.Vec2{X: one, Y: one}) {
		t.Fatalf("hero stopped at %v, want flush against the top-left corner", got)
	}
	step(t, a, Command{Move: fixed.Vec2{X: -one, Y: one}}, 10)
	got := a.Hero().Body.Footprint.Min
	if got.X != one || got.Y <= one {
		t.Fatalf("hero at %v, want it to slide down the left wall", got)
	}
}

func TestMoveIsNotFasterOnADiagonal(t *testing.T) {
	straight, diagonal := build(t, open, 3, 2, [2]int{7, 2}), build(t, open, 3, 2, [2]int{7, 2})
	step(t, straight, Command{Move: fixed.Vec2{X: one}}, 10)
	step(t, diagonal, Command{Move: fixed.Vec2{X: one, Y: one}}, 10)
	s, d := straight.Hero().Body.Footprint.Min, diagonal.Hero().Body.Footprint.Min
	start := bodyAt(at(3.5, 2.5)).Min
	along := d.X.Sub(start.X).Abs() + d.Y.Sub(start.Y).Abs()
	// The diagonal covers the same length, which is about 1.41 times as many axis units.
	if limit := s.X.Sub(start.X) * 3 / 2; along > limit {
		t.Fatalf("diagonal covered %d axis units, more than %d allowed", along, limit)
	}
}

func TestSwingHitsEachEnemyOncePerSwing(t *testing.T) {
	a := build(t, corridor, 1, 1, [2]int{3, 1})
	// The enemy stands against the wall, so the knockback cannot carry it out of the hitbox.
	setHero(t, a, 3.0, 1.5, fixed.Vec2{X: one})
	e := plant(t, a, Grunt, 3, 3.8125, 1.5)
	struck := 0
	for range SwingTicks {
		step(t, a, Command{Attack: a.Hero().swing == 0 && a.tick == 0}, 1)
		struck += count(a, Struck)
	}
	if struck != 1 || e.HP != 2 {
		t.Fatalf("one swing struck %d times and left HP %d, want 1 and 2", struck, e.HP)
	}
	step(t, a, Command{Attack: true}, 1)
	step(t, a, Command{}, SwingTicks)
	if e.HP != 1 {
		t.Fatalf("a second swing left HP %d, want 1", e.HP)
	}
}

func TestOneSwingDefeatsARunner(t *testing.T) {
	a := build(t, corridor, 1, 1, [2]int{3, 1})
	setHero(t, a, 3.0, 1.5, fixed.Vec2{X: one})
	e := plant(t, a, Runner, kinds[Runner].hp, 3.8125, 1.5)
	step(t, a, Command{Attack: true}, SwingTicks)
	if e.Alive {
		t.Fatalf("runner survived a swing with HP %d", e.HP)
	}
	if _, ok := a.bodies.Get(e.ID); ok {
		t.Fatal("a defeated enemy still blocks other bodies")
	}
}

func TestSwingMissesBehindTheHero(t *testing.T) {
	a := build(t, corridor, 1, 1, [2]int{3, 1})
	setHero(t, a, 3.0, 1.5, fixed.Vec2{X: one})
	e := plant(t, a, Grunt, 2, 1.3, 1.5)
	step(t, a, Command{Attack: true}, 1)
	for range SwingTicks {
		step(t, a, Command{}, 1)
		if count(a, Struck) > 0 {
			t.Fatal("a swing struck an enemy behind the hero")
		}
	}
	if e.HP != 2 {
		t.Fatalf("enemy HP %d, want 2", e.HP)
	}
}

func TestKnockbackStopsAtAWall(t *testing.T) {
	a := build(t, corridor, 1, 1, [2]int{3, 1})
	setHero(t, a, 3.0, 1.5, fixed.Vec2{X: one})
	e := plant(t, a, Grunt, 3, 3.5, 1.5)
	step(t, a, Command{Attack: true}, 1)
	for count(a, Struck) == 0 {
		step(t, a, Command{}, 1)
	}
	step(t, a, Command{}, knockStun-1)
	if got := e.Body.Footprint.Max.X; got != fixed.FromInt(4) {
		t.Fatalf("knocked enemy ends at %d, want flush against the wall at %d", got, fixed.FromInt(4))
	}
}

func TestDashStopsAtAWallAndCoolsDown(t *testing.T) {
	a := build(t, open, 3, 2, [2]int{7, 2})
	setHero(t, a, 2.0, 2.5, fixed.Vec2{X: -one})
	dashes := 0
	for range DashCooldown {
		step(t, a, Command{Dash: true}, 1)
		dashes += count(a, Dashed)
	}
	if got := a.Hero().Body.Footprint.Min.X; got != one {
		t.Fatalf("dash ended at %d, want flush against the wall at %d", got, one)
	}
	if dashes != 1 {
		t.Fatalf("held dash button started %d dashes during the cooldown, want 1", dashes)
	}
	step(t, a, Command{Dash: true}, 1)
	if count(a, Dashed) != 1 {
		t.Fatal("the dash was not ready when its cooldown ended")
	}
}

func TestDashIgnoresDamageUntilItEnds(t *testing.T) {
	a := build(t, open, 3, 2, [2]int{7, 2})
	setHero(t, a, 1.1875, 2.5, fixed.Vec2{X: -one}) // Flush against the left wall.
	plant(t, a, Grunt, 2, 1.5625, 2.5)              // Touching the hero.
	step(t, a, Command{Dash: true}, 1)
	for range dashTicks - 1 {
		step(t, a, Command{}, 1)
		if a.Hero().HP != HeroHP {
			t.Fatal("the hero took damage during a dash")
		}
	}
	step(t, a, Command{}, 1)
	if a.Hero().HP != HeroHP-1 || count(a, Hurt) != 1 {
		t.Fatalf("hero HP %d after the dash, want %d", a.Hero().HP, HeroHP-1)
	}
	step(t, a, Command{}, hurtTicks-1)
	if a.Hero().HP != HeroHP-1 {
		t.Fatal("the hero took damage while immune after a hit")
	}
}

func TestEnemyRoutesAroundAWall(t *testing.T) {
	rows := []string{room, "#...#...#", "#...#...#", "#.......#", room}
	a := build(t, rows, 1, 1, [2]int{7, 1})
	e := plant(t, a, Grunt, 2, 7.5, 1.5)
	near := func() bool {
		d := center(e.Body.Footprint).Sub(center(a.Hero().Body.Footprint))
		return d.X.Abs() < one*3/4 && d.Y.Abs() < one*3/4
	}
	for i := 0; !near(); i++ {
		if i == 900 {
			t.Fatalf("enemy never reached the hero; it is at %v", e.Body.Footprint.Min)
		}
		step(t, a, Command{}, 1)
	}
}

func TestWavesSpawnAndGameEnds(t *testing.T) {
	a := build(t, open, 3, 2, [2]int{7, 1}, [2]int{7, 3})
	a.waveWait = waveDelay
	for i := 0; a.Phase() == Fighting; i++ {
		if i == 20000 {
			t.Fatalf("game still going at wave %d with %d enemies", a.Wave(), len(a.Enemies()))
		}
		a.hero.hurt = hurtTicks // The hero is not what this test is about.
		step(t, a, Command{}, 1)
		if len(a.pending) == 0 {
			for j := range a.Enemies() {
				if e := &a.enemies[j]; e.Alive {
					e.Alive = false
					a.bodies.Remove(e.ID)
				}
			}
		}
	}
	want := 0
	for _, w := range waves {
		want += len(w)
	}
	if a.Phase() != Won || a.Wave() != Waves() || len(a.Enemies()) != want {
		t.Fatalf("phase %d wave %d spawned %d, want won after %d waves and %d enemies",
			a.Phase(), a.Wave(), len(a.Enemies()), Waves(), want)
	}
}

func TestHeroFallsAndTheGameStops(t *testing.T) {
	a := build(t, open, 3, 2, [2]int{7, 2})
	a.hero.HP = 1
	plant(t, a, Grunt, 2, 3.5, 2.5+0.375) // Touching the hero from below.
	step(t, a, Command{}, 1)
	if a.Phase() != Lost || count(a, GameLost) != 1 {
		t.Fatalf("phase %d, want lost", a.Phase())
	}
	ticks, trace := a.Ticks(), a.Trace()
	step(t, a, Command{Move: fixed.Vec2{X: one}, Attack: true}, 5)
	if a.Ticks() != ticks || a.Trace() != trace {
		t.Fatal("the game changed after it was lost")
	}
}

// script is a deterministic command history that moves, swings, and dashes.
func script(tick int) Command {
	angle := tick / 20 % 8
	dirs := [8]fixed.Vec2{
		{X: one},
		{X: one, Y: one},
		{Y: one},
		{X: -one, Y: one},
		{X: -one},
		{X: -one, Y: -one},
		{Y: -one},
		{X: one, Y: -one},
	}
	return Command{Move: dirs[angle], Attack: tick%25 == 0, Dash: tick%70 == 0}
}

func TestCrowdNeverOverlapsOrEntersWalls(t *testing.T) {
	rows := []string{room, "#.......#", "#..##...#", "#.......#", "#...##..#", "#.......#", room}
	a := build(t, rows, 1, 1, [2]int{7, 1}, [2]int{7, 5}, [2]int{1, 5})
	a.waveWait = 10
	peak := 0
	for i := range 3000 {
		a.hero.hurt = hurtTicks // The hero must live long enough for a crowd to form.
		step(t, a, script(i), 1)
		var shapes []collide.Shape
		shapes = append(shapes, a.hero.Body)
		for j := range a.enemies {
			if a.enemies[j].Alive {
				shapes = append(shapes, a.enemies[j].Body)
			}
		}
		for x, p := range shapes {
			fp := p.Footprint
			if fp.Min.X < one || fp.Min.Y < one || fp.Max.X > one*8 || fp.Max.Y > one*6 {
				t.Fatalf("tick %d: body %d left the room at %v", i, p.ID, fp)
			}
			if w := a.world.Overlaps(nil, fp, p.Vertical); len(w) > 0 {
				t.Fatalf("tick %d: body %d overlaps solid %d", i, p.ID, w[0].ID)
			}
			for _, q := range shapes[x+1:] {
				if fp.Overlaps(q.Footprint) {
					t.Fatalf("tick %d: bodies %d and %d overlap", i, p.ID, q.ID)
				}
			}
		}
		peak = max(peak, len(shapes)-1)
		if a.Phase() != Fighting {
			break
		}
	}
	if peak < 4 {
		t.Fatalf("at most %d enemies were alive together, too few to test a crowd", peak)
	}
}

// run plays the script for 600 ticks, with the move command of tick change cleared, and
// returns the trace.
func run(tb testing.TB, change int) uint64 {
	tb.Helper()
	a := build(tb, open, 3, 2, [2]int{7, 1}, [2]int{7, 3})
	a.waveWait = 10
	for i := range 600 {
		cmd := script(i)
		if i == change {
			cmd.Move = fixed.Vec2{}
		}
		step(tb, a, cmd, 1)
	}
	return a.Trace()
}

func TestSameCommandsGiveTheSameTrace(t *testing.T) {
	if a, b := run(t, -1), run(t, -1); a != b {
		t.Fatalf("traces differ for the same history: %x and %x", a, b)
	}
	if a, b := run(t, -1), run(t, 301); a == b {
		t.Fatal("one changed command did not change the trace")
	}
}

func TestNewRejectsBadLevels(t *testing.T) {
	for name, build := range map[string]string{
		"no hero":  `{"version":1,"rows":["..."],"placements":[{"id":2,"kind":"spawn","x":1,"y":0}]}`,
		"no spawn": `{"version":1,"rows":["..."],"placements":[{"id":1,"kind":"hero","x":1,"y":0}]}`,
		"unknown":  `{"version":1,"rows":["..."],"placements":[{"id":1,"kind":"hero","x":1,"y":0},{"id":2,"kind":"spawn","x":0,"y":0},{"id":3,"kind":"gem","x":2,"y":0}]}`,
	} {
		board, err := level.Decode(strings.NewReader(build))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if _, err := New(board); err == nil {
			t.Errorf("%s: New accepted the level", name)
		}
	}
}

// goldenTrace is the trace of the script above. The same value on every target is the
// replay guarantee: a change to a rule or to the arithmetic must change it on purpose.
const goldenTrace uint64 = 0x72a1179aa33ae147

func TestTraceMatchesTheRecordedValueOnEveryTarget(t *testing.T) {
	if got := run(t, -1); got != goldenTrace {
		t.Fatalf("trace %#x, want %#x", got, goldenTrace)
	}
}

// TestAutopilotClearsEveryWave keeps the smokes honest: they play a whole game with the
// autopilot, so it must be able to win one.
func TestAutopilotClearsEveryWave(t *testing.T) {
	t.Parallel()
	f, err := os.Open("../assets/arena.json")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	board, err := level.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	a, err := New(board)
	if err != nil {
		t.Fatal(err)
	}
	for range 20_000 {
		if err := a.Step(a.Autopilot()); err != nil {
			t.Fatal(err)
		}
		if a.Phase() != Fighting {
			break
		}
	}
	if a.Phase() != Won {
		t.Fatalf("phase %d after %d ticks, want Won; hero HP %d", a.Phase(), a.Ticks(), a.Hero().HP)
	}
}

func TestSwingComesFromTheClipsWindowAndHitbox(t *testing.T) {
	// The shipped hero clip draws a 24 pixel square 20 pixels ahead of the pivot, for ticks 4 to 10.
	got, err := SwingFromClip(4, 10, image.Rect(8, -12, 32, 12))
	if err != nil || got != DefaultSwing {
		t.Fatalf("the shipped clip gives %+v, %v, want %+v", got, err, DefaultSwing)
	}
	for name, c := range map[string]struct {
		from, to int
		box      image.Rectangle
	}{
		"empty window":         {4, 4, image.Rect(8, -12, 32, 12)},
		"window before start":  {-1, 4, image.Rect(8, -12, 32, 12)},
		"window past the end":  {4, SwingTicks + 1, image.Rect(8, -12, 32, 12)},
		"no box":               {4, 10, image.Rectangle{}},
		"box behind the hero":  {4, 10, image.Rect(-32, -12, -8, 12)},
		"box centered on hero": {4, 10, image.Rect(-12, -12, 12, 12)},
	} {
		if _, err := SwingFromClip(c.from, c.to, c.box); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}

	// The window decides when a swing hits, so a later one hits later.
	firstStrike := func(s Swing) int {
		a := build(t, corridor, 1, 1, [2]int{3, 1})
		a.swing = s
		setHero(t, a, 3.0, 1.5, fixed.Vec2{X: one})
		plant(t, a, Grunt, 3, 3.8125, 1.5)
		step(t, a, Command{Attack: true}, 1)
		for range SwingTicks {
			if count(a, Struck) > 0 {
				return a.Hero().SwingElapsed()
			}
			step(t, a, Command{}, 1)
		}
		return -1
	}
	late := DefaultSwing
	late.From, late.To = 12, 16
	if d, l := firstStrike(DefaultSwing), firstStrike(late); d >= late.From || l < late.From {
		t.Errorf(
			"the default swing first hit at tick %d and the late one at %d, want %d and at least %d",
			d,
			l,
			DefaultSwing.From,
			late.From,
		)
	}
	// The box decides how far it reaches: a short one cannot hit the enemy until it has walked up.
	short := DefaultSwing
	short.Reach, short.Half = 40, 40
	if s, d := firstStrike(short), firstStrike(DefaultSwing); s != -1 && s <= d {
		t.Errorf("a short swing first hit at tick %d, no later than the default's %d", s, d)
	}
}
