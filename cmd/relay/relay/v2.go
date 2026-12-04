package relay

import (
	"crypto/rand"
	"encoding/binary"
	"errors"
	"math"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/krapht-foundation/goje/netlink/ws"
)

// Message types of the versioned room mode, defined by specs/relay-m18.md.
// Data (0x04) and PeerLeft (0x03) keep their v1 values; v2 Data carries an
// epoch. The netlink client decodes the same values.
const (
	msgWelcome2  = 0x05
	msgEpoch     = 0x06
	msgPaused    = 0x07
	msgWatcher   = 0x08
	msgView      = 0x09
	msgEnd       = 0x0A
	msgResume    = 0x0B
	msgKeepAlive = 0x0D
)

const (
	// tokenLen is the length of a resume credential.
	tokenLen = 32
	// headerLen is a v2 Data or View message's type byte and 8-byte epoch or
	// spectator id.
	headerLen = 9
	// keepAliveTimeout closes a v2 connection that sent nothing, not even a
	// keepalive, for this long. Clients send one every 5 seconds.
	keepAliveTimeout = 15 * time.Second
	// resumeAuthTimeout is how long a resume connection may take to present
	// its credential. A client sends it as its first message.
	resumeAuthTimeout = 5 * time.Second
	// watcherSlot is the spectator's slot in its Welcome.
	watcherSlot = 2
)

// room2 is a v2 room: two player slots that survive a transport loss, and one
// spectator seat. Fields other than out and last are guarded by Server.mu.
type room2 struct {
	code, view string
	// out[i] serializes writes to player i with the check of the epoch they
	// belong to, so a message from an old epoch never follows an Epoch
	// message. Lock order: out[0], out[1], then Server.mu.
	out [2]sync.Mutex
	// last is the time of the last forwarded Data, as time since the server
	// started.
	last atomic.Int64

	opened, closed bool
	// joined means the guest slot has been claimed by /v2/join.
	joined bool
	conns  [2]*ws.Conn
	tokens [2][tokenLen]byte
	// held[i] means player i lost its transport at lost[i] and its slot is
	// reserved for a resume.
	held     [2]bool
	lost     [2]time.Duration
	openedAt time.Duration
	// epoch counts pairings; live means both players are connected in it.
	epoch uint64
	live  bool
	// watching means the spectator seat is taken or being upgraded.
	watching bool
	watcher  *watcher
	watchGen uint64
	timer    *time.Timer
	// matchKey is the quick-match key while the room may be listed, and empty
	// for other rooms and for a match room whose host was lost. waiting means
	// the room is in Server.waiting.
	matchKey string
	waiting  bool
	// addr is the address key of the host of a quick-match room.
	addr netip.Addr
}

// watcher is a connected spectator. Its writer goroutine drains q, so a
// slow spectator never blocks a player; q is closed exactly once, by
// whoever detaches the watcher from its room under Server.mu.
type watcher struct {
	id      uint64
	c       *ws.Conn
	q       chan []byte
	evicted bool
}

type tokenRef struct {
	rm   *room2
	slot int
}

// note is a message to write to a connection once Server.mu is released.
type note struct {
	c   *ws.Conn
	msg []byte
}

func (s *Server) now() time.Duration { return time.Since(s.start) }

func (s *Server) wsOptions2() ws.Options {
	return ws.Options{
		Limit: headerLen + s.cfg.MaxMessage, ReadTimeout: s.keepAlive,
		Origins: s.cfg.Origins,
	}
}

// update runs f under Server.mu with both player write locks held, then
// writes the messages f returned in order. A failed write closes that
// connection, and its reader then treats the player as lost.
func (s *Server) update(rm *room2, f func() []note) {
	rm.out[0].Lock()
	defer rm.out[0].Unlock()
	rm.out[1].Lock()
	defer rm.out[1].Unlock()
	s.mu.Lock()
	notes := f()
	s.mu.Unlock()
	for _, n := range notes {
		if err := n.c.WriteMessage(n.msg); err != nil {
			closeQuietly(n.c)
		}
	}
}

func (s *Server) handleNew2(w http.ResponseWriter, r *http.Request) {
	l := s.admit(w, r, true)
	if l == nil {
		return
	}
	defer l.release()
	s.mu.Lock()
	rm, err := s.reserve2Locked("")
	s.mu.Unlock()
	if err != nil {
		s.refuseOpen(w, err)
		return
	}
	s.host2(w, r, l, rm)
}

