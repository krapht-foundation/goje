package relay

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/krapht-foundation/goje/netlink/ws"
)

// proxyHeader is the header through which tests choose their client address.
const proxyHeader = "X-Client-Addr"

func asOpts(ip string) ws.Options {
	o := clientOpts
	o.Header = http.Header{proxyHeader: {ip}}
	return o
}

// dialAs dials url as the client address ip. The relay must have been started
// with ProxyHeader set to proxyHeader.
func dialAs(tb testing.TB, url, ip string) (*ws.Conn, error) {
	tb.Helper()
	c, err := ws.Dial(context.Background(), url, asOpts(ip))
	if err == nil {
		tb.Cleanup(func() { c.Close() })
	}
	return c, err
}

func mustDialAs(tb testing.TB, url, ip string) *ws.Conn {
	tb.Helper()
	c, err := dialAs(tb, url, ip)
	if err != nil {
		tb.Fatal(err)
	}
	return c
}

// hostAs opens a v1 room as ip.
func hostAs(tb testing.TB, r testRelay, ip string) (c *ws.Conn, code string) {
	tb.Helper()
	c = mustDialAs(tb, r.url+"/new", ip)
	return c, string(read(tb, c)[2:])
}

// host2As opens a v2 room as ip.
func host2As(tb testing.TB, r testRelay, ip string) (c *ws.Conn, code, view string) {
	tb.Helper()
	c = mustDialAs(tb, r.url+"/v2/new", ip)
	w := read(tb, c)
	return c, string(w[2:8]), string(w[8:14])
}

// get sends a plain GET without upgrade headers as ip and returns the status
// and Retry-After. A request that the relay admits answers 400 or 404, and a
// refusal by a limit answers its own status.
func get(tb testing.TB, url, ip string) (code int, retry string) {
	tb.Helper()
	return getWith(tb, url, ip, "")
}

// peek is get from a browser page, with an Origin header. The relay never
// strikes such a request when it has no origin allow-list, so tests use it to
// probe an address without changing its strikes.
func peek(tb testing.TB, url, ip string) (code int, retry string) {
	tb.Helper()
	return getWith(tb, url, ip, "https://page.example")
}

func getWith(tb testing.TB, url, ip, origin string) (code int, retry string) {
	tb.Helper()
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet,
		strings.Replace(url, "ws:", "http:", 1), http.NoBody)
	if err != nil {
		tb.Fatal(err)
	}
	req.Header.Set(proxyHeader, ip)
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		tb.Fatal(err)
	}
	resp.Body.Close()
	return resp.StatusCode, resp.Header.Get("Retry-After")
}

func (r testRelay) leased() int {
	r.addrs.mu.Lock()
	defer r.addrs.mu.Unlock()
	return r.addrs.conns
}

func (r testRelay) tracked() int {
	r.addrs.mu.Lock()
	defer r.addrs.mu.Unlock()
	return len(r.addrs.m)
}

func (r testRelay) known(ip string) bool {
	r.addrs.mu.Lock()
	defer r.addrs.mu.Unlock()
	return r.addrs.m[addrKey(netip.MustParseAddr(ip))] != nil
}

func (r testRelay) waitingLen() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	n := 0
	for _, q := range r.waiting {
		n += len(q)
	}
	return n
}

// allRoutes are the paths that every limit applies to before the upgrade.
var allRoutes = []string{
	"/new", "/join?room=ZZZZZZ", "/v2/new", "/v2/join?room=ZZZZZZ", "/v2/watch?room=ZZZZZZ",
	"/v2/resume", "/v2/match?key=k",
}

func TestDefaults(t *testing.T) {
	s := New(Config{Logger: slog.New(slog.DiscardHandler)})
	c := s.cfg
	if c.MaxConns != 8192 || c.MaxConnsPerIP != 8 || c.OpenRate != 20 || c.Strikes != 20 ||
		c.StrikeWindow != 10*time.Minute || c.Ban != 15*time.Minute || c.TrackMax != 65536 ||
		c.MatchWait != time.Minute {
		t.Fatalf("defaults %+v", c)
	}
	off := New(Config{
		MaxConns: -1, MaxConnsPerIP: -1, OpenRate: -1, Strikes: -1,
		Logger: slog.New(slog.DiscardHandler),
	}).cfg
	if off.MaxConns >= 0 || off.MaxConnsPerIP >= 0 || off.OpenRate >= 0 || off.Strikes >= 0 {
		t.Fatalf("negative limits became %+v", off)
	}
}

