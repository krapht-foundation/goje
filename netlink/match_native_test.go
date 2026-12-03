//go:build !js

package netlink

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/krapht-foundation/goje/cmd/relay/relay"
)

func matchT(tb testing.TB, base, key string) *Conn {
	tb.Helper()
	c, err := Match(tb.Context(), base, key)
	if err != nil {
		tb.Fatal(err)
	}
	tb.Cleanup(func() { c.Close() })
	return c
}

func TestMatchPairsAndExchanges(t *testing.T) {
	base := startRelay2(t, relay.Config{MatchSameAddress: true})
	h := matchT(t, base, "pair/1")
	if h.Slot() != 0 || len(h.Code()) != 6 || len(h.ViewCode()) != 6 || h.PeerJoined() {
		t.Fatalf(
			"waiting caller: slot %d, code %q, view %q, joined %v",
			h.Slot(),
			h.Code(),
			h.ViewCode(),
			h.PeerJoined(),
		)
	}
	g := matchT(t, base, "pair/1")
	if g.Slot() != 1 || g.Code() != h.Code() || g.ViewCode() != h.ViewCode() {
		t.Fatalf(
			"second caller: slot %d, code %q, want slot 1 in room %q",
			g.Slot(),
			g.Code(),
			h.Code(),
		)
	}
	eventually(t, "epoch 1", func() bool { return h.Epoch() == 1 && g.Epoch() == 1 })
	for i := range 20 {
		if err := h.SendEpoch(1, fmt.Appendf(nil, "h%d", i)); err != nil {
			t.Fatal(err)
		}
		if err := g.SendEpoch(1, fmt.Appendf(nil, "g%d", i)); err != nil {
			t.Fatal(err)
		}
	}
	for i := range 20 {
		if got, want := recvEpoch(t, g, 1), fmt.Sprintf("h%d", i); got != want {
			t.Fatalf("guest got %q, want %q", got, want)
		}
		if got, want := recvEpoch(t, h, 1), fmt.Sprintf("g%d", i); got != want {
			t.Fatalf("host got %q, want %q", got, want)
		}
	}
}

func TestMatchKeysDoNotPair(t *testing.T) {
	base := startRelay2(t, relay.Config{MatchSameAddress: true})
	a := matchT(t, base, "alpha")
	b := matchT(t, base, "beta")
	if a.Slot() != 0 || b.Slot() != 0 || a.Code() == b.Code() {
		t.Fatalf(
			"different keys paired: slots %d and %d, codes %q and %q",
			a.Slot(),
			b.Slot(),
			a.Code(),
			b.Code(),
		)
	}
	// A key is case-sensitive, and the waiting callers stay unpaired.
	c := matchT(t, base, "ALPHA")
	if c.Slot() != 0 {
		t.Fatalf("a key of another case paired as slot %d", c.Slot())
	}
	d := matchT(t, base, "alpha")
	if d.Slot() != 1 || d.Code() != a.Code() {
		t.Fatalf("same key joined slot %d of room %q, want slot 1 of %q", d.Slot(), d.Code(), a.Code())
	}
	time.Sleep(50 * time.Millisecond)
	if b.PeerJoined() || b.Epoch() != 0 || c.PeerJoined() {
		t.Fatal("a caller of another key received a partner")
	}
}

func TestMatchSkipsClosedWaiter(t *testing.T) {
	base := startRelay2(t, relay.Config{MatchSameAddress: true})
	a := matchT(t, base, "leaver")
	code := a.Code()
	a.Close()
	// The room is gone once an invitation to it fails.
	eventually(t, "the waiting room to end", func() bool {
		c, err := Dial(t.Context(), base+"/v2/join?room="+strings.ToLower(code))
		if err == nil {
			c.Close()
		}
		time.Sleep(5 * time.Millisecond)
		return err != nil
	})
	b := matchT(t, base, "leaver")
	if b.Slot() != 0 || b.Code() == code {
		t.Fatalf("matched a caller that had closed: slot %d, room %q", b.Slot(), b.Code())
	}
}

func TestMatchServesWaitersInOrder(t *testing.T) {
	base := startRelay2(t, relay.Config{MatchSameAddress: true})
	first := matchT(t, base, "queue")
	// A second caller joins the first, so a third waits on its own.
	second := matchT(t, base, "queue")
	third := matchT(t, base, "queue")
	if second.Code() != first.Code() || third.Slot() != 0 || third.Code() == first.Code() {
		t.Fatalf(
			"pairing order: second in %q, third slot %d in %q; first in %q",
			second.Code(),
			third.Slot(),
			third.Code(),
			first.Code(),
		)
	}
}

func TestMatchRejectsBadInput(t *testing.T) {
	base := startRelay2(t, relay.Config{MatchSameAddress: true})
	for _, tc := range []struct{ base, key string }{
		{base, ""},
		{base, "has space"},
		{base, strings.Repeat("k", 65)},
		{base + "/path", "k"},
		{"http" + strings.TrimPrefix(base, "ws"), "k"},
	} {
		if c, err := Match(t.Context(), tc.base, tc.key); err == nil {
			c.Close()
			t.Errorf("Match(%q, %q) succeeded", tc.base, tc.key)
		}
	}
}
