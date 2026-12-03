package arena_test

import (
	"encoding/binary"
	"errors"
	"math/rand/v2"
	"os"
	"testing"
	"time"

	"github.com/krapht-foundation/goje/engine/fixed"
	"github.com/krapht-foundation/goje/engine/lockstep"
	"github.com/krapht-foundation/goje/engine/rollback"
	"github.com/krapht-foundation/goje/examples/hero/arena"
	"github.com/krapht-foundation/goje/level"
)

const (
	slowTicks      = 3600 // inputs each player submits
	slowDelay      = 2    // input delay of the rollback session
	slowWindow     = 8
	slowSpan       = 30 // hash interval
	slowRounds     = 1_000_000
	autopilotShare = 7
)

func slowBoard(tb testing.TB) level.Board {
	tb.Helper()
	f, err := os.Open("../assets/arena.json")
	if err != nil {
		tb.Fatal(err)
	}
	defer f.Close()
	board, err := level.Decode(f)
	if err != nil {
		tb.Fatal(err)
	}
	return board
}

func slowArena(tb testing.TB) *arena.Arena {
	tb.Helper()
	a, err := arena.NewWithHeroes(slowBoard(tb), arena.DefaultSwing, 2)
	if err != nil {
		tb.Fatal(err)
	}
	return a
}

// heroGame is the arena as a rollback.Game: an empty input, as in the ticks of the delay, is the
// zero command. A step that finds the game over loads the initial snapshot and counts a new game,
// so that every tick of a long run is a fight. The state is the arena and the count of games.
type heroGame struct {
	a     *arena.Arena
	cmds  []arena.Command
	start []byte // the arena's initial snapshot, a constant and not part of the state
	games uint64
}

func newHeroGame(tb testing.TB) *heroGame {
	tb.Helper()
	a := slowArena(tb)
	return &heroGame{a: a, cmds: make([]arena.Command, 2), start: a.Save(nil), games: 1}
}

// play applies one command for each hero, starting a new game first if the last one is over.
func (g *heroGame) play(cmds []arena.Command) error {
	if g.a.Phase() != arena.Fighting {
		if err := g.a.Load(g.start); err != nil {
			return err
		}
		g.games++
	}
	return g.a.StepAll(cmds)
}

func (g *heroGame) Step(inputs [][]byte, _ bool) error {
	for p, in := range inputs {
		g.cmds[p] = arena.Command{}
		if len(in) > 0 {
			c, err := arena.DecodeCommand(in)
			if err != nil {
				return err
			}
			g.cmds[p] = c
		}
	}
	return g.play(g.cmds)
}

func (g *heroGame) Save(dst []byte) []byte {
	return binary.LittleEndian.AppendUint64(g.a.Save(dst), g.games)
}

func (g *heroGame) Load(src []byte) error {
	if len(src) < 8 {
		return errors.New("hero game: snapshot too short")
	}
	n := len(src) - 8
	if err := g.a.Load(src[:n]); err != nil {
		return err
	}
	g.games = binary.LittleEndian.Uint64(src[n:])
	return nil
}

func (g *heroGame) Hash() uint64 { return g.a.Hash() ^ g.games*0x9e3779b97f4a7c15 }

// slowScript is the commands of two heroes and the hash of a run that applied each at its tick.
type slowScript struct {
	payloads [2][][]byte
	want     uint64
	stepTime time.Duration
	saveTime time.Duration
	games    uint64
}

// newSlowScript plays the reference run: every hero's k-th command is applied at tick k plus the
// delay. A hero follows the autopilot or a held random move, and swings and dashes at random.
func newSlowScript(tb testing.TB) *slowScript {
	tb.Helper()
	rng := rand.New(rand.NewPCG(50, 3600))
	ref := newHeroGame(tb)
	s := &slowScript{}
	var held [2]arena.Command
	var left [2]int
	cmds := make([]arena.Command, 2)
	var buf []byte
	const saves = 4
	for n := 1; n <= slowDelay+slowTicks; n++ {
		for i := range cmds {
			cmds[i] = arena.Command{}
			if n <= slowDelay {
				continue
			}
			if left[i] == 0 {
				left[i] = 1 + rng.IntN(12)
				held[i] = arena.Command{Move: fixed.Vec2{X: randomNum(rng), Y: randomNum(rng)}}
				if rng.IntN(10) < autopilotShare {
					held[i] = ref.a.AutopilotFor(i)
				}
			}
			left[i]--
			cmds[i] = held[i]
			if rng.IntN(8) == 0 {
				cmds[i].Attack = true
			}
			if rng.IntN(30) == 0 {
				cmds[i].Dash = true
			}
			s.payloads[i] = append(s.payloads[i], arena.EncodeCommand(nil, cmds[i]))
		}
		start := time.Now()
		if err := ref.play(cmds); err != nil {
			tb.Fatal(err)
		}
		s.stepTime += time.Since(start)
		start = time.Now()
		for range saves {
			buf = ref.Save(buf[:0])
		}
		s.saveTime += time.Since(start)
	}
	s.stepTime /= slowDelay + slowTicks
	s.saveTime /= (slowDelay + slowTicks) * saves
	s.want, s.games = ref.Hash(), ref.games
	return s
}