func TestClientAddress(t *testing.T) {
	const h = "X-Real"
	tests := []struct {
		name, proxy, peer string
		header            []string
		want              string
	}{
		{"peer", "", "192.0.2.1:5000", nil, "192.0.2.1"},
		{"header ignored without the flag", "", "192.0.2.1:5000", []string{"203.0.113.9"}, "192.0.2.1"},
		{"header", h, "192.0.2.1:5000", []string{"203.0.113.9"}, "203.0.113.9"},
		{"last value", h, "192.0.2.1:5000", []string{"1.1.1.1, 2.2.2.2,  203.0.113.9 "}, "203.0.113.9"},
		{"last line", h, "192.0.2.1:5000", []string{"1.1.1.1", "9.9.9.9, 203.0.113.9"}, "203.0.113.9"},
		{"absent header", h, "192.0.2.1:5000", nil, "192.0.2.1"},
		{"not an address", h, "192.0.2.1:5000", []string{"1.1.1.1, unknown"}, "192.0.2.1"},
		{"empty last value", h, "192.0.2.1:5000", []string{"1.1.1.1,"}, "192.0.2.1"},
		{"IPv6 peer", "", "[2001:db8::1]:5000", nil, "2001:db8::1"},
		{"mapped peer", "", "[::ffff:192.0.2.7]:5000", nil, "192.0.2.7"},
		{"mapped header", h, "192.0.2.1:5000", []string{"::ffff:203.0.113.9"}, "203.0.113.9"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s := New(Config{ProxyHeader: tc.proxy, Logger: slog.New(slog.DiscardHandler)})
			r, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "/new", http.NoBody)
			if err != nil {
				t.Fatal(err)
			}
			r.RemoteAddr = tc.peer
			for _, v := range tc.header {
				r.Header.Add(h, v)
			}
			if got := s.clientAddr(r); got != netip.MustParseAddr(tc.want) {
				t.Fatalf("client address %v, want %s", got, tc.want)
			}
		})
	}

	// An IPv4 address is its own key, an IPv6 address is keyed by its /64, and
	// a mapped address is the IPv4 address.
	key := func(s string) netip.Addr { return addrKey(netip.MustParseAddr(s)) }
	if key("192.0.2.1") != netip.MustParseAddr("192.0.2.1") {
		t.Error("an IPv4 address is not its own key")
	}
	if key("2001:db8:1:2:aaaa::1") != key("2001:db8:1:2:bbbb::2") {
		t.Error("addresses of one /64 have different keys")
	}
	if key("2001:db8:1:2::1") == key("2001:db8:1:3::1") {
		t.Error("addresses of different /64 networks share a key")
	}
}

func TestConnectionsPerAddress(t *testing.T) {
	r := start(t, Config{MaxConnsPerIP: 2, ProxyHeader: proxyHeader})
	hostAs(t, r, "10.0.0.1")
	hostAs(t, r, "10.0.0.1")
	for _, path := range allRoutes {
		if code, retry := get(
			t,
			r.url+path,
			"10.0.0.1",
		); code != http.StatusTooManyRequests ||
			retry != "1" {
			t.Errorf("%s beyond the limit: status %d, Retry-After %q", path, code, retry)
		}
	}
	// Another address is not affected.
	if code, _ := get(t, r.url+"/new", "10.0.0.2"); code != http.StatusBadRequest {
		t.Errorf("other address: status %d", code)
	}

	// Spectators and pending resumes count, as every kind of connection does.
	h, _, view := host2As(t, r, "10.0.0.3")

	mustDialAs(t, r.url+"/v2/watch?room="+view, "10.0.0.3")
	if code, _ := get(t, r.url+"/v2/resume", "10.0.0.3"); code != http.StatusTooManyRequests {
		t.Errorf("resume beyond the limit after a host and a spectator: status %d", code)
	}

	// Only the four open connections hold places: the refused and failed
	// requests gave theirs back.
	waitFor(t, "failed requests to give back their places", func() bool { return r.leased() == 4 })
	h.Close()
	waitFor(t, "the host's place", func() bool {
		code, _ := get(t, r.url+"/v2/resume", "10.0.0.3")
		return code == http.StatusBadRequest
	})
	if code, _ := get(t, r.url+"/new", "10.0.0.1"); code != http.StatusTooManyRequests {
		t.Errorf("the other address got a place back: status %d", code)
	}
}