// reserve2Locked reserves a room and its two codes before the upgrade, so the
// room count stays bounded, though nobody can reach the room until its host
// has a connection. The caller holds s.mu.
func (s *Server) reserve2Locked(key string) (*room2, error) {
	if err := s.fullLocked(); err != nil {
		return nil, err
	}
	rm := &room2{matchKey: key}
	code, err := s.newCodeLocked()
	if err != nil {
		return nil, err
	}
	rm.code = code
	s.rooms2[code] = rm // Reserved first, so the view code cannot equal it.
	rm.view, err = s.newCodeLocked()
	if err != nil {
		delete(s.rooms2, code)
		return nil, err
	}
	s.views[rm.view] = rm
	return rm, nil
}

// host2 upgrades the request of a reserved room's host and serves it.
func (s *Server) host2(w http.ResponseWriter, r *http.Request, l *lease, rm *room2) {
	c, err := ws.Accept(w, r, s.wsOptions2())
	if err != nil {
		s.upgradeFailed("v2/new", err, l)
		s.closeRoom2(rm, closeNone, "upgrade failed")
		return
	}
	s.mu.Lock()
	if rm.closed {
		s.mu.Unlock()
		closeQuietly(c)
		return
	}
	ok := s.openLocked(rm, c)
	s.mu.Unlock()
	s.serveHost(rm, c, l, ok)
}

// openLocked sends the host's Welcome and opens the reserved room. A
// quick-match room is listed as waiting. It reports whether the Welcome was
// written. The caller holds s.mu.
func (s *Server) openLocked(rm *room2, c *ws.Conn) bool {
	// As in v1, the Welcome is written under the lock: nobody can reach the
	// room before it is opened, and a few bytes fit in the socket buffer.
	rm.tokens[0] = newToken()
	if c.WriteMessage(welcome2(rm, 0)) != nil {
		return false
	}
	s.tokens[rm.tokens[0]] = tokenRef{rm, 0}
	rm.conns[0] = c
	rm.opened = true
	rm.openedAt = s.now()
	rm.timer = time.AfterFunc(s.cfg.JoinWindow, func() { s.expire2(rm) })
	if rm.matchKey != "" {
		rm.waiting = true
		s.waitBy[rm.addr]++
		s.waiting[rm.matchKey] = append(s.waiting[rm.matchKey], rm)
		s.rearmLocked(rm)
	}
	return true
}

// serveHost serves the host of a room that openLocked tried to open.
func (s *Server) serveHost(rm *room2, c *ws.Conn, l *lease, opened bool) {
	if !opened {
		closeQuietly(c)
		s.closeRoom2(rm, closeNone, "welcome failed")
		return
	}
	s.stats.roomsOpened.Add(1)
	s.cfg.Logger.Info("room opened", "room", rm.code, "version", 2)
	s.serve2(rm, 0, c, l)
}

func (s *Server) handleJoin2(w http.ResponseWriter, r *http.Request) {
	l := s.admit(w, r, false)
	if l == nil {
		return
	}
	defer l.release()
	code := strings.ToUpper(r.URL.Query().Get("room"))
	s.mu.Lock()
	rm := s.rooms2[code]
	if rm == nil || !rm.opened {
		s.mu.Unlock()
		l.strike()
		s.refuse(w, refNotFound, 0, "no such room")
		return
	}
	if rm.joined {
		s.mu.Unlock()
		l.strike()
		s.refuse(w, refTaken, 0, "the room is full")
		return
	}
	rm.joined = true
	s.unlistLocked(rm)
	s.mu.Unlock()
	s.guest2(w, r, l, rm)
}

// guest2 upgrades the request of a guest that has claimed rm's guest slot and
// serves it.
func (s *Server) guest2(w http.ResponseWriter, r *http.Request, l *lease, rm *room2) {
	c, err := ws.Accept(w, r, s.wsOptions2())
	if err != nil {
		s.mu.Lock()
		rm.joined = false
		s.relistLocked(rm)
		s.mu.Unlock()
		s.upgradeFailed("v2/join", err, l)
		return
	}
	s.seatGuest(rm, c, l, false)
}

