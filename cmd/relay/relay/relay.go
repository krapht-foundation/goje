// Package relay is the server behind cmd/relay. It pairs two players in a
// room identified by a short code and forwards each player's binary messages
// to the other unchanged, without reading them. It knows nothing about games.
//
// The routes, the wire contract, the limits, and the deployment notes are in
// specs/relay-m16.md. Connections use the WebSocket subset of netlink/ws.
package relay

import (
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/krapht-foundation/goje/netlink/ws"
)

// Message types the relay sends, defined by specs/relay-m16.md. The netlink
// client decodes the same values.
const (
	msgWelcome    = 0x01
	msgPeerJoined = 0x02
	msgPeerLeft   = 0x03
	msgData       = 0x04
)

// codeAlphabet leaves out letters and digits that look alike: I, L, O, 0, 1.
const (
	codeAlphabet = "ABCDEFGHJKMNPQRSTUVWXYZ23456789"
	codeLen      = 6
)

// MaxMessageLimit is the largest Config.MaxMessage.
const MaxMessageLimit = 1 << 20

// Config holds the relay's limits. A zero field takes the default given in
// its comment. MaxConns, MaxConnsPerIP, OpenRate, and Strikes turn their limit
// off when negative, which cmd/relay sets for the flag value zero.
type Config struct {
	// MaxRooms bounds open rooms of both versions, including rooms waiting
	// for a guest; 256.
	MaxRooms int
	// Origins is the allow-list for browser Origin headers; empty allows all.
	// A request whose Origin is not on a non-empty list is refused with 403
	// before it is counted or struck. When the list is empty, a request that
	// carries any Origin header comes from a page of any site, and its address
	// is never struck, so that a page cannot get its visitors blocked.
	Origins []string
	// Idle closes a paired room after this long without a message; 30 s.
	Idle time.Duration
	// JoinWindow closes a room that no guest joined within it; 2 min.
	JoinWindow time.Duration
	// Rate is each connection's sustained limit in messages per second, with
	// bursts of up to one second's worth; 240.
	Rate int
	// MaxMessage is the largest message payload a client may send, in bytes;
	// 2048, and at most MaxMessageLimit, which a larger value is cut to. A v2 message adds a 9-byte
	// header to it.
	MaxMessage int
	// Rejoin holds a v2 player's slot for this long after its transport is
	// lost; 30 s.
	Rejoin time.Duration
	// MaxPending bounds /v2/resume connections that have not yet presented
	// their credential; 64.
	MaxPending int
	// ViewQueue bounds the messages waiting for a spectator; a spectator
	// that falls this far behind is disconnected; 64.
	ViewQueue int
	// MaxConns bounds open connections of all kinds; 8192. Negative is off.
	MaxConns int
	// MaxConnsPerIP bounds open connections from one client address; 8.
	// Negative is off.
	MaxConnsPerIP int
	// OpenRate is the rooms opened or matches begun per minute from one
	// client address; 20. Negative is off.
	OpenRate int
	// Strikes is the strikes within StrikeWindow that block an address; 20.
	// Negative is off.
	Strikes int
	// StrikeWindow is how long a strike counts; 10 min.
	StrikeWindow time.Duration
	// Ban is how long a blocked address is refused; 15 min.
	Ban time.Duration
	// Block lists networks that are always refused.
	Block []netip.Prefix
	// TrackMax bounds the addresses with counters; 65536.
	TrackMax int
	// ProxyHeader names the header in which a trusted proxy puts the client
	// address; empty uses the peer address.
	ProxyHeader string
	// MatchWait is how long a quick-match room waits for a partner; 60 s.
	MatchWait time.Duration
	// MatchSameAddress lets quick match seat two callers of one address in a
	// room and removes the cap of waiting rooms for an address. It is for
	// tests and single-host setups; with it off, one address cannot fill a
	// queue and then match itself.
	MatchSameAddress bool
	// LogAddr adds the address to the log lines of blocks and unblocks.
	LogAddr bool
	// Logger receives room events, never message contents; slog.Default().
	Logger *slog.Logger
}

