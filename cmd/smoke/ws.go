//go:build !wasm

//nolint:wrapcheck // The reader and the writer return the connection's errors, and cdp.go adds the context.
package main

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
)

// maxMessage bounds one DevTools message. A screenshot of a large canvas is the biggest, as
// base64 text, so the bound is generous and still stops a runaway peer.
const maxMessage = 256 << 20

// wsConn is the client end of a WebSocket that carries whole text messages. The DevTools
// protocol needs text frames, fragmentation, and large messages, which netlink/ws rejects on
// purpose, so this client is a separate small one. It trusts its peer: the browser that the
// command started, on the loopback interface. Reading is for one goroutine, writing for any.
type wsConn struct {
	rw   io.ReadWriteCloser
	br   *bufio.Reader
	wmu  sync.Mutex
	hdr  [14]byte
	mask [4]byte
}

// dialWS upgrades a ws:// URL. Go's HTTP client hands the connection back on a 101 response.
func dialWS(ctx context.Context, rawURL string) (*wsConn, error) {
	var key [16]byte
	if _, err := rand.Read(key[:]); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodGet,
		"http"+strings.TrimPrefix(rawURL, "ws"),
		http.NoBody,
	)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Connection", "Upgrade")
	req.Header.Set("Upgrade", "websocket")
	req.Header.Set("Sec-WebSocket-Version", "13")
	req.Header.Set("Sec-WebSocket-Key", base64.StdEncoding.EncodeToString(key[:]))
	resp, err := http.DefaultClient.Do(req) // #nosec G704 -- The loopback URL of our own browser.
	if err != nil {
		return nil, err
	}
	rw, ok := resp.Body.(io.ReadWriteCloser)
	if resp.StatusCode != http.StatusSwitchingProtocols || !ok {
		err = fmt.Errorf("the browser answered %s to the WebSocket upgrade", resp.Status)
		return nil, errors.Join(err, resp.Body.Close())
	}
	return &wsConn{rw: rw, br: bufio.NewReader(rw)}, nil
}

// read returns the next whole message, answering pings on the way. It returns io.EOF when the
// peer closes.
func (c *wsConn) read() ([]byte, error) {
	var msg []byte
	for {
		var h [2]byte
		if _, err := io.ReadFull(c.br, h[:]); err != nil {
			return nil, err
		}
		n := uint64(h[1] & 0x7f)
		switch n {
		case 126:
			var b [2]byte
			if _, err := io.ReadFull(c.br, b[:]); err != nil {
				return nil, err
			}
			n = uint64(binary.BigEndian.Uint16(b[:]))
		case 127:
			var b [8]byte
			if _, err := io.ReadFull(c.br, b[:]); err != nil {
				return nil, err
			}
			n = binary.BigEndian.Uint64(b[:])
		}
		if h[1]&0x80 != 0 || n > maxMessage-uint64(len(msg)) {
			return nil, errors.New("the browser sent a masked or oversized WebSocket frame")
		}
		payload := make([]byte, n)
		if _, err := io.ReadFull(c.br, payload); err != nil {
			return nil, err
		}
		switch op := h[0] & 0x0f; op {
		case 0x0, 0x1, 0x2:
			msg = append(msg, payload...)
			if h[0]&0x80 != 0 {
				return msg, nil
			}
		case 0x8:
			return nil, io.EOF
		case 0x9:
			if err := c.write(0xA, payload); err != nil {
				return nil, err
			}
		case 0xA:
		default:
			return nil, fmt.Errorf("the browser sent WebSocket opcode %#x", op)
		}
	}
}

// writeText sends one unfragmented text message.
func (c *wsConn) writeText(p []byte) error { return c.write(0x1, p) }

func (c *wsConn) write(op byte, p []byte) error {
	c.wmu.Lock()
	defer c.wmu.Unlock()
	h := append(c.hdr[:0], 0x80|op)
	//nolint:gosec // The conversions below are of lengths that the cases bound.
	switch n := len(p); {
	case n < 126:
		h = append(h, 0x80|byte(n))
	case n <= 0xffff:
		h = append(h, 0x80|126, byte(n>>8), byte(n))
	default:
		h = binary.BigEndian.AppendUint64(append(h, 0x80|127), uint64(n))
	}
	if _, err := rand.Read(c.mask[:]); err != nil {
		return err
	}
	h = append(h, c.mask[:]...)
	body := make([]byte, len(p))
	for i, b := range p {
		body[i] = b ^ c.mask[i%4]
	}
	_, err := c.rw.Write(append(h, body...))
	return err
}

func (c *wsConn) close() error { return c.rw.Close() }
