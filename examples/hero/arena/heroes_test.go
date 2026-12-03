package arena

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/krapht-foundation/goje/engine"
	"github.com/krapht-foundation/goje/engine/fixed"
	"github.com/krapht-foundation/goje/level"
)

var _ engine.Snapshotter = (*Arena)(nil)

// boardOf decodes a level of terrain rows with a hero at (1, 1) and spawns at the given cells.
func boardOf(tb testing.TB, rows []string, hero [2]int, spawns ...[2]int) level.Board {
	tb.Helper()
	var b strings.Builder
	b.WriteString(`{"version": 1, "rows": [`)
	for i, row := range rows {
		if i > 0 {
			b.WriteString(", ")
		}
		fmt.Fprintf(&b, "%q", row)
	}
	fmt.Fprintf(&b, `], "placements": [{"id": 1, "kind": "hero", "x": %d, "y": %d}`, hero[0], hero[1])
	for i, s := range spawns {
		fmt.Fprintf(&b, `, {"id": %d, "kind": "spawn", "x": %d, "y": %d}`, 10+i, s[0], s[1])
	}
	b.WriteString("]}")
	board, err := level.Decode(strings.NewReader(b.String()))
	if err != nil {
		tb.Fatal(err)
	}
	return board
}

var (
	arenaRows   = []string{room, "#.......#", "#..#.#..#", "#.......#", "#.......#", room}
	arenaHero   = [2]int{3, 3}
	arenaSpawns = [][2]int{{7, 1}, {7, 4}}
)

// newHeroes builds the arena of the tests below with n heroes and real wave timing.
func newHeroes(tb testing.TB, n int) *Arena {
	tb.Helper()
	a, err := NewWithHeroes(boardOf(tb, arenaRows, arenaHero, arenaSpawns...), DefaultSwing, n)
	if err != nil {
		tb.Fatal(err)
	}
	return a
}

// openHeroes is an open room with n heroes and no wave, so a test can plant its own enemies.
func openHeroes(tb testing.TB, n int) *Arena {
	tb.Helper()
	a, err := NewWithHeroes(
		boardOf(tb, open, [2]int{3, 2}, [2]int{7, 1}, [2]int{7, 3}),
		DefaultSwing,
		n,
	)
	if err != nil {
		tb.Fatal(err)
	}
	a.waveWait = 1 << 30
	return a
}

// putHero moves hero i's center to (x, y) tiles.
func putHero(tb testing.TB, a *Arena, i int, x, y float64, facing fixed.Vec2) {
	tb.Helper()
	h := &a.heroes[i]
	h.Body.Footprint, h.Facing = bodyAt(at(x, y)), facing
	if err := a.bodies.Set(h.Body); err != nil {
		tb.Fatal(err)
	}
}

func stepAll(tb testing.TB, a *Arena, cmds ...Command) {
	tb.Helper()
	if err := a.StepAll(cmds); err != nil {
		tb.Fatal(err)
	}
}

func countHero(a *Arena, kind EventKind, hero int) (n int) {
	for _, e := range a.Events() {
		if e.Kind == kind && e.Hero == hero {
			n++
		}
	}
	return n
}

func TestHeroesStartOnTheNearestFreeCells(t *testing.T) {
	a := openHeroes(t, 4)
	// Around (3, 2): above, then left and right in row order, then below.
	want := [][2]int{{3, 2}, {3, 1}, {2, 2}, {4, 2}}
	seen := map[uint64]bool{}
	for i, h := range a.Heroes() {
		c := center(h.Body.Footprint)
		if c.X.Floor() != want[i][0] || c.Y.Floor() != want[i][1] {
			t.Errorf("hero %d at cell (%d, %d), want %v", i, c.X.Floor(), c.Y.Floor(), want[i])
		}
		if seen[h.Body.ID] || h.Body.ID >= enemyBase {
			t.Errorf("hero %d has ID %d", i, h.Body.ID)
		}
		seen[h.Body.ID] = true
	}
	if a.Hero() != &a.Heroes()[0] || a.Hero().Body.ID != 1 {
		t.Error("Hero is not the first hero, with the placement's ID")
	}
}

