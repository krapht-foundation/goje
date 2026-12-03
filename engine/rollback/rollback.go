// Package rollback runs one deterministic game on two to four peers without
// waiting for their inputs. Each peer steps its own copy at once, with a
// prediction in place of an input that has not arrived, and when the real input
// differs from the prediction it restores the state from before that tick and
// steps forward again.
//
// The package sits beside lockstep: it reuses lockstep's Link, MemoryNet,
// DesyncError, and ProtocolError, and has its own session and messages. It does
// no I/O, reads no clock, and knows no game rules. The rules of the session are
// defined in specs/rollback-m50.md, and docs/rollback.md shows how a game uses
// it.
package rollback

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"

	"github.com/krapht-foundation/goje/engine/lockstep"
)

const (
	// Version is the protocol version that Hello carries.
	Version = 1
	// MaxPlayers is the most players a session holds.
	MaxPlayers = lockstep.MaxPlayers
	// MaxDelay is the largest Config.Delay.
	MaxDelay = 8
	// MaxWindow is the largest Config.Window.
	MaxWindow = 12
	// MaxReach is the largest sum of Config.Window and Config.Delay.
	MaxReach = 16
	// MaxInputSize is the largest Config.InputSize in bytes.
	MaxInputSize = 32
	// MaxState is the largest snapshot a game may save, in bytes.
	MaxState = 64 << 10
	// MaxInterval is the largest Config.Interval, the limit of its wire field.
	MaxInterval = 1<<16 - 1
	maxGame     = 32
	maxMessage  = 1 + 1 + maxGame + 8 + 6 + 2 // the longest Hello
	inputHeader = 1 + 1 + 8
	hashSize    = 1 + 1 + 8 + 8
	byeSize     = 1 + 1
)

// Message types, the first byte of every message.
const (
	msgHello byte = 1 + iota
	msgInput
	msgHash
	msgBye
)

var (
	// ErrStalled reports that Advance could not step on Config.StallLimit
	// consecutive calls.
	ErrStalled = errors.New("rollback: the session stopped advancing")
	// ErrPeerLeft reports that another player sent Bye.
	ErrPeerLeft = errors.New("rollback: a player left the match")
	// ErrAhead reports that Submit refused an input because the local inputs
	// are already as far ahead of the confirmed tick as the protocol allows.
	// The input is not recorded; the game submits it again on a later update.
	ErrAhead = errors.New("rollback: local inputs are too far ahead of the confirmed tick")
	// ErrInputSize reports a payload whose length is not Config.InputSize.
	ErrInputSize = errors.New("rollback: payload length is not the configured input size")
	// ErrStateTooLarge reports a snapshot larger than MaxState.
	ErrStateTooLarge = errors.New("rollback: snapshot larger than MaxState")
)

// Game is the deterministic simulation that a session runs.
type Game interface {
	// Step applies one tick. inputs[p] is player p's payload for it. The
	// payloads are borrowed for the call. resimulating is true when the tick is
	// being replayed after a rollback, so the game does not present it again.
	Step(inputs [][]byte, resimulating bool) error
	// Save appends the whole state to dst and returns it.
	Save(dst []byte) []byte
	// Load replaces the state with one that Save wrote, or fails and changes
	// nothing.
	Load(src []byte) error
	// Hash returns the 64-bit digest of the state, a function of the state
	// alone.
	Hash() uint64
}

// Config describes a session. Every player must use the same values apart
// from Local, and Predict, which only the local peer uses.
type Config struct {
	// Game names the game, 1 to 32 bytes.
	Game string
	// Content identifies the match content, such as replay.ContentHash.
	Content uint64
	// Players is the number of players, 2 to MaxPlayers.
	Players int
	// Local is this player's index, below Players.
	Local int
	// Delay is the number of ticks, 0 to MaxDelay, between a call of Submit
	// and the tick that its input is applied at.
	Delay int
	// Window is how many ticks the game may step past the confirmed tick,
	// 1 to MaxWindow. Window plus Delay is at most MaxReach.
	Window int
	// InputSize is the length of every payload in bytes, 1 to MaxInputSize.
	InputSize int
	// Interval is the number of ticks between hash checkpoints, 1 to
	// MaxInterval.
	Interval int
	// StallLimit is the number of consecutive calls of Advance that cannot
	// step after which the session ends with ErrStalled, at least 1.
	StallLimit int
	// Predict appends to dst the input to assume for a player after its last
	// known input last, which is empty when the player has none. A nil Predict
	// repeats last.
	Predict func(dst, last []byte) []byte
}