func randomNum(rng *rand.Rand) fixed.Num {
	return fixed.Num(rng.IntN(2*int(fixed.One)+1) - int(fixed.One))
}

// roundLink delays what its receiver reads from an inner link, which is lockstep.MemoryNet without
// latency of its own, by a number of rounds of the test, and releases it only on rounds that are a
// multiple of burst. MemoryNet counts latency in polls, and a poll is not a tick, because a peer
// polls once or more per update depending on the traffic. A message is stamped when it is first
// polled, at most one round after it was sent.
type roundLink struct {
	inner          lockstep.Link
	round          *int
	latency, burst int
	held           []heldMessage
	last           []byte
}

type heldMessage struct {
	msg []byte
	due int
}

func (l *roundLink) Send(msg []byte) error { return l.inner.Send(msg) }

func (l *roundLink) Recv() (msg []byte, ok bool, err error) {
	for {
		m, ok, err := l.inner.Recv()
		if err != nil || !ok {
			if err != nil {
				return nil, false, err
			}
			break
		}
		due := *l.round
		if due > handshake {
			due += l.latency
		}
		l.held = append(l.held, heldMessage{append([]byte(nil), m...), due})
	}
	if len(l.held) == 0 || l.held[0].due > *l.round || (l.burst > 1 && *l.round%l.burst != 0) {
		return nil, false, nil
	}
	l.last = l.held[0].msg
	l.held = l.held[1:]
	return l.last, true, nil
}

// handshake is the number of rounds in which the link has no latency, so the peers start together
// and then run into the latency, as peers that have been playing for a while do.
const handshake = 2

// slowNet returns the links of two players with the given latency and burst, and the round counter
// that the caller advances once per update of every peer.
func slowNet(latency, burst int) (links [2]lockstep.Link, round *int) {
	net := lockstep.NewMemoryNet(2)
	round = new(int)
	for i := range links {
		links[i] = &roundLink{inner: net.Link(i), round: round, latency: latency, burst: burst}
	}
	return links, round
}

type slowResult struct {
	hash                        [2]uint64
	stalls, rollbacks, maxDepth [2]int
	games                       [2]uint64
}

// runRollback plays two rollback peers, round-robin, over a link that delays each message by
// latency rounds, the updates of both peers, and delivers in bursts.
func runRollback(tb testing.TB, scr *slowScript, latency, burst int) slowResult {
	tb.Helper()
	links, round := slowNet(latency, burst)
	var sessions [2]*rollback.Session
	var games [2]*heroGame
	for i := range sessions {
		games[i] = newHeroGame(tb)
		s, err := rollback.New(rollback.Config{
			Game: "hero", Content: 1, Players: 2, Local: i, Delay: slowDelay, Window: slowWindow,
			InputSize: arena.CommandSize, Interval: slowSpan, StallLimit: slowRounds,
			Predict: arena.PredictCommand,
		}, games[i], links[i])
		if err != nil {
			tb.Fatal(err)
		}
		sessions[i] = s
	}
	const end = slowDelay + slowTicks
	var res slowResult
	var next [2]int
	var reached [2]bool
	for range slowRounds {
		*round++
		done := true
		for i, s := range sessions {
			if next[i] < slowTicks {
				switch err := s.Submit(scr.payloads[i][next[i]]); {
				case err == nil:
					next[i]++
				case !errors.Is(err, rollback.ErrAhead):
					tb.Fatalf("Submit(%d): %v", i, err)
				}
			}
			if _, err := s.Advance(); err != nil {
				tb.Fatalf("Advance(%d): %v", i, err)
			}
			if !reached[i] && s.Tick() == end {
				reached[i] = true
				// Waiting for the last inputs after the final tick is not a stall of the match.
				res.stalls[i] = s.Stalls()
			}
			done = done && s.Tick() == end && s.Confirmed() == end
		}
		if done {
			for i, s := range sessions {
				res.hash[i], res.rollbacks[i], res.maxDepth[i] = games[i].Hash(), s.Rollbacks(), s.MaxDepth()
				res.games[i] = games[i].games
			}
			return res
		}
	}
	tb.Fatal("the rollback peers did not finish")
	return res
}

