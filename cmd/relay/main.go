// Command relay pairs two players by room code and forwards their messages
// for online lockstep play. See specs/relay-m16.md for the routes, limits,
// and deployment behind a TLS-terminating reverse proxy, and
// specs/relay-m51.md for per-address limits, quick match, TLS, and the admin
// view.
package main

import (
	"context"
	"crypto/tls"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/krapht-foundation/goje/cmd/relay/relay"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "relay:", err)
		os.Exit(1)
	}
}

func run() error {
	var cfg relay.Config
	addr := flag.String("addr", ":8080", "TCP address to listen on")
	admin := flag.String(
		"admin",
		"",
		"address of the unauthenticated /healthz and /stats server; bind it privately",
	)
	adminPublic := flag.Bool("admin-public", false,
		"allow -admin on an address that is not loopback or private")
	certFile := flag.String("tls-cert", "", "certificate file; serve wss with -tls-key")
	keyFile := flag.String("tls-key", "", "private key file; serve wss with -tls-cert")
	flag.IntVar(&cfg.MaxRooms, "max-rooms", 256, "most rooms open at once")
	flag.Func("origin", "allowed browser Origin; repeat for more (default: any)",
		func(origin string) error {
			cfg.Origins = append(cfg.Origins, origin)
			return nil
		})
	flag.DurationVar(&cfg.Idle, "idle", 30*time.Second, "close a paired room idle this long")
	flag.DurationVar(&cfg.JoinWindow, "join-window", 2*time.Minute,
		"close a room not joined within this time")
	flag.IntVar(&cfg.Rate, "rate", 240, "messages per second allowed on each connection")
	flag.IntVar(&cfg.MaxMessage, "max-message", 2048,
		fmt.Sprintf("largest client message in bytes, at most %d", relay.MaxMessageLimit))
	flag.DurationVar(&cfg.Rejoin, "rejoin", 30*time.Second,
		"hold a v2 player's slot this long after its connection is lost")
	flag.IntVar(&cfg.MaxPending, "max-pending", 64, "most v2 resumes waiting to authenticate")
	flag.IntVar(&cfg.ViewQueue, "view-queue", 64, "messages a spectator may fall behind")
	flag.IntVar(&cfg.MaxConns, "max-conns", 8192, "most open connections of all kinds; 0 is no limit")
	flag.IntVar(&cfg.MaxConnsPerIP, "max-conns-per-ip", 8,
		"most open connections from one address; 0 is no limit")
	flag.IntVar(&cfg.OpenRate, "open-rate", 20,
		"rooms opened or matches begun per minute from one address; 0 is no limit")
	flag.IntVar(&cfg.Strikes, "strikes", 20,
		"strikes within -strike-window that block an address; 0 never blocks")
	flag.DurationVar(&cfg.StrikeWindow, "strike-window", 10*time.Minute, "how long a strike counts")
	flag.DurationVar(&cfg.Ban, "ban", 15*time.Minute, "how long a blocked address is refused")
	flag.Func("block", "CIDR network that is always refused; repeat for more", func(v string) error {
		p, err := netip.ParsePrefix(v)
		if err != nil {
			return fmt.Errorf("parse CIDR: %w", err)
		}
		if a := p.Addr(); a.Is4In6() && p.Bits() >= 96 {
			// The relay compares IPv4 clients as IPv4 addresses.
			p = netip.PrefixFrom(a.Unmap(), p.Bits()-96)
		}
		cfg.Block = append(cfg.Block, p.Masked())
		return nil
	})
	flag.IntVar(&cfg.TrackMax, "track-max", 65536, "most addresses the relay keeps counters for")
	flag.StringVar(&cfg.ProxyHeader, "proxy-header", "",
		"header in which a trusted proxy puts the client address; set only behind that proxy")
	flag.DurationVar(&cfg.MatchWait, "match-wait", time.Minute, "how long a quick-match room waits")
	flag.BoolVar(&cfg.MatchSameAddress, "match-same-address", false,
		"let quick match seat two callers of one address; for tests and single-host setups")
	flag.BoolVar(&cfg.LogAddr, "log-addr", false, "put addresses in the log lines of blocks")
	flag.Parse()
	// Zero turns these limits off, and the relay's Config spells that as negative.
	for _, limit := range []*int{&cfg.MaxConns, &cfg.MaxConnsPerIP, &cfg.OpenRate, &cfg.Strikes} {
		if *limit == 0 {
			*limit = -1
		}
	}
	if cfg.MaxMessage > relay.MaxMessageLimit {
		return fmt.Errorf("-max-message %d is above %d", cfg.MaxMessage, relay.MaxMessageLimit)
	}
	if *admin != "" {
		if err := checkAdminAddr(*admin, *adminPublic); err != nil {
			return err
		}
	}
	cfg.Logger = slog.New(slog.NewTextHandler(os.Stderr, nil))
	tc, err := loadTLS(*certFile, *keyFile)
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	var lc net.ListenConfig
	ln, err := lc.Listen(ctx, "tcp", *addr)
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}
	rs := relay.New(cfg)
	srv := newServer(rs, tc)
	servers := []*http.Server{srv}
	served := make(chan error, 2)
	go func() { served <- serve(srv, rs.LimitListener(ln), tc != nil) }()
	cfg.Logger.Info("relay listening", "addr", ln.Addr().String(), "tls", tc != nil)
	if *admin != "" {
		aln, err := lc.Listen(ctx, "tcp", *admin)
		if err != nil {
			return errors.Join(fmt.Errorf("listen admin: %w", err), ln.Close())
		}
		asrv := newServer(rs.AdminHandler(), nil)
		servers = append(servers, asrv)
		go func() { served <- serve(asrv, aln, false) }()
		cfg.Logger.Info("relay admin listening", "addr", aln.Addr().String())
	}
	var serveErr error
	select {
	case serveErr = <-served:
		serveErr = fmt.Errorf("serve: %w", serveErr)
	case <-ctx.Done():
		cfg.Logger.Info("relay shutting down")
	}
	// Close first, so that /healthz reports the shutdown while the servers drain.
	rs.Close()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for _, s := range servers {
		if err := s.Shutdown(shutdownCtx); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serveErr = errors.Join(serveErr, fmt.Errorf("shutdown: %w", err))
		}
	}
	return serveErr
}