// Result describes one call of Advance.
type Result struct {
	// Stepped is true when a new tick ran.
	Stepped bool
	// Stalled is true when the session was running and could not step.
	Stalled bool
	// Depth is the number of ticks replayed after a rollback.
	Depth int
	// Tick is the number of ticks the game has stepped.
	Tick uint64
	// Confirmed is the tick up to which every player's input is known.
	Confirmed uint64
}

// Session is one player's view of a rollback match. It is driven from one
// goroutine, normally the game's update.
type Session struct {
	cfg  Config
	link lockstep.Link
	game Game

	tick      uint64
	confirmed uint64
	known     [MaxPlayers]uint64 // highest tick whose inputs of the player are all known
	mark      uint64             // earliest tick stepped with a wrong input, or 0

	helloed uint8 // bit p set when player p's Hello arrived, including Local
	running bool

	ahead, reach uint64 // how far Submit and a peer's input may run past confirmed
	slots        uint64 // length of the input rings
	states       [][]byte
	real         [MaxPlayers][][]byte // inputs received or submitted, by tick modulo slots
	used         [MaxPlayers][][]byte // inputs the ticks above confirmed were stepped with
	inputs       [][]byte

	hashes     uint64               // length of the hash rings
	nextHash   [MaxPlayers]uint64   // next checkpoint tick expected from each player
	sentTo     uint64               // last checkpoint whose local hash was sent
	localHash  []uint64             // by checkpoint index modulo hashes
	remoteHash [MaxPlayers][]uint64 // hashes that arrived before the local one was sent

	msg                        []byte
	stalled, stalls, rollbacks int
	maxDepth                   int
	err                        error
}