func TestConnectionsOfTheRelay(t *testing.T) {
	r := start(t, Config{MaxConns: 2, ProxyHeader: proxyHeader})
	a, _ := hostAs(t, r, "10.0.0.1")
	hostAs(t, r, "10.0.0.2")
	for _, path := range allRoutes {
		if code, retry := get(
			t,
			r.url+path,
			"10.0.0.3",
		); code != http.StatusServiceUnavailable ||
			retry == "" {
			t.Errorf("%s beyond the limit: status %d, Retry-After %q", path, code, retry)
		}
	}
	a.Close()
	waitFor(t, "a connection to free", func() bool {
		code, _ := get(t, r.url+"/new", "10.0.0.3")
		return code == http.StatusBadRequest
	})
	if got := r.statsView().Refused.MaxConns; got < int64(len(allRoutes)) {
		t.Errorf("max_conns refusals = %d", got)
	}
}

func TestOpenRate(t *testing.T) {
	r := start(t, Config{OpenRate: 60, ProxyHeader: proxyHeader})
	// Rooms and matches share a bucket that holds the minute's worth, and the
	// admitted requests, which fail their upgrade, still spend a token.
	opened := 0
	paths := []string{"/new", "/v2/new", "/v2/match?key=k"}
	var retry string
	for {
		code, ra := get(t, r.url+paths[opened%len(paths)], "10.0.0.1")
		if code == http.StatusTooManyRequests {
			retry = ra
			break
		}
		if code != http.StatusBadRequest || opened > 70 {
			t.Fatalf("request %d: status %d", opened, code)
		}
		opened++
	}
	if opened < 60 || retry == "" || retry == "0" {
		t.Fatalf("%d opens admitted, Retry-After %q", opened, retry)
	}
	for _, path := range paths {
		if code, _ := get(t, r.url+path, "10.0.0.1"); code != http.StatusTooManyRequests {
			t.Errorf("%s with an empty bucket: status %d", path, code)
		}
	}
	// Joins, watches, and resumes do not count.
	for range 100 {
		for path, want := range map[string]int{
			"/join?room=ZZZZZZ": http.StatusNotFound, "/v2/join?room=ZZZZZZ": http.StatusNotFound,
			"/v2/watch?room=ZZZZZZ": http.StatusNotFound, "/v2/resume": http.StatusBadRequest,
		} {
			if code, _ := get(t, r.url+path, "10.0.0.1"); code != want {
				t.Fatalf("%s: status %d, want %d", path, code, want)
			}
		}
	}
	if code, _ := get(t, r.url+"/new", "10.0.0.2"); code != http.StatusBadRequest {
		t.Errorf("another address: status %d", code)
	}
	// One token a second comes back.
	waitFor(t, "the bucket to refill", func() bool {
		code, _ := get(t, r.url+"/new", "10.0.0.1")
		return code == http.StatusBadRequest
	})
}

// strikeCause makes a client at ip commit one strike. r allows five messages a
// second, at most 100 bytes of payload, and keepalive silence of 300 ms.
type strikeCause struct {
	name string
	do   func(t *testing.T, r testRelay, ip string)
}

