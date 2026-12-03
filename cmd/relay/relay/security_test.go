package relay

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/krapht-foundation/goje/netlink/ws"
)

// rawClient is a TCP connection that has completed a WebSocket upgrade by
// hand, so that a test can send frames that ws.Conn never would.
type rawClient struct {
	net.Conn
	br *bufio.Reader
}

func rawUpgrade(tb testing.TB, base, path, ip string) *rawClient {
	tb.Helper()
	var d net.Dialer
	nc, err := d.DialContext(context.Background(), "tcp", strings.TrimPrefix(base, "ws://"))
	if err != nil {
		tb.Fatal(err)
	}
	tb.Cleanup(func() { nc.Close() })
	req := "GET " + path + " HTTP/1.1\r\nHost: relay\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n" +
		"Sec-WebSocket-Version: 13\r\nSec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==\r\n"
	if ip != "" {
		req += proxyHeader + ": " + ip + "\r\n"
	}
	if _, err := io.WriteString(nc, req+"\r\n"); err != nil {
		tb.Fatal(err)
	}
	br := bufio.NewReader(nc)
	for {
		line, err := br.ReadString('\n')
		if err != nil {
			tb.Fatal(err)
		}
		if line == "\r\n" {
			break
		}
	}
	return &rawClient{nc, br}
}

// maskedFrame is a final frame from a client with an all-zero mask key.
func maskedFrame(op byte, payload []byte) []byte {
	return append([]byte{0x80 | op, 0x80 | byte(len(payload)), 0, 0, 0, 0}, payload...)
}

// closedWithin reports whether the relay closes c, discarding what it sends.
func closedWithin(c net.Conn, d time.Duration) bool {
	_ = c.SetReadDeadline(time.Now().Add(d))
	buf := make([]byte, 512)
	for {
		if _, err := c.Read(buf); err != nil {
			return !errors.Is(err, os.ErrDeadlineExceeded)
		}
	}
}

func TestOriginIsCheckedBeforeAnythingIsCounted(t *testing.T) {
	r := start(t, Config{
		Origins: []string{"https://play.example"}, Strikes: 1, OpenRate: 1, ProxyHeader: proxyHeader,
	})
	const ip = "10.0.0.1"
	for _, path := range allRoutes {
		for range 3 {
			code, _ := getWith(t, r.url+path, ip, "https://evil.example")
			if code != http.StatusForbidden {
				t.Fatalf("%s from a foreign origin: status %d", path, code)
			}
		}
	}
	if s := r.statsView(); s.BlockedAddresses != 0 || s.Refused.NotFound != 0 ||
		s.Refused.Blocked != 0 {
		t.Fatalf("a foreign origin was counted: %+v", s.Refused)
	}
	// The visitor was not struck and kept its open token.
	if code, _ := getWith(
		t,
		r.url+"/join?room=ZZZZZZ",
		ip,
		"https://play.example",
	); code != http.StatusNotFound {
		t.Fatalf("allowed origin: status %d", code)
	}
}

func TestBrowserRequestsDoNotStrikeWithoutAnAllowList(t *testing.T) {
	r := start(t, Config{Strikes: 3, ProxyHeader: proxyHeader})
	for range 30 {
		if code, _ := peek(t, r.url+"/join?room=ZZZZZZ", "10.0.0.1"); code != http.StatusNotFound {
			t.Fatalf("page request: status %d", code)
		}
	}
	if code, _ := peek(t, r.url+"/new", "10.0.0.1"); code == http.StatusForbidden {
		t.Fatal("a page got its visitor blocked")
	}
	if got := r.statsView().Refused.NotFound; got != 30 {
		t.Fatalf("not_found = %d; page requests are still counted as refusals", got)
	}
	// A program is struck as specified.
	for range 3 {
		get(t, r.url+"/join?room=ZZZZZZ", "10.0.0.2")
	}
	if code, _ := get(t, r.url+"/new", "10.0.0.2"); code != http.StatusForbidden {
		t.Fatalf("program after strikes: status %d", code)
	}
}