// seatGuest seats an upgraded connection in rm's guest slot, which it has
// claimed, and serves it.
func (s *Server) seatGuest(rm *room2, c *ws.Conn, l *lease, match bool) {
	ok := false
	s.update(rm, func() []note {
		if rm.closed {
			return nil
		}
		ok = true
		rm.tokens[1] = newToken()
		s.tokens[rm.tokens[1]] = tokenRef{rm, 1}
		if match {
			// Counted before the callers are notified, so that a caller that has seen its match
			// also sees it in the statistics.
			s.stats.matchesMade.Add(1)
		}
		return s.attachLocked(rm, 1, c)
	})
	if !ok {
		sendLeftAndClose(c)
		return
	}
	s.cfg.Logger.Info("guest joined", "room", rm.code)
	s.serve2(rm, 1, c, l)
}

// validKey reports whether key is 1 to 64 characters of A-Z a-z 0-9 . _ - /.
func validKey(key string) bool {
	if key == "" || len(key) > 64 {
		return false
	}
	for _, c := range []byte(key) {
		ok := c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' ||
			c == '.' || c == '_' || c == '-' || c == '/'
		if !ok {
			return false
		}
	}
	return true
}

// maxWaitingPerAddr bounds the quick-match rooms that one address key holds
// waiting at once.
const maxWaitingPerAddr = 2

// matchableLocked returns the oldest room waiting for key that a caller from
// addr may join: one that has not outlived its wait and, unless the relay
// allows matches within one address, was not opened from addr. The caller
// holds s.mu.
func (s *Server) matchableLocked(key string, addr netip.Addr) *room2 {
	for _, rm := range s.waiting[key] {
		if s.now() >= rm.openedAt+s.cfg.MatchWait {
			continue // Left for its timer to close.
		}
		if rm.addr == addr && !s.cfg.MatchSameAddress {
			continue
		}
		return rm
	}
	return nil
}

// tooManyWaitingLocked reports whether addr already holds the most waiting
// rooms it may.
func (s *Server) tooManyWaitingLocked(addr netip.Addr) bool {
	return !s.cfg.MatchSameAddress && s.waitBy[addr] >= maxWaitingPerAddr
}

// handleMatch joins the oldest waiting room of the key, as /v2/join would, or
// opens a room that waits. The caller is upgraded first and then either seated
// or listed under one hold of the lock, so two callers that arrive together
// never both wait. A caller is never seated with a room opened from its own
// address, and an address holds at most maxWaitingPerAddr waiting rooms; both
// rules are off with Config.MatchSameAddress.
func (s *Server) handleMatch(w http.ResponseWriter, r *http.Request) {
	l := s.admit(w, r, true)
	if l == nil {
		return
	}
	defer l.release()
	key := r.URL.Query().Get("key")
	if !validKey(key) {
		s.refuse(w, refBadRequest, 0, "the key must be 1 to 64 characters of A-Z a-z 0-9 . _ - /")
		return
	}
	addr := l.e.key
	s.mu.Lock()
	var err error
	if s.matchableLocked(key, addr) == nil {
		if s.tooManyWaitingLocked(addr) {
			s.mu.Unlock()
			s.refuse(w, refConnsPerIP, time.Second, "too many waiting matches")
			return
		}
		err = s.fullLocked()
	}
	s.mu.Unlock()
	if err != nil {
		s.refuseOpen(w, err)
		return
	}
	c, err := ws.Accept(w, r, s.wsOptions2())
	if err != nil {
		s.upgradeFailed("v2/match", err, l)
		return
	}
	s.mu.Lock()
	if rm := s.matchableLocked(key, addr); rm != nil {
		rm.joined = true
		s.unlistLocked(rm)
		s.mu.Unlock()
		s.seatGuest(rm, c, l, true)
		return
	}
	var rm *room2
	if s.tooManyWaitingLocked(addr) {
		err = errTooManyWaiting
	} else {
		rm, err = s.reserve2Locked(key)
	}
	if err != nil {
		// The state changed after the checks before the upgrade.
		s.mu.Unlock()
		switch {
		case errors.Is(err, errRoomsFull):
			s.stats.refused[refMaxRooms].Add(1)
		case errors.Is(err, errTooManyWaiting):
			s.stats.refused[refConnsPerIP].Add(1)
		}
		sendLeftAndClose(c)
		return
	}
	rm.addr = addr
	ok := s.openLocked(rm, c)
	s.mu.Unlock()
	s.serveHost(rm, c, l, ok)
}

