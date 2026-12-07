//go:build !js

package netlink

import (
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/krapht-foundation/goje/cmd/relay/relay"
)

func startRelayWith(tb testing.TB, cfg relay.Config) string {
	tb.Helper()
	cfg.Logger = slog.New(slog.DiscardHandler)
	s := relay.New(cfg)
	srv := httptest.NewServer(s)
	tb.Cleanup(func() {
		srv.Close()
		s.Close()
	})
	return "ws" + strings.TrimPrefix(srv.URL, "http")
}

func TestDialWrongRoomCode(t *testing.T) {
	url := startRelayWith(t, relay.Config{})
	for _, route := range []string{"/join", "/v2/join", "/v2/watch"} {
		_, err := Dial(t.Context(), url+route+"?room=AAAAAA")
		want := "netlink: no room with that code (the relay answered 404 Not Found)"
		if !errors.Is(err, ErrRoomNotFound) || err.Error() != want {
			t.Errorf("%s: %v, want %q wrapping ErrRoomNotFound", route, err, want)
		}
		if errors.Is(err, ErrRelayFull) || errors.Is(err, ErrLost) {
			t.Errorf("%s: %v matches another sentinel", route, err)
		}
	}
}

func TestDialFullRelay(t *testing.T) {
	url := startRelayWith(t, relay.Config{MaxRooms: 1})
	dialT(t, url+"/new")
	_, err := Dial(t.Context(), url+"/new")
	if want := "netlink: the relay is full or busy (503 Service Unavailable)"; !errors.Is(
		err,
		ErrRelayFull,
	) ||
		err.Error() != want {
		t.Fatalf("%v, want %q wrapping ErrRelayFull", err, want)
	}
	if errors.Is(err, ErrRoomNotFound) {
		t.Fatalf("%v matches ErrRoomNotFound", err)
	}
}

func TestDialReportsRetryAfterAndKeepsOtherRefusals(t *testing.T) {
	status := http.StatusServiceUnavailable
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if status == http.StatusServiceUnavailable {
			w.Header().Set("Retry-After", "7")
		}
		http.Error(w, "something else", status)
	}))
	defer srv.Close()
	url := "ws" + strings.TrimPrefix(srv.URL, "http")
	_, err := Dial(t.Context(), url)
	if want := "netlink: the relay is full or busy (503 Service Unavailable, retry after 7 seconds)"; !errors.Is(
		err,
		ErrRelayFull,
	) ||
		err.Error() != want {
		t.Fatalf("%v, want %q", err, want)
	}
	// A 404 that is not the relay's missing room, such as a wrong path, and any
	// other refusal keep the ws text and match no sentinel.
	for _, status = range []int{http.StatusNotFound, http.StatusBadRequest, http.StatusTooManyRequests} {
		_, err = Dial(t.Context(), url)
		want := "netlink: ws: protocol error: status " + strconv.Itoa(
			status,
		) + " " + http.StatusText(
			status,
		)
		if err == nil || err.Error() != want || errors.Is(err, ErrRoomNotFound) ||
			errors.Is(err, ErrRelayFull) {
			t.Errorf("status %d: %v, want %q", status, err, want)
		}
	}
}

func TestRelayClosingARoomIsNotReportedAsLost(t *testing.T) {
	// A v1 room that idles is closed by the relay with a normal close and no
	// PeerLeft.
	url := startRelayWith(t, relay.Config{Idle: 50 * time.Millisecond})
	h, _ := pairConns(t, url)
	_, err := recv(t, h)
	want := "netlink: the relay closed the connection (status 1000): " +
		"the room expired, the relay shut down, or a limit was broken"
	if err == nil || err.Error() != want {
		t.Fatalf("Recv after the idle expiry = %v, want %q", err, want)
	}
	if !errors.Is(err, ErrLost) || errors.Is(err, ErrPeerLeft) {
		t.Fatalf("%v must match ErrLost only", err)
	}
	if strings.Contains(err.Error(), "lost") {
		t.Fatalf("%q calls a deliberate close lost", err)
	}
}

func TestOtherCloseStatusesStillSayLost(t *testing.T) {
	err := closedByRelay(1001)
	if want := "netlink: connection to the relay lost: closed by the relay (status 1001)"; err.Error() != want ||
		!errors.Is(err, ErrLost) {
		t.Fatalf("%v, want %q", err, want)
	}
}
