package relay

import (
	"bytes"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/krapht-foundation/goje/netlink/ws"
)

type matched struct {
	c          *ws.Conn
	slot       byte
	code, view string
	token      []byte
}

// callMatch dials /v2/match for key and reads the Welcome.
func callMatch(tb testing.TB, r testRelay, key string) matched {
	tb.Helper()
	c := dial(tb, r.url+"/v2/match?key="+url.QueryEscape(key))
	w := read(tb, c)
	if len(w) != 2+6+6+tokenLen || w[0] != msgWelcome2 {
		tb.Fatalf("match welcome % x", w)
	}
	return matched{c, w[1], string(w[2:8]), string(w[8:14]), w[14:]}
}

// upgradeHeaders make a request a valid WebSocket upgrade, so that only the
// relay's own checks can refuse it.
func upgradeHeaders() http.Header {
	return http.Header{
		"Upgrade":               {"websocket"},
		"Connection":            {"Upgrade"},
		"Sec-Websocket-Version": {"13"},
		"Sec-Websocket-Key":     {"dGhlIHNhbXBsZSBub25jZQ=="},
	}
}

func TestMatchPairsEqualKeys(t *testing.T) {
	r := start(t, Config{MatchSameAddress: true})
	a := callMatch(t, r, "game/1")
	if a.slot != 0 || r.waitingLen() != 1 {
		t.Fatalf("first caller slot %d, %d waiting", a.slot, r.waitingLen())
	}
	// A caller with another key does not meet it.
	other := callMatch(t, r, "game/2")
	if other.slot != 0 || other.code == a.code || r.waitingLen() != 2 {
		t.Fatalf("different key: slot %d, %d waiting", other.slot, r.waitingLen())
	}
	b := callMatch(t, r, "game/1")
	if b.slot != 1 || b.code != a.code || b.view != a.view {
		t.Fatalf(
			"second caller slot %d, room %s, view %s, want slot 1 in %s",
			b.slot,
			b.code,
			b.view,
			a.code,
		)
	}
	expect(t, a.c, idMessage(msgEpoch, 1))
	expect(t, b.c, idMessage(msgEpoch, 1))
	send(t, a.c, data2(1, "hello"))
	expect(t, b.c, data2(1, "hello"))
	send(t, b.c, data2(1, "hi"))
	expect(t, a.c, data2(1, "hi"))
	if bytes.Equal(a.token, b.token) || r.waitingLen() != 1 {
		t.Fatal("tokens collide or the matched room still waits")
	}
	if got := r.statsView().MatchesMade; got != 1 {
		t.Fatalf("matches_made = %d", got)
	}
}

func TestMatchOrderOfArrival(t *testing.T) {
	r := start(t, Config{MatchSameAddress: true})
	// Callers that arrive together may both wait; the oldest waiting room is
	// served first. Retry with fresh keys until two rooms wait for one key.
	var key string
	var first, second string
	for i := range 200 {
		key = fmt.Sprint("order", i)
		var wg sync.WaitGroup
		conns := make([]matched, 2)
		for j := range conns {
			wg.Go(func() {
				c, err := ws.Dial(t.Context(), r.url+"/v2/match?key="+key, clientOpts)
				if err != nil {
					t.Error(err)
					return
				}
				t.Cleanup(func() { c.Close() })
				w := read(t, c)
				conns[j] = matched{c, w[1], string(w[2:8]), string(w[8:14]), w[14:]}
			})
		}
		wg.Wait()
		if t.Failed() {
			return
		}
		r.mu.Lock()
		q := r.waiting[key]
		if len(q) == 2 {
			first, second = q[0].code, q[1].code
		}
		r.mu.Unlock()
		if first != "" {
			break
		}
	}
	if first == "" {
		t.Skip("two callers never arrived together")
	}
	c := callMatch(t, r, key)
	d := callMatch(t, r, key)
	if c.slot != 1 || c.code != first || d.slot != 1 || d.code != second {
		t.Fatalf("third caller joined %s, fourth %s; want %s then %s", c.code, d.code, first, second)
	}
}

func TestMatchKeys(t *testing.T) {
	r := start(t, Config{MatchSameAddress: true, Strikes: 1})
	alphabet := "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789._-/"
	for _, key := range []string{"a", alphabet[:64], alphabet[len(alphabet)-64:], "mode/1.2_beta-3"} {
		c := callMatch(t, r, key)
		if c.slot != 0 {
			t.Errorf("key %q: slot %d", key, c.slot)
		}
	}
	bad := []string{
		"",
		strings.Repeat("a", 65),
		"a b",
		"é",
		"a:b",
		"a?b",
		"a+b",
		"a=b",
		"a%00",
		"a\\b",
		"a,b",
	}
	for _, key := range bad {
		u := r.url + "/v2/match?key=" + url.QueryEscape(key)
		if got := status(t, u, upgradeHeaders()); got != http.StatusBadRequest {
			t.Errorf("key %q: status %d", key, got)
		}
	}
	if got := status(t, r.url+"/v2/match", upgradeHeaders()); got != http.StatusBadRequest {
		t.Errorf("no key: status %d", got)
	}
	if got := r.statsView().Refused.BadRequest; got != int64(len(bad)+1) {
		t.Errorf("bad_request = %d", got)
	}
	// A bad key is not a strike.
	if got := status(t, r.url+"/v2/match?key=k", nil); got == http.StatusForbidden {
		t.Error("bad keys blocked the address")
	}
}