func (c *Config) setDefaults() {
	if c.MaxRooms <= 0 {
		c.MaxRooms = 256
	}
	if c.Idle <= 0 {
		c.Idle = 30 * time.Second
	}
	if c.JoinWindow <= 0 {
		c.JoinWindow = 2 * time.Minute
	}
	if c.Rate <= 0 {
		c.Rate = 240
	}
	if c.MaxMessage <= 0 {
		c.MaxMessage = 2048
	}
	c.MaxMessage = min(c.MaxMessage, MaxMessageLimit)
	if c.Rejoin <= 0 {
		c.Rejoin = 30 * time.Second
	}
	if c.MaxPending <= 0 {
		c.MaxPending = 64
	}
	if c.ViewQueue <= 0 {
		c.ViewQueue = 64
	}
	c.MaxConns = orDefault(c.MaxConns, 8192)
	c.MaxConnsPerIP = orDefault(c.MaxConnsPerIP, 8)
	c.OpenRate = orDefault(c.OpenRate, 20)
	c.Strikes = orDefault(c.Strikes, 20)
	if c.StrikeWindow <= 0 {
		c.StrikeWindow = 10 * time.Minute
	}
	if c.Ban <= 0 {
		c.Ban = 15 * time.Minute
	}
	if c.TrackMax <= 0 {
		c.TrackMax = 65536
	}
	if c.MatchWait <= 0 {
		c.MatchWait = time.Minute
	}
	if c.Logger == nil {
		c.Logger = slog.Default()
	}
}

// orDefault maps zero to def and keeps a negative value, which means off.
func orDefault(v, def int) int {
	if v == 0 {
		return def
	}
	return v
}

// Server is the relay's HTTP handler. Use New to create one.
type Server struct {
	cfg   Config
	mux   *http.ServeMux
	start time.Time
	// keepAlive is keepAliveTimeout and resumeWait is resumeAuthTimeout; tests
	// shorten them.
	keepAlive, resumeWait time.Duration
	// refusalLogEvery is refusalLogEvery; tests shorten it.
	refusalLogEvery time.Duration

	addrs addrTable
	stats counters

	mu     sync.Mutex
	rooms  map[string]*room
	rooms2 map[string]*room2 // v2 rooms by invitation code
	views  map[string]*room2 // v2 rooms by spectator code
	tokens map[[tokenLen]byte]tokenRef
	// waiting lists the quick-match rooms that wait for a guest, by key,
	// oldest first.
	waiting map[string][]*room2
	// waitBy counts the waiting rooms of each host address key.
	waitBy map[netip.Addr]int
	// pending counts resume connections not yet authenticated.
	pending int
	closed  bool
}

// room is one match's meeting point. Fields other than the atomics are
// guarded by Server.mu.
type room struct {
	code string
	// conns[0] is the host and conns[1] the guest; each is set once, and the
	// guest before paired becomes true.
	conns  [2]*ws.Conn
	guest  bool // The guest slot is taken or being upgraded.
	closed bool
	timer  *time.Timer
	paired atomic.Bool
	// last is the time of the last forwarded message, as time since the
	// server started so the comparison is monotonic.
	last atomic.Int64
}

// New returns a relay with cfg's limits.
func New(cfg Config) *Server {
	cfg.setDefaults()
	s := &Server{
		cfg:       cfg,
		mux:       http.NewServeMux(),
		start:     time.Now(),
		keepAlive: keepAliveTimeout, resumeWait: resumeAuthTimeout, refusalLogEvery: refusalLogEvery,
		rooms:   map[string]*room{},
		rooms2:  map[string]*room2{},
		views:   map[string]*room2{},
		tokens:  map[[tokenLen]byte]tokenRef{},
		waiting: map[string][]*room2{}, waitBy: map[netip.Addr]int{},
	}
	s.addrs.m = map[netip.Addr]*addrEntry{}
	s.mux.HandleFunc("GET /new", s.handleNew)
	s.mux.HandleFunc("GET /join", s.handleJoin)
	s.mux.HandleFunc("GET /v2/new", s.handleNew2)
	s.mux.HandleFunc("GET /v2/join", s.handleJoin2)
	s.mux.HandleFunc("GET /v2/watch", s.handleWatch)
	s.mux.HandleFunc("GET /v2/resume", s.handleResume)
	s.mux.HandleFunc("GET /v2/match", s.handleMatch)
	cfg.Logger.Info("relay limits",
		"max_rooms", cfg.MaxRooms, "max_conns", max(cfg.MaxConns, 0),
		"max_conns_per_ip", max(cfg.MaxConnsPerIP, 0), "open_rate", max(cfg.OpenRate, 0),
		"strikes", max(cfg.Strikes, 0), "strike_window", cfg.StrikeWindow, "ban", cfg.Ban,
		"blocked_networks", len(cfg.Block), "track_max", cfg.TrackMax,
		"match_wait", cfg.MatchWait, "proxy_header", cfg.ProxyHeader, "log_addr", cfg.LogAddr)
	return s
}

