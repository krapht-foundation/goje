//go:build !(js && wasm)

package netlink

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/krapht-foundation/goje/netlink/ws"
)

// writeTimeout bounds each write to the relay. It matches the lockstep
// session's ten-second peer timeout: a relay that accepts nothing for that
// long is gone.
const writeTimeout = 10 * time.Second

// Dial connects to a relay URL, such as ws://host:8080/new to open a room or
// ws://host:8080/join?room=CODE to join one, and returns once the relay's
// Welcome has arrived. The v2 routes /v2/new, /v2/join?room=CODE, and
// /v2/watch?room=VIEW work the same way. It blocks, so a game calls it from a
// goroutine. The context bounds connecting and waiting for the Welcome only.
func Dial(ctx context.Context, rawURL string) (*Conn, error) {
	return dial(ctx, rawURL, nil, nil)
}

// DialWithHeader is Dial with extra request headers on the opening
// handshake, for tools that stand behind a proxy header. The handshake's own
// headers cannot be overridden.
func DialWithHeader(ctx context.Context, rawURL string, header http.Header) (*Conn, error) {
	return dial(ctx, rawURL, nil, header)
}

// Match pairs the caller with another caller of the same key through the
// relay's quick match, specs/relay-m51.md, and returns once the Welcome has
// arrived. base is the relay's ws:// or wss:// URL without a path and key is
// 1 to 64 of A-Z a-z 0-9 . _ - /; anything else fails without dialing.
// Conn.Slot is 0 for the caller that waited as host and 1 for the one that
// joined it as guest. The context bounds connecting and waiting for the
// Welcome, which for a host arrives at once, before any partner is found.
func Match(ctx context.Context, base, key string) (*Conn, error) {
	return MatchWithHeader(ctx, base, key, nil)
}

// MatchWithHeader is Match with extra request headers, as DialWithHeader.
func MatchWithHeader(ctx context.Context, base, key string, header http.Header) (*Conn, error) {
	u, err := matchURL(base, key)
	if err != nil {
		return nil, err
	}
	return dial(ctx, u, nil, header)
}

// Resume takes a v2 player's slot back after ErrLost. rawURL is the relay's
// /v2/resume route, such as wss://host/v2/resume, and token the lost
// connection's ResumeToken, which is sent as the first message, never in the
// URL. It fails with ErrPeerLeft when the room has ended or the token is
// unknown, and with an error wrapping ErrLost when the relay still sees the
// old connection or the network failed, in which case trying again within
// the 30-second hold may succeed.
func Resume(ctx context.Context, rawURL string, token [32]byte) (*Conn, error) {
	return dial(ctx, rawURL, resumeMessage(token), nil)
}

func dial(ctx context.Context, rawURL string, first []byte, header http.Header) (*Conn, error) {
	// The relay prefixes each forwarded message with a header.
	wc, err := ws.Dial(
		ctx,
		rawURL,
		ws.Options{Limit: maxFrame, WriteTimeout: writeTimeout, Header: header},
	)
	if err != nil {
		return nil, dialError(err)
	}
	buf := make([]byte, maxFrame)
	// Closing the connection is the only way to interrupt a read, and a
	// cancelled Dial discards the connection anyway.
	stop := context.AfterFunc(ctx, func() {
		//nolint:errcheck // The read below reports the failure.
		_ = wc.Close()
	})
	if first != nil {
		err = wc.WriteMessage(first)
	}
	var msg []byte
	if err == nil {
		msg, err = wc.ReadMessage(buf)
	}
	if !stop() {
		err = errors.Join(ctx.Err(), err)
	}
	var w welcome
	switch {
	case err != nil && first != nil:
		err = transportError(err)
	case err == nil:
		w, err = parseFirst(msg, first != nil)
	}
	if err != nil {
		return nil, errors.Join(fmt.Errorf("netlink: welcome: %w", err), wc.Close())
	}
	c := newConn(wsTransport{wc}, w)
	go c.writeLoop()
	go readLoop(c, wc, buf)
	return c, nil
}

// refusal is a relay's answer to the handshake in the relay's terms. It matches
// its sentinel and, for a program that wants the status, the ws.ResponseError.
type refusal struct {
	text     string
	sentinel error
	cause    *ws.ResponseError
}

func (r *refusal) Error() string   { return r.text }
func (r *refusal) Unwrap() []error { return []error{r.sentinel, r.cause} }

// dialError names why the relay refused the opening handshake, in the relay's
// terms, for the refusals a game can act on. Other errors keep the ws text.
func dialError(err error) error {
	re, ok := errors.AsType[*ws.ResponseError](err)
	if !ok {
		return fmt.Errorf("netlink: %w", err)
	}
	switch {
	case re.Status == http.StatusNotFound && strings.HasPrefix(re.Body, "no such room"):
		return &refusal{
			text:     fmt.Sprintf("%v (the relay answered %s)", ErrRoomNotFound, re.StatusText),
			sentinel: ErrRoomNotFound, cause: re,
		}
	case re.Status == http.StatusServiceUnavailable:
		detail := re.StatusText
		if re.RetryAfter > 0 {
			detail += fmt.Sprintf(", retry after %d seconds", int(re.RetryAfter.Seconds()))
		}
		return &refusal{
			text:     fmt.Sprintf("%v (%s)", ErrRelayFull, detail),
			sentinel: ErrRelayFull, cause: re,
		}
	}
	return fmt.Errorf("netlink: %w", err)
}

// transportError is lost(err), except that a close frame from the relay is
// reported as the relay's own act.
func transportError(err error) error {
	if ce, ok := errors.AsType[*ws.CloseError](err); ok {
		return closedByRelay(int(ce.Code))
	}
	return lost(err)
}

// readLoop feeds the relay's messages to c until the connection fails.
func readLoop(c *Conn, wc *ws.Conn, buf []byte) {
	for {
		msg, err := wc.ReadMessage(buf)
		if err != nil {
			c.fail(transportError(err))
			return
		}
		if err := c.receive(msg); err != nil {
			c.fail(err)
			return
		}
	}
}

type wsTransport struct{ c *ws.Conn }

func (t wsTransport) write(msg []byte) error { return t.c.WriteMessage(msg) }

func (t wsTransport) close(lost bool) {
	code := uint16(1000)
	if lost {
		code = closeLost
	}
	//nolint:errcheck // The connection is finished; there is nothing to recover.
	_ = t.c.CloseWith(code)
}