// unlistLocked stops a room waiting for a match.
func (s *Server) unlistLocked(rm *room2) {
	if !rm.waiting {
		return
	}
	rm.waiting = false
	s.waitBy[rm.addr]--
	if s.waitBy[rm.addr] <= 0 {
		delete(s.waitBy, rm.addr)
	}
	q := slices.DeleteFunc(s.waiting[rm.matchKey], func(o *room2) bool { return o == rm })
	if len(q) == 0 {
		delete(s.waiting, rm.matchKey)
	} else {
		s.waiting[rm.matchKey] = q
	}
}

// relistLocked puts a room whose claiming guest failed to upgrade back at the
// front of its queue, unless it no longer can wait.
func (s *Server) relistLocked(rm *room2) {
	if rm.matchKey == "" || rm.closed || rm.joined || rm.waiting || rm.conns[0] == nil ||
		s.now() >= rm.openedAt+s.cfg.MatchWait {
		return
	}
	rm.waiting = true
	s.waitBy[rm.addr]++
	s.waiting[rm.matchKey] = slices.Insert(s.waiting[rm.matchKey], 0, rm)
}

func (s *Server) handleResume(w http.ResponseWriter, r *http.Request) {
	l := s.admit(w, r, false)
	if l == nil {
		return
	}
	defer l.release()
	if !l.beginPending() {
		s.refuse(w, refConnsPerIP, time.Second, "too many pending resumes")
		return
	}
	s.mu.Lock()
	if s.closed || s.pending >= s.cfg.MaxPending {
		s.mu.Unlock()
		http.Error(w, "the relay is busy", http.StatusServiceUnavailable)
		return
	}
	s.pending++
	s.mu.Unlock()

	c, err := ws.Accept(w, r, s.wsOptions2())
	if err != nil {
		s.mu.Lock()
		s.pending--
		s.mu.Unlock()
		s.upgradeFailed("v2/resume", err, l)
		return
	}
	// A short read deadline bounds how long an unauthenticated connection
	// waits; the client sends its credential first.
	c.SetReadTimeout(s.resumeWait)
	msg, err := c.ReadMessage(make([]byte, 1+tokenLen))
	l.endPending()
	c.SetReadTimeout(s.keepAlive)
	s.mu.Lock()
	s.pending--
	var ref tokenRef
	if err == nil && len(msg) == 1+tokenLen && msg[0] == msgResume {
		ref = s.tokens[[tokenLen]byte(msg[1:])]
	}
	s.mu.Unlock()
	switch {
	case err != nil:
		// Closing before authenticating holds a pending slot for nothing.
		l.strike()
		s.cfg.Logger.Info("resume rejected", "reason", reasonOf(err))
		return
	case len(msg) != 1+tokenLen || msg[0] != msgResume:
		l.strike()
		s.cfg.Logger.Info("resume rejected", "err", "malformed credential")
		closeQuietly(c)
		return
	case ref.rm == nil:
		// Unknown, or its room has ended; never logged, as it is a credential.
		l.strike()
		s.cfg.Logger.Info("resume rejected", "err", "unknown credential")
		sendLeftAndClose(c)
		return
	}
	rm, slot := ref.rm, ref.slot
	ended, accepted := false, false
	s.update(rm, func() []note {
		switch {
		case rm.closed:
			ended = true
		case rm.conns[slot] == nil: // A connected player is never replaced.
			accepted = true
			return s.attachLocked(rm, slot, c)
		}
		return nil
	})
	switch {
	case ended:
		sendLeftAndClose(c)
	case !accepted:
		s.cfg.Logger.Info("resume rejected", "room", rm.code, "slot", slot, "err", "slot connected")
		closeQuietly(c)
	default:
		s.cfg.Logger.Info("player resumed", "room", rm.code, "slot", slot)
		s.serve2(rm, slot, c, l)
	}
}