func TestPendingResumesPerAddress(t *testing.T) {
	r := startWith(
		t,
		Config{ProxyHeader: proxyHeader},
		func(s *Server) { s.resumeWait = 300 * time.Millisecond },
	)
	a := mustDialAs(t, r.url+"/v2/resume", "10.0.0.1")
	b := mustDialAs(t, r.url+"/v2/resume", "10.0.0.1")
	if code, retry := get(
		t,
		r.url+"/v2/resume",
		"10.0.0.1",
	); code != http.StatusTooManyRequests ||
		retry == "" {
		t.Fatalf("third pending resume: status %d, Retry-After %q", code, retry)
	}
	if code, _ := get(t, r.url+"/v2/resume", "10.0.0.2"); code != http.StatusBadRequest {
		t.Fatalf("another address: status %d", code)
	}
	// The relay does not wait long for the credential.
	started := time.Now()
	drain(t, a)
	drain(t, b)
	if d := time.Since(started); d > 3*time.Second {
		t.Fatalf("silent resumes lasted %v", d)
	}
	waitFor(t, "the pending resumes to end", func() bool {
		code, _ := get(t, r.url+"/v2/resume", "10.0.0.1")
		return code == http.StatusBadRequest
	})
}

func TestResumeThatClosesBeforeAuthenticatingIsAStrike(t *testing.T) {
	r := start(t, Config{Strikes: 2, ProxyHeader: proxyHeader})
	for range 2 {
		mustDialAs(t, r.url+"/v2/resume", "10.0.0.1").Close()
	}
	waitFor(t, "the address to be blocked", func() bool {
		code, _ := peek(t, r.url+"/new", "10.0.0.1")
		return code == http.StatusForbidden
	})
}

func TestResumeAuthDeadlineLeavesKeepAliveAlone(t *testing.T) {
	r := startWith(
		t,
		Config{ProxyHeader: proxyHeader},
		func(s *Server) { s.resumeWait = 100 * time.Millisecond },
	)
	rm := pair2(t, r)
	rm.g.CloseWith(4000)
	expect(t, rm.h, []byte{msgPaused})
	g := dial(t, r.url+"/v2/resume")
	send(t, g, append([]byte{msgResume}, rm.gTok...))
	read(t, g)
	expect(t, g, idMessage(msgEpoch, 2))
	// Past the authentication deadline the connection lives by the keepalive
	// timeout, not by that one.
	time.Sleep(300 * time.Millisecond)
	send(t, rm.h, data2(2, "still here"))
	expect(t, g, data2(2, "still here"))
}

func TestRawConnectionsAreLimited(t *testing.T) {
	s := New(Config{MaxConnsPerIP: 2, MaxConns: 100, Logger: slog.New(slog.DiscardHandler)})
	var lc net.ListenConfig
	ln, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: s, ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = srv.Serve(s.LimitListener(ln)) }()
	t.Cleanup(func() { srv.Close() })

	// From one address, twice the per-address limit may sit without a request.
	conns := make([]net.Conn, 0, 10)
	var d net.Dialer
	for range 10 {
		c, err := d.DialContext(t.Context(), "tcp", ln.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { c.Close() })
		conns = append(conns, c)
	}
	var alive []net.Conn
	closed := 0
	for _, c := range conns {
		if closedWithin(c, 300*time.Millisecond) {
			closed++
		} else {
			alive = append(alive, c)
		}
	}
	if len(alive) != 4 || closed != 6 {
		t.Fatalf("%d connections kept and %d closed, want 4 and 6", len(alive), closed)
	}
	// A closed connection gives its place back.
	alive[0].Close()
	waitFor(t, "a place to free", func() bool {
		c, err := d.DialContext(t.Context(), "tcp", ln.Addr().String())
		if err != nil {
			return false
		}
		defer c.Close()
		return !closedWithin(c, 100*time.Millisecond)
	})
}

func TestRawConnectionsBehindAProxyAreCountedInTotal(t *testing.T) {
	s := New(
		Config{
			MaxConns:      2,
			MaxConnsPerIP: 1,
			ProxyHeader:   proxyHeader,
			Logger:        slog.New(slog.DiscardHandler),
		},
	)
	var lc net.ListenConfig
	ln, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: s, ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = srv.Serve(s.LimitListener(ln)) }()
	t.Cleanup(func() { srv.Close() })
	var d net.Dialer
	alive := 0
	for range 8 {
		c, err := d.DialContext(t.Context(), "tcp", ln.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { c.Close() })
		if !closedWithin(c, 200*time.Millisecond) {
			alive++
		}
	}
	// The proxy is one address, so only the total applies: twice MaxConns.
	if alive != 4 {
		t.Fatalf("%d connections kept, want 4", alive)
	}
}

func TestRefusalsCloseTheConnection(t *testing.T) {
	r := start(t, Config{MaxConnsPerIP: 1, ProxyHeader: proxyHeader, Block: nil})
	hostAs(t, r, "10.0.0.1")
	for _, tc := range []struct{ path, ip string }{
		{"/join?room=ZZZZZZ", "10.0.0.2"}, // 404
		{"/new", "10.0.0.1"},              // 429
	} {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet,
			strings.Replace(r.url, "ws:", "http:", 1)+tc.path, http.NoBody)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set(proxyHeader, tc.ip)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if !resp.Close {
			t.Errorf("%s: the refusal %d did not say Connection: close", tc.path, resp.StatusCode)
		}
	}
}

