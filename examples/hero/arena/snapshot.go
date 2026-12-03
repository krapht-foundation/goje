package arena

import (
	"encoding/binary"
	"errors"
	"fmt"

	"github.com/krapht-foundation/goje/engine/collide"
	"github.com/krapht-foundation/goje/engine/fixed"
)

// ErrSnapshot is wrapped by every error Load returns, and so by Restore's.
var ErrSnapshot = errors.New("arena: invalid snapshot")

// The snapshot is little-endian: the tag, the version, the hero count and the board size, then
// the scalars, the pending kinds, each hero, and each enemy. Its size is snapshotSize.
const (
	snapshotTag     = "GJAR"
	snapshotVersion = 1
	snapshotHead    = 4 + 1 + 1 + 4 + 4 + 8 + 8 + 1 + 1 + 4 + 4 + 1 + 1
	heroBytes       = 12 * 4
	enemyBytes      = 1 + 1 + 4 + 8 + 4 + 8 + 8 + 1 + 8 // Without the hit counters, 4 per hero.
)

// snapshotSize returns the size of a snapshot of the given heroes, pending kinds, and enemies.
func snapshotSize(heroes, pending, enemies int) int {
	return snapshotHead + pending + heroes*heroBytes + enemies*(enemyBytes+4*heroes)
}

// spawnOrder lists every enemy of a game in spawn order, and spawned[w] is how many of them
// the first w waves hold.
var spawnOrder, spawned = func() ([]Kind, []int) {
	var order []Kind
	counts := make([]int, 1, len(waves)+1)
	for _, w := range waves {
		order = append(order, w...)
		counts = append(counts, len(order))
	}
	return order, counts
}()

// Save appends the whole state to dst and returns it. Events are not state.
func (a *Arena) Save(dst []byte) []byte {
	dst = append(dst, snapshotTag...)
	dst = append(dst, snapshotVersion, byte(len(a.heroes))) // #nosec G115 -- at most MaxHeroes.
	dst = putInt(dst, a.width)
	dst = putInt(dst, a.height)
	dst = binary.LittleEndian.AppendUint64(dst, a.tick)
	dst = binary.LittleEndian.AppendUint64(dst, a.trace)
	dst = append(dst, byte(a.phase), byte(a.wave)) // #nosec G115 -- at most len(waves).
	dst = putInt(dst, a.waveWait)
	dst = putInt(dst, a.spawnWait)
	dst = append(dst, byte(len(a.pending)), byte(len(a.enemies))) // #nosec G115 -- at most 32.
	for _, k := range a.pending {
		dst = append(dst, byte(k))
	}
	for i := range a.heroes {
		h := &a.heroes[i]
		dst = putNums(dst, h.Body.Footprint.Min.X, h.Body.Footprint.Min.Y)
		dst = putInt(dst, h.HP)
		dst = putNums(dst, h.Facing.X, h.Facing.Y)
		dst = putInt(dst, h.swing)
		dst = putInt(dst, h.swingSeq)
		dst = putInt(dst, h.dashLeft)
		dst = putInt(dst, h.cooling)
		dst = putNums(dst, h.dashDir.X, h.dashDir.Y)
		dst = putInt(dst, h.hurt)
	}
	for i := range a.enemies {
		e := &a.enemies[i]
		dst = append(dst, byte(e.Kind), boolByte(e.Alive))
		dst = putInt(dst, e.HP)
		dst = putNums(dst, e.Body.Footprint.Min.X, e.Body.Footprint.Min.Y)
		dst = putInt(dst, e.stun)
		dst = putNums(dst, e.push.X, e.push.Y)
		for j := range a.heroes {
			dst = putInt(dst, e.hitBy[j])
		}
		dst = putNums(dst, e.way.X, e.way.Y)
		dst = append(dst, boolByte(e.hasWay))
		dst = binary.LittleEndian.AppendUint64(dst, e.repathAt)
	}
	return dst
}

// Load replaces the state with one that Save wrote on an arena of the same level, swing, and hero
// count. It rejects anything else, wrapping ErrSnapshot, and then changes nothing.
func (a *Arena) Load(src []byte) error {
	st, err := a.decode(src)
	if err != nil {
		return err
	}
	for i := range a.enemies {
		a.bodies.Remove(a.enemies[i].ID)
	}
	for i := range a.heroes {
		a.bodies.Remove(a.heroes[i].Body.ID)
	}
	// Set cannot fail here: decode checked that every body is inside the board, and at most
	// MaxHeroes and the spawned enemies are stored.
	for i := range st.heroes {
		a.heroes[i] = st.heroes[i]
		if !a.heroes[i].down() {
			if err := a.bodies.Set(a.heroes[i].Body); err != nil {
				return fmt.Errorf("arena: load hero %d: %w", i, err)
			}
		}
	}
	for i := range st.enemies {
		if e := &st.enemies[i]; e.Alive {
			if err := a.bodies.Set(e.Body); err != nil {
				return fmt.Errorf("arena: load enemy %d: %w", e.ID, err)
			}
		}
	}
	a.enemies = append(a.enemies[:0], st.enemies...)
	a.pending = append(a.pending[:0], st.pending...)
	a.seq, a.events = len(a.enemies), a.events[:0]
	a.tick, a.trace, a.phase, a.wave = st.tick, st.trace, st.phase, st.wave
	a.waveWait, a.spawnWait = st.waveWait, st.spawnWait
	return nil
}

