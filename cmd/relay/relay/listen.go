package relay

import (
	"net"
	"net/netip"
	"sync"
)

// rawHeadroom is how many times the connection limits the listener allows,
// before a request is parsed. The per-address limit of the handlers is
// exact; this one only stops a host from holding sockets that never send a
// request.
const rawHeadroom = 2

// LimitListener returns ln with a cap on the connections that have been
// accepted and not yet closed, which includes those whose request has not
// arrived and so are invisible to the limits of the handlers. Beyond twice
// Config.MaxConns in total, or twice Config.MaxConnsPerIP from one address, an
// accepted connection is closed at once. The per-address cap needs the peer to
// be the client, so it applies only without Config.ProxyHeader.
func (s *Server) LimitListener(ln net.Listener) net.Listener {
	return &limitListener{Listener: ln, s: s, per: map[netip.Addr]int{}}
}

type limitListener struct {
	net.Listener
	s *Server

	mu    sync.Mutex
	total int
	per   map[netip.Addr]int
}

func (l *limitListener) Accept() (net.Conn, error) {
	for {
		c, err := l.Listener.Accept()
		if err != nil {
			return nil, err //nolint:wrapcheck // The server tests for net.ErrClosed.
		}
		if tc, ok := l.admit(c); ok {
			return tc, nil
		}
		closeNet(c)
	}
}

func (l *limitListener) admit(c net.Conn) (net.Conn, bool) {
	cfg := &l.s.cfg
	var key netip.Addr
	if cfg.ProxyHeader == "" && cfg.MaxConnsPerIP > 0 {
		if ap, err := netip.ParseAddrPort(c.RemoteAddr().String()); err == nil {
			key = addrKey(ap.Addr().WithZone("").Unmap())
		}
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if cfg.MaxConns > 0 && l.total >= rawHeadroom*cfg.MaxConns {
		return nil, false
	}
	if key.IsValid() && l.per[key] >= rawHeadroom*cfg.MaxConnsPerIP {
		return nil, false
	}
	l.total++
	if key.IsValid() {
		l.per[key]++
	}
	return &limitedConn{Conn: c, l: l, key: key}, true
}

func (l *limitListener) release(key netip.Addr) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.total--
	if key.IsValid() {
		l.per[key]--
		if l.per[key] <= 0 {
			delete(l.per, key)
		}
	}
}

// limitedConn gives its place back when it is closed, which the HTTP server
// does for a finished request and the WebSocket code does for a room.
type limitedConn struct {
	net.Conn
	l    *limitListener
	key  netip.Addr
	once sync.Once
}

func (c *limitedConn) Close() error {
	c.once.Do(func() { c.l.release(c.key) })
	return c.Conn.Close() //nolint:wrapcheck // A connection's error is passed through.
}

func closeNet(c net.Conn) {
	//nolint:errcheck // The connection is being refused; there is nothing to recover.
	_ = c.Close()
}