func TestNewWithHeroesRejectsBadCounts(t *testing.T) {
	board := boardOf(t, corridor, [2]int{1, 1}, [2]int{2, 1})
	for _, n := range []int{0, -1, MaxHeroes + 1} {
		if _, err := NewWithHeroes(board, DefaultSwing, n); err == nil {
			t.Errorf("%d heroes accepted", n)
		}
	}
	if _, err := NewWithHeroes(board, DefaultSwing, 4); err == nil {
		t.Error("four heroes accepted on a three-cell level")
	}
	two := openHeroes(t, 2)
	if err := two.Step(Command{}); err == nil {
		t.Error("Step on a two-hero arena accepted one command")
	}
	if err := openHeroes(t, 1).StepAll(make([]Command, 2)); err == nil {
		t.Error("StepAll accepted two commands for one hero")
	}
}

func TestEnemiesChaseTheNearestHeroThatIsUp(t *testing.T) {
	a := openHeroes(t, 2)
	putHero(t, a, 0, 1.5, 2.5, fixed.Vec2{Y: one})
	putHero(t, a, 1, 7.5, 2.5, fixed.Vec2{Y: one})
	c := at(4.5, 2.5)
	if got := a.nearestHero(c); got != center(a.heroes[0].Body.Footprint) {
		t.Fatalf("a tie went to %v, want hero 0", got)
	}
	c = at(5, 2.5)
	if got := a.nearestHero(c); got != center(a.heroes[1].Body.Footprint) {
		t.Fatalf("nearest hero %v, want hero 1", got)
	}
	a.heroes[1].HP = 0
	if got := a.nearestHero(c); got != center(a.heroes[0].Body.Footprint) {
		t.Fatalf("a hero that is down was chased: %v", got)
	}
	a.heroes[1].HP = HeroHP
	e := plant(t, a, Grunt, 2, 5, 2.5)
	x := center(e.Body.Footprint).X
	step2 := []Command{{}, {}}
	stepAll(t, a, step2...)
	stepAll(t, a, step2...)
	if center(e.Body.Footprint).X <= x {
		t.Fatal("the enemy did not walk toward the nearer hero")
	}
}

func TestAHeroThatIsDownIsInertAndDoesNotBlock(t *testing.T) {
	a := openHeroes(t, 2)
	putHero(t, a, 0, 1.5, 2.5, fixed.Vec2{Y: one})
	putHero(t, a, 1, 6.5, 2.5, fixed.Vec2{Y: one})
	a.heroes[1].HP = 1
	e := plant(t, a, Grunt, 2, 6.5, 2.5+0.375) // Touching hero 1 from below.
	stepAll(t, a, Command{}, Command{Attack: true})
	if countHero(a, Swung, 1) != 1 || countHero(a, Hurt, 1) != 1 || !a.heroes[1].down() {
		t.Fatalf("events %v, hero 1 HP %d", a.Events(), a.heroes[1].HP)
	}
	if a.Phase() != Fighting {
		t.Fatal("the game ended with a hero still up")
	}
	id := a.heroes[1].Body.ID
	if _, ok := a.bodies.Get(id); ok {
		t.Fatal("a hero that is down still blocks")
	}
	if len(a.bodies.Overlaps(nil, a.heroes[1].Body.Footprint, a.heroes[1].Body.Vertical)) != 0 {
		t.Fatal("a body overlaps the footprint of a hero that is down")
	}
	// A down hero ignores every command and is never hurt again. The enemy keeps its old
	// waypoint until its next repath, so it turns to the hero that is up within 32 ticks.
	at1, x := a.heroes[1].Body.Footprint, center(e.Body.Footprint).X
	a.heroes[1].hurt = 0
	for range 40 {
		stepAll(t, a, Command{}, Command{Move: fixed.Vec2{X: one}, Attack: true, Dash: true})
		if countHero(a, Swung, 1)+countHero(a, Dashed, 1)+countHero(a, Hurt, 1) != 0 {
			t.Fatalf("a hero that is down acted: %v", a.Events())
		}
	}
	if a.heroes[1].Body.Footprint != at1 || a.heroes[1].HP != 0 || a.heroes[1].swing != 0 {
		t.Fatal("a hero that is down moved or changed")
	}
	if center(e.Body.Footprint).X >= x {
		t.Fatal("the enemy did not turn to the hero that is up")
	}
	// The game is lost only when the last hero falls.
	a.heroes[0].HP, a.heroes[0].hurt = 1, 0
	plant(t, a, Grunt, 2, 1.5, 2.5+0.375)
	stepAll(t, a, Command{}, Command{})
	if a.Phase() != Lost || count(a, GameLost) != 1 {
		t.Fatalf("phase %d after the last hero fell", a.Phase())
	}
}

