package relay

import (
	"container/list"
	"errors"
	"io"
	"math"
	"net"
	"net/http"
	"net/netip"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/krapht-foundation/goje/netlink/ws"
)

// refusal is why a request was turned away. Each has a counter in the admin
// view, and the first five are the limits of specs/relay-m51.md.
type refusal uint8

const (
	refMaxRooms refusal = iota
	refMaxConns
	refConnsPerIP
	refOpenRate
	refBlocked
	refBadRequest
	refNotFound
	refTaken
	numRefusals
)

var refusalStatus = [numRefusals]int{
	http.StatusServiceUnavailable, http.StatusServiceUnavailable, http.StatusTooManyRequests,
	http.StatusTooManyRequests, http.StatusForbidden, http.StatusBadRequest,
	http.StatusNotFound, http.StatusConflict,
}

// refusalNames are the keys of refused in /stats, and the reason of a logged
// refusal.
var refusalNames = [numRefusals]string{
	"max_rooms",
	"max_conns",
	"conns_per_ip",
	"open_rate",
	"blocked",
	"bad_request",
	"not_found",
	"taken",
}

// refusalLogEvery is the shortest time between two log lines for one reason.
const refusalLogEvery = 10 * time.Second

// countRefusal counts a refusal and, for the first of a reason in
// refusalLogEvery, logs it with the number of refusals of that reason since the
// last line. One client can therefore make at most one line per reason per
// interval, and the check is two atomic operations without a lock. attrs are
// added to the line.
func (s *Server) countRefusal(why refusal, attrs ...any) {
	s.stats.refused[why].Add(1)
	l := &s.stats.refusalLog[why]
	now := int64(s.now()) + 1
	last := l.last.Load()
	if last != 0 && now-last < int64(s.refusalLogEvery) || !l.last.CompareAndSwap(last, now) {
		l.suppressed.Add(1)
		return
	}
	attrs = append([]any{"reason", refusalNames[why]}, attrs...)
	if n := l.suppressed.Swap(0); n > 0 {
		attrs = append(attrs, "suppressed", n)
	}
	s.cfg.Logger.Info("request refused", attrs...)
}

// refuse counts a refusal and answers it. A positive retry adds Retry-After.
func (s *Server) refuse(w http.ResponseWriter, why refusal, retry time.Duration, msg string) {
	s.countRefusal(why)
	// A refused client must not keep its socket for further requests.
	w.Header().Set("Connection", "close")
	if retry > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(retry.Seconds()))))
	}
	http.Error(w, msg, refusalStatus[why])
}

// addrTable holds the counters of each client address. It is bounded by
// Config.TrackMax. Its lock is a leaf: nothing else is locked while it is held.
type addrTable struct {
	mu sync.Mutex
	m  map[netip.Addr]*addrEntry
	// idle lists the entries with no open connection and no block, least
	// recently seen first. Only these can be forgotten.
	idle    list.List
	conns   int
	blocked int
}

type addrEntry struct {
	key   netip.Addr
	conns int
	// pending counts the open resume connections that have not authenticated.
	pending int
	// tokens is the open-rate bucket as of refilled, in time since the start.
	tokens, refilled float64
	strikes          []time.Duration
	blocked          bool
	until            time.Duration
	elem             *list.Element // In idle, or nil.
}

// lease is one admitted connection. release must run exactly once, when the
// connection's handler returns.
type lease struct {
	s *Server
	e *addrEntry
	// lenient means the request came from a browser page that any origin may
	// load, whose visitor must not be struck for what the page makes it do.
	lenient bool
	pending bool // The lease holds one of the address's pending resumes.
}

// maxPendingPerAddr bounds the resume connections of one address that have
// not yet presented their credential.
const maxPendingPerAddr = 2