// New validates cfg, creates a session around game, and sends the local Hello
// on link. game must be in the state that every player starts from. The
// session allocates everything it needs here.
func New(cfg Config, game Game, link lockstep.Link) (*Session, error) {
	switch {
	case cfg.Players < 2 || cfg.Players > MaxPlayers:
		return nil, fmt.Errorf("rollback: %d players, want 2 to %d", cfg.Players, MaxPlayers)
	case cfg.Local < 0 || cfg.Local >= cfg.Players:
		return nil, fmt.Errorf("rollback: local player %d of %d", cfg.Local, cfg.Players)
	case cfg.Delay < 0 || cfg.Delay > MaxDelay:
		return nil, fmt.Errorf("rollback: delay %d, want 0 to %d", cfg.Delay, MaxDelay)
	case cfg.Window < 1 || cfg.Window > MaxWindow:
		return nil, fmt.Errorf("rollback: window %d, want 1 to %d", cfg.Window, MaxWindow)
	case cfg.Window+cfg.Delay > MaxReach:
		return nil, fmt.Errorf("rollback: window %d plus delay %d, want at most %d",
			cfg.Window, cfg.Delay, MaxReach)
	case cfg.InputSize < 1 || cfg.InputSize > MaxInputSize:
		return nil, fmt.Errorf("rollback: input size %d, want 1 to %d", cfg.InputSize, MaxInputSize)
	case cfg.Interval < 1 || cfg.Interval > MaxInterval:
		return nil, fmt.Errorf("rollback: interval %d, want 1 to %d", cfg.Interval, MaxInterval)
	case cfg.StallLimit < 1:
		return nil, fmt.Errorf("rollback: stall limit %d, want at least 1", cfg.StallLimit)
	case cfg.Game == "" || len(cfg.Game) > maxGame:
		return nil, fmt.Errorf("rollback: game name of %d bytes, want 1 to %d", len(cfg.Game), maxGame)
	case game == nil || link == nil:
		return nil, errors.New("rollback: game and link are required")
	}
	// The local inputs run at most ahead ticks past the confirmed tick, and a
	// peer's, which are measured against its own confirmed tick, at most twice
	// that past the local one. See the spec's schedule.
	ahead := uint64(cfg.Window + cfg.Delay + 1) // #nosec G115 -- At most MaxReach+1.
	s := &Session{
		cfg:     cfg,
		link:    link,
		game:    game,
		helloed: 1 << cfg.Local,
		ahead:   ahead,
		reach:   2 * ahead,
		slots:   2*ahead + 1,
		hashes:  4*ahead + 8,
		inputs:  make([][]byte, cfg.Players),
		msg:     make([]byte, 0, maxMessage),
	}
	delay := uint64(cfg.Delay) // #nosec G115 -- Delay is 0..MaxDelay.
	states := make([]byte, (cfg.Window+2)*MaxState)
	s.states = make([][]byte, cfg.Window+2)
	for i := range s.states {
		s.states[i] = states[i*MaxState : i*MaxState : (i+1)*MaxState]
	}
	s.localHash = make([]uint64, s.hashes)
	for p := range cfg.Players {
		s.known[p] = delay
		s.nextHash[p] = uint64(cfg.Interval) // #nosec G115 -- Interval is positive.
		s.remoteHash[p] = make([]uint64, s.hashes)
		realBuf := make([]byte, int(s.slots)*cfg.InputSize) // #nosec G115 -- slots is small.
		usedBuf := make([]byte, int(s.slots)*cfg.InputSize) // #nosec G115 -- slots is small.
		s.real[p] = make([][]byte, s.slots)
		s.used[p] = make([][]byte, s.slots)
		for i := range s.real[p] {
			lo, hi := i*cfg.InputSize, (i+1)*cfg.InputSize
			s.real[p][i] = realBuf[lo:hi:hi]
			s.used[p][i] = usedBuf[lo:lo:hi]
		}
	}
	s.confirmed = delay
	if err := s.save(0); err != nil {
		return nil, err
	}
	m := s.msg[:0]
	m = append(m, msgHello, Version, byte(len(cfg.Game))) // #nosec G115 -- At most maxGame.
	m = append(m, cfg.Game...)
	m = binary.LittleEndian.AppendUint64(m, cfg.Content)
	// #nosec G115 -- Every value was validated above to fit a byte.
	m = append(
		m,
		byte(cfg.Players),
		byte(cfg.Local),
		byte(cfg.Delay),
		byte(cfg.Window),
		byte(cfg.InputSize),
	)
	m = binary.LittleEndian.AppendUint16(
		m,
		uint16(cfg.Interval),
	) // #nosec G115 -- At most MaxInterval.
	if err := link.Send(m); err != nil {
		return nil, fmt.Errorf("rollback: send hello: %w", err)
	}
	return s, nil
}

// Tick returns the number of ticks the game has stepped.
func (s *Session) Tick() uint64 { return s.tick }

// Confirmed returns the tick up to which every player's input is known, so
// that every tick at or below it was stepped with real inputs or will be.
func (s *Session) Confirmed() uint64 { return s.confirmed }

// Running reports whether every player's Hello has arrived and agreed.
func (s *Session) Running() bool { return s.running }

// Stalls returns the number of calls of Advance that stalled.
func (s *Session) Stalls() int { return s.stalls }

// Rollbacks returns the number of calls of Advance that replayed ticks.
func (s *Session) Rollbacks() int { return s.rollbacks }

// MaxDepth returns the largest number of ticks one call of Advance replayed.
func (s *Session) MaxDepth() int { return s.maxDepth }