// ServeHTTP routes GET /new, GET /join?room=CODE, the v2 routes of
// specs/relay-m18.md, and GET /v2/match?key=KEY of specs/relay-m51.md.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mux.ServeHTTP(w, r)
}

// Close closes every room and refuses new ones. The connections' goroutines
// return soon after. http.Server.Shutdown does not track upgraded
// connections, so a graceful shutdown calls both.
func (s *Server) Close() {
	s.mu.Lock()
	s.closed = true
	rooms := make([]*room, 0, len(s.rooms))
	for _, rm := range s.rooms {
		rooms = append(rooms, rm)
	}
	rooms2 := make([]*room2, 0, len(s.rooms2))
	for _, rm := range s.rooms2 {
		rooms2 = append(rooms2, rm)
	}
	s.mu.Unlock()
	// Rooms close in parallel, so a peer that never reads delays only its own
	// room, and the wait is bounded: a room still closing after it has its
	// connections closed, which ends the writes that hold it up.
	var wg sync.WaitGroup
	for _, rm := range rooms {
		wg.Go(func() { s.closeRoom(rm, -1, closeShutdown, "") })
	}
	for _, rm := range rooms2 {
		wg.Go(func() { s.closeRoom2(rm, closeShutdown, "") })
	}
	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(shutdownWait):
		var stuck []*ws.Conn
		s.mu.Lock()
		for _, rm := range s.rooms {
			stuck = append(stuck, rm.conns[:]...)
		}
		for _, rm := range s.rooms2 {
			stuck = append(stuck, rm.conns[:]...)
		}
		s.mu.Unlock()
		for _, c := range stuck {
			if c != nil {
				closeQuietly(c)
			}
		}
	}
}

const (
	// notifyTimeout bounds the write of a PeerLeft to a peer that may not read.
	notifyTimeout = 2 * time.Second
	// shutdownWait is how long Close waits for rooms to close politely.
	shutdownWait = 2 * time.Second
)

var (
	errClosed    = errors.New("relay: closed")
	errRoomsFull = errors.New("relay: no room available")
	// errTooManyWaiting is a caller's address having the most waiting rooms.
	errTooManyWaiting = errors.New("relay: too many waiting rooms for the address")
)

// fullLocked reports why a new room cannot be opened, or nil.
func (s *Server) fullLocked() error {
	switch {
	case s.closed:
		return errClosed
	case len(s.rooms)+len(s.rooms2) >= s.cfg.MaxRooms:
		return errRoomsFull
	}
	return nil
}

// refuseOpen answers a failed room reservation.
func (s *Server) refuseOpen(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, errRoomsFull):
		s.refuse(w, refMaxRooms, 0, "the relay is full")
	case errors.Is(err, errClosed):
		http.Error(w, "the relay is full", http.StatusServiceUnavailable)
	default:
		s.cfg.Logger.Error("room code", "err", err)
		http.Error(w, "no room code available", http.StatusServiceUnavailable)
	}
}

// upgradeFailed records a request that ws.Accept answered with an error.
// A failed handshake is a strike for a program, which can send a correct one.
func (s *Server) upgradeFailed(route string, err error, l *lease) {
	if violation(err) {
		l.strike()
	}
	s.countRefusal(refBadRequest, "route", route, "cause", reasonOf(err))
}

func (s *Server) wsOptions() ws.Options {
	// No read deadline: the room's timer closes idle and unjoined rooms.
	return ws.Options{Limit: s.cfg.MaxMessage, Origins: s.cfg.Origins}
}