// Hash returns Trace, which is a function of the whole history and so of the state.
func (a *Arena) Hash() uint64 { return a.trace }

// Snapshot returns the state in bytes that the caller owns. It implements engine.Snapshotter.
func (a *Arena) Snapshot() ([]byte, error) {
	return a.Save(make([]byte, 0, snapshotSize(len(a.heroes), len(a.pending), len(a.enemies)))), nil
}

// Restore is Load. It implements engine.Snapshotter.
func (a *Arena) Restore(src []byte) error { return a.Load(src) }

// loaded is a decoded snapshot, checked but not yet applied.
type loaded struct {
	tick, trace         uint64
	phase               Phase
	wave                int
	waveWait, spawnWait int
	pending             []Kind
	heroes              []Hero
	enemies             []Enemy
}

func rejected(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrSnapshot, fmt.Sprintf(format, args...))
}

// decode reads and checks a snapshot without touching the arena.
func (a *Arena) decode(src []byte) (*loaded, error) {
	if len(src) < snapshotHead {
		return nil, rejected("%d bytes is shorter than the %d byte header", len(src), snapshotHead)
	}
	r := reader{src}
	if tag := string(r.bytes(len(snapshotTag))); tag != snapshotTag {
		return nil, rejected("tag %q", tag)
	}
	if v := r.u8(); v != snapshotVersion {
		return nil, rejected("version %d, want %d", v, snapshotVersion)
	}
	if n := int(r.u8()); n != len(a.heroes) {
		return nil, rejected("%d heroes, want %d", n, len(a.heroes))
	}
	if w, h := r.i32(), r.i32(); int(w) != a.width || int(h) != a.height {
		return nil, rejected("board %dx%d, want %dx%d", w, h, a.width, a.height)
	}
	st := &loaded{tick: r.u64(), trace: r.u64(), phase: Phase(r.u8())}
	st.wave, st.waveWait, st.spawnWait = int(r.u8()), int(r.i32()), int(r.i32())
	pending, count := int(r.u8()), int(r.u8())
	if st.wave > len(waves) || count > len(spawnOrder) || count+pending != spawned[st.wave] {
		return nil, rejected("%d enemies and %d pending after %d waves", count, pending, st.wave)
	}
	if want := snapshotSize(len(a.heroes), pending, count); len(src) != want {
		return nil, rejected("%d bytes, want %d", len(src), want)
	}
	// A tick count is far below 2^63, so the conversion keeps its sign.
	lowest := -int64(st.tick) // #nosec G115 -- see above.
	if st.waveWait < 1 || st.waveWait > waveDelay || st.spawnWait > spawnGap ||
		int64(st.spawnWait) < lowest {
		return nil, rejected("wave timers %d and %d", st.waveWait, st.spawnWait)
	}
	for k := range pending {
		if kind := Kind(r.u8()); kind != spawnOrder[count+k] {
			return nil, rejected("pending kind %d at %d", kind, k)
		}
		st.pending = append(st.pending, spawnOrder[count+k])
	}
	up, err := a.decodeHeroes(&r, st)
	if err != nil {
		return nil, err
	}
	alive, err := a.decodeEnemies(&r, st, count)
	if err != nil {
		return nil, err
	}
	switch {
	case st.phase == Fighting && up, st.phase == Lost && !up:
	case st.phase == Won && up && st.wave == len(waves) && pending == 0 && alive == 0:
	default:
		return nil, rejected("phase %d with %d enemies alive and heroes up %t", st.phase, alive, up)
	}
	return st, nil
}

// decodeHeroes reads the heroes into st and reports whether any is up.
func (a *Arena) decodeHeroes(r *reader, st *loaded) (bool, error) {
	up := false
	for i := range a.heroes {
		h := Hero{Body: a.heroes[i].Body}
		at := r.vec()
		h.HP, h.Facing = int(r.i32()), r.vec()
		h.swing, h.swingSeq, h.dashLeft, h.cooling = int(
			r.i32(),
		), int(
			r.i32(),
		), int(
			r.i32(),
		), int(
			r.i32(),
		)
		h.dashDir, h.hurt = r.vec(), int(r.i32())
		switch {
		case !a.inside(at):
			return false, rejected("hero %d is outside the board", i)
		case h.HP < 0 || h.HP > HeroHP, h.hurt < 0 || h.hurt > hurtTicks,
			h.swing < 0 || h.swing > SwingTicks, h.dashLeft < 0 || h.dashLeft > dashTicks,
			h.cooling < 0 || h.cooling > DashCooldown:
			return false, rejected("hero %d has a timer or health out of range", i)
		case h.swingSeq < 0 || uint64(h.swingSeq) > st.tick || h.swing > 0 && h.swingSeq == 0: // #nosec G115 -- checked.
			return false, rejected("hero %d swing count %d", i, h.swingSeq)
		case h.Facing == (fixed.Vec2{}) || !within(h.Facing, fixed.One) || !within(h.dashDir, fixed.One):
			return false, rejected("hero %d facing or dash direction", i)
		}
		h.Body.Footprint = bodyFrom(at)
		up = up || !h.down()
		st.heroes = append(st.heroes, h)
	}
	return up, nil
}