// Submit records the local input for the next tick that has none, which is
// Delay ticks after the tick that the game is stepping, and sends it. The
// payload must be InputSize bytes. When the local inputs are already as far
// ahead of the confirmed tick as the protocol allows, Submit records nothing
// and returns ErrAhead; the game submits the input again later.
func (s *Session) Submit(payload []byte) error {
	if s.err != nil {
		return s.err
	}
	if len(payload) != s.cfg.InputSize {
		return fmt.Errorf("%w: %d bytes, want %d", ErrInputSize, len(payload), s.cfg.InputSize)
	}
	l := s.cfg.Local
	n := s.known[l] + 1
	if n > s.confirmed+s.ahead {
		return ErrAhead
	}
	copy(s.real[l][n%s.slots], payload)
	s.known[l] = n
	s.confirm()
	m := s.msg[:0]
	m = append(m, msgInput, byte(l)) // #nosec G115 -- Local < MaxPlayers.
	m = binary.LittleEndian.AppendUint64(m, n)
	m = append(m, payload...)
	if err := s.link.Send(m); err != nil {
		s.err = fmt.Errorf("rollback: send input: %w", err)
	}
	return s.err
}

// Advance reads the messages that have arrived, replays the ticks that were
// stepped with a wrong input, steps one new tick if the window and the local
// input allow, and sends the hashes of the checkpoints that were confirmed. It
// returns the error that ended the session, if any, and the same error on
// every later call. Before every Hello has arrived it steps nothing.
func (s *Session) Advance() (Result, error) {
	var r Result
	if s.err == nil {
		s.err = s.poll()
	}
	if s.err == nil && s.running {
		s.err = s.run(&r)
	}
	r.Tick, r.Confirmed = s.tick, s.confirmed
	return r, s.err
}

// Leave tells the other players that this one is leaving by sending Bye.
func (s *Session) Leave() error {
	// #nosec G115 -- Local < MaxPlayers.
	if err := s.link.Send(append(s.msg[:0], msgBye, byte(s.cfg.Local))); err != nil {
		return fmt.Errorf("rollback: send bye: %w", err)
	}
	return nil
}

func (s *Session) poll() error {
	for {
		msg, ok, err := s.link.Recv()
		if err != nil {
			return fmt.Errorf("rollback: receive: %w", err)
		}
		if !ok {
			return nil
		}
		if err := s.handle(msg); err != nil {
			return err
		}
	}
}

func (s *Session) run(r *Result) error {
	if s.mark != 0 && s.mark <= s.tick {
		from := s.mark
		r.Depth = int(s.tick - from + 1) // #nosec G115 -- At most MaxWindow.
		s.rollbacks++
		s.maxDepth = max(s.maxDepth, r.Depth)
		if err := s.game.Load(s.states[(from-1)%uint64(len(s.states))]); err != nil {
			return fmt.Errorf("rollback: load tick %d: %w", from-1, err)
		}
		for n := from; n <= s.tick; n++ {
			if err := s.step(n, true); err != nil {
				return err
			}
		}
	}
	s.mark = 0
	window := uint64(s.cfg.Window) // #nosec G115 -- Window is 1..MaxWindow.
	if s.tick < s.confirmed+window && s.known[s.cfg.Local] > s.tick {
		s.tick++
		if err := s.step(s.tick, false); err != nil {
			return err
		}
		r.Stepped = true
		s.stalled = 0
	} else {
		r.Stalled = true
		s.stalls++
		s.stalled++
		if s.stalled >= s.cfg.StallLimit {
			return ErrStalled
		}
	}
	return s.sendHashes()
}

// step runs tick n with the best known inputs, keeps the inputs, saves the
// state, and takes the hash when n is a checkpoint.
func (s *Session) step(n uint64, replay bool) error {
	for p := range s.cfg.Players {
		s.inputs[p] = s.best(p, n)
	}
	if err := s.game.Step(s.inputs, replay); err != nil {
		return fmt.Errorf("rollback: step tick %d: %w", n, err)
	}
	if n%uint64(s.cfg.Interval) == 0 { // #nosec G115 -- Interval is positive.
		s.localHash[s.checkpoint(n)] = s.game.Hash()
	}
	return s.save(n)
}