func TestLoadKeepsAHeroDownWithoutABody(t *testing.T) {
	a := newHeroes(t, 2)
	a.heroes[1].HP = 0
	a.bodies.Remove(a.heroes[1].Body.ID)
	for range 5 {
		stepAll(t, a, Command{}, Command{Attack: true})
	}
	b := newHeroes(t, 2)
	if err := b.Load(a.Save(nil)); err != nil {
		t.Fatal(err)
	}
	if _, ok := b.bodies.Get(
		b.heroes[1].Body.ID,
	); ok || !b.heroes[1].down() ||
		!bytes.Equal(a.Save(nil), b.Save(nil)) {
		t.Fatal("Load did not rebuild the bodies of a game with a hero down")
	}
}

func TestEachHeroSwingHitsAndTheHitsAreKeptApart(t *testing.T) {
	a := openHeroes(t, 2)
	putHero(t, a, 0, 3.5, 1.6, fixed.Vec2{X: one})
	putHero(t, a, 1, 3.5, 2.0, fixed.Vec2{X: one})
	e := plant(t, a, Grunt, 3, 4.3, 1.8)
	swing := Command{Attack: true}
	var struck [2]int
	for range 12 {
		stepAll(t, a, swing, swing)
		for i := range struck {
			struck[i] += countHero(a, Struck, i)
		}
	}
	// Both swings are the first of their hero, so a count shared by the heroes would let only one
	// hit.
	if struck != [2]int{1, 1} || e.HP != 1 {
		t.Fatalf("hits %v and enemy HP %d, want one hit each and HP 1", struck, e.HP)
	}
}

func TestOneHeroStepIsStepAll(t *testing.T) {
	a, b := newHeroes(t, 1), newHeroes(t, 1)
	for i := range 300 {
		cmd := script(i)
		if err := a.Step(cmd); err != nil {
			t.Fatal(err)
		}
		stepAll(t, b, cmd)
		if a.Trace() != b.Trace() || !slices.Equal(a.Events(), b.Events()) {
			t.Fatalf("Step and StepAll differ at tick %d", i)
		}
	}
}

// drive makes the commands of one tick for every hero of a, from a seeded stream. An odd seed
// plays the autopilot with dashes, an even one plays at random.
func drive(a *Arena, rng *rand.Rand, seed uint64, cmds []Command) {
	for i := range cmds {
		if seed%2 == 1 {
			cmds[i] = a.AutopilotFor(i)
			cmds[i].Dash = rng.IntN(40) == 0
			continue
		}
		cmds[i] = Command{
			Move:   fixed.Vec2{X: fixed.Num(rng.IntN(513) - 256), Y: fixed.Num(rng.IntN(513) - 256)},
			Attack: rng.IntN(6) == 0, Dash: rng.IntN(25) == 0,
		}
	}
}

type follower struct {
	a    *Arena
	left int
}