func strikeCauses() []strikeCause {
	other := "10.9.9.9"
	probe := func(path string) func(*testing.T, testRelay, string) {
		return func(t *testing.T, r testRelay, ip string) {
			t.Helper()
			get(t, r.url+path, ip)
		}
	}
	// burst sends enough messages to break the limit of five a second.
	burst := func(c *ws.Conn, msg []byte) {
		for range 30 {
			if c.WriteMessage(msg) != nil {
				return
			}
		}
	}
	v2msg := func(typ byte, n int) []byte { return append([]byte{typ}, make([]byte, n)...) }
	return []strikeCause{
		{"unknown v1 room", probe("/join?room=ZZZZZZ")},
		{"unknown v2 room", probe("/v2/join?room=ZZZZZZ")},
		{"unknown spectator code", probe("/v2/watch?room=ZZZZZZ")},
		{"full v1 room", func(t *testing.T, r testRelay, ip string) {
			t.Helper()
			_, code := hostAs(t, r, other)
			mustDialAs(t, r.url+"/join?room="+code, other)
			get(t, r.url+"/join?room="+code, ip)
		}},
		{"full v2 room", func(t *testing.T, r testRelay, ip string) {
			t.Helper()
			_, code, _ := host2As(t, r, other)
			mustDialAs(t, r.url+"/v2/join?room="+code, other)
			get(t, r.url+"/v2/join?room="+code, ip)
		}},
		{"taken spectator seat", func(t *testing.T, r testRelay, ip string) {
			t.Helper()
			_, _, view := host2As(t, r, other)
			mustDialAs(t, r.url+"/v2/watch?room="+view, other)
			get(t, r.url+"/v2/watch?room="+view, ip)
		}},
		{"unknown resume token", func(t *testing.T, r testRelay, ip string) {
			t.Helper()
			c := mustDialAs(t, r.url+"/v2/resume", ip)
			send(t, c, append([]byte{msgResume}, make([]byte, tokenLen)...))
			expectLeft(t, c)
		}},
		{"malformed resume", func(t *testing.T, r testRelay, ip string) {
			t.Helper()
			c := mustDialAs(t, r.url+"/v2/resume", ip)
			send(t, c, []byte{msgResume, 1, 2})
			expectClosed(t, c)
		}},
		{"resume without a token", func(t *testing.T, r testRelay, ip string) {
			t.Helper()
			expectClosed(t, mustDialAs(t, r.url+"/v2/resume", ip))
		}},
		{"oversized v1 message", func(t *testing.T, r testRelay, ip string) {
			t.Helper()
			c, _ := hostAs(t, r, ip)
			send(t, c, make([]byte, 101))
			expectClosed(t, c)
		}},
		{"empty v1 message", func(t *testing.T, r testRelay, ip string) {
			t.Helper()
			c, _ := hostAs(t, r, ip)
			send(t, c, nil)
			expectClosed(t, c)
		}},
		{"v1 rate limit", func(t *testing.T, r testRelay, ip string) {
			t.Helper()
			c, _ := hostAs(t, r, ip)
			burst(c, []byte{1})
			expectClosed(t, c)
		}},
		{"oversized v2 message", func(t *testing.T, r testRelay, ip string) {
			t.Helper()
			c, _, _ := host2As(t, r, ip)
			send(t, c, v2msg(msgData, 100+headerLen))
			drain(t, c)
		}},
		{"empty v2 message", func(t *testing.T, r testRelay, ip string) {
			t.Helper()
			c, _, _ := host2As(t, r, ip)
			send(t, c, nil)
			drain(t, c)
		}},
		{"v2 message not allowed", func(t *testing.T, r testRelay, ip string) {
			t.Helper()
			c, _, _ := host2As(t, r, ip)
			send(t, c, []byte{msgPaused})
			drain(t, c)
		}},
		{"v2 rate limit", func(t *testing.T, r testRelay, ip string) {
			t.Helper()
			c, _, _ := host2As(t, r, ip)
			burst(c, []byte{msgKeepAlive})
			drain(t, c)
		}},
		{"spectator that sends a message", func(t *testing.T, r testRelay, ip string) {
			t.Helper()
			_, _, view := host2As(t, r, other)
			w := mustDialAs(t, r.url+"/v2/watch?room="+view, ip)
			read(t, w)
			send(t, w, data2(1, "x"))
			drain(t, w)
		}},
		{"spectator rate limit", func(t *testing.T, r testRelay, ip string) {
			t.Helper()
			_, _, view := host2As(t, r, other)
			w := mustDialAs(t, r.url+"/v2/watch?room="+view, ip)
			read(t, w)
			burst(w, []byte{msgKeepAlive})
			drain(t, w)
		}},
	}
}

func strikeRelay(t *testing.T, strikes int) testRelay {
	t.Helper()
	return startWith(t, Config{
		Strikes: strikes, MaxMessage: 100, Rate: 5, ProxyHeader: proxyHeader, Ban: time.Hour,
	}, func(s *Server) { s.keepAlive, s.resumeWait = 300*time.Millisecond, 300*time.Millisecond })
}