// best returns player p's input for tick n, real when known and predicted
// otherwise, and keeps it in the ring of stepped inputs.
func (s *Session) best(p int, n uint64) []byte {
	i := n % s.slots
	u := s.used[p][i][:0]
	switch known := s.known[p]; {
	case n <= uint64(s.cfg.Delay): // #nosec G115 -- Delay is 0..MaxDelay.
	case n <= known:
		u = append(u, s.real[p][i]...)
	default:
		var last []byte
		if known > uint64(s.cfg.Delay) { // #nosec G115 -- Delay is 0..MaxDelay.
			last = s.real[p][known%s.slots]
		}
		if s.cfg.Predict == nil {
			u = append(u, last...)
		} else {
			u = s.cfg.Predict(u, last)
		}
	}
	s.used[p][i] = u
	return u
}

func (s *Session) save(n uint64) error {
	i := n % uint64(len(s.states))
	b := s.game.Save(s.states[i][:0])
	if len(b) > MaxState {
		return fmt.Errorf("rollback: tick %d: %w", n, ErrStateTooLarge)
	}
	s.states[i] = b
	return nil
}

// checkpoint returns the hash ring index of checkpoint tick n.
func (s *Session) checkpoint(n uint64) uint64 {
	return n / uint64(s.cfg.Interval) % s.hashes // #nosec G115 -- Interval is positive.
}

// confirm recomputes the confirmed tick after a known tick advanced.
func (s *Session) confirm() {
	c := s.known[0]
	for _, k := range s.known[1:s.cfg.Players] {
		c = min(c, k)
	}
	s.confirmed = c
}

// sendHashes sends the hash of each checkpoint that is confirmed and stepped,
// and compares it with the hashes that arrived earlier.
func (s *Session) sendHashes() error {
	interval := uint64(s.cfg.Interval) // #nosec G115 -- Interval is positive.
	for {
		c := s.sentTo + interval
		if c > s.confirmed || c > s.tick {
			return nil
		}
		// A peer's hashes trail its inputs by about Window+Delay ticks, so one
		// that trails by more than the ring holds is not coming.
		for p := range s.cfg.Players {
			if p != s.cfg.Local && s.nextHash[p]+s.hashes/2*interval <= c {
				return &lockstep.ProtocolError{Player: p, Reason: "Hash is missing"}
			}
		}
		i := s.checkpoint(c)
		h := s.localHash[i]
		m := s.msg[:0]
		m = append(m, msgHash, byte(s.cfg.Local)) // #nosec G115 -- Local < MaxPlayers.
		m = binary.LittleEndian.AppendUint64(m, c)
		m = binary.LittleEndian.AppendUint64(m, h)
		if err := s.link.Send(m); err != nil {
			return fmt.Errorf("rollback: send hash: %w", err)
		}
		s.sentTo = c
		for p := range s.cfg.Players {
			if p != s.cfg.Local && s.nextHash[p] > c && s.remoteHash[p][i] != h {
				return &lockstep.DesyncError{Tick: c, Local: h, Remote: s.remoteHash[p][i], Player: p}
			}
		}
	}
}

// handle decodes and applies one message from the link. Every field is checked
// against its limit before it is used, because the bytes come from another
// machine.
func (s *Session) handle(msg []byte) error {
	if len(msg) < 2 {
		return &lockstep.ProtocolError{Player: -1, Reason: fmt.Sprintf("message of %d bytes", len(msg))}
	}
	if msg[0] == msgHello {
		return s.hello(msg)
	}
	p := int(msg[1])
	if p >= s.cfg.Players || p == s.cfg.Local || s.helloed&(1<<p) == 0 {
		return &lockstep.ProtocolError{Player: p, Reason: "message from a player without a Hello"}
	}
	switch msg[0] {
	case msgInput:
		return s.input(p, msg)
	case msgHash:
		return s.hash(p, msg)
	case msgBye:
		if len(msg) != byeSize {
			return &lockstep.ProtocolError{Player: p, Reason: "malformed Bye"}
		}
		return fmt.Errorf("rollback: player %d: %w", p, ErrPeerLeft)
	default:
		return &lockstep.ProtocolError{
			Player: p,
			Reason: fmt.Sprintf("unknown message type %d", msg[0]),
		}
	}
}