func TestMatchWaitingCallerThatLeavesIsNotMatched(t *testing.T) {
	r := start(t, Config{MatchSameAddress: true})
	a := callMatch(t, r, "k")
	a.c.Close()
	waitFor(t, "the room to stop waiting", func() bool { return r.waitingLen() == 0 })
	b := callMatch(t, r, "k")
	if b.slot != 0 || b.code == a.code {
		t.Fatalf("caller joined a room whose host left: slot %d room %s", b.slot, b.code)
	}
}

func TestMatchHostLostWhileWaiting(t *testing.T) {
	r := start(t, Config{MatchSameAddress: true})
	a := callMatch(t, r, "k")
	a.c.CloseWith(4000)
	waitFor(t, "the room to stop waiting", func() bool { return r.waitingLen() == 0 })
	b := callMatch(t, r, "k")
	if b.slot != 0 || b.code == a.code {
		t.Fatalf("caller joined a room whose host was lost: slot %d", b.slot)
	}
	// The lost host may resume, and is not listed again.
	g := dial(t, r.url+"/v2/resume")
	send(t, g, append([]byte{msgResume}, a.token...))
	if w := read(t, g); w[0] != msgWelcome2 || w[1] != 0 || string(w[2:8]) != a.code {
		t.Fatalf("resume welcome % x", w)
	}
	if r.waitingLen() != 1 {
		t.Fatalf("%d rooms wait, want only the new caller's", r.waitingLen())
	}
	c := callMatch(t, r, "k")
	if c.code != b.code || c.slot != 1 {
		t.Fatalf("third caller joined %s, want %s", c.code, b.code)
	}
}

func TestMatchGuestByAnyRoute(t *testing.T) {
	r := start(t, Config{MatchSameAddress: true})
	a := callMatch(t, r, "k")
	g := dial(t, r.url+"/v2/join?room="+a.code)
	if w := read(t, g); w[1] != 1 {
		t.Fatalf("guest welcome % x", w)
	}
	if r.waitingLen() != 0 {
		t.Fatal("a room with a guest still waits")
	}
	b := callMatch(t, r, "k")
	if b.slot != 0 || b.code == a.code {
		t.Fatalf("caller joined a room that has a guest: slot %d", b.slot)
	}
}

func TestMatchWaitExpires(t *testing.T) {
	r := start(t, Config{MatchSameAddress: true, MatchWait: 150 * time.Millisecond})
	a := callMatch(t, r, "k")
	began := time.Now()
	expectLeft(t, a.c)
	if d := time.Since(began); d > 3*time.Second {
		t.Fatalf("the wait took %v", d)
	}
	waitFor(t, "the room to close", func() bool { return r.rooms2Len() == 0 && r.waitingLen() == 0 })
	if got := r.statsView().RoomsClosed.JoinWindow; got != 1 {
		t.Fatalf("join_window = %d", got)
	}
	// A matched room does not expire by the wait.
	x := callMatch(t, r, "k")
	y := callMatch(t, r, "k")
	expect(t, x.c, idMessage(msgEpoch, 1))
	time.Sleep(400 * time.Millisecond)
	send(t, y.c, data2(1, "later"))
	read(t, y.c) // y's own Epoch.
	expect(t, x.c, data2(1, "later"))
}

func TestMatchCountsAgainstMaxRooms(t *testing.T) {
	r := start(t, Config{MatchSameAddress: true, MaxRooms: 2})
	a := callMatch(t, r, "a")
	callMatch(t, r, "b")
	if got := status(
		t,
		r.url+"/v2/match?key=c",
		upgradeHeaders(),
	); got != http.StatusServiceUnavailable {
		t.Fatalf("match beyond the cap: status %d", got)
	}
	if got := status(t, r.url+"/v2/new", nil); got != http.StatusServiceUnavailable {
		t.Fatalf("room beyond the cap: status %d", got)
	}
	// A caller that joins a waiting room needs no new room.
	if b := callMatch(t, r, "a"); b.code != a.code || b.slot != 1 {
		t.Fatalf("joiner at the cap: slot %d", b.slot)
	}
	if r.statsView().Rooms != 2 {
		t.Fatalf("%d rooms", r.statsView().Rooms)
	}
	// The waiting list is never longer than the room cap.
	r2 := start(t, Config{MatchSameAddress: true, MaxRooms: 3})
	for i := range 10 {
		c, err := ws.Dial(t.Context(), r2.url+fmt.Sprintf("/v2/match?key=k%d", i), clientOpts)
		if err == nil {
			t.Cleanup(func() { c.Close() })
			read(t, c)
		}
	}
	if r2.waitingLen() != 3 || r2.statsView().Rooms != 3 {
		t.Fatalf("%d waiting in %d rooms", r2.waitingLen(), r2.statsView().Rooms)
	}
}