func TestStrikesBlock(t *testing.T) {
	for _, tc := range strikeCauses() {
		t.Run(tc.name, func(t *testing.T) {
			r := strikeRelay(t, 1)
			tc.do(t, r, "10.0.0.1")
			waitFor(t, "the address to be blocked", func() bool {
				code, _ := peek(t, r.url+"/new", "10.0.0.1")
				return code == http.StatusForbidden
			})
			if code, _ := peek(t, r.url+"/new", "10.0.0.2"); code != http.StatusBadRequest {
				t.Errorf("an innocent address: status %d", code)
			}
		})
	}
}

func TestNoStrikeForGoodBehavior(t *testing.T) {
	r := strikeRelay(t, 1)
	const ip = "10.0.0.1"
	// A bad upgrade, a v1 room that ends normally, a v2 room whose host is lost
	// and whose room then expires, and a room that ends by its guest leaving.
	_, g := pair(t, r)
	g.Close()
	h2, _, _ := host2As(t, r, ip)
	h2.CloseWith(4000)
	h3, _, _ := host2As(t, r, ip)
	h3.Close()
	c, code := hostAs(t, r, ip)
	send(t, c, []byte("quiet"))
	mustDialAs(t, r.url+"/join?room="+code, "10.0.0.2")
	c.Close()
	// A refusal by a limit is not a strike either.
	waitFor(t, "connections to close", func() bool { return r.leased() == 0 })
	time.Sleep(50 * time.Millisecond)
	if code, _ := peek(t, r.url+"/new", ip); code != http.StatusBadRequest {
		t.Fatalf("a well-behaved client: status %d", code)
	}

	lim := startWith(
		t,
		Config{Strikes: 1, MaxConnsPerIP: 1, OpenRate: 1, ProxyHeader: proxyHeader},
		nil,
	)
	hostAs(t, lim, ip)
	for range 5 {
		if code, _ := peek(t, lim.url+"/new", ip); code != http.StatusTooManyRequests {
			t.Fatalf("refusal by the connection limit: status %d", code)
		}
	}
	if lim.statsView().BlockedAddresses != 0 {
		t.Fatal("refusals by a limit struck the address")
	}
}

func TestRoomExpiryIsNoStrike(t *testing.T) {
	r := startWith(
		t,
		Config{Strikes: 1, JoinWindow: 80 * time.Millisecond, ProxyHeader: proxyHeader},
		nil,
	)
	h, _ := hostAs(t, r, "10.0.0.1")
	expectClosed(t, h)
	waitFor(t, "the connection to be released", func() bool { return r.leased() == 0 })
	if code, _ := peek(t, r.url+"/new", "10.0.0.1"); code != http.StatusBadRequest {
		t.Fatalf("after the room expired: status %d", code)
	}
}

func TestBlockLifecycle(t *testing.T) {
	r := startWith(t, Config{
		Strikes: 3, StrikeWindow: 400 * time.Millisecond, Ban: 600 * time.Millisecond,
		ProxyHeader: proxyHeader,
	}, nil)
	const ip = "10.0.0.1"
	strike := func() { get(t, r.url+"/join?room=ZZZZZZ", ip) }

	// Strikes older than the window are forgotten.
	strike()
	strike()
	time.Sleep(500 * time.Millisecond)
	strike()
	if code, _ := peek(t, r.url+"/new", ip); code != http.StatusBadRequest {
		t.Fatalf("strikes outside the window blocked the address: status %d", code)
	}

	// A connection that is open when the block starts stays open.
	h, code := hostAs(t, r, ip)
	g := mustDialAs(t, r.url+"/join?room="+code, "10.0.0.2")
	read(t, g)
	read(t, h)
	strike()
	strike()
	for _, path := range allRoutes {
		if code, retry := get(
			t,
			r.url+path,
			ip,
		); code != http.StatusForbidden || retry == "" ||
			retry == "0" {
			t.Errorf("%s from a blocked address: status %d, Retry-After %q", path, code, retry)
		}
	}
	if r.statsView().BlockedAddresses != 1 {
		t.Fatal("the block is not counted")
	}
	send(t, h, []byte("still open"))
	if m := read(t, g); string(m) != "\x04still open" {
		t.Fatalf("guest got %q", m)
	}
	// Refusals do not extend the block, and it ends after the ban.
	waitFor(t, "the ban to end", func() bool {
		code, _ := peek(t, r.url+"/new", ip)
		return code == http.StatusBadRequest
	})
	if r.statsView().BlockedAddresses != 0 {
		t.Fatal("the end of the block is not counted")
	}
	// The count starts again from zero.
	strike()
	if code, _ := peek(t, r.url+"/new", ip); code != http.StatusBadRequest {
		t.Fatalf("an old strike survived the block: status %d", code)
	}
}

