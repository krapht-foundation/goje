package relay

import (
	"encoding/json"
	"log/slog"
	"regexp"
	"strings"
	"testing"
	"time"
)

// loggedRelay starts a relay whose log goes to the returned buffer.
func loggedRelay(tb testing.TB, cfg Config, every time.Duration) (testRelay, *syncBuffer) {
	tb.Helper()
	var buf syncBuffer
	return startWith(tb, cfg, func(s *Server) {
		s.cfg.Logger = slog.New(slog.NewTextHandler(&buf, nil))
		if every > 0 {
			s.refusalLogEvery = every
		}
	}), &buf
}

// closedCounts returns the rooms_closed counters of /stats by key.
func closedCounts(tb testing.TB, r testRelay) map[string]float64 {
	tb.Helper()
	data, err := json.Marshal(r.statsView())
	if err != nil {
		tb.Fatal(err)
	}
	var v struct {
		Closed map[string]float64 `json:"rooms_closed"`
	}
	if err := json.Unmarshal(data, &v); err != nil {
		tb.Fatal(err)
	}
	return v.Closed
}

var reasonRE = regexp.MustCompile(`msg="room closed" room=\w+ reason=(\w+)`)

func TestClosedRoomLogsTheWordThatStatsCounts(t *testing.T) {
	for _, tc := range []struct {
		word string
		cfg  Config
		run  func(*testing.T, testRelay)
	}{
		{"left", Config{}, func(t *testing.T, r testRelay) {
			t.Helper()
			_, g := pair(t, r)
			g.Close()
		}},
		{"lost", Config{}, func(t *testing.T, r testRelay) {
			t.Helper()
			// A client that vanishes without a close frame.
			rawUpgrade(t, r.url, "/new", "").Close()
		}},
		{"idle", Config{Idle: 50 * time.Millisecond}, func(t *testing.T, r testRelay) { t.Helper(); pair(t, r) }},
		{"join_window", Config{JoinWindow: 50 * time.Millisecond}, func(t *testing.T, r testRelay) { t.Helper(); host(t, r) }},
		{"rejoin", Config{Rejoin: 50 * time.Millisecond, Idle: time.Hour}, func(t *testing.T, r testRelay) {
			t.Helper()
			pair2(t, r).h.CloseWith(4000)
		}},
		{"shutdown", Config{}, func(t *testing.T, r testRelay) {
			t.Helper()
			host(t, r)
			r.Close()
		}},
		{"violation", Config{}, func(t *testing.T, r testRelay) {
			t.Helper()
			h, _ := pair(t, r)
			send(t, h, nil)
		}},
	} {
		t.Run(tc.word, func(t *testing.T) {
			r, buf := loggedRelay(t, tc.cfg, 0)
			tc.run(t, r)
			waitFor(t, "the room to be counted", func() bool { return closedCounts(t, r)[tc.word] == 1 })
			waitFor(t, "the room to be logged", func() bool { return reasonRE.MatchString(buf.String()) })
			counts := closedCounts(t, r)
			for key, n := range counts {
				if (key == tc.word) != (n == 1) || n > 1 {
					t.Errorf("rooms_closed = %v, want only %q counted", counts, tc.word)
				}
			}
			lines := reasonRE.FindAllStringSubmatch(buf.String(), -1)
			if len(lines) != 1 || lines[0][1] != tc.word {
				t.Errorf("room closed lines %q, want one with reason=%s\n%s", lines, tc.word, buf.String())
			}
		})
	}
}

func TestRefusalsAreLoggedOncePerReasonPerInterval(t *testing.T) {
	const every = 300 * time.Millisecond
	r, buf := loggedRelay(t, Config{MaxRooms: 1}, every)
	host(t, r)
	refuse := func() { status(t, r.url+"/new", nil) }
	count := func(s string) int { return strings.Count(buf.String(), s) }

	for range 5 {
		refuse()
	}
	if got := count("msg=\"request refused\" reason=max_rooms"); got != 1 {
		t.Fatalf("%d lines for 5 refusals in one interval, want 1:\n%s", got, buf.String())
	}
	if strings.Contains(buf.String(), "suppressed") {
		t.Fatalf("the first line reports suppressed refusals:\n%s", buf.String())
	}
	// Another reason has its own allowance.
	status(t, r.url+"/join?room=AAAAAA", nil)
	if got := count("msg=\"request refused\" reason=not_found"); got != 1 {
		t.Fatalf("%d not_found lines, want 1:\n%s", got, buf.String())
	}
	time.Sleep(every + 50*time.Millisecond)
	refuse()
	if got := count("msg=\"request refused\" reason=max_rooms suppressed=4"); got != 1 {
		t.Fatalf("no line with the 4 suppressed refusals:\n%s", buf.String())
	}
}
