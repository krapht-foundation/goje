//go:build !wasm

// Command relayload opens rooms on a relay and measures it, and floods it from
// one address to show how it refuses. See specs/relay-m51.md, "Load tool".
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"time"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run returns 0 for a completed run, 1 when the relay lost or mixed up
// messages, refused players, or paired callers of different keys, and 2 for
// usage errors.
func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("relayload", flag.ContinueOnError)
	fs.SetOutput(stderr)
	prm := &params{t0: time.Now()}
	mode := fs.String("mode", "rooms", "rooms, abuse, or match")
	fs.StringVar(&prm.base, "url", "ws://127.0.0.1:8080", "relay URL, ws:// or wss:// without a path")
	fs.StringVar(&prm.header, "proxy-header", "X-Forwarded-For",
		"header carrying each client's address; start the relay with the same -proxy-header")
	fs.IntVar(&prm.rooms, "rooms", 10, "rooms mode: pairs of players")
	fs.IntVar(&prm.rate, "rate", 60, "rooms mode: messages per second from each player")
	fs.IntVar(&prm.size, "size", 64, "rooms mode: bytes in a message, at least 16")
	fs.DurationVar(&prm.duration, "duration", 10*time.Second,
		"how long players send, or abuse floods, or a caller waits for a partner")
	fs.DurationVar(&prm.poll, "poll", 2*time.Millisecond,
		"how often a player looks for messages; also the floor of measured latency")
	fs.IntVar(&prm.callers, "callers", 100, "match mode: callers")
	fs.IntVar(&prm.keys, "keys", 5, "match mode: keys the callers share")
	fs.IntVar(&prm.abuseConn, "abuse-conns", 32, "abuse mode: connections to hold open")
	fs.IntVar(
		&prm.first,
		"first-addr",
		0,
		"index of the first fake address; give each of several tools its own range",
	)
	fs.DurationVar(&prm.pause, "abuse-pause", 20*time.Millisecond,
		"abuse mode: wait between attempts of one kind; each kind runs in its own loop")
	statsURL := fs.String("stats", "", "relay /stats URL, such as http://127.0.0.1:9090/stats")
	pid := fs.Int("pid", 0, "relay process id, to report its CPU time and memory")
	if fs.Parse(args) != nil {
		return 2
	}
	if prm.rooms < 1 || prm.rate < 1 || prm.rate > 1000 || prm.size < headLen ||
		prm.duration <= 0 || prm.poll <= 0 || prm.callers < 1 || prm.keys < 1 ||
		!strings.HasPrefix(prm.base, "ws") {
		say(stderr, "relayload: invalid flag value; see -h")
		return 2
	}
	need := uint64(2*prm.rooms + prm.callers + prm.abuseConn + 64) // #nosec G115 -- Positive.
	if got, err := raiseFiles(); err != nil {
		say(stderr, "relayload: file limit:", err)
	} else if got < need {
		sayf(
			stderr,
			"relayload: the limit of %d open files is below the %d this run may need\n",
			got,
			need,
		)
	}
	ctx, stop := context.WithTimeout(context.Background(), 10*time.Minute+prm.duration)
	defer stop()
	before := stats(ctx, *statsURL)
	cpu0, rss0 := proc(*pid)
	code := 0
	start := time.Now()
	switch *mode {
	case "rooms":
		code = reportRooms(stdout, runRooms(ctx, prm), prm)
	case "match":
		code = reportMatch(stdout, runMatch(ctx, prm))
	case "abuse":
		actx, cancel := context.WithTimeout(ctx, prm.duration)
		counts := runAbuse(actx, prm)
		cancel()
		for _, k := range slices.Sorted(maps.Keys(counts)) {
			sayf(stdout, "%-50s %d\n", k, counts[k])
		}
	default:
		say(stderr, "relayload: unknown mode", *mode)
		return 2
	}
	wall := time.Since(start)
	if *pid != 0 {
		cpu1, rss1 := proc(*pid)
		sayf(stdout, "relay cpu %.1f%% of one core (%.2fs over %.1fs), rss %d KiB -> %d KiB\n",
			100*(cpu1-cpu0)/wall.Seconds(), cpu1-cpu0, wall.Seconds(), rss0, rss1)
	}
	if after := stats(ctx, *statsURL); after != nil {
		for _, k := range slices.Sorted(maps.Keys(after)) {
			sayf(stdout, "stats %-28s %v -> %v\n", k, before[k], after[k])
		}
	}
	return code
}