type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

func TestBlockLogs(t *testing.T) {
	for _, logAddr := range []bool{false, true} {
		t.Run(fmt.Sprint("log-addr=", logAddr), func(t *testing.T) {
			var buf syncBuffer
			s := New(Config{
				Strikes: 2, Ban: 100 * time.Millisecond, ProxyHeader: proxyHeader, LogAddr: logAddr,
				MaxConnsPerIP: 5, Logger: slog.New(slog.NewTextHandler(&buf, nil)),
			})
			srv := newTestServer(t, s)
			for range 2 {
				get(t, srv+"/join?room=ZZZZZZ", "203.0.113.77")
			}
			// A hostile client chose the room code and key, never logged here.
			waitFor(
				t,
				"the unblock line",
				func() bool { return strings.Contains(buf.String(), "address unblocked") },
			)
			log := buf.String()
			for _, want := range []string{"relay limits", "max_conns_per_ip=5", "strikes=2", "address blocked"} {
				if !strings.Contains(log, want) {
					t.Errorf("log lacks %q:\n%s", want, log)
				}
			}
			if got := strings.Contains(log, "203.0.113.77"); got != logAddr {
				t.Errorf("address in the log = %v, want %v:\n%s", got, logAddr, log)
			}
			if strings.Contains(log, "ZZZZZZ") {
				t.Errorf("the log has a room code:\n%s", log)
			}
		})
	}
}

func TestStaticBlock(t *testing.T) {
	r := start(t, Config{
		Block: []netip.Prefix{
			netip.MustParsePrefix("10.0.0.0/8"),
			netip.MustParsePrefix("2001:db8::/32"),
		},
		ProxyHeader: proxyHeader,
		MaxConns:    1,
	})
	for _, ip := range []string{"10.1.2.3", "10.255.255.255", "2001:db8:aaaa::1", "::ffff:10.1.2.3"} {
		for _, path := range allRoutes {
			if code, retry := get(t, r.url+path, ip); code != http.StatusForbidden || retry == "" {
				t.Errorf("%s from %s: status %d, Retry-After %q", path, ip, code, retry)
			}
		}
	}
	if r.tracked() != 0 {
		t.Error("a blocked network took table entries")
	}
	// The block is checked before the limits: a full relay says 403 to a blocked
	// address and 503 to others.
	hostAs(t, r, "192.0.2.1")
	if code, _ := get(t, r.url+"/new", "10.1.2.3"); code != http.StatusForbidden {
		t.Errorf("blocked address at a full relay: status %d", code)
	}
	if code, _ := get(t, r.url+"/new", "192.0.2.2"); code != http.StatusServiceUnavailable {
		t.Errorf("other address at a full relay: status %d", code)
	}
	if code, _ := get(t, r.url+"/new", "11.0.0.1"); code != http.StatusServiceUnavailable {
		t.Errorf("address outside the network: status %d", code)
	}
}