func TestLoadThenSteppingEqualsSteppingOn(t *testing.T) {
	const ticks, every, follow = 900, 23, 100
	var swinging, dashing, midWave int // Over all games, so that every kind of state was saved.
	for _, heroes := range []int{1, 2, 3} {
		for seed := range uint64(4) {
			t.Run(fmt.Sprintf("heroes %d seed %d", heroes, seed), func(t *testing.T) {
				a := newHeroes(t, heroes)
				rng := rand.New(rand.NewPCG(seed, 7))
				cmds := make([]Command, heroes)
				var followers []follower
				for tick := range ticks {
					if tick%every == 0 {
						snap := a.Save(nil)
						b := newHeroes(t, heroes)
						if err := b.Load(snap); err != nil {
							t.Fatalf("tick %d: %v", tick, err)
						}
						if got := b.Save(nil); !bytes.Equal(got, snap) || b.Hash() != a.Hash() {
							t.Fatalf("tick %d: Load did not give back the saved state", tick)
						}
						followers = append(followers, follower{b, follow})
						for _, h := range a.Heroes() {
							if h.Swinging() {
								swinging++
							}
							if h.Dashing() {
								dashing++
							}
						}
						if len(a.pending) > 0 {
							midWave++
						}
					}
					drive(a, rng, seed, cmds)
					stepAll(t, a, cmds...)
					for i := range followers {
						f := &followers[i]
						stepAll(t, f.a, cmds...)
						if f.a.Trace() != a.Trace() || !slices.Equal(f.a.Events(), a.Events()) {
							t.Fatalf("tick %d: a loaded arena diverged", tick)
						}
						f.left--
						if f.left == 0 && !bytes.Equal(f.a.Save(nil), a.Save(nil)) {
							t.Fatalf("tick %d: a loaded arena ended in another state", tick)
						}
					}
					followers = slices.DeleteFunc(followers, func(f follower) bool { return f.left == 0 })
				}
			})
		}
	}
	if swinging == 0 || dashing == 0 || midWave == 0 {
		t.Fatalf(
			"snapshots missed a swing (%d), a dash (%d), or a wave (%d)",
			swinging,
			dashing,
			midWave,
		)
	}
}

func TestSnapshotFitsInTheLimitAtMaxEnemies(t *testing.T) {
	longest := 0
	for _, w := range waves {
		longest = max(longest, len(w))
	}
	if n := snapshotSize(MaxHeroes, longest, MaxEnemies); n > 64<<10 {
		t.Fatalf("a snapshot of %d heroes and %d enemies is %d bytes", MaxHeroes, MaxEnemies, n)
	}
	a := newHeroes(t, 2)
	rng := rand.New(rand.NewPCG(1, 1))
	cmds := make([]Command, 2)
	for range 3000 {
		drive(a, rng, 1, cmds)
		stepAll(t, a, cmds...)
	}
	data, err := a.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	if want := snapshotSize(
		2,
		len(a.pending),
		len(a.enemies),
	); len(data) != want ||
		len(data) > 64<<10 {
		t.Fatalf("snapshot is %d bytes, want %d and at most 64 KiB", len(data), want)
	}
	b := newHeroes(t, 2)
	if err := b.Restore(data); err != nil || b.Hash() != a.Hash() {
		t.Fatalf("Restore: %v", err)
	}
}

func put32(b []byte, off int, v int32) {
	binary.LittleEndian.PutUint32(b[off:], uint32(v))
}