func TestMatchCountsAgainstOpenRate(t *testing.T) {
	r := start(t, Config{MatchSameAddress: true, OpenRate: 2})
	callMatch(t, r, "k") // Waits.
	callMatch(t, r, "k") // Joins, and counts too.
	if code, retry := get(
		t,
		r.url+"/v2/match?key=k",
		"",
	); code != http.StatusTooManyRequests ||
		retry == "" {
		t.Fatalf("third match: status %d, Retry-After %q", code, retry)
	}
}

func TestMatchedRoomIsOrdinary(t *testing.T) {
	r := start(t, Config{MatchSameAddress: true})
	a := callMatch(t, r, "k")
	b := callMatch(t, r, "k")
	expect(t, a.c, idMessage(msgEpoch, 1))
	expect(t, b.c, idMessage(msgEpoch, 1))
	// The invitation code is taken, and the spectator code works.
	if got := status(t, r.url+"/v2/join?room="+a.code, nil); got != http.StatusConflict {
		t.Fatalf("join of a matched room: status %d", got)
	}
	w := dial(t, r.url+"/v2/watch?room="+a.view)
	expect(t, w, append([]byte{msgWelcome2, 2}, a.view...))
	expect(t, a.c, idMessage(msgWatcher, 1))
	expect(t, b.c, idMessage(msgWatcher, 1))
	send(t, a.c, view2(1, "seen"))
	expect(t, w, []byte("\x09seen"))
	// A player whose transport is lost resumes with its token.
	b.c.CloseWith(4000)
	expect(t, a.c, []byte{msgPaused})
	g := dial(t, r.url+"/v2/resume")
	send(t, g, append([]byte{msgResume}, b.token...))
	if m := read(t, g); m[0] != msgWelcome2 || m[1] != 1 || !bytes.Equal(m[14:], b.token) {
		t.Fatalf("resume welcome % x", m)
	}
	// The spectator's presence follows the Welcome.
	expect(t, g, idMessage(msgWatcher, 1))
	expect(t, g, idMessage(msgEpoch, 2))
	expect(t, a.c, idMessage(msgEpoch, 2))
	send(t, a.c, data2(2, "after"))
	expect(t, g, data2(2, "after"))
}

func TestMatchFailedUpgradeKeepsTheRoomWaiting(t *testing.T) {
	r := start(t, Config{MatchSameAddress: true})
	a := callMatch(t, r, "k")
	if got := status(t, r.url+"/v2/match?key=k", nil); got != http.StatusBadRequest {
		t.Fatalf("match without an upgrade: status %d", got)
	}
	// The same for a join that fails to upgrade.
	if got := status(t, r.url+"/v2/join?room="+a.code, nil); got != http.StatusBadRequest {
		t.Fatalf("join without an upgrade: status %d", got)
	}
	if r.waitingLen() != 1 {
		t.Fatalf("%d rooms wait after failed upgrades, want 1", r.waitingLen())
	}
	if b := callMatch(t, r, "k"); b.code != a.code || b.slot != 1 {
		t.Fatalf("caller after failed upgrades: slot %d", b.slot)
	}
}

func TestMatchManyCallers(t *testing.T) {
	r := start(t, Config{MatchSameAddress: true, MaxRooms: 100, MaxConns: -1})
	const callers, keys = 60, 4
	results := make([]matched, callers)
	var wg sync.WaitGroup
	for i := range callers {
		wg.Go(func() {
			c, err := ws.Dial(t.Context(), r.url+fmt.Sprintf("/v2/match?key=key%d", i%keys), clientOpts)
			if err != nil {
				t.Error(err)
				return
			}
			t.Cleanup(func() { c.Close() })
			w := read(t, c)
			results[i] = matched{c, w[1], string(w[2:8]), string(w[8:14]), w[14:]}
		})
	}
	wg.Wait()
	if t.Failed() {
		return
	}
	rooms := map[string][]int{}
	for i, m := range results {
		rooms[m.code] = append(rooms[m.code], i)
	}
	pairs := 0
	for code, members := range rooms {
		if len(members) > 2 {
			t.Fatalf("room %s has %d callers", code, len(members))
		}
		for _, i := range members {
			if i%keys != members[0]%keys {
				t.Fatalf("room %s joins keys %d and %d", code, members[0]%keys, i%keys)
			}
		}
		if len(members) == 2 {
			pairs++
		}
	}
	if got := r.statsView().MatchesMade; got != int64(pairs) {
		t.Fatalf("matches_made = %d, %d rooms with two callers", got, pairs)
	}
	// Every caller is in a room with a partner or waits for one.
	if want := len(rooms) - pairs; r.waitingLen() != want {
		t.Fatalf("%d waiting, want %d", r.waitingLen(), want)
	}
}