func TestTableBound(t *testing.T) {
	const capacity = 8
	r := start(t, Config{TrackMax: capacity, ProxyHeader: proxyHeader, Strikes: 1, Ban: time.Hour})
	ip := func(i int) string { return fmt.Sprintf("10.1.%d.%d", i/250, i%250) }

	// A flood of addresses, each of which asks for a room that does not exist,
	// never grows the table and is never refused for want of room.
	// The first of them gets a strike and a block, which pins its entry.
	for i := range 500 {
		code, _ := peek(t, r.url+"/new", ip(i))
		if code != http.StatusBadRequest {
			t.Fatalf("address %d: status %d", i, code)
		}
		if n := r.tracked(); n > capacity {
			t.Fatalf("%d addresses tracked after %d, limit %d", n, i+1, capacity)
		}
	}
	if n := r.tracked(); n != capacity {
		t.Fatalf("%d addresses tracked, want %d", n, capacity)
	}
	// The least recently seen address is the one that is forgotten.
	if !r.known(ip(499)) || r.known(ip(0)) {
		t.Fatal("the table did not keep the most recent addresses")
	}
	peek(t, r.url+"/new", ip(492)) // The oldest remembered, now the newest.
	peek(t, r.url+"/new", ip(1000))
	if !r.known(ip(492)) || r.known(ip(493)) {
		t.Fatal("seeing an address did not protect it from being forgotten")
	}

	// Addresses with an open connection or a block are never forgotten, so
	// when all are such, a new address is refused.
	for i := range capacity - 2 {
		hostAs(t, r, ip(2000+i))
	}
	get(t, r.url+"/join?room=ZZZZZZ", ip(3000)) // A strike: blocked.
	get(t, r.url+"/join?room=ZZZZZZ", ip(3001))
	for i := range capacity - 2 {
		if !r.known(ip(2000 + i)) {
			t.Fatalf("an address with an open connection was forgotten (%d)", i)
		}
	}
	if code, retry := get(
		t,
		r.url+"/new",
		ip(4000),
	); code != http.StatusServiceUnavailable ||
		retry == "" {
		t.Fatalf("new address with a full table: status %d, Retry-After %q", code, retry)
	}
	if code, _ := peek(t, r.url+"/new", ip(2000)); code != http.StatusBadRequest {
		t.Fatalf("a tracked address with a full table: status %d", code)
	}
	if code, _ := peek(t, r.url+"/new", ip(3000)); code != http.StatusForbidden {
		t.Fatalf("the block of a pinned address was forgotten: status %d", code)
	}
	if r.tracked() != capacity {
		t.Fatalf("%d addresses tracked", r.tracked())
	}
}

func TestAdminHandler(t *testing.T) {
	r := startWith(
		t,
		Config{MaxRooms: 3, MaxConnsPerIP: 6, ProxyHeader: proxyHeader, MatchWait: time.Hour},
		nil,
	)
	admin := newTestServer(t, r.AdminHandler())
	getBody := func(path string) (int, string) {
		code, _, body := fetch(t, strings.Replace(admin, "ws:", "http:", 1)+path)
		return code, body
	}
	if code, body := getBody("/healthz"); code != http.StatusOK || body != "ok" {
		t.Fatalf("healthz = %d %q", code, body)
	}
	if code, _ := getBody("/nope"); code != http.StatusNotFound {
		t.Fatalf("unknown admin route = %d", code)
	}

	h, g := pair(t, r)
	send(t, h, []byte("12345"))
	read(t, g)
	send(t, g, []byte("123"))
	read(t, h)
	rm := pair2(t, r)
	w := mustDialAs(t, r.url+"/v2/watch?room="+rm.view, "10.0.0.7")
	read(t, w)
	waiter := mustDialAs(t, r.url+"/v2/match?key=k", "10.0.0.8")
	read(t, waiter)
	get(t, r.url+"/join?room=ZZZZZZ", "10.0.0.1")
	get(t, r.url+"/v2/resume", "10.0.0.1")
	g.Close()
	expectLeft(t, h)

	var s map[string]any
	waitFor(t, "the counters to settle", func() bool {
		var body string
		_, body = getBody("/stats")
		s = decodeStats(t, body)
		return s["rooms_closed"].(map[string]any)["left"] == float64(1) &&
			s["connections"] == float64(
				4,
			) && s["rooms_opened"] == float64(3) // Counted after the Welcome is sent.
	})
	for key, want := range map[string]float64{
		"rooms": 2, "waiting": 1, "spectators": 1, "pending_resumes": 0, "rooms_opened": 3,
		"matches_made": 0, "messages_forwarded": 2, "bytes_forwarded": 8,
	} {
		if s[key] != want {
			t.Errorf("%s = %v, want %v", key, s[key], want)
		}
	}
	for _, key := range []string{"uptime_seconds", "tracked_addresses", "blocked_addresses", "goroutines"} {
		if _, ok := s[key].(float64); !ok {
			t.Errorf("%s = %v", key, s[key])
		}
	}
	if s["tracked_addresses"].(float64) < 3 || s["goroutines"].(float64) < 1 {
		t.Errorf("tracked %v goroutines %v", s["tracked_addresses"], s["goroutines"])
	}
	closed := s["rooms_closed"].(map[string]any)
	for _, reason := range []string{"left", "lost", "idle", "join_window", "rejoin", "shutdown", "violation"} {
		if _, ok := closed[reason].(float64); !ok {
			t.Errorf("rooms_closed lacks %q", reason)
		}
	}
	if len(closed) != 7 || len(s) != 15 {
		t.Errorf("unexpected fields: %v", s)
	}
	refused := s["refused"].(map[string]any)
	if len(refused) != 8 || refused["not_found"] != float64(1) ||
		refused["bad_request"] != float64(1) {
		t.Errorf("refused = %v", refused)
	}

	// The room cap, and the match that completes the waiting room.
	hostAs(t, r, "10.0.0.9")
	if code, _ := get(t, r.url+"/new", "10.0.0.9"); code != http.StatusServiceUnavailable {
		t.Fatalf("room beyond the cap: status %d", code)
	}
	joiner := mustDialAs(t, r.url+"/v2/match?key=k", "10.0.0.9")
	read(t, joiner)
	waitFor(t, "the match to count", func() bool {
		_, body := getBody("/stats")
		s = decodeStats(t, body)
		return s["matches_made"] == float64(1) && s["waiting"] == float64(0)
	})
	if s["refused"].(map[string]any)["max_rooms"] != float64(1) {
		t.Errorf("refused = %v", s["refused"])
	}

	r.Close()
	if code, _ := getBody("/healthz"); code != http.StatusServiceUnavailable {
		t.Fatalf("healthz after Close = %d", code)
	}
	if _, body := getBody(
		"/stats",
	); strings.Contains(body, "10.0.0.") ||
		strings.Contains(body, rm.code) {
		t.Fatalf("stats leak an address or a code: %s", body)
	}
}