// attachLocked seats c in slot and returns its Welcome, the spectator's
// presence, and the start of a new epoch when both players are now present.
func (s *Server) attachLocked(rm *room2, slot int, c *ws.Conn) []note {
	rm.conns[slot] = c
	rm.held[slot] = false
	notes := []note{{c, welcome2(rm, slot)}}
	if w := rm.watcher; w != nil {
		notes = append(notes, note{c, idMessage(msgWatcher, w.id)})
	}
	if rm.conns[0] != nil && rm.conns[1] != nil {
		rm.epoch++
		rm.live = true
		rm.last.Store(int64(s.now()))
		m := idMessage(msgEpoch, rm.epoch)
		notes = append(notes, note{rm.conns[0], m}, note{rm.conns[1], m})
		s.cfg.Logger.Info("room paired", "room", rm.code, "epoch", rm.epoch)
	}
	s.rearmLocked(rm)
	return notes
}

// serve2 reads one player's messages until the connection ends, then either
// ends the room or holds the player's slot for a resume.
func (s *Server) serve2(rm *room2, slot int, c *ws.Conn, l *lease) {
	buf := make([]byte, headerLen+s.cfg.MaxMessage)
	b := newBucket(s.cfg.Rate)
	terminal, kind, reason := true, closeLeft, ""
read:
	for {
		msg, err := c.ReadMessage(buf)
		if err != nil {
			terminal, kind, reason = closedOnPurpose(err), l.readFailed(err), reasonOf(err)
			break
		}
		if !b.take() {
			kind, reason = closeViolation, "rate limit"
			l.strike()
			break
		}
		switch {
		case len(msg) == 0:
			kind, reason = closeViolation, "empty message"
			l.strike()
			break read
		case msg[0] == msgData && len(msg) > headerLen:
			s.forward(rm, 1-slot, msg)
		case msg[0] == msgView && len(msg) > headerLen:
			if slot == 0 {
				s.view(rm, binary.BigEndian.Uint64(msg[1:headerLen]), msg[headerLen:])
			}
		case msg[0] == msgKeepAlive && len(msg) == 1:
			rm.out[slot].Lock()
			err := c.WriteMessage(msg)
			rm.out[slot].Unlock()
			if err != nil {
				closeQuietly(c)
			}
		case msg[0] == msgEnd && len(msg) == 1:
			reason = "ended"
			break read
		default:
			kind, reason = closeViolation, "protocol violation"
			l.strike()
			break read
		}
	}
	if terminal {
		s.closeRoom2(rm, kind, reason)
		return
	}
	held := false
	s.update(rm, func() []note {
		if rm.closed || rm.conns[slot] != c {
			return nil
		}
		held = true
		s.unlistLocked(rm)
		rm.matchKey = "" // A host that was lost is not matched again.
		rm.conns[slot] = nil
		rm.held[slot] = true
		rm.lost[slot] = s.now()
		var notes []note
		if rm.live {
			rm.live = false
			if o := rm.conns[1-slot]; o != nil {
				notes = append(notes, note{o, []byte{msgPaused}})
			}
		}
		s.rearmLocked(rm)
		return notes
	})
	if held {
		s.cfg.Logger.Info("player lost", "room", rm.code, "slot", slot, "reason", reason)
	}
}

// closedOnPurpose reports whether a read error ends the room rather than
// reserving the slot: a normal close frame (1000), which netlink sends on
// Close, or a frame outside the WebSocket subset. Other close codes, such as
// 1001 from a client whose read failed and 4000 from netlink after it lost
// the relay, and network errors and timeouts are transport loss.
func closedOnPurpose(err error) bool {
	if ce, ok := errors.AsType[*ws.CloseError](err); ok {
		return ce.Code == 1000
	}
	return errors.Is(err, ws.ErrTooBig) || errors.Is(err, ws.ErrProtocol)
}

// forward writes a Data message to player to when it belongs to the current
// live epoch and drops it otherwise.
func (s *Server) forward(rm *room2, to int, msg []byte) {
	epoch := binary.BigEndian.Uint64(msg[1:headerLen])
	rm.out[to].Lock()
	defer rm.out[to].Unlock()
	s.mu.Lock()
	c := rm.conns[to]
	ok := rm.live && epoch == rm.epoch && c != nil
	s.mu.Unlock()
	if !ok {
		return
	}
	rm.last.Store(int64(s.now()))
	if err := c.WriteMessage(msg); err != nil {
		closeQuietly(c)
		return
	}
	s.stats.messages.Add(1)
	s.stats.bytes.Add(int64(len(msg) - headerLen))
}