// runLockstep plays the same match under lockstep on the same link. Lockstep applies the first
// payload after Delay+1 empty ticks, so Delay is one less than the rollback delay.
func runLockstep(
	tb testing.TB,
	scr *slowScript,
	latency, burst int,
) (hash [2]uint64, stalls [2]int) {
	tb.Helper()
	links, round := slowNet(latency, burst)
	var sessions [2]*lockstep.Session
	var games [2]*heroGame
	for i := range sessions {
		games[i] = newHeroGame(tb)
		s, err := lockstep.New(lockstep.Config{
			Game: "hero", Content: 1, Players: 2, Local: i, Delay: slowDelay - 1,
			HashInterval: slowSpan, StallLimit: slowRounds,
		}, links[i])
		if err != nil {
			tb.Fatal(err)
		}
		sessions[i] = s
	}
	const end = slowDelay + slowTicks
	var submitted [2]bool
	var reached [2]bool
	var sent [2]int
	for range slowRounds {
		*round++
		done := true
		for i, s := range sessions {
			if reached[i] {
				if err := s.Poll(); err != nil {
					tb.Fatalf("Poll(%d): %v", i, err)
				}
				continue
			}
			done = false
			if err := s.Poll(); err != nil {
				tb.Fatalf("Poll(%d): %v", i, err)
			}
			// A payload submitted before the match starts would replace the empty first frame.
			if s.Running() && !submitted[i] && sent[i] < slowTicks {
				if err := s.Submit(scr.payloads[i][sent[i]]); err != nil {
					tb.Fatal(err)
				}
				sent[i]++
				submitted[i] = true
			}
			payloads, ok := s.Ready()
			if !ok {
				stalls[i]++
				continue
			}
			if err := games[i].Step(payloads, false); err != nil {
				tb.Fatal(err)
			}
			if err := s.Done(games[i].Hash()); err != nil {
				tb.Fatalf("Done(%d): %v", i, err)
			}
			submitted[i] = false
			reached[i] = s.Tick() == end
		}
		if done {
			return [2]uint64{games[0].Hash(), games[1].Hash()}, stalls
		}
	}
	tb.Fatal("the lockstep peers did not finish")
	return hash, stalls
}

// TestRollbackOnASlowLink plays 3,600 ticks of two heroes over links of growing latency, in bursts,
// and slower than the window, and compares the end state with the run that had every input in time
// and with lockstep on the same link. A latency is in rounds, one update of each peer.
func TestRollbackOnASlowLink(t *testing.T) {
	scr := newSlowScript(t)
	t.Logf("reference: %d games in %d ticks, step %v, save %v during fights, window %d, delay %d",
		scr.games, slowDelay+slowTicks, scr.stepTime, scr.saveTime, slowWindow, slowDelay)
	for _, tc := range []struct {
		name           string
		latency, burst int
		fits           bool // the link is within the window, so the session never stalls
	}{
		{"no latency", 0, 0, true},
		{"1 round", 1, 0, true},
		{"2 rounds", 2, 0, true},
		{"4 rounds", 4, 0, true},
		{"6 rounds", 6, 0, true},
		{"8 rounds", 8, 0, true},
		{"2 rounds in bursts of 4", 2, 4, true},
		{"1 round in bursts of 6", 1, 6, true},
		{"20 rounds", 20, 0, false},
		{"12 rounds in bursts of 8", 12, 8, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res := runRollback(t, scr, tc.latency, tc.burst)
			for i := range res.hash {
				if res.hash[i] != scr.want {
					t.Errorf(
						"peer %d ends with hash %016x, the reference with %016x",
						i,
						res.hash[i],
						scr.want,
					)
				}
				if tc.fits && res.stalls[i] != 0 {
					t.Errorf("peer %d stalled %d times on a link within the window", i, res.stalls[i])
				}
				if !tc.fits && res.stalls[i] == 0 {
					t.Errorf("peer %d never stalled on a link slower than the window", i)
				}
				if res.games[i] != scr.games {
					t.Errorf("peer %d played %d games, the reference %d", i, res.games[i], scr.games)
				}
				if res.maxDepth[i] > slowWindow {
					t.Errorf("peer %d replayed %d ticks with a window of %d", i, res.maxDepth[i], slowWindow)
				}
			}
			if tc.latency > slowDelay && res.rollbacks[0]+res.rollbacks[1] == 0 {
				t.Error("a link slower than the input delay never rolled back")
			}
			lockHash, lockStalls := runLockstep(t, scr, tc.latency, tc.burst)
			for i := range lockHash {
				if lockHash[i] != scr.want {
					t.Errorf("lockstep peer %d ends with hash %016x, the reference with %016x",
						i, lockHash[i], scr.want)
				}
			}
			if tc.latency >= 4 && (lockStalls[0] == 0 || lockStalls[1] == 0) {
				t.Errorf("lockstep with the same delay did not stall: %v", lockStalls)
			}
			t.Logf("rollback: games %v, stalls %v, rollbacks %v, deepest replay %v; lockstep stalls %v",
				res.games, res.stalls, res.rollbacks, res.maxDepth, lockStalls)
		})
	}
}