func reportRooms(w io.Writer, r *roomsResult, prm *params) int {
	sayf(w, "rooms %d connected, %d failed; players failed during the run %d\n",
		r.connected, r.failed, r.deadPlayers)
	sayf(w, "messages sent %d, received %d, lost %d, repeated %d, reordered %d, send queue full %d\n",
		r.sent, r.got, r.lost, r.dups, r.reordered, r.qfull)
	sayf(w, "connect (per room, two players) p50 %v p99 %v max %v\n",
		r.connect.quantile(.5), r.connect.quantile(.99), r.connect.peak())
	sayf(w, "latency p50 %v p99 %v p99.9 %v max %v (poll %v)\n",
		r.latency.quantile(.5), r.latency.quantile(.99), r.latency.quantile(.999),
		r.latency.peak(), prm.poll)
	if r.firstErr != nil {
		say(w, "first error:", r.firstErr)
	}
	if r.failed+r.deadPlayers > 0 || r.lost+r.dups+r.reordered > 0 {
		return 1
	}
	return 0
}

func reportMatch(w io.Writer, r *matchResult) int {
	sayf(w, "callers %d, matched %d, rooms made %d, pairs with different keys %d\n",
		r.callers, r.matched, r.rooms, r.mismatched)
	sayf(w, "time to match p50 %v p99 %v max %v\n",
		r.wait.quantile(.5), r.wait.quantile(.99), r.wait.peak())
	if r.firstErr != nil {
		say(w, "first error:", r.firstErr)
	}
	if r.matched != r.callers || r.mismatched > 0 {
		return 1
	}
	return 0
}

// stats reads the relay's /stats as numbers named by their path, or returns
// nil when there is no URL or it cannot be read.
func stats(ctx context.Context, url string) map[string]float64 {
	if url == "" {
		return nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, http.NoBody)
	if err != nil {
		return nil
	}
	resp, err := http.DefaultClient.Do(req) // #nosec G704 -- The operator names the URL.
	if err != nil {
		return nil
	}
	defer resp.Body.Close() //nolint:errcheck // Read only.
	var tree map[string]any
	if json.NewDecoder(resp.Body).Decode(&tree) != nil {
		return nil
	}
	flat := map[string]float64{}
	var walk func(string, map[string]any)
	walk = func(prefix string, m map[string]any) {
		for k, v := range m {
			switch v := v.(type) {
			case float64:
				flat[prefix+k] = v
			case map[string]any:
				walk(prefix+k+".", v)
			}
		}
	}
	walk("", tree)
	return flat
}

// proc returns the CPU seconds and resident KiB of process pid from ps, or
// zeros when there is none. Its time column reads [[dd-]hh:]mm:ss[.cc].
func proc(pid int) (cpu float64, rssKiB int) {
	if pid == 0 {
		return 0, 0
	}
	// #nosec G204 -- The pid is an int.
	out, err := exec.CommandContext(context.Background(), "ps", "-o", "time=,rss=", "-p", strconv.Itoa(pid)).
		Output()
	if err != nil {
		return 0, 0
	}
	f := strings.Fields(string(out))
	if len(f) != 2 {
		return 0, 0
	}
	rssKiB, _ = strconv.Atoi(f[1]) //nolint:errcheck // A bad column reads as zero.
	t := f[0]
	if d, rest, ok := strings.Cut(t, "-"); ok {
		days, _ := strconv.Atoi(d) //nolint:errcheck // As above.
		cpu = float64(days) * 86400
		t = rest
	}
	var sec float64
	for part := range strings.SplitSeq(t, ":") {
		v, _ := strconv.ParseFloat(part, 64) //nolint:errcheck // As above.
		sec = sec*60 + v
	}
	return cpu + sec, rssKiB
}

// say and sayf write report lines.
func say(w io.Writer, a ...any) { sayf(w, "%s", fmt.Sprintln(a...)) }

func sayf(w io.Writer, format string, a ...any) {
	if _, err := fmt.Fprintf(w, format, a...); err != nil {
		slog.Error("write output", "error", err)
	}
}