func TestLogsHaveNoClientAddress(t *testing.T) {
	var buf syncBuffer
	s := New(Config{Logger: slog.New(slog.NewTextHandler(&buf, nil)), Rejoin: time.Hour})
	s.keepAlive = 200 * time.Millisecond
	srv := httptest.NewServer(s)
	t.Cleanup(func() { srv.Close(); s.Close() })
	base := "ws" + strings.TrimPrefix(srv.URL, "http")

	// A reset: the client vanishes with an RST.
	for _, path := range []string{"/new", "/v2/new"} {
		c := rawUpgrade(t, base, path, "")
		time.Sleep(50 * time.Millisecond)
		tcp, ok := c.Conn.(*net.TCPConn)
		if !ok {
			t.Fatal("not a TCP connection")
		}
		if err := tcp.SetLinger(0); err != nil {
			t.Fatal(err)
		}
		c.Close()
	}
	// A timeout: a v2 player that sends no keepalive.
	h, _ := host2Plain(t, base)
	_ = h
	waitFor(t, "the reset and timeout lines", func() bool {
		log := buf.String()
		return strings.Contains(log, "reason=reset") && strings.Contains(log, "reason=timeout")
	})
	log := buf.String()
	for _, addr := range []string{"127.0.0.1", "[::1]"} {
		if strings.Contains(log, addr) {
			t.Fatalf("the log has a client address:\n%s", log)
		}
	}
}

// host2Plain opens a v2 room on base and then stays silent.
func host2Plain(tb testing.TB, base string) (c *ws.Conn, code string) {
	tb.Helper()
	c = dial(tb, base+"/v2/new")
	w := read(tb, c)
	return c, string(w[2:8])
}

func TestReasonOf(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want string
	}{
		{&ws.CloseError{Code: 1000}, "closed"},
		{fmt.Errorf("x: %w", ws.ErrTooBig), "violation"},
		{fmt.Errorf("x: %w", ws.ErrProtocol), "violation"},
		{fmt.Errorf("x: %w", os.ErrDeadlineExceeded), "timeout"},
		{fmt.Errorf("x: %w", io.EOF), "eof"},
		{&net.OpError{Op: "read", Err: syscall.ECONNRESET}, "reset"},
		{errors.New("read tcp 127.0.0.1:1->127.0.0.1:2: something"), "other"},
	} {
		if got := reasonOf(tc.err); got != tc.want {
			t.Errorf("reasonOf(%v) = %q, want %q", tc.err, got, tc.want)
		}
	}
}

func TestPingFloodClosesAndStrikes(t *testing.T) {
	for _, path := range []string{"/new", "/v2/new"} {
		t.Run(path, func(t *testing.T) {
			r := start(t, Config{Strikes: 1, ProxyHeader: proxyHeader})
			c := rawUpgrade(t, r.url, path, "10.0.0.1")
			burst := make([]byte, 0, 40*7)
			for range 40 {
				burst = append(burst, maskedFrame(0x9, []byte("p"))...)
			}
			if _, err := c.Write(burst); err != nil {
				t.Fatal(err)
			}
			if !closedWithin(c, 3*time.Second) {
				t.Fatal("a ping flood did not close the connection")
			}
			waitFor(t, "the address to be blocked", func() bool {
				code, _ := peek(t, r.url+"/new", "10.0.0.1")
				return code == http.StatusForbidden
			})
		})
	}
}

func TestKeepAlivesCountAgainstTheRate(t *testing.T) {
	r := start(t, Config{Rate: 5, ProxyHeader: proxyHeader})
	c, _ := host2Plain(t, r.url)
	for range 40 {
		if c.WriteMessage([]byte{msgKeepAlive}) != nil {
			break
		}
	}
	drain(t, c)
	if got := r.statsView().RoomsClosed.Violation; got != 1 {
		t.Fatalf("violation closes = %d", got)
	}
}

func TestFailedHandshakeIsAStrikeForPrograms(t *testing.T) {
	r := start(t, Config{Strikes: 2, ProxyHeader: proxyHeader})
	for range 2 {
		if code, _ := get(t, r.url+"/v2/resume", "10.0.0.1"); code != http.StatusBadRequest {
			t.Fatalf("bad handshake: status %d", code)
		}
	}
	if code, _ := get(t, r.url+"/v2/resume", "10.0.0.1"); code != http.StatusForbidden {
		t.Fatalf("after two failed handshakes: status %d", code)
	}
	// A page's failed handshake is not.
	for range 5 {
		peek(t, r.url+"/v2/resume", "10.0.0.2")
	}
	if code, _ := get(t, r.url+"/v2/resume", "10.0.0.2"); code != http.StatusBadRequest {
		t.Fatalf("page address: status %d", code)
	}
}