// view queues a host's view payload for the spectator with that id. A full
// queue evicts the spectator rather than wait for it.
func (s *Server) view(rm *room2, id uint64, payload []byte) {
	s.mu.Lock()
	w := rm.watcher
	evict := w != nil && w.id == id && !w.enqueueLocked(append([]byte{msgView}, payload...))
	s.mu.Unlock()
	if evict {
		closeQuietly(w.c)
	}
}

// enqueueLocked queues msg without blocking and reports whether it fit. A
// spectator that did not fit is evicted and receives nothing more.
func (w *watcher) enqueueLocked(msg []byte) bool {
	if w.evicted {
		return true
	}
	select {
	case w.q <- msg:
		return true
	default:
		w.evicted = true
		return false
	}
}

// write drains the spectator's queue until it is closed, then closes the
// connection.
func (w *watcher) write() {
	ok := true
	for msg := range w.q {
		if ok && w.c.WriteMessage(msg) != nil {
			ok = false
			closeQuietly(w.c)
		}
	}
	closeQuietly(w.c)
}

func (s *Server) handleWatch(w http.ResponseWriter, r *http.Request) {
	l := s.admit(w, r, false)
	if l == nil {
		return
	}
	defer l.release()
	view := strings.ToUpper(r.URL.Query().Get("room"))
	s.mu.Lock()
	rm := s.views[view]
	if rm == nil || !rm.opened {
		s.mu.Unlock()
		l.strike()
		s.refuse(w, refNotFound, 0, "no such room")
		return
	}
	if rm.watching {
		s.mu.Unlock()
		l.strike()
		s.refuse(w, refTaken, 0, "the room already has a spectator")
		return
	}
	rm.watching = true
	s.mu.Unlock()

	c, err := ws.Accept(w, r, s.wsOptions2())
	if err != nil {
		s.mu.Lock()
		rm.watching = false
		s.mu.Unlock()
		s.upgradeFailed("v2/watch", err, l)
		return
	}
	wt := &watcher{c: c, q: make(chan []byte, s.cfg.ViewQueue)}
	ok := false
	s.update(rm, func() []note {
		if rm.closed {
			return nil
		}
		ok = true
		rm.watchGen++
		wt.id = rm.watchGen
		rm.watcher = wt
		wt.q <- append([]byte{msgWelcome2, watcherSlot}, rm.view...)
		return s.toPlayersLocked(rm, idMessage(msgWatcher, wt.id))
	})
	if !ok {
		sendLeftAndClose(c)
		return
	}
	go wt.write()
	s.cfg.Logger.Info("spectator joined", "room", rm.code)

	buf := make([]byte, 1)
	b := newBucket(s.cfg.Rate)
	reason := "read-only spectator sent a message"
	for {
		msg, err := c.ReadMessage(buf)
		if err != nil {
			if violation(err) {
				l.strike()
			}
			reason = reasonOf(err)
			break
		}
		if !b.take() {
			reason = "rate limit"
			l.strike()
			break
		}
		if len(msg) != 1 || msg[0] != msgKeepAlive {
			l.strike()
			break
		}
		s.mu.Lock()
		evict := rm.watcher == wt && !wt.enqueueLocked([]byte{msgKeepAlive})
		s.mu.Unlock()
		if evict {
			closeQuietly(c)
		}
	}
	detached := false
	s.update(rm, func() []note {
		if rm.watcher != wt {
			return nil
		}
		detached = true
		rm.watcher = nil
		rm.watching = false
		close(wt.q)
		return s.toPlayersLocked(rm, idMessage(msgWatcher, 0))
	})
	if detached {
		// The room still runs; a spectator that broke the contract is dropped
		// even though its queue still holds messages.
		closeQuietly(c)
		s.cfg.Logger.Info("spectator left", "room", rm.code, "reason", reason)
	}
}

func (s *Server) toPlayersLocked(rm *room2, msg []byte) []note {
	var notes []note
	for _, c := range rm.conns {
		if c != nil {
			notes = append(notes, note{c, msg})
		}
	}
	return notes
}