func TestLoadRejectsWhatIsNotAStateOfThisArena(t *testing.T) {
	a := newHeroes(t, 2)
	rng := rand.New(rand.NewPCG(5, 5))
	cmds := make([]Command, 2)
	for range 4000 {
		drive(a, rng, 1, cmds)
		stepAll(t, a, cmds...)
		if len(a.pending) > 0 && a.aliveCount() >= 2 && slices.ContainsFunc(a.enemies, hasPath) {
			break
		}
	}
	if len(a.pending) == 0 || len(a.enemies) < 2 {
		t.Fatal("no game with enemies and a wave under way to snapshot")
	}
	snap := a.Save(nil)
	p, count := len(a.pending), len(a.enemies)
	hero := func(i, field int) int { return snapshotHead + p + i*heroBytes + 4*field }
	enemy := func(k, off int) int { return snapshotHead + p + 2*heroBytes + k*(enemyBytes+8) + off }
	k := slices.IndexFunc(a.enemies, hasPath)
	if k < 0 {
		t.Fatal("no live enemy with a path")
	}
	tick := int32(a.tick)
	cases := map[string]func(b []byte) []byte{
		"empty":            func([]byte) []byte { return nil },
		"short header":     func(b []byte) []byte { return b[:snapshotHead-1] },
		"truncated":        func(b []byte) []byte { return b[:len(b)-1] },
		"trailing byte":    func(b []byte) []byte { return append(b, 0) },
		"tag":              func(b []byte) []byte { b[0] = 'X'; return b },
		"version":          func(b []byte) []byte { b[4] = snapshotVersion + 1; return b },
		"one hero":         func(b []byte) []byte { b[5] = 1; return b },
		"five heroes":      func(b []byte) []byte { b[5] = 5; return b },
		"width":            func(b []byte) []byte { put32(b, 6, 99); return b },
		"height":           func(b []byte) []byte { put32(b, 10, 99); return b },
		"unknown phase":    func(b []byte) []byte { b[30] = 3; return b },
		"won too early":    func(b []byte) []byte { b[30] = byte(Won); return b },
		"lost with heroes": func(b []byte) []byte { b[30] = byte(Lost); return b },
		"wave too high":    func(b []byte) []byte { b[31] = byte(len(waves) + 1); return b },
		"wave mismatch":    func(b []byte) []byte { b[31]--; return b },
		"wave wait zero":   func(b []byte) []byte { put32(b, 32, 0); return b },
		"wave wait high":   func(b []byte) []byte { put32(b, 32, waveDelay+1); return b },
		"spawn wait high":  func(b []byte) []byte { put32(b, 36, spawnGap+1); return b },
		"spawn wait low":   func(b []byte) []byte { put32(b, 36, -tick-1); return b },
		"pending count":    func(b []byte) []byte { b[40]++; return b },
		"enemy count high": func(b []byte) []byte { b[41] = 255; return b },
		"enemy count":      func(b []byte) []byte { b[41]--; return b },
		"pending kind":     func(b []byte) []byte { b[snapshotHead] = 9; return b },
		"hero outside":     func(b []byte) []byte { put32(b, hero(0, 0), -1); return b },
		"hero far":         func(b []byte) []byte { put32(b, hero(1, 1), 1<<30); return b },
		"hero HP high":     func(b []byte) []byte { put32(b, hero(0, 2), HeroHP+1); return b },
		"hero HP negative": func(b []byte) []byte { put32(b, hero(1, 2), -1); return b },
		"facing zero": func(b []byte) []byte {
			put32(b, hero(0, 3), 0)
			put32(b, hero(0, 4), 0)
			return b
		},
		"facing long":      func(b []byte) []byte { put32(b, hero(0, 3), int32(one)+1); return b },
		"swing high":       func(b []byte) []byte { put32(b, hero(0, 5), SwingTicks+1); return b },
		"swing count":      func(b []byte) []byte { put32(b, hero(1, 6), tick+1); return b },
		"swing no count":   func(b []byte) []byte { put32(b, hero(1, 5), 1); put32(b, hero(1, 6), 0); return b },
		"dash high":        func(b []byte) []byte { put32(b, hero(0, 7), dashTicks+1); return b },
		"cooling high":     func(b []byte) []byte { put32(b, hero(0, 8), DashCooldown+1); return b },
		"dash direction":   func(b []byte) []byte { put32(b, hero(0, 9), int32(one)*2); return b },
		"hurt high":        func(b []byte) []byte { put32(b, hero(0, 11), hurtTicks+1); return b },
		"all heroes down":  func(b []byte) []byte { put32(b, hero(0, 2), 0); put32(b, hero(1, 2), 0); return b },
		"enemy kind":       func(b []byte) []byte { b[enemy(k, 0)] ^= 3; return b },
		"enemy alive flag": func(b []byte) []byte { b[enemy(k, 1)] = 2; return b },
		"live no health":   func(b []byte) []byte { put32(b, enemy(k, 2), 0); return b },
		"enemy HP high":    func(b []byte) []byte { put32(b, enemy(k, 2), 99); return b },
		"dead with health": func(b []byte) []byte { b[enemy(k, 1)] = 0; return b },
		"enemy outside":    func(b []byte) []byte { put32(b, enemy(k, 6), -5); return b },
		"enemy stun":       func(b []byte) []byte { put32(b, enemy(k, 14), knockStun+1); return b },
		"enemy push":       func(b []byte) []byte { put32(b, enemy(k, 18), int32(knockSpeed)+1); return b },
		"hit count":        func(b []byte) []byte { put32(b, enemy(k, 26), 1<<30); return b },
		"way outside":      func(b []byte) []byte { put32(b, enemy(k, 34), -1); return b },
		"path flag":        func(b []byte) []byte { b[enemy(k, 42)] = 2; return b },
		"no path, a way":   func(b []byte) []byte { b[enemy(k, 42)] = 0; return b },
		"repath far": func(b []byte) []byte {
			binary.LittleEndian.PutUint64(b[enemy(k, 43):], a.tick+3*repathPeriod)
			return b
		},
	}
	if count == 0 || enemy(count-1, enemyBytes+8) != len(snap) {
		t.Fatalf("the layout offsets are off: %d bytes", len(snap))
	}
	before := a.Save(nil)
	for name, mutate := range cases {
		err := a.Load(mutate(slices.Clone(snap)))
		if !errors.Is(err, ErrSnapshot) {
			t.Errorf("%s: err %v, want ErrSnapshot", name, err)
		}
		if !bytes.Equal(a.Save(nil), before) {
			t.Errorf("%s: a failed Load changed the arena", name)
		}
	}
	// The arena still works after the rejections, and a one-hero arena rejects the snapshot.
	if err := newHeroes(t, 1).Load(snap); !errors.Is(err, ErrSnapshot) {
		t.Errorf("hero count mismatch: %v", err)
	}
	other, err := NewWithHeroes(boardOf(t, open, [2]int{3, 2}, [2]int{7, 1}), DefaultSwing, 2)
	if err != nil {
		t.Fatal(err)
	}
	if err := other.Load(snap); !errors.Is(err, ErrSnapshot) {
		t.Errorf("board mismatch: %v", err)
	}
	if err := a.Load(snap); err != nil || !bytes.Equal(a.Save(nil), snap) {
		t.Fatalf("a valid snapshot was refused after the rejections: %v", err)
	}
}