// hello checks a Hello against the local configuration and starts the match
// when every player's Hello has agreed.
func (s *Session) hello(msg []byte) error {
	if len(msg) < 3 || len(msg) != 3+int(msg[2])+8+5+2 {
		return &lockstep.ProtocolError{Player: -1, Reason: "malformed Hello"}
	}
	o := 3 + int(msg[2])
	players, p, delay, window, size := int(
		msg[o+8],
	), int(
		msg[o+9],
	), int(
		msg[o+10],
	), int(
		msg[o+11],
	), int(
		msg[o+12],
	)
	reason := ""
	switch {
	case msg[1] != Version:
		reason = fmt.Sprintf("protocol version %d, want %d", msg[1], Version)
	case string(msg[3:o]) != s.cfg.Game:
		reason = "different game"
	case binary.LittleEndian.Uint64(msg[o:]) != s.cfg.Content:
		reason = "different content"
	case players != s.cfg.Players:
		reason = fmt.Sprintf("%d players, want %d", players, s.cfg.Players)
	case delay != s.cfg.Delay:
		reason = fmt.Sprintf("delay %d, want %d", delay, s.cfg.Delay)
	case window != s.cfg.Window:
		reason = fmt.Sprintf("window %d, want %d", window, s.cfg.Window)
	case size != s.cfg.InputSize:
		reason = fmt.Sprintf("input size %d, want %d", size, s.cfg.InputSize)
	case int(binary.LittleEndian.Uint16(msg[o+13:])) != s.cfg.Interval:
		reason = fmt.Sprintf(
			"interval %d, want %d",
			binary.LittleEndian.Uint16(msg[o+13:]),
			s.cfg.Interval,
		)
	case p >= s.cfg.Players || s.helloed&(1<<p) != 0:
		reason = "player index out of range or taken"
	}
	if reason != "" {
		return &lockstep.ProtocolError{Player: p, Reason: reason}
	}
	s.helloed |= 1 << p
	s.running = s.helloed == 1<<s.cfg.Players-1
	return nil
}

// input stores a peer's input for its next expected tick and marks the tick if
// it was stepped with another payload.
func (s *Session) input(p int, msg []byte) error {
	if len(msg) != inputHeader+s.cfg.InputSize {
		return &lockstep.ProtocolError{Player: p, Reason: "malformed Input"}
	}
	tick := binary.LittleEndian.Uint64(msg[2:])
	switch {
	case tick != s.known[p]+1:
		return &lockstep.ProtocolError{
			Player: p,
			Reason: fmt.Sprintf("Input for tick %d, want %d", tick, s.known[p]+1),
		}
	case tick > s.confirmed+s.reach:
		return &lockstep.ProtocolError{
			Player: p,
			Reason: fmt.Sprintf("Input for tick %d is too far ahead", tick),
		}
	}
	i := tick % s.slots
	copy(s.real[p][i], msg[inputHeader:])
	s.known[p] = tick
	if tick <= s.tick && (s.mark == 0 || tick < s.mark) && !bytes.Equal(s.used[p][i], s.real[p][i]) {
		s.mark = tick
	}
	s.confirm()
	return nil
}

// hash compares a peer's hash for its next checkpoint with the local one, or
// keeps it until the local one is sent.
func (s *Session) hash(p int, msg []byte) error {
	if len(msg) != hashSize {
		return &lockstep.ProtocolError{Player: p, Reason: "malformed Hash"}
	}
	tick := binary.LittleEndian.Uint64(msg[2:])
	// A peer confirms a tick only after every player's input for it was sent,
	// so a tick beyond the local inputs cannot have a hash.
	if tick != s.nextHash[p] || tick > s.known[s.cfg.Local] {
		return &lockstep.ProtocolError{Player: p, Reason: fmt.Sprintf("Hash for tick %d", tick)}
	}
	s.nextHash[p] += uint64(s.cfg.Interval) // #nosec G115 -- Interval is positive.
	h := binary.LittleEndian.Uint64(msg[10:])
	i := s.checkpoint(tick)
	if tick > s.sentTo {
		s.remoteHash[p][i] = h
	} else if local := s.localHash[i]; local != h {
		return &lockstep.DesyncError{Tick: tick, Local: local, Remote: h, Player: p}
	}
	return nil
}