// expire2 runs from the room's timer. It ends a room past its deadline and
// otherwise rearms the timer.
func (s *Server) expire2(rm *room2) {
	s.mu.Lock()
	if rm.closed {
		s.mu.Unlock()
		return
	}
	now := s.now()
	if d := s.deadlineLocked(rm) - now; d > 0 {
		rm.timer.Reset(d)
		s.mu.Unlock()
		return
	}
	kind := closeIdle
	if rm.epoch == 0 {
		kind = closeJoinWindow
	}
	for i, held := range rm.held {
		if held && now >= rm.lost[i]+s.cfg.Rejoin {
			kind = closeRejoin
		}
	}
	s.mu.Unlock()
	s.closeRoom2(rm, kind, "expired")
}

// deadlineLocked is when the room expires: the join window before the first
// pairing, the idle period while live, and the earliest held slot's resume
// window.
func (s *Server) deadlineLocked(rm *room2) time.Duration {
	d := time.Duration(math.MaxInt64)
	switch {
	case rm.epoch == 0:
		d = rm.openedAt + s.cfg.JoinWindow
	case rm.live:
		d = time.Duration(rm.last.Load()) + s.cfg.Idle
	}
	if rm.waiting {
		d = min(d, rm.openedAt+s.cfg.MatchWait)
	}
	for i, held := range rm.held {
		if held {
			d = min(d, rm.lost[i]+s.cfg.Rejoin)
		}
	}
	return d
}

func (s *Server) rearmLocked(rm *room2) {
	if rm.timer != nil {
		rm.timer.Reset(max(0, s.deadlineLocked(rm)-s.now()))
	}
}

// closeRoom2 ends a room: every connected player and the spectator receive
// PeerLeft, the spectator after the views already queued for it, and all
// credentials stop working.
func (s *Server) closeRoom2(rm *room2, kind closeKind, reason string) {
	rm.out[0].Lock()
	defer rm.out[0].Unlock()
	rm.out[1].Lock()
	defer rm.out[1].Unlock()
	s.mu.Lock()
	if rm.closed {
		s.mu.Unlock()
		return
	}
	rm.closed = true
	s.unlistLocked(rm)
	delete(s.rooms2, rm.code)
	delete(s.views, rm.view)
	for _, t := range rm.tokens {
		if t != ([tokenLen]byte{}) {
			delete(s.tokens, t)
		}
	}
	if rm.timer != nil {
		rm.timer.Stop()
	}
	conns := rm.conns
	w := rm.watcher
	rm.watcher = nil
	evict := false
	if w != nil {
		evict = !w.enqueueLocked([]byte{msgPeerLeft})
		close(w.q)
	}
	s.mu.Unlock()
	if kind != closeNone {
		s.stats.closed[kind].Add(1)
	}
	if evict {
		closeQuietly(w.c)
	}
	for _, c := range conns {
		if c != nil {
			sendLeftAndClose(c)
		}
	}
	s.cfg.Logger.Info("room closed", "room", rm.code, "reason", reason)
}

func sendLeftAndClose(c *ws.Conn) {
	//nolint:errcheck // The connection is closed next either way.
	_ = c.WriteMessageTimeout([]byte{msgPeerLeft}, notifyTimeout)
	closeQuietly(c)
}

func welcome2(rm *room2, slot int) []byte {
	m := append([]byte{msgWelcome2, "\x00\x01"[slot]}, rm.code...)
	m = append(m, rm.view...)
	return append(m, rm.tokens[slot][:]...)
}

func idMessage(typ byte, v uint64) []byte {
	return binary.BigEndian.AppendUint64([]byte{typ}, v)
}

func newToken() (t [tokenLen]byte) {
	_, _ = rand.Read(t[:]) // It never returns an error since Go 1.24.
	return t
}

// bucket is a connection's token-bucket rate limit, holding one second's
// worth of messages.
type bucket struct {
	rate, tokens float64
	last         time.Time
}

func newBucket(rate int) bucket {
	return bucket{rate: float64(rate), tokens: float64(rate), last: time.Now()}
}

// take spends one token and reports whether there was one.
func (b *bucket) take() bool {
	now := time.Now()
	b.tokens = min(b.rate, b.tokens+now.Sub(b.last).Seconds()*b.rate)
	b.last = now
	if b.tokens < 1 {
		return false
	}
	b.tokens--
	return true
}
