package relay

import (
	"encoding/json"
	"net/http"
	"runtime"
	"sync/atomic"
)

// closeKind is why a room ended, for the counters of the admin view.
// closeNone is for a room that never opened and is not counted.
type closeKind uint8

const (
	closeNone closeKind = iota
	closeLeft
	closeLost
	closeIdle
	closeJoinWindow
	closeRejoin
	closeShutdown
	closeViolation
	numCloseKinds
)

// closeKindNames are the words of the log's reason for a closed room. Apart
// from none, they are the keys of rooms_closed, so a log line and a counter
// name the same event with the same word.
var closeKindNames = [numCloseKinds]string{
	"none", "left", "lost", "idle", "join_window", "rejoin", "shutdown", "violation",
}

// counters are the totals since the start. They are atomics so that counting a
// forwarded message takes no lock and allocates nothing.
type counters struct {
	roomsOpened, matchesMade, messages, bytes atomic.Int64
	closed                                    [numCloseKinds]atomic.Int64
	refused                                   [numRefusals]atomic.Int64
	// refusalLog rate-limits the log line of each refusal reason.
	refusalLog [numRefusals]struct {
		// last is 1 plus the time of the last logged line, or 0 for none.
		last atomic.Int64
		// suppressed counts the refusals since that line.
		suppressed atomic.Int64
	}
}

// statsView is the JSON of GET /stats. It holds no message, token, room code,
// or client address. BytesForwarded counts message payloads, not headers.
type statsView struct {
	Uptime            int64 `json:"uptime_seconds"`
	Rooms             int   `json:"rooms"`
	Waiting           int   `json:"waiting"`
	Connections       int   `json:"connections"`
	Spectators        int   `json:"spectators"`
	PendingResumes    int   `json:"pending_resumes"`
	TrackedAddresses  int   `json:"tracked_addresses"`
	BlockedAddresses  int   `json:"blocked_addresses"`
	Goroutines        int   `json:"goroutines"`
	RoomsOpened       int64 `json:"rooms_opened"`
	MatchesMade       int64 `json:"matches_made"`
	MessagesForwarded int64 `json:"messages_forwarded"`
	BytesForwarded    int64 `json:"bytes_forwarded"`
	RoomsClosed       struct {
		Left       int64 `json:"left"`
		Lost       int64 `json:"lost"`
		Idle       int64 `json:"idle"`
		JoinWindow int64 `json:"join_window"`
		Rejoin     int64 `json:"rejoin"`
		Shutdown   int64 `json:"shutdown"`
		Violation  int64 `json:"violation"`
	} `json:"rooms_closed"`
	Refused struct {
		MaxRooms   int64 `json:"max_rooms"`
		MaxConns   int64 `json:"max_conns"`
		ConnsPerIP int64 `json:"conns_per_ip"`
		OpenRate   int64 `json:"open_rate"`
		Blocked    int64 `json:"blocked"`
		BadRequest int64 `json:"bad_request"`
		NotFound   int64 `json:"not_found"`
		Taken      int64 `json:"taken"`
	} `json:"refused"`
}

// AdminHandler serves GET /healthz and GET /stats of specs/relay-m51.md. It
// has no authentication, so the caller binds it to a private address.
func (s *Server) AdminHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		s.mu.Lock()
		closed := s.closed
		s.mu.Unlock()
		if closed {
			http.Error(w, "shutting down", http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte("ok")) //nolint:errcheck // The client may be gone.
	})
	mux.HandleFunc("GET /stats", func(w http.ResponseWriter, _ *http.Request) {
		v := s.statsView()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(&v) //nolint:errcheck // The client may be gone.
	})
	return mux
}

func (s *Server) statsView() statsView {
	var v statsView
	v.Uptime = int64(s.now().Seconds())
	s.mu.Lock()
	v.Rooms = len(s.rooms) + len(s.rooms2)
	for _, q := range s.waiting {
		v.Waiting += len(q)
	}
	for _, rm := range s.rooms2 {
		if rm.watcher != nil {
			v.Spectators++
		}
	}
	v.PendingResumes = s.pending
	s.mu.Unlock()
	s.addrs.mu.Lock()
	v.Connections, v.TrackedAddresses, v.BlockedAddresses = s.addrs.conns, len(
		s.addrs.m,
	), s.addrs.blocked
	s.addrs.mu.Unlock()
	v.Goroutines = runtime.NumGoroutine()
	c := &s.stats
	v.RoomsOpened, v.MatchesMade = c.roomsOpened.Load(), c.matchesMade.Load()
	v.MessagesForwarded, v.BytesForwarded = c.messages.Load(), c.bytes.Load()
	rc := &v.RoomsClosed
	rc.Left, rc.Lost, rc.Idle = c.closed[closeLeft].Load(), c.closed[closeLost].Load(), c.closed[closeIdle].Load()
	rc.JoinWindow, rc.Rejoin = c.closed[closeJoinWindow].Load(), c.closed[closeRejoin].Load()
	rc.Shutdown, rc.Violation = c.closed[closeShutdown].Load(), c.closed[closeViolation].Load()
	rf := &v.Refused
	rf.MaxRooms, rf.MaxConns, rf.ConnsPerIP = c.refused[refMaxRooms].Load(), c.refused[refMaxConns].Load(), c.refused[refConnsPerIP].Load()
	rf.OpenRate, rf.Blocked, rf.BadRequest = c.refused[refOpenRate].Load(), c.refused[refBlocked].Load(), c.refused[refBadRequest].Load()
	rf.NotFound, rf.Taken = c.refused[refNotFound].Load(), c.refused[refTaken].Load()
	return v
}