func hasPath(e Enemy) bool { return e.Alive && e.hasWay }

func (a *Arena) aliveCount() (n int) {
	for i := range a.enemies {
		if a.enemies[i].Alive {
			n++
		}
	}
	return n
}

func TestCommandEncoding(t *testing.T) {
	for _, c := range []Command{
		{},
		{Move: fixed.Vec2{X: one, Y: -one}, Attack: true},
		{Move: fixed.Vec2{X: -1, Y: 1}, Dash: true},
		{Move: fixed.Vec2{X: fixed.Num(-1 << 31), Y: fixed.Num(1<<31 - 1)}, Attack: true, Dash: true},
	} {
		b := EncodeCommand([]byte{0xAA}, c)
		if len(b) != 1+CommandSize || b[0] != 0xAA {
			t.Fatalf("encoded %v into %d bytes", c, len(b))
		}
		got, err := DecodeCommand(b[1:])
		if err != nil || got != c {
			t.Errorf("round trip of %v gave %v, %v", c, got, err)
		}
	}
	// X and Y are little-endian signed 32-bit values, then the flags.
	want := []byte{0xFE, 0xFF, 0xFF, 0xFF, 0x01, 0x00, 0x00, 0x00, 3}
	if got := EncodeCommand(
		nil,
		Command{Move: fixed.Vec2{X: -2, Y: 1}, Attack: true, Dash: true},
	); !bytes.Equal(
		got,
		want,
	) {
		t.Errorf("encoded %v, want %v", got, want)
	}
	for _, bad := range [][]byte{nil, make([]byte, 8), make([]byte, 10), {0, 0, 0, 0, 0, 0, 0, 0, 4}, {0, 0, 0, 0, 0, 0, 0, 0, 0x80}} {
		if _, err := DecodeCommand(bad); err == nil {
			t.Errorf("%v accepted", bad)
		}
	}
}

func TestPredictCommandKeepsTheMoveAndClearsTheFlags(t *testing.T) {
	last := EncodeCommand(nil, Command{Move: fixed.Vec2{X: 77, Y: -3}, Attack: true, Dash: true})
	got := PredictCommand([]byte{9}, last)
	cmd, err := DecodeCommand(got[1:])
	if err != nil || got[0] != 9 || cmd != (Command{Move: fixed.Vec2{X: 77, Y: -3}}) {
		t.Errorf("prediction %v, %v", got, err)
	}
	if got := PredictCommand(nil, nil); !bytes.Equal(got, make([]byte, CommandSize)) {
		t.Errorf("prediction from nothing is %v", got)
	}
}
