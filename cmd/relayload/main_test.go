//go:build !wasm

package main

import (
	"context"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/krapht-foundation/goje/cmd/relay/relay"
)

func TestPayloadRoundTrip(t *testing.T) {
	msg := make([]byte, 64)
	encode(msg, 1<<40+7, 123456789*time.Nanosecond)
	seq, sent, ok := decode(msg)
	if !ok || seq != 1<<40+7 || sent != 123456789 {
		t.Fatalf("decode = %d, %v, %v", seq, sent, ok)
	}
	if _, _, ok := decode(msg[:headLen-1]); ok {
		t.Fatal("a short message decoded")
	}
}

func TestHistQuantiles(t *testing.T) {
	var h, o hist
	for i := 1; i <= 1000; i++ {
		h.add(time.Duration(i) * time.Millisecond)
	}
	o.add(5 * time.Second)
	h.merge(&o)
	for _, c := range []struct {
		q    float64
		want time.Duration
	}{{.5, 500 * time.Millisecond}, {.99, 990 * time.Millisecond}, {1, 5 * time.Second}} {
		got := h.quantile(c.q)
		if got < c.want || got > c.want+c.want/16 {
			t.Errorf("quantile(%v) = %v, want %v within 1/16 above", c.q, got, c.want)
		}
	}
	if h.max != uint64(5*time.Second) || h.n != 1001 {
		t.Errorf("max %d, n %d", h.max, h.n)
	}
	for v := range uint64(5000) {
		if b := bucket(v); v > upper(b) || (b > 0 && v <= upper(b-1)) {
			t.Fatalf("value %d is outside bucket %d", v, b)
		}
	}
}

func startRelay(t *testing.T) string {
	t.Helper()
	s := relay.New(relay.Config{
		Logger:      slog.New(slog.DiscardHandler),
		ProxyHeader: "X-Forwarded-For",
	})
	srv := httptest.NewServer(s)
	t.Cleanup(func() { srv.Close(); s.Close() })
	return "ws" + strings.TrimPrefix(srv.URL, "http")
}

func TestRoomsAndMatchAgainstRelay(t *testing.T) {
	prm := &params{
		base: startRelay(t), header: "X-Forwarded-For", rooms: 10, rate: 50, size: 64,
		duration: 2 * time.Second, poll: 2 * time.Millisecond, callers: 18, keys: 3,
		t0: time.Now(),
	}
	r := runRooms(t.Context(), prm)
	if r.connected != 10 || r.failed != 0 || r.deadPlayers != 0 || r.firstErr != nil {
		t.Fatalf("rooms: %+v", r)
	}
	if r.sent < 10*2*90 || r.lost != 0 || r.dups != 0 || r.reordered != 0 || r.got != r.sent {
		t.Fatalf("sent %d, got %d, lost %d, repeated %d, reordered %d",
			r.sent, r.got, r.lost, r.dups, r.reordered)
	}
	prm.duration = 5 * time.Second
	m := runMatch(t.Context(), prm)
	if m.matched != 18 || m.rooms != 9 || m.mismatched != 0 || m.firstErr != nil {
		t.Fatalf("match: %+v", m)
	}
}

func TestAbuseIsRefused(t *testing.T) {
	prm := &params{
		base: startRelay(
			t,
		),
		header:    "X-Forwarded-For",
		duration:  time.Second,
		abuseConn: 12,
		pause:     5 * time.Millisecond,
		t0:        time.Now(),
	}
	ctx, cancel := context.WithTimeout(t.Context(), prm.duration)
	defer cancel()
	got := runAbuse(ctx, prm)
	var refused bool
	for k := range got {
		refused = refused || strings.Contains(k, "HTTP 4")
	}
	if !refused {
		t.Fatalf("the relay refused nothing: %v", got)
	}
}
