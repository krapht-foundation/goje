//go:build !wasm

package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseSteps(t *testing.T) {
	steps, err := parseSteps(strings.NewReader(`
# A comment line.
wait 30            # ticks
wait 250ms
key Enter
key ArrowRight 12
keydown shift
keyup shift
move 1 2
click 10.5 20 right
drag 0 0 50 50
wheel 5 5 -120
wheel 5 5 -120 30
touch 4 4
touch 4 4 8 8
expect-hash-changed
expect-hash-equal
expect-no-console-error
screenshot out/a.png
`))
	if err != nil {
		t.Fatal(err)
	}
	if len(steps) != 17 || steps[0].line != 3 || steps[3].text != "key ArrowRight 12" {
		t.Errorf("got %d steps, first at line %d, fourth %q", len(steps), steps[0].line, steps[3].text)
	}
	for _, bad := range []string{
		"jump", "wait", "wait -1", "wait 2000000", "wait 5s", "key", "key Enter 1 2", "key Enter x",
		"keydown a 3", "key nonsense", "click 1", "click 1 2 middle", "click a b", "drag 1 2 3",
		"wheel 1 2", "touch 1 2 3", "move 1 2 3", "expect-hash-changed now", "screenshot a.jpg", "screenshot",
	} {
		if _, err := parseSteps(strings.NewReader("wait 1\n" + bad + "\n")); err == nil ||
			!strings.Contains(err.Error(), "line 2") {
			t.Errorf("%q: error %v, want one naming line 2", bad, err)
		}
	}
}

func TestLookupKey(t *testing.T) {
	for name, want := range map[string]key{
		"a": {"KeyA", "a", 65, 0}, "KeyZ": {"KeyZ", "z", 90, 0}, "7": {"Digit7", "7", '7', 0},
		"Digit0": {"Digit0", "0", '0', 0}, "F5": {"F5", "F5", 116, 0}, "f12": {"F12", "F12", 123, 0},
		"esc": {"Escape", "Escape", 27, 0}, "Left": {"ArrowLeft", "ArrowLeft", 37, 0},
		"space": {"Space", " ", 32, 0}, "Shift": {"ShiftLeft", "Shift", 16, modShift},
		"minus": {"Minus", "-", 189, 0},
	} {
		if got, err := lookupKey(name); err != nil || got != want {
			t.Errorf("lookupKey(%q) = %+v, %v; want %+v", name, got, err, want)
		}
	}
	for _, name := range []string{"", "f0", "f13", "f1x", "digit", "keyab", "enterx"} {
		if _, err := lookupKey(name); err == nil {
			t.Errorf("lookupKey(%q) succeeded", name)
		}
	}
}

// echoServer answers a WebSocket upgrade and then runs serve on the raw connection.
func echoServer(t *testing.T, serve func(net.Conn)) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, rw, err := w.(http.Hijacker).Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		defer conn.Close()
		_, _ = rw.WriteString(
			"HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n\r\n",
		)
		_ = rw.Flush()
		serve(conn)
	}))
	t.Cleanup(srv.Close)
	return "ws" + strings.TrimPrefix(srv.URL, "http")
}

func TestWebSocketMessages(t *testing.T) {
	big := bytes.Repeat([]byte("x"), 70_000) // Needs the 8-byte length.
	got := make(chan []byte, 1)
	url := echoServer(t, func(conn net.Conn) {
		frame := func(op byte, payload []byte) []byte {
			f := []byte{op}
			switch n := len(payload); {
			case n < 126:
				f = append(f, byte(n))
			case n <= 0xffff:
				f = append(f, 126, byte(n>>8), byte(n))
			default:
				f = binary.BigEndian.AppendUint64(append(f, 127), uint64(n))
			}
			return append(f, payload...)
		}
		// A ping between the two halves of a fragmented message, then a 70,000-byte message.
		for _, f := range [][]byte{
			frame(0x01, []byte("hel")), frame(0x89, []byte("p")), frame(0x80, []byte("lo")),
			frame(0x81, big),
		} {
			_, _ = conn.Write(f)
		}
		// The client's frame is masked, and so is its answer to the ping.
		pong := make([]byte, 7) // Header, mask, and one payload byte.
		_, _ = io.ReadFull(conn, pong)
		hdr := make([]byte, 6)
		_, _ = io.ReadFull(conn, hdr)
		text := make([]byte, hdr[1]&0x7f)
		_, _ = io.ReadFull(conn, text)
		for i := range text {
			text[i] ^= hdr[2+i%4]
		}
		got <- append([]byte{hdr[0], pong[6] ^ pong[2]}, text...) // [first byte, pong payload, text...]
	})
	c, err := dialWS(t.Context(), url)
	if err != nil {
		t.Fatal(err)
	}
	defer c.close()
	for _, want := range [][]byte{[]byte("hello"), big} {
		msg, err := c.read()
		if err != nil || !bytes.Equal(msg, want) {
			t.Fatalf("read: %d bytes, %v; want %d bytes", len(msg), err, len(want))
		}
	}
	if err := c.writeText([]byte("ok?")); err != nil {
		t.Fatal(err)
	}
	if received, want := string(<-got), "\x81pok?"; received != want {
		t.Errorf("the server received %q, want %q", received, want)
	}
}

func TestWebSocketRefusesUpgrade(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	defer srv.Close()
	if _, err := dialWS(t.Context(), "ws"+strings.TrimPrefix(srv.URL, "http")); err == nil {
		t.Error("a 404 answer was taken for a WebSocket")
	}
}