// decodeEnemies reads count enemies into st and returns how many are alive.
func (a *Arena) decodeEnemies(r *reader, st *loaded, count int) (int, error) {
	alive := 0
	maxX, maxY := fixed.FromInt(a.width), fixed.FromInt(a.height)
	for k := range count {
		e := Enemy{ID: enemyBase + uint64(k)} // #nosec G115 -- k is not negative.
		e.Kind = Kind(r.u8())
		life := r.u8()
		e.HP = int(r.i32())
		at := r.vec()
		e.stun, e.push = int(r.i32()), r.vec()
		for j := range a.heroes {
			e.hitBy[j] = int(r.i32())
		}
		e.way = r.vec()
		way := r.u8()
		e.repathAt = r.u64()
		e.Alive, e.hasWay = life == 1, way == 1
		switch {
		case e.Kind != spawnOrder[k] || life > 1 || way > 1:
			return 0, rejected("enemy %d kind, alive, or path flag", k)
		case !a.inside(at):
			return 0, rejected("enemy %d is outside the board", k)
		case e.Alive && (e.HP < 1 || e.HP > kinds[e.Kind].hp), !e.Alive && e.HP != 0:
			return 0, rejected("enemy %d health %d", k, e.HP)
		case e.stun < 0 || e.stun > knockStun || !within(e.push, knockSpeed):
			return 0, rejected("enemy %d stun or push", k)
		case e.way.X < 0 || e.way.Y < 0 || e.way.X > maxX || e.way.Y > maxY ||
			e.repathAt > st.tick+2*repathPeriod || !e.hasWay && (e.way != fixed.Vec2{} || e.repathAt != 0):
			return 0, rejected("enemy %d waypoint", k)
		}
		for j := range a.heroes {
			if h := e.hitBy[j]; h < 0 || h > st.heroes[j].swingSeq {
				return 0, rejected("enemy %d hit count %d for hero %d", k, h, j)
			}
		}
		e.Body = collide.Shape{
			ID: e.ID, Vertical: collide.Interval{Bottom: 0, Top: BodyTop}, Layer: enemyLayer,
			Footprint: bodyFrom(at),
		}
		if e.Alive {
			alive++
		}
		st.enemies = append(st.enemies, e)
	}
	if alive > MaxEnemies {
		return 0, rejected("%d enemies alive", alive)
	}
	return alive, nil
}

// bodyFrom returns the footprint of a body whose top-left corner is at.
func bodyFrom(at fixed.Vec2) fixed.Rect {
	return fixed.Rect{Min: at, Max: fixed.Vec2{X: at.X.Add(BodySize), Y: at.Y.Add(BodySize)}}
}

// inside reports whether a body whose footprint starts at corner lies inside the board.
func (a *Arena) inside(corner fixed.Vec2) bool {
	return corner.X >= 0 && corner.Y >= 0 &&
		int64(corner.X)+int64(BodySize) <= int64(fixed.FromInt(a.width)) &&
		int64(corner.Y)+int64(BodySize) <= int64(fixed.FromInt(a.height))
}

// within reports whether both components of v are at most limit in size.
func within(v fixed.Vec2, limit fixed.Num) bool { return v.X.Abs() <= limit && v.Y.Abs() <= limit }

func boolByte(b bool) byte {
	if b {
		return 1
	}
	return 0
}

func putInt(dst []byte, v int) []byte {
	return binary.LittleEndian.AppendUint32(
		dst,
		uint32(int32(v)),
	) // #nosec G115 -- the bit pattern is stored, and values are small.
}

func putNums(dst []byte, v ...fixed.Num) []byte {
	for _, n := range v {
		dst = binary.LittleEndian.AppendUint32(
			dst,
			uint32(n),
		) // #nosec G115 -- the bit pattern is stored.
	}
	return dst
}

// reader reads fields from a slice whose length the caller has checked.
type reader struct{ b []byte }

func (r *reader) bytes(n int) []byte {
	v := r.b[:n]
	r.b = r.b[n:]
	return v
}

func (r *reader) u8() uint8 { return r.bytes(1)[0] }

func (r *reader) i32() int32 {
	return int32(binary.LittleEndian.Uint32(r.bytes(4))) // #nosec G115 -- the bit pattern is stored.
}

func (r *reader) u64() uint64 { return binary.LittleEndian.Uint64(r.bytes(8)) }

func (r *reader) vec() fixed.Vec2 { return fixed.Vec2{X: fixed.Num(r.i32()), Y: fixed.Num(r.i32())} }