// clientAddr is the address of the request's client: the last value of the
// proxy header when it is configured and holds an address, otherwise the peer.
func (s *Server) clientAddr(r *http.Request) netip.Addr {
	if h := s.cfg.ProxyHeader; h != "" {
		if v := r.Header.Values(h); len(v) > 0 {
			last := v[len(v)-1]
			last = strings.TrimSpace(last[strings.LastIndexByte(last, ',')+1:])
			if a, err := netip.ParseAddr(last); err == nil {
				return a.WithZone("").Unmap()
			}
		}
	}
	if ap, err := netip.ParseAddrPort(r.RemoteAddr); err == nil {
		return ap.Addr().WithZone("").Unmap()
	}
	return netip.Addr{} // A peer without an IP address, such as a Unix socket, shares one entry.
}

// addrKey is the table key: an IPv4 address, or the /64 prefix of an IPv6 one.
func addrKey(a netip.Addr) netip.Addr {
	if a.Is6() {
		return netip.PrefixFrom(a, 64).Masked().Addr()
	}
	return a
}

// admit applies the static blocks and the per-address limits to a request
// before its upgrade. On refusal it has answered and returns nil. opens is true
// for the routes that open a room or begin a match.
func (s *Server) admit(w http.ResponseWriter, r *http.Request, opens bool) *lease {
	origin := r.Header.Get("Origin")
	if origin != "" && len(s.cfg.Origins) > 0 && !slices.Contains(s.cfg.Origins, origin) {
		// Checked before anything is looked up or counted, so a page on another
		// site can neither strike a visitor nor spend its open-rate tokens.
		s.countRefusal(refBadRequest, "cause", "origin")
		w.Header().Set("Connection", "close")
		http.Error(w, "origin not allowed", http.StatusForbidden)
		return nil
	}
	l, why, retry := s.lease(s.clientAddr(r), opens)
	if l != nil {
		l.lenient = origin != "" && len(s.cfg.Origins) == 0
	}
	if l == nil {
		msgs := [numRefusals]string{
			refMaxConns: "the relay is full", refConnsPerIP: "too many connections",
			refOpenRate: "too many rooms opened", refBlocked: "blocked",
		}
		s.refuse(w, why, retry, msgs[why])
	}
	return l
}

func (s *Server) lease(raw netip.Addr, opens bool) (l *lease, why refusal, retry time.Duration) {
	for _, p := range s.cfg.Block {
		if p.Contains(raw) {
			return nil, refBlocked, s.cfg.Ban
		}
	}
	key := addrKey(raw)
	t := &s.addrs
	t.mu.Lock()
	defer t.mu.Unlock()
	now := s.now()
	e := t.m[key]
	switch {
	case e != nil:
		if e.elem != nil {
			t.idle.MoveToBack(e.elem)
		}
	case len(t.m) < s.cfg.TrackMax || t.forgetLocked():
		e = &addrEntry{key: key, tokens: float64(s.cfg.OpenRate), refilled: now.Seconds()}
		e.elem = t.idle.PushBack(e)
		t.m[key] = e
	default:
		return nil, refMaxConns, 5 * time.Second
	}
	switch {
	case e.blocked:
		return nil, refBlocked, e.until - now
	case s.cfg.MaxConns > 0 && t.conns >= s.cfg.MaxConns:
		return nil, refMaxConns, 5 * time.Second
	case s.cfg.MaxConnsPerIP > 0 && e.conns >= s.cfg.MaxConnsPerIP:
		return nil, refConnsPerIP, time.Second
	}
	if opens && s.cfg.OpenRate > 0 {
		perSec := float64(s.cfg.OpenRate) / 60
		e.tokens = min(float64(s.cfg.OpenRate), e.tokens+(now.Seconds()-e.refilled)*perSec)
		e.refilled = now.Seconds()
		if e.tokens < 1 {
			return nil, refOpenRate, time.Duration((1 - e.tokens) / perSec * float64(time.Second))
		}
		e.tokens--
	}
	e.conns++
	t.conns++
	if e.elem != nil {
		t.idle.Remove(e.elem)
		e.elem = nil
	}
	return &lease{s: s, e: e}, 0, 0
}