// fakePage stands for a game's web build: it counts ticks and keeps a hash of the input it saw,
// and it publishes both through window.gojeDebug only with ?debug=1, as the real host does.
const fakePage = `<!doctype html><link rel="icon" href="data:,"><canvas id="goje" width="64" height="48" tabindex="0" style="width:100%;height:100%"></canvas>
<script>
let tick = 0, hash = 1;
const mix = (n) => { hash = (Math.imul(hash, 31) + n) >>> 0; };
setInterval(() => tick++, 16);
const canvas = document.getElementById("goje");
canvas.focus();
addEventListener("keydown", e => { mix(e.code.length + (e.shiftKey ? 1000 : 0)); if (e.code === "KeyB") console.error("boom"); if (e.code === "KeyS" && e.shiftKey) console.error("shifted"); });
addEventListener("mousedown", e => mix(100 + e.button));
addEventListener("mousemove", e => { if (e.buttons) mix(7); });
addEventListener("pointerdown", e => { if (e.pointerType === "touch") mix(200); });
addEventListener("wheel", e => mix(300 + Math.sign(e.deltaY)));
if (new URLSearchParams(location.search).get("debug") === "1") {
  Object.defineProperty(window, "gojeDebug", { value: Object.freeze({
    get tick() { return tick; }, get hash() { return hash.toString(16).padStart(16, "0"); }, width: 64, height: 48,
  }) });
}
</script>`

func TestPlayAgainstFakePage(t *testing.T) {
	if _, err := findBrowser(""); err != nil {
		t.Skip(err)
	}
	dir := t.TempDir()
	for name, content := range map[string]string{"index.html": fakePage, "game.wasm": ""} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		name, steps, failure string
	}{
		{name: "input reaches the page", steps: `
wait 3
expect-hash-equal
key ArrowRight 4
expect-hash-changed
key a
expect-hash-changed
keydown shift
key a
keyup shift
expect-hash-changed
click 10 10
expect-hash-changed
click 10 10 right
expect-hash-changed
drag 5 5 40 30
expect-hash-changed
wheel 20 20 -100
expect-hash-changed
touch 12 12
expect-hash-changed
move 3 3
expect-hash-equal
wait 100ms
screenshot shots/a.png
expect-no-console-error
`},
		{name: "a hash that stayed put", steps: "wait 2\nexpect-hash-equal\nexpect-hash-changed\n", failure: "step 3, line 3"},
		{name: "a hash that moved", steps: "key a\nexpect-hash-equal\n", failure: "step 2, line 2"},
		{name: "a held modifier reaches the page", steps: "key s\nexpect-no-console-error\nkeydown shift\nkey s\nkeyup shift\nexpect-no-console-error\n", failure: "shifted"},
		{name: "a console error", steps: "key b\nexpect-no-console-error\n", failure: "boom"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			steps := filepath.Join(t.TempDir(), "steps.txt")
			if err := os.WriteFile(steps, []byte(tc.steps), 0o600); err != nil {
				t.Fatal(err)
			}
			out := t.TempDir()
			var stdout, stderr bytes.Buffer
			code := run([]string{"-web", dir, "-out", out, "-scale", "2", steps}, &stdout, &stderr)
			if tc.failure == "" {
				if code != 0 {
					t.Fatalf("exit %d: %s", code, stderr.String())
				}
				shot, err := os.ReadFile(filepath.Join(out, "shots", "a.png"))
				if err != nil || !bytes.HasPrefix(shot, []byte("\x89PNG")) {
					t.Errorf("the screenshot was not written: %v", err)
				}
				return
			}
			if code != 1 || !strings.Contains(stderr.String(), tc.failure) {
				t.Fatalf("exit %d, stderr %q; want 1 and %q", code, stderr.String(), tc.failure)
			}
			if _, err := os.Stat(filepath.Join(out, "failure.png")); err != nil {
				t.Errorf("no picture of the failure: %v", err)
			}
		})
	}
}

func TestRunUsage(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run(nil, &stdout, &stderr); code != 2 {
		t.Errorf("no step file: exit %d, want 2", code)
	}
	steps := filepath.Join(t.TempDir(), "steps.txt")
	if err := os.WriteFile(steps, []byte("jump\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if code := run(
		[]string{steps},
		&stdout,
		&stderr,
	); code != 2 ||
		!strings.Contains(stderr.String(), "line 1") {
		t.Errorf("bad step: exit %d, %q", code, stderr.String())
	}
	if err := os.WriteFile(steps, []byte("wait 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if code := run([]string{"-web", t.TempDir(), steps}, &stdout, &stderr); code != 2 ||
		!strings.Contains(stderr.String(), "goje build") {
		t.Errorf("no build: exit %d, %q", code, stderr.String())
	}
}

func TestNoBrowser(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	if _, err := findBrowser("definitely-not-a-browser"); err == nil {
		t.Error("a missing -browser was accepted")
	}
	var buf bytes.Buffer
	dir := t.TempDir()
	for _, name := range []string{"index.html", "game.wasm"} {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	steps := filepath.Join(t.TempDir(), "steps.txt")
	if err := os.WriteFile(steps, []byte("wait 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := findBrowser(""); errors.Is(err, errNoBrowser) {
		if code := run(
			[]string{"-web", dir, steps},
			io.Discard,
			&buf,
		); code != 3 ||
			!strings.Contains(buf.String(), "no Chromium") {
			t.Errorf("exit %d, %q; want 3 and the message", code, buf.String())
		}
	}
}