func (s *Server) handleNew(w http.ResponseWriter, r *http.Request) {
	l := s.admit(w, r, true)
	if l == nil {
		return
	}
	defer l.release()
	s.mu.Lock()
	err := s.fullLocked()
	var code string
	if err == nil {
		code, err = s.newCodeLocked()
	}
	if err != nil {
		s.mu.Unlock()
		s.refuseOpen(w, err)
		return
	}
	// The room is reserved before the upgrade so the room count stays bounded,
	// but it cannot be joined until its host has a connection.
	rm := &room{code: code}
	s.rooms[code] = rm
	s.mu.Unlock()

	c, err := ws.Accept(w, r, s.wsOptions())
	if err != nil {
		s.upgradeFailed("new", err, l)
		s.closeRoom(rm, -1, closeNone, "upgrade failed")
		return
	}
	s.mu.Lock()
	if rm.closed {
		s.mu.Unlock()
		closeQuietly(c)
		return
	}
	// The Welcome is written under the lock so that a guest, who can only
	// learn the code from it, never finds the room without its host. A few
	// bytes on a fresh connection fit in the socket buffer, so the write does
	// not block other rooms.
	if err := c.WriteMessage(append([]byte{msgWelcome, 0}, code...)); err != nil {
		s.mu.Unlock()
		closeQuietly(c)
		s.closeRoom(rm, -1, closeNone, "welcome failed")
		return
	}
	rm.conns[0] = c
	rm.timer = time.AfterFunc(s.cfg.JoinWindow, func() { s.expire(rm) })
	s.mu.Unlock()
	s.stats.roomsOpened.Add(1)
	s.cfg.Logger.Info("room opened", "room", code)
	s.serve(rm, 0, l)
}

func (s *Server) handleJoin(w http.ResponseWriter, r *http.Request) {
	l := s.admit(w, r, false)
	if l == nil {
		return
	}
	defer l.release()
	code := strings.ToUpper(r.URL.Query().Get("room"))
	s.mu.Lock()
	rm := s.rooms[code]
	if rm == nil || rm.conns[0] == nil {
		s.mu.Unlock()
		l.strike()
		s.refuse(w, refNotFound, 0, "no such room")
		return
	}
	if rm.guest {
		s.mu.Unlock()
		l.strike()
		s.refuse(w, refTaken, 0, "the room is full")
		return
	}
	rm.guest = true
	s.mu.Unlock()

	c, err := ws.Accept(w, r, s.wsOptions())
	s.mu.Lock()
	if err != nil {
		rm.guest = false
		s.mu.Unlock()
		s.upgradeFailed("join", err, l)
		return
	}
	if rm.closed {
		s.mu.Unlock()
		closeQuietly(c)
		return
	}
	rm.conns[1] = c
	s.mu.Unlock()

	// The host's messages are forwarded only once paired is set, so the guest
	// receives its Welcome first. paired is set before PeerJoined goes out,
	// or a host that answers PeerJoined at once could have its first message
	// dropped as sent before pairing. The guest's messages are read only
	// after PeerJoined is written, so the host learns of the guest first.
	if err := c.WriteMessage(append([]byte{msgWelcome, 1}, code...)); err != nil {
		s.closeRoom(rm, -1, closeLost, "welcome failed")
		return
	}
	rm.last.Store(int64(time.Since(s.start)))
	rm.paired.Store(true)
	if err := rm.conns[0].WriteMessage([]byte{msgPeerJoined}); err != nil {
		s.closeRoom(rm, -1, closeLost, "host unreachable")
		return
	}
	s.mu.Lock()
	if !rm.closed {
		rm.timer.Reset(s.cfg.Idle)
	}
	s.mu.Unlock()
	s.cfg.Logger.Info("room paired", "room", code)
	s.serve(rm, 1, l)
}

// serve reads one player's messages and forwards them to the other until
// either connection fails or a limit is broken, then closes the room. It runs
// on the request's goroutine.
func (s *Server) serve(rm *room, slot int, l *lease) {
	c := rm.conns[slot]
	// The forwarded message is the data type followed by the payload, so the
	// payload is read directly after the type byte.
	buf := make([]byte, 1+s.cfg.MaxMessage)
	buf[0] = msgData
	rate := float64(s.cfg.Rate)
	tokens, last := rate, time.Now()
	leaver, kind, reason := slot, closeLeft, ""
	for {
		msg, err := c.ReadMessage(buf[1:])
		if err != nil {
			kind, reason = l.readFailed(err), reasonOf(err)
			break
		}
		if len(msg) == 0 {
			kind, reason = closeViolation, "empty message"
			l.strike()
			break
		}
		now := time.Now()
		tokens = min(rate, tokens+now.Sub(last).Seconds()*rate)
		last = now
		if tokens < 1 {
			kind, reason = closeViolation, "rate limit"
			l.strike()
			break
		}
		tokens--
		// Messages sent before the guest has joined have no recipient.
		if !rm.paired.Load() {
			continue
		}
		rm.last.Store(int64(time.Since(s.start)))
		if err := rm.conns[1-slot].WriteMessage(buf[:1+len(msg)]); err != nil {
			leaver, kind, reason = 1-slot, closeLost, reasonOf(err)
			break
		}
		s.stats.messages.Add(1)
		s.stats.bytes.Add(int64(len(msg)))
	}
	s.closeRoom(rm, leaver, kind, reason)
}