// forgetLocked drops the least recently seen idle address and reports whether
// there was one.
func (t *addrTable) forgetLocked() bool {
	front := t.idle.Front()
	if front == nil {
		return false
	}
	e, ok := t.idle.Remove(front).(*addrEntry)
	if ok {
		delete(t.m, e.key)
	}
	return true
}

func (l *lease) release() {
	t := &l.s.addrs
	t.mu.Lock()
	defer t.mu.Unlock()
	t.conns--
	if l.pending {
		l.e.pending--
	}
	l.e.conns--
	if l.e.conns == 0 && !l.e.blocked {
		l.e.elem = t.idle.PushBack(l.e)
	}
}

// beginPending reserves one of the address's pending resumes and reports
// whether there was one.
func (l *lease) beginPending() bool {
	t := &l.s.addrs
	t.mu.Lock()
	defer t.mu.Unlock()
	if l.e.pending >= maxPendingPerAddr {
		return false
	}
	l.e.pending++
	l.pending = true
	return true
}

// endPending gives the pending resume back once the connection has presented
// its credential or failed to.
func (l *lease) endPending() {
	t := &l.s.addrs
	t.mu.Lock()
	defer t.mu.Unlock()
	if l.pending {
		l.pending = false
		l.e.pending--
	}
}

// strike counts a strike against the lease's address and blocks the address
// when it reaches Config.Strikes within Config.StrikeWindow.
func (l *lease) strike() {
	s, e := l.s, l.e
	if s.cfg.Strikes <= 0 || l.lenient {
		return
	}
	t := &s.addrs
	t.mu.Lock()
	defer t.mu.Unlock()
	if e.blocked {
		return
	}
	now := s.now()
	old := 0
	for old < len(e.strikes) && e.strikes[old] < now-s.cfg.StrikeWindow {
		old++
	}
	e.strikes = append(append(e.strikes[:0], e.strikes[old:]...), now)
	if len(e.strikes) < s.cfg.Strikes {
		return
	}
	n := len(e.strikes)
	e.strikes, e.blocked, e.until = nil, true, now+s.cfg.Ban
	t.blocked++
	time.AfterFunc(s.cfg.Ban, func() { s.unblock(e) })
	attrs := []any{"strikes", n}
	if s.cfg.LogAddr {
		attrs = append(attrs, "addr", e.key)
	}
	s.cfg.Logger.Info("address blocked", attrs...)
}

func (s *Server) unblock(e *addrEntry) {
	t := &s.addrs
	t.mu.Lock()
	defer t.mu.Unlock()
	if !e.blocked {
		return
	}
	e.blocked = false
	t.blocked--
	if e.conns == 0 {
		e.elem = t.idle.PushBack(e)
	}
	var attrs []any
	if s.cfg.LogAddr {
		attrs = append(attrs, "addr", e.key)
	}
	s.cfg.Logger.Info("address unblocked", attrs...)
}

// readFailed classifies a failed read and strikes for a break of the wire
// contract: a message that is oversized or outside the WebSocket subset.
func (l *lease) readFailed(err error) closeKind {
	switch {
	case violation(err):
		l.strike()
		return closeViolation
	case errors.Is(err, ws.ErrClosed):
		return closeLeft
	}
	return closeLost
}

func violation(err error) bool {
	return errors.Is(err, ws.ErrTooBig) || errors.Is(err, ws.ErrProtocol)
}

// reasonOf names why a connection failed without quoting the error, whose
// text holds both network addresses of a failed read or write.
func reasonOf(err error) string {
	switch {
	case err == nil:
		return "none"
	case errors.Is(err, ws.ErrClosed):
		return "closed"
	case violation(err):
		return "violation"
	case errors.Is(err, os.ErrDeadlineExceeded):
		return "timeout"
	case errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF):
		return "eof"
	case errors.Is(err, syscall.ECONNRESET),
		errors.Is(err, syscall.EPIPE),
		errors.Is(err, net.ErrClosed):
		return "reset"
	}
	return "other"
}