func TestNoLeakAfterRefusalsAndFailures(t *testing.T) {
	baseline := runtime.NumGoroutine()
	r := start(t, Config{
		MaxRooms: 4, MaxConnsPerIP: 3, OpenRate: 30, Strikes: 5, ProxyHeader: proxyHeader,
		Ban: 50 * time.Millisecond, MatchWait: 50 * time.Millisecond, Rejoin: 50 * time.Millisecond,
	})
	var wg sync.WaitGroup
	for i := range 12 {
		wg.Go(func() {
			ip := fmt.Sprintf("10.0.0.%d", i%4)
			for _, path := range allRoutes {
				get(t, r.url+path, ip)
			}
			// Connections that succeed, are refused, and end every way.
			for _, path := range []string{"/new", "/v2/new", "/v2/match?key=x", "/v2/match?key=x"} {
				c, err := ws.Dial(context.Background(), r.url+path, asOpts(ip))
				if err != nil {
					continue
				}
				_, _ = c.ReadMessage(nil)
				if i%2 == 0 {
					c.CloseWith(4000)
				} else {
					c.Close()
				}
			}
		})
	}
	wg.Wait()
	// Rooms close after their connections do, and the relay allows only four.
	waitFor(t, "the rooms to close", func() bool { return r.rooms()+r.rooms2Len() == 0 })
	host2As(t, r, "10.1.1.1")

	r.Close()
	waitFor(t, "every connection to be released", func() bool { return r.leased() == 0 })
	waitFor(t, "connection goroutines to exit", func() bool {
		http.DefaultClient.CloseIdleConnections()
		return runtime.NumGoroutine() <= baseline+2
	})
}

// newTestServer serves h on a test server and returns its ws:// base URL.
func newTestServer(tb testing.TB, h http.Handler) string {
	tb.Helper()
	srv := httptest.NewServer(h)
	tb.Cleanup(srv.Close)
	return "ws" + strings.TrimPrefix(srv.URL, "http")
}

// fetch gets an http:// URL and returns the status, Retry-After, and body.
func fetch(tb testing.TB, url string) (code int, retry, body string) {
	tb.Helper()
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, url, http.NoBody)
	if err != nil {
		tb.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		tb.Fatal(err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		tb.Fatal(err)
	}
	return resp.StatusCode, resp.Header.Get("Retry-After"), string(b)
}

func decodeStats(tb testing.TB, body string) map[string]any {
	tb.Helper()
	var s map[string]any
	if err := json.Unmarshal([]byte(body), &s); err != nil {
		tb.Fatalf("stats %q: %v", body, err)
	}
	return s
}

// drain reads until the connection ends, whatever arrives first, including a
// reset when the relay closes with data unread.
func drain(tb testing.TB, c *ws.Conn) {
	tb.Helper()
	for {
		if _, err := c.ReadMessage(nil); err != nil {
			return
		}
	}
}
