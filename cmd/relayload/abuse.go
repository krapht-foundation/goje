//go:build !wasm

package main

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/krapht-foundation/goje/netlink"
	"github.com/krapht-foundation/goje/netlink/ws"
)

// abuserIP is the one address every abuse connection claims.
const abuserIP = "192.0.2.1"

var statusRE = regexp.MustCompile(`status (\d{3})`)

// tally counts how the relay answered each kind of abuse.
type tally struct {
	mu sync.Mutex
	n  map[string]int
}

func (t *tally) add(kind string, err error) {
	t.mu.Lock()
	t.n[kind+": "+outcome(err)]++
	t.mu.Unlock()
}

// outcome names how the relay ended an attempt: its HTTP refusal, the close
// code it sent, or what the connection reported.
func outcome(err error) string {
	var ce *ws.CloseError
	switch m := statusRE.FindStringSubmatch(fmt.Sprint(err)); {
	case err == nil:
		return "accepted"
	case errors.As(err, &ce):
		return fmt.Sprintf("closed %d", ce.Code)
	case m != nil:
		return "HTTP " + m[1]
	case errors.Is(err, netlink.ErrPeerLeft):
		return "not found"
	case errors.Is(err, context.DeadlineExceeded), errors.Is(err, context.Canceled):
		return "run ended first"
	case strings.Contains(err.Error(), "connection reset"):
		return "connection reset"
	}
	return "error " + err.Error()
}

// runAbuse floods the relay from one address until ctx ends and returns how it
// was answered: connections held past the per-address cap, joins of unknown
// codes, resumes of unknown tokens, oversized messages, and messages past the
// rate limit.
func runAbuse(ctx context.Context, prm *params) map[string]int {
	t := &tally{n: map[string]int{}}
	opts := ws.Options{Limit: 8192, ReadTimeout: 2 * time.Second, Header: prm.hdr(abuserIP)}
	loops := map[string]func(context.Context) error{
		"unknown join": func(ctx context.Context) error {
			c, err := netlink.DialWithHeader(ctx, prm.base+"/join?room=ZZZZZZ", prm.hdr(abuserIP))
			return closeAfter(c, err)
		},
		// netlink.Resume cannot set a header, so the first message is written
		// by hand to keep this attempt on the abuser's address.
		"unknown token": func(ctx context.Context) error {
			msg := make([]byte, 33)
			msg[0] = msgResume
			if _, err := rand.Read(msg[1:]); err != nil {
				return fmt.Errorf("token: %w", err)
			}
			return roundTrip(ctx, prm.base+"/v2/resume", opts, msg)
		},
		"oversized": func(ctx context.Context) error { return burst(ctx, prm, opts, 1, 4096) },
		"over rate": func(ctx context.Context) error { return burst(ctx, prm, opts, 2000, 16) },
	}
	// First meet the cap on one address by holding connections open, then let
	// them go so that the attempts below are judged by their own strikes.
	var held []*ws.Conn
	for range prm.abuseConn {
		c, err := ws.Dial(ctx, prm.base+"/new", opts)
		if err == nil {
			held = append(held, c)
		}
		t.add("held connection", err)
	}
	for _, c := range held {
		_ = c.Close() //nolint:errcheck // Only the relay's answer matters.
	}
	var wg sync.WaitGroup
	for kind, f := range loops {
		wg.Go(func() {
			for ctx.Err() == nil {
				t.add(kind, f(ctx))
				time.Sleep(prm.pause)
			}
		})
	}
	wg.Wait()
	return t.n
}

// msgResume is the first message of a v2 resume, specs/relay-m18.md.
const msgResume = 0x0B

// roundTrip opens url, writes first, and returns how the relay ended the
// connection.
func roundTrip(ctx context.Context, url string, opts ws.Options, first []byte) error {
	c, err := ws.Dial(ctx, url, opts)
	if err != nil {
		return err
	}
	defer c.Close() //nolint:errcheck // The relay has already ended it.
	if err := c.WriteMessage(first); err != nil {
		return err
	}
	buf := make([]byte, 64)
	for {
		if _, err := c.ReadMessage(buf); err != nil {
			return err
		}
	}
}

func closeAfter(c *netlink.Conn, err error) error {
	if err != nil {
		return err
	}
	return c.Close()
}

// burst opens a room and writes count messages of size bytes at once, then
// returns how the relay ended the connection.
func burst(ctx context.Context, prm *params, opts ws.Options, count, size int) error {
	c, err := ws.Dial(ctx, prm.base+"/new", opts)
	if err != nil {
		return err
	}
	defer c.Close() //nolint:errcheck // The relay has already ended it.
	buf := make([]byte, size)
	if _, err := c.ReadMessage(buf); err != nil { // The Welcome.
		return err
	}
	for range count {
		if err := c.WriteMessage(buf); err != nil {
			break
		}
	}
	for {
		if _, err := c.ReadMessage(buf); err != nil {
			return err
		}
	}
}