func serve(srv *http.Server, ln net.Listener, useTLS bool) error {
	var err error
	if useTLS {
		err = srv.ServeTLS(ln, "", "")
	} else {
		err = srv.Serve(ln)
	}
	return err //nolint:wrapcheck // The caller adds the context.
}

// newServer returns an HTTP server for h. The timeouts cover the HTTP
// exchange before the upgrade; upgraded connections set their own deadlines
// and are closed by the room timers. It speaks HTTP/1.1 only, so a WebSocket
// upgrade works over TLS.
func newServer(h http.Handler, tc *tls.Config) *http.Server {
	var protocols http.Protocols
	protocols.SetHTTP1(true)
	return &http.Server{
		Handler:   h,
		TLSConfig: tc,
		// net/http logs the address of a client whose TLS handshake or request
		// failed; the relay's log has none.
		ErrorLog:          slog.NewLogLogger(slog.DiscardHandler, slog.LevelError),
		Protocols:         &protocols,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       30 * time.Second,
		MaxHeaderBytes:    8 << 10,
	}
}

// loadTLS reads the certificate and key once. Both files are given or neither,
// and neither returns a nil configuration for plain ws.
func loadTLS(certFile, keyFile string) (*tls.Config, error) {
	if certFile == "" && keyFile == "" {
		return nil, nil //nolint:nilnil // No TLS is a valid configuration.
	}
	if certFile == "" || keyFile == "" {
		return nil, errors.New("-tls-cert and -tls-key are given together or not at all")
	}
	cert, err := tls.LoadX509KeyPair(certFile, keyFile)
	if err != nil {
		return nil, fmt.Errorf("load TLS key pair: %w", err)
	}
	return &tls.Config{
		Certificates: []tls.Certificate{cert},
		MinVersion:   tls.VersionTLS12,
		NextProtos:   []string{"http/1.1"},
	}, nil
}

// checkAdminAddr refuses an address for the unauthenticated admin server that
// is not loopback, private (RFC 1918 or unique local), or link-local, unless
// public is set. A host name other than localhost cannot be checked and is
// refused too, as is an empty host, which binds every interface.
func checkAdminAddr(addr string, public bool) error {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("-admin %q: %w", addr, err)
	}
	if public || host == "localhost" {
		return nil
	}
	ip, err := netip.ParseAddr(host)
	if err == nil && (ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast()) {
		return nil
	}
	return fmt.Errorf("-admin %q is not a loopback or private address; the admin view has no "+
		"authentication, so give -admin-public to expose it anyway", addr)
}