func TestFailedUpgradeSpendsAnOpenToken(t *testing.T) {
	r := start(t, Config{OpenRate: 2, ProxyHeader: proxyHeader})
	get(t, r.url+"/new", "10.0.0.1")
	get(t, r.url+"/v2/new", "10.0.0.1")
	if code, _ := get(t, r.url+"/v2/match?key=k", "10.0.0.1"); code != http.StatusTooManyRequests {
		t.Fatalf("after two failed upgrades: status %d", code)
	}
}

func TestCloseDoesNotWaitForPeersThatNeverRead(t *testing.T) {
	r := start(t, Config{Rate: 1 << 20, MaxConnsPerIP: -1})
	rm := pair2(t, r)
	// A second room whose guest is a raw client that never reads, and a host
	// that floods it until the relay's writes block.
	h, code := host2Plain(t, r.url)
	var d net.Dialer
	nc, err := d.DialContext(t.Context(), "tcp", strings.TrimPrefix(r.url, "ws://"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { nc.Close() })
	if tcp, ok := nc.(*net.TCPConn); ok {
		if err := tcp.SetReadBuffer(4096); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := io.WriteString(
		nc,
		"GET /v2/join?room="+code+" HTTP/1.1\r\nHost: relay\r\nUpgrade: websocket\r\n"+
			"Connection: Upgrade\r\nSec-WebSocket-Version: 13\r\nSec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==\r\n\r\n",
	); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the guest to join", func() bool {
		r.mu.Lock()
		defer r.mu.Unlock()
		o := r.rooms2[code]
		return o != nil && o.live
	})
	big := data2(1, strings.Repeat("x", 2000))
	go func() {
		for range 20000 {
			if h.WriteMessage(big) != nil {
				return
			}
		}
	}()
	time.Sleep(700 * time.Millisecond)
	started := time.Now()
	r.Close()
	took := time.Since(started)
	t.Logf("Close took %v", took)
	if took > 4*time.Second {
		t.Fatalf("Close took %v", took)
	}
	_ = rm
}

func TestQuickMatchSeparatesAddresses(t *testing.T) {
	r := start(t, Config{ProxyHeader: proxyHeader})
	call := func(ip string) (slot byte, code string) {
		c := mustDialAs(t, r.url+"/v2/match?key=k", ip)
		w := read(t, c)
		return w[1], string(w[2:8])
	}
	s1, room1 := call("10.0.0.1")
	s2, room2 := call("10.0.0.1")
	if s1 != 0 || s2 != 0 || room1 == room2 {
		t.Fatalf("one address matched itself: slots %d %d, rooms %s %s", s1, s2, room1, room2)
	}
	// An address holds at most two waiting rooms.
	if code, _ := get(t, r.url+"/v2/match?key=k", "10.0.0.1"); code != http.StatusBadRequest {
		// The probe has no upgrade, so it is the pre-upgrade check that answers.
		t.Logf("probe status %d", code)
	}
	if code, retry := getWith(
		t,
		r.url+"/v2/match?key=other",
		"10.0.0.1",
		"https://p.example",
	); code != http.StatusTooManyRequests ||
		retry == "" {
		t.Fatalf("third waiting room: status %d, Retry-After %q", code, retry)
	}
	// Another address takes the oldest, and the first address's other room waits on.
	s3, room3 := call("10.0.0.2")
	if s3 != 1 || room3 != room1 {
		t.Fatalf("other address: slot %d room %s, want slot 1 in %s", s3, room3, room1)
	}
	if r.waitingLen() != 1 {
		t.Fatalf("%d rooms wait", r.waitingLen())
	}
	// The first address, with one room waiting, is still not seated with it.
	s4, room4 := call("10.0.0.1")
	if s4 != 0 || room4 == room2 {
		t.Fatalf("one address was seated with its own room: slot %d room %s", s4, room4)
	}
	if r.waitingLen() != 2 {
		t.Fatalf("%d rooms wait, want 2", r.waitingLen())
	}
}

func TestMaxMessageIsBounded(t *testing.T) {
	if got := New(
		Config{MaxMessage: 1 << 30, Logger: slog.New(slog.DiscardHandler)},
	).cfg.MaxMessage; got != MaxMessageLimit {
		t.Fatalf("MaxMessage = %d", got)
	}
}