// expire runs from the room's timer. It closes a room that was not joined in
// time or has been idle, and otherwise rearms the timer for the rest of the
// idle period.
func (s *Server) expire(rm *room) {
	s.mu.Lock()
	if rm.closed {
		s.mu.Unlock()
		return
	}
	kind := closeJoinWindow
	if rm.paired.Load() {
		idle := time.Since(s.start) - time.Duration(rm.last.Load())
		if idle < s.cfg.Idle {
			rm.timer.Reset(s.cfg.Idle - idle)
			s.mu.Unlock()
			return
		}
		kind = closeIdle
	}
	s.mu.Unlock()
	s.closeRoom(rm, -1, kind, "")
}

// closeRoom removes a room and closes both connections. When a player left a
// paired room, the other player is told first. leaver is -1 when the relay
// closes the room itself. kind is closeNone for a room that never opened. cause
// refines kind in the log and may be empty.
func (s *Server) closeRoom(rm *room, leaver int, kind closeKind, cause string) {
	s.mu.Lock()
	if rm.closed {
		s.mu.Unlock()
		return
	}
	rm.closed = true
	delete(s.rooms, rm.code)
	if rm.timer != nil {
		rm.timer.Stop()
	}
	conns := rm.conns
	s.mu.Unlock()
	if kind != closeNone {
		s.stats.closed[kind].Add(1)
	}
	if leaver >= 0 && rm.paired.Load() {
		//nolint:errcheck // The room is closing; a peer that cannot be told is closed below.
		_ = conns[1-leaver].WriteMessageTimeout([]byte{msgPeerLeft}, notifyTimeout)
	}
	for _, c := range conns {
		if c != nil {
			closeQuietly(c)
		}
	}
	s.logRoomClosed(rm.code, kind, cause)
}

// logRoomClosed logs a closed room with the word that rooms_closed counts it
// under, and with the cause, such as a transport error class, when there is one.
func (s *Server) logRoomClosed(code string, kind closeKind, cause string) {
	if cause == "" {
		s.cfg.Logger.Info("room closed", "room", code, "reason", closeKindNames[kind])
		return
	}
	s.cfg.Logger.Info("room closed", "room", code, "reason", closeKindNames[kind], "cause", cause)
}

// newCodeLocked returns an unused room code. The caller holds s.mu.
func (s *Server) newCodeLocked() (string, error) {
	// With 31⁶ codes and at most a few hundred rooms, a collision is rare,
	// so a few attempts suffice.
	for range 8 {
		var b [codeLen]byte
		for i := range b {
			b[i] = codeAlphabet[randomIndex(len(codeAlphabet))]
		}
		// v1 codes, v2 invitation codes, and v2 spectator codes never collide.
		if code := string(b[:]); s.rooms[code] == nil && s.rooms2[code] == nil && s.views[code] == nil {
			return code, nil
		}
	}
	return "", fmt.Errorf("relay: no unused room code after 8 attempts with %d rooms",
		len(s.rooms)+len(s.rooms2))
}

// randomIndex returns a uniform random index below n, which is at most 256.
func randomIndex(n int) int {
	// Bytes at or above the largest multiple of n are rejected so that every
	// index is equally likely.
	limit := 256 - 256%n
	for {
		var b [1]byte
		_, _ = rand.Read(b[:]) // It never returns an error since Go 1.24.
		if int(b[0]) < limit {
			return int(b[0]) % n
		}
	}
}

func closeQuietly(c *ws.Conn) {
	//nolint:errcheck // The connection is being discarded; there is nothing to recover.
	_ = c.Close()
}
