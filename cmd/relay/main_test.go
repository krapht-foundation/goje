package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"io"
	"log"
	"log/slog"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/krapht-foundation/goje/cmd/relay/relay"
)

// writeCert writes a certificate for 127.0.0.1 and its key, and returns the
// files and a pool that trusts the certificate.
func writeCert(t *testing.T) (certFile, keyFile string, pool *x509.CertPool) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "relay test"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		IPAddresses:           []net.IP{net.IPv4(127, 0, 0, 1)},
		BasicConstraintsValid: true,
		IsCA:                  true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	certFile, keyFile = filepath.Join(dir, "cert.pem"), filepath.Join(dir, "key.pem")
	write := func(path, typ string, b []byte) {
		data := pem.EncodeToMemory(&pem.Block{Type: typ, Bytes: b})
		if werr := os.WriteFile(path, data, 0o600); werr != nil {
			t.Fatal(werr)
		}
	}
	write(certFile, "CERTIFICATE", der)
	write(keyFile, "EC PRIVATE KEY", keyDER)
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	pool = x509.NewCertPool()
	pool.AddCert(cert)
	return certFile, keyFile, pool
}

func TestLoadTLSNeedsBothFiles(t *testing.T) {
	certFile, keyFile, _ := writeCert(t)
	for _, files := range [][2]string{{certFile, ""}, {"", keyFile}} {
		if _, err := loadTLS(files[0], files[1]); err == nil {
			t.Errorf("loadTLS(%q, %q) succeeded", files[0], files[1])
		}
	}
	if tc, err := loadTLS("", ""); tc != nil || err != nil {
		t.Errorf("no TLS flags: %v, %v", tc, err)
	}
	if _, err := loadTLS(certFile, keyFile+".missing"); err == nil {
		t.Error("a missing key file was accepted")
	}
}

func TestServesWSS(t *testing.T) {
	certFile, keyFile, pool := writeCert(t)
	tc, err := loadTLS(certFile, keyFile)
	if err != nil {
		t.Fatal(err)
	}
	rs := relay.New(relay.Config{Logger: slog.New(slog.DiscardHandler)})
	t.Cleanup(rs.Close)
	srv := newServer(rs, tc)
	ln := listen(t)
	go func() { _ = serve(srv, ln, true) }()
	t.Cleanup(func() { srv.Close() })
	addr := ln.Addr().String()

	// The client offers HTTP/2 and is served HTTP/1.1, so the upgrade works.
	conn, err := dialTLS(t, addr, &tls.Config{
		RootCAs: pool, NextProtos: []string{"h2", "http/1.1"}, MinVersion: tls.VersionTLS12,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if got := conn.ConnectionState().NegotiatedProtocol; got != "http/1.1" {
		t.Fatalf("negotiated %q", got)
	}
	_, err = conn.Write([]byte("GET /new HTTP/1.1\r\nHost: " + addr + "\r\nUpgrade: websocket\r\n" +
		"Connection: Upgrade\r\nSec-WebSocket-Version: 13\r\nSec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==\r\n\r\n"))
	if err != nil {
		t.Fatal(err)
	}
	line, err := bufio.NewReader(conn).ReadString('\n')
	if err != nil || !strings.Contains(line, "101") {
		t.Fatalf("upgrade over TLS: %q, %v", line, err)
	}

	// Plain HTTP over TLS works for the routes that answer a status.
	client := &http.Client{
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12},
		},
	}
	req, err := http.NewRequestWithContext(
		context.Background(),
		http.MethodGet,
		"https://"+addr+"/join?room=ZZZZZZ",
		http.NoBody,
	)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound || resp.ProtoMajor != 1 {
		t.Fatalf("https request: %s %d", resp.Proto, resp.StatusCode)
	}

	// TLS 1.1 is refused.
	_, err = dialTLS(t, addr, &tls.Config{
		RootCAs: pool, MinVersion: tls.VersionTLS10, MaxVersion: tls.VersionTLS11,
	})
	if err == nil {
		t.Error("TLS 1.1 handshake succeeded")
	}
}

func TestAdminServer(t *testing.T) {
	rs := relay.New(relay.Config{Logger: slog.New(slog.DiscardHandler)})
	srv := newServer(rs.AdminHandler(), nil)
	ln := listen(t)
	go func() { _ = serve(srv, ln, false) }()
	t.Cleanup(func() { srv.Close() })
	get := func(path string) int {
		req, err := http.NewRequestWithContext(
			context.Background(),
			http.MethodGet,
			"http://"+ln.Addr().String()+path,
			http.NoBody,
		)
		if err != nil {
			t.Fatal(err)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	if get("/healthz") != http.StatusOK || get("/stats") != http.StatusOK {
		t.Fatal("admin routes do not answer 200")
	}
	rs.Close()
	if got := get("/healthz"); got != http.StatusServiceUnavailable {
		t.Fatalf("healthz after Close = %d", got)
	}
}

func listen(t *testing.T) net.Listener {
	t.Helper()
	var lc net.ListenConfig
	ln, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	return ln
}

func dialTLS(t *testing.T, addr string, cfg *tls.Config) (*tls.Conn, error) {
	t.Helper()
	d := tls.Dialer{Config: cfg}
	c, err := d.DialContext(t.Context(), "tcp", addr)
	if err != nil {
		return nil, err
	}
	return c.(*tls.Conn), nil //nolint:forcetypeassert // A TLS dialer returns a TLS connection.
}

func TestCheckAdminAddr(t *testing.T) {
	for addr, public := range map[string]bool{
		"127.0.0.1:9090": false, "[::1]:9090": false, "localhost:9090": false,
		"10.1.2.3:9090": false, "192.168.0.5:9090": false, "172.16.0.1:9090": false,
		"[fd00::1]:9090": false, "169.254.1.1:9090": false, "[fe80::1]:9090": false,
		"203.0.113.9:9090": true, ":9090": true, "0.0.0.0:9090": true,
	} {
		if err := checkAdminAddr(addr, public); err != nil {
			t.Errorf("checkAdminAddr(%q, %v) = %v", addr, public, err)
		}
		if public {
			if err := checkAdminAddr(addr, false); err == nil {
				t.Errorf("checkAdminAddr(%q, false) accepted a public address", addr)
			}
		}
	}
	for _, addr := range []string{"example.com:9090", "9090", "[2001:db8::1]:9090"} {
		if err := checkAdminAddr(addr, false); err == nil {
			t.Errorf("checkAdminAddr(%q, false) succeeded", addr)
		}
	}
}

func TestHTTPErrorsAreNotLogged(t *testing.T) {
	certFile, keyFile, _ := writeCert(t)
	tc, err := loadTLS(certFile, keyFile)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	rs := relay.New(relay.Config{Logger: slog.New(slog.DiscardHandler)})
	t.Cleanup(rs.Close)
	srv := newServer(rs, tc)
	ln := listen(t)
	go func() { _ = serve(srv, ln, true) }()
	t.Cleanup(func() { srv.Close() })
	// Plain text to a TLS port makes net/http report a handshake error.
	var d net.Dialer
	c, err := d.DialContext(t.Context(), "tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Write([]byte("GET / HTTP/1.1\r\n\r\n")); err != nil {
		t.Fatal(err)
	}
	_, _ = io.ReadAll(c)
	c.Close()
	time.Sleep(200 * time.Millisecond)
	if buf.Len() != 0 {
		t.Fatalf("net/http logged %q", buf.String())
	}
}
